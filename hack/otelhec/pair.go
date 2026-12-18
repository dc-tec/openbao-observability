package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	splunkImage = "splunk/splunk:10.4@sha256:" +
		"7611898413f3141a1fbc0fd40f8682bf931db3ab13b700df0bbb52b9096b1282"
	splunkBuild    = "9074c80013a8"
	splunkPassword = "Synthetic-qualification-98-only"
)

type splunkPairEvidence struct {
	Splunk                string `json:"splunk"`
	Collector             string `json:"collector"`
	Outcome               string `json:"outcome"`
	Version               string `json:"version,omitempty"`
	Metrics               string `json:"metrics,omitempty"`
	Logs                  string `json:"logs,omitempty"`
	CollectorConfigSHA256 string `json:"collector_config_sha256,omitempty"`
}

type splunkAPI struct {
	ctx     context.Context
	address string
	client  *http.Client
}

func newSplunkAPI(ctx context.Context, address string) *splunkAPI {
	return &splunkAPI{ctx: ctx, address: address, client: &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{
			// This owned disposable bridge uses Splunk's generated self-signed certificate.
			InsecureSkipVerify: true, // #nosec G402 -- Local synthetic endpoint only.
		}},
	}}
}

func (api *splunkAPI) read(path string, values url.Values) ([]byte, error) {
	method := http.MethodGet
	var body io.Reader
	if values != nil {
		method = http.MethodPost
		body = strings.NewReader(values.Encode())
	}
	request, err := http.NewRequestWithContext(api.ctx, method, api.address+path, body)
	if err != nil {
		return nil, err
	}
	request.SetBasicAuth("admin", splunkPassword)
	if values != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	response, err := api.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("synthetic Splunk API HTTP %d", response.StatusCode)
	}
	return data, nil
}

func checkSplunkRunning(ctx context.Context, name string) error {
	state, err := docker(ctx, "inspect", "--format", "{{.State.Status}} {{.State.ExitCode}}", name)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(state)) != "running 0" {
		return fmt.Errorf("container stopped before Splunk was ready (status and exit code: %s), see splunk-startup.log",
			strings.TrimSpace(string(state)))
	}
	return nil
}

func (api *splunkAPI) waitReady(name string) ([]byte, error) {
	for range 120 {
		info, err := api.read("/services/server/info?output_mode=json", nil)
		if err == nil {
			return info, nil
		}
		if err = checkSplunkRunning(api.ctx, name); err != nil {
			return nil, err
		}
		select {
		case <-api.ctx.Done():
			return nil, api.ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
	return nil, errors.New("local Splunk server did not become ready within ten minutes")
}

func splunkVersion(info []byte) (string, error) {
	var server struct {
		Entry []struct {
			Content struct {
				Version string `json:"version"`
				Build   string `json:"build"`
			}
		}
	}
	if err := json.Unmarshal(info, &server); err != nil {
		return "", err
	}
	if len(server.Entry) != 1 || server.Entry[0].Content.Version != "10.4.6" ||
		server.Entry[0].Content.Build != splunkBuild {
		return "", errors.New("local Splunk binary does not match approved 10.4.6")
	}
	return server.Entry[0].Content.Version, nil
}

func (api *splunkAPI) configureHEC() error {
	settings := url.Values{"disabled": {"0"}, "enableSSL": {"0"}}
	if _, err := api.read("/services/data/inputs/http/http", settings); err != nil {
		return err
	}
	inputs, err := api.read("/services/data/inputs/http?output_mode=json", nil)
	if err != nil {
		return err
	}
	var existing struct {
		Entry []struct {
			Name    string
			Content struct {
				Token string `json:"token"`
			}
		}
	}
	if err = json.Unmarshal(inputs, &existing); err != nil {
		return err
	}
	path := "/services/data/inputs/http"
	values := url.Values{
		"name":     {"synthetic-qualification"},
		"token":    {fixtureToken},
		"disabled": {"0"},
		"index":    {"openbao_audit"},
		"indexes":  {"openbao_metrics,openbao_audit,openbao_operational,openbao_completed,openbao_platform"},
	}
	for _, entry := range existing.Entry {
		if entry.Content.Token == fixtureToken {
			path += "/" + url.PathEscape(entry.Name)
			values.Del("name")
			values.Del("token")
			break
		}
	}
	_, err = api.read(path, values)
	return err
}

func (f *fixture) pullSplunk(ctx context.Context) error {
	if _, err := docker(ctx, "pull", "--platform=linux/amd64", splunkImage); err != nil {
		return err
	}
	return f.recordImage(ctx, splunkImage, "splunk-image.json")
}

func (f *fixture) startSplunk(ctx context.Context, name string) (*splunkAPI, error) {
	root, err := filepath.Abs(".")
	if err != nil {
		return nil, err
	}
	args := []string{
		"run", "--detach", "--platform=linux/amd64", "--name", name, "--hostname", "splunk",
		"--network", f.network, "--network-alias", "splunk", "--user", "0", "--entrypoint", "/bin/sh",
		// Omit the source so Docker creates an empty, anonymous volume for this run alone.
		"--mount", "type=volume,target=/opt/splunk/var,volume-nocopy",
		"--env", "SPLUNK_START_ARGS=--accept-license",
		"--env", "SPLUNK_GENERAL_TERMS=--accept-sgt-current-at-splunk-com",
		"--env", "SPLUNK_PASSWORD=" + splunkPassword, "--env", "SPLUNK_HEC_TOKEN=" + fixtureToken,
	}
	for target, source := range map[string]string{
		"/openbao/profile":      "generated/splunk/app/openbao_observability",
		"/openbao/indexes.conf": "examples/splunk/local/indexes.conf",
		"/openbao/start.sh":     "examples/splunk/local/start.sh",
		"/openbao/storage.py":   "hack/splunk/qualification_storage.py",
	} {
		args = append(args, "--mount", "type=bind,source="+filepath.Join(root, source)+",target="+target+",readonly")
	}
	args = append(args, splunkImage, "-ec",
		"/usr/bin/python3 -I -S /openbao/storage.py && exec /bin/sh /openbao/start.sh")
	if _, err = docker(ctx, args...); err != nil {
		return nil, err
	}
	address, err := f.containerIP(ctx, name)
	if err != nil {
		return nil, errors.Join(err, checkSplunkRunning(ctx, name))
	}
	return newSplunkAPI(ctx, "https://"+address+":8089"), nil
}

func (f *fixture) containerIP(ctx context.Context, name string) (string, error) {
	format := `{{(index .NetworkSettings.Networks "` + f.network + `").IPAddress}}`
	raw, err := docker(ctx, "inspect", "--format", format, name)
	if err != nil {
		return "", err
	}
	address := strings.TrimSpace(string(raw))
	if net.ParseIP(address) == nil {
		return "", errors.New("qualification container has no address on the owned network")
	}
	return address, nil
}

func pairCollectorConfig(source []byte, target string) ([]byte, error) {
	config, err := fixtureConfig(source, target, "http://splunk:8088/services/collector")
	if err != nil {
		return nil, err
	}
	var document yaml.Node
	if err = yaml.Unmarshal(config, &document); err != nil {
		return nil, err
	}
	audit, err := responseConfig(source, "http://splunk:8088/services/collector")
	if err != nil {
		return nil, err
	}
	var auditDoc yaml.Node
	if err = yaml.Unmarshal(audit, &auditDoc); err != nil {
		return nil, err
	}
	rootConfig := document.Content[0]
	receivers, err := lookup(rootConfig, "receivers")
	if err != nil {
		return nil, err
	}
	otlpReceiver, err := lookup(auditDoc.Content[0], "receivers", "otlp")
	if err != nil {
		return nil, err
	}
	put(receivers, "otlp", otlpReceiver)
	exporters, err := lookup(rootConfig, "exporters")
	if err != nil {
		return nil, err
	}
	auditExporter, err := lookup(auditDoc.Content[0], "exporters", "splunk_hec/audit")
	if err != nil {
		return nil, err
	}
	put(exporters, "splunk_hec/audit", auditExporter)
	pipelines, err := lookup(rootConfig, "service", "pipelines")
	if err != nil {
		return nil, err
	}
	logsPipeline, err := lookup(auditDoc.Content[0], "service", "pipelines", "logs")
	if err != nil {
		return nil, err
	}
	put(pipelines, "logs", logsPipeline)
	combined, err := yaml.Marshal(rootConfig)
	if err != nil {
		return nil, err
	}
	return addProbes(source, combined, target)
}

func (f *fixture) startCollector(ctx context.Context, name, image, config string) (string, error) {
	uid := strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid())
	_, err := docker(ctx, "run", "--detach", "--name", name, "--network", f.network,
		"--add-host", "host.docker.internal:"+f.gateway, "--read-only", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--user", uid,
		"--volume", filepath.Join(f.directory, config)+":/qualification.yaml:ro", image, "--config=/qualification.yaml")
	if err != nil {
		return "", err
	}
	return f.containerIP(ctx, name)
}

func sendPairLogs(ctx context.Context, client *http.Client, endpoint string) error {
	for range 60 {
		status, _, err := postOTLP(ctx, client, endpoint, 8)
		if err == nil {
			if status == http.StatusOK {
				return nil
			}
			return fmt.Errorf("pair OTLP HTTP %d", status)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return errors.New("pair collector did not accept synthetic logs")
}

func (api *splunkAPI) query(search string) ([]byte, error) {
	return api.read("/services/search/jobs/export", url.Values{
		"search": {search}, "output_mode": {"json"}, "earliest_time": {"-10m"},
	})
}

func (f *fixture) awaitIndexed(api *splunkAPI) error {
	metricSearch := `| mstats latest(_value) AS value WHERE index=openbao_metrics metric_name=vault_core_active ` +
		`BY openbao_namespace scrape_scheme scrape_metrics_path | sort openbao_namespace`
	logSearch := `search index=openbao_audit "synthetic-record-" | stats count AS count dc(_raw) AS distinct`
	probeSearch := `| mstats latest(_value) AS value WHERE index=openbao_metrics metric_name=probe_success ` +
		`cluster=compose scrape_profile=external BY job | sort job`
	var metrics, logs, probes []byte
	passed := false
	for range 60 {
		var err error
		metrics, err = api.query(metricSearch)
		if err != nil {
			return err
		}
		logs, err = api.query(logSearch)
		if err != nil {
			return err
		}
		probes, err = api.query(probeSearch)
		if err != nil {
			return err
		}
		if validateIndexed(metrics, logs) == nil && checkIndexedProbes(probes) == nil {
			passed = true
			break
		}
		select {
		case <-api.ctx.Done():
			return api.ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if err := f.write("splunk-metrics-search.jsonl", metrics); err != nil {
		return err
	}
	if err := f.write("splunk-logs-search.jsonl", logs); err != nil {
		return err
	}
	if err := f.write("splunk-probes-search.jsonl", probes); err != nil {
		return err
	}
	err := f.indexedDiagnostics(api)
	if !passed {
		return errors.Join(err, errors.New("indexed metrics, probe or log assertions failed"))
	}
	return err
}

func (f *fixture) finishSplunk(name string, collectors []string) error {
	cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, item := range collectors {
		_, _ = docker(cleanup, "rm", "--force", "--volumes", item)
	}
	logs, logErr := docker(cleanup, "logs", name)
	// Startup can include the public synthetic password; do not retain raw logs.
	logs = []byte(redactFixture(string(logs)))
	_, removeErr := docker(cleanup, "rm", "--force", "--volumes", name)
	return errors.Join(logErr, removeErr, f.write("splunk-startup.log", logs))
}

func (f *fixture) splunkPair(ctx context.Context, collector string) (evidence *splunkPairEvidence, pairErr error) {
	evidence = &splunkPairEvidence{Splunk: splunkImage, Collector: collector, Outcome: "failed"}
	if err := f.pullSplunk(ctx); err != nil {
		return evidence, err
	}
	name := f.name + "-splunk"
	collectors := make([]string, 0, 1)
	defer func() { pairErr = errors.Join(pairErr, f.finishSplunk(name, collectors)) }()
	api, err := f.startSplunk(ctx, name)
	if err != nil {
		return evidence, err
	}
	info, err := api.waitReady(name)
	if err != nil {
		return evidence, err
	}
	evidence.Version, err = splunkVersion(info)
	if err != nil {
		return evidence, err
	}
	// Keep only the reviewed version, build and response digest. Server metadata includes a deployment ID.
	identity, err := json.Marshal(map[string]string{
		"version": evidence.Version, "build": splunkBuild, "response_sha256": digest(info),
	})
	if err != nil {
		return evidence, err
	}
	if err = f.write("splunk-server-info.json", identity); err != nil {
		return evidence, err
	}
	if err = api.configureHEC(); err != nil {
		return evidence, err
	}
	config, err := pairCollectorConfig(f.source, f.target)
	if err != nil {
		return evidence, err
	}
	if err = f.write("splunk-pair-collector.yaml", config); err != nil {
		return evidence, err
	}
	collectorName := f.name + "-pair-collector"
	collectors = append(collectors, collectorName)
	address, err := f.startCollector(ctx, collectorName, collector, "splunk-pair-collector.yaml")
	if err != nil {
		return evidence, err
	}
	f.capture.exposed.Store(true)
	if err = sendPairLogs(ctx, api.client, "http://"+address+":4318/v1/logs"); err != nil {
		return evidence, err
	}
	if err = f.awaitIndexed(api); err != nil {
		return evidence, err
	}
	evidence.Metrics = "two namespaces, exact values, searchable dimensions and preserved existing labels"
	evidence.Logs = "eight distinct synthetic records, each indexed once"
	evidence.CollectorConfigSHA256 = digest(config)
	evidence.Outcome = "passed"
	return evidence, nil
}

func indexedResults(data []byte) ([]map[string]string, error) {
	var results []map[string]string
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	for {
		var entry struct {
			Result map[string]string `json:"result"`
		}
		err := decoder.Decode(&entry)
		if errors.Is(err, io.EOF) {
			return results, nil
		}
		if err != nil {
			return nil, err
		}
		if entry.Result != nil {
			results = append(results, entry.Result)
		}
	}
}

func validateIndexedMetrics(rows []map[string]string) error {
	if len(rows) != 2 {
		return errors.New("expected two metric namespaces")
	}
	for i, namespace := range []string{"team-a", "team-b"} {
		want := "1"
		if i == 1 {
			want = "0"
		}
		row := rows[i]
		if row["openbao_namespace"] != namespace || row["value"] != want ||
			row["scrape_scheme"] != "http" || row["scrape_metrics_path"] != metricPath {
			return errors.New("indexed metric value or dimensions changed")
		}
	}
	return nil
}

func validateIndexed(metrics, logs []byte) error {
	rows, err := indexedResults(metrics)
	if err != nil {
		return err
	}
	if err = validateIndexedMetrics(rows); err != nil {
		return err
	}
	rows, err = indexedResults(logs)
	if err != nil {
		return err
	}
	if len(rows) != 1 || rows[0]["count"] != "8" || rows[0]["distinct"] != "8" {
		return errors.New("logs missing or duplicated")
	}
	return nil
}

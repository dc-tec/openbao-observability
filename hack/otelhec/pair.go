package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	splunkImage    = "splunk/splunk:10.4@sha256:3d97c5bbe14248688d311dc2cef21a6a2bb859faf448421b0df2a0a214869982"
	splunkPassword = "Synthetic-qualification-98-only"
)

func (f *fixture) splunkPair(ctx context.Context, collector string) (evidence map[string]any, pairErr error) {
	evidence = map[string]any{"splunk": splunkImage, "collector": collector, "outcome": "failed"}
	if _, err := docker(ctx, "pull", "--platform=linux/amd64", splunkImage); err != nil {
		return evidence, err
	}
	image, err := docker(ctx, "image", "inspect", splunkImage)
	if err != nil {
		return evidence, err
	}
	if err = f.write("splunk-image.json", image); err != nil {
		return evidence, err
	}
	name := f.name + "-splunk"
	var collectors []string
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for _, item := range collectors {
			_, _ = docker(cleanup, "rm", "--force", "--volumes", item)
		}
		// Named by this fixture; --volumes removes only its anonymous image volumes.
		logs, logErr := docker(cleanup, "logs", name)
		// Startup can include the public synthetic password; do not retain raw logs.
		logs = []byte(strings.ReplaceAll(string(logs), splunkPassword, "[synthetic-password]"))
		_, removeErr := docker(cleanup, "rm", "--force", "--volumes", name)
		pairErr = errors.Join(pairErr, logErr, removeErr, f.write("splunk-startup.log", logs))
	}()
	root, err := filepath.Abs(".")
	if err != nil {
		return evidence, err
	}
	args := []string{
		"run", "--detach", "--platform=linux/amd64", "--name", name, "--hostname", "splunk", "--network", f.network, "--network-alias", "splunk", "--user", "0",
		"--entrypoint", "/bin/sh", "--env", "SPLUNK_START_ARGS=--accept-license",
		"--env", "SPLUNK_GENERAL_TERMS=--accept-sgt-current-at-splunk-com",
		"--env", "SPLUNK_PASSWORD=" + splunkPassword, "--env", "SPLUNK_HEC_TOKEN=" + fixtureToken,
	}
	for target, source := range map[string]string{
		"/openbao/profile":      "generated/splunk/app/openbao_observability",
		"/openbao/indexes.conf": "examples/splunk/local/indexes.conf",
		"/openbao/start.sh":     "examples/splunk/local/start.sh",
	} {
		args = append(args, "--mount", "type=bind,source="+filepath.Join(root, source)+",target="+target+",readonly")
	}
	args = append(args, splunkImage, "/openbao/start.sh")
	if _, err = docker(ctx, args...); err != nil {
		return evidence, err
	}
	address, err := docker(ctx, "inspect", "--format", `{{(index .NetworkSettings.Networks "`+f.network+`").IPAddress}}`, name)
	if err != nil {
		return evidence, err
	}
	api := "https://" + strings.TrimSpace(string(address)) + ":8089"
	// This owned disposable bridge uses Splunk's generated self-signed certificate.
	client := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} // #nosec G402 -- Local synthetic endpoint only.
	read := func(path string, values url.Values) ([]byte, error) {
		method := http.MethodGet
		var body io.Reader
		if values != nil {
			method = http.MethodPost
			body = strings.NewReader(values.Encode())
		}
		request, err := http.NewRequestWithContext(ctx, method, api+path, body)
		if err != nil {
			return nil, err
		}
		request.SetBasicAuth("admin", splunkPassword)
		if values != nil {
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		response, err := client.Do(request)
		if err != nil {
			return nil, err
		}
		defer func() { _ = response.Body.Close() }()
		data, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
		if err != nil {
			return nil, err
		}
		if response.StatusCode != 200 && response.StatusCode != 201 {
			return nil, fmt.Errorf("synthetic Splunk API HTTP %d", response.StatusCode)
		}
		return data, nil
	}
	var info []byte
	ready := false
	for range 120 {
		info, err = read("/services/server/info?output_mode=json", nil)
		if err == nil {
			ready = true
			break
		}
		select {
		case <-ctx.Done():
			return evidence, ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
	if !ready {
		return evidence, errors.New("Splunk did not become ready within ten minutes")
	}
	var server struct {
		Entry []struct {
			Content struct {
				Version string `json:"version"`
			}
		}
	}
	if err = json.Unmarshal(info, &server); err != nil {
		return evidence, err
	}
	if len(server.Entry) != 1 || server.Entry[0].Content.Version != "10.4.6" {
		return evidence, errors.New("Splunk binary does not match approved 10.4.6")
	}
	evidence["version"] = server.Entry[0].Content.Version
	if err = f.write("splunk-server-info.json", info); err != nil {
		return evidence, err
	}
	// Configure only the disposable local endpoint; no external Splunk provider is used.
	_, err = read("/services/data/inputs/http/http", url.Values{"disabled": {"0"}, "enableSSL": {"0"}})
	if err != nil {
		return evidence, err
	}
	inputs, err := read("/services/data/inputs/http?output_mode=json", nil)
	if err != nil {
		return evidence, err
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
		return evidence, err
	}
	path := "/services/data/inputs/http"
	values := url.Values{"name": {"synthetic-qualification"}, "token": {fixtureToken}, "disabled": {"0"}, "index": {"openbao_audit"}, "indexes": {"openbao_metrics,openbao_audit,openbao_operational,openbao_completed,openbao_platform"}}
	for _, entry := range existing.Entry {
		if entry.Content.Token == fixtureToken {
			path += "/" + url.PathEscape(entry.Name)
			values.Del("name")
			values.Del("token")
			break
		}
	}
	if _, err = read(path, values); err != nil {
		return evidence, err
	}

	// Derive the metrics pipeline from the profile, preserving its actual transforms.
	config, err := fixtureConfig(f.source, f.target, "http://splunk:8088/services/collector")
	if err != nil {
		return evidence, err
	}
	var document yaml.Node
	if err = yaml.Unmarshal(config, &document); err != nil {
		return evidence, err
	}
	rootConfig := document.Content[0]
	audit, err := responseConfig(f.source, "http://splunk:8088/services/collector")
	if err != nil {
		return evidence, err
	}
	var auditDoc yaml.Node
	if err = yaml.Unmarshal(audit, &auditDoc); err != nil {
		return evidence, err
	}
	receivers, _ := lookup(rootConfig, "receivers")
	otlpReceiver, _ := lookup(auditDoc.Content[0], "receivers", "otlp")
	put(receivers, "otlp", otlpReceiver)
	exporters, _ := lookup(rootConfig, "exporters")
	auditExporter, _ := lookup(auditDoc.Content[0], "exporters", "splunk_hec/audit")
	put(exporters, "splunk_hec/audit", auditExporter)
	pipelines, _ := lookup(rootConfig, "service", "pipelines")
	logsPipeline, _ := lookup(auditDoc.Content[0], "service", "pipelines", "logs")
	put(pipelines, "logs", logsPipeline)
	config, err = yaml.Marshal(rootConfig)
	if err != nil {
		return evidence, err
	}
	if err = f.write("splunk-pair-collector.yaml", config); err != nil {
		return evidence, err
	}
	collectorName := f.name + "-pair-collector"
	collectors = append(collectors, collectorName)
	_, err = docker(ctx, "run", "--detach", "--name", collectorName, "--network", f.network, "--add-host", "host.docker.internal:"+f.gateway, "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--user", strconv.Itoa(os.Getuid())+":"+strconv.Itoa(os.Getgid()),
		"--volume", filepath.Join(f.directory, "splunk-pair-collector.yaml")+":/qualification.yaml:ro", collector, "--config=/qualification.yaml")
	if err != nil {
		return evidence, err
	}
	f.capture.exposed.Store(true)
	address, err = docker(ctx, "inspect", "--format", `{{(index .NetworkSettings.Networks "`+f.network+`").IPAddress}}`, collectorName)
	if err != nil {
		return evidence, err
	}
	otlp := "http://" + strings.TrimSpace(string(address)) + ":4318/v1/logs"
	// Wait for this new receiver before sending one finite synthetic log batch.
	sent := false
	for range 60 {
		request, _ := http.NewRequestWithContext(ctx, http.MethodPost, otlp, strings.NewReader(string(otlpLogs(8))))
		request.Header.Set("Content-Type", "application/json")
		response, sendErr := client.Do(request)
		if sendErr == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			if response.StatusCode == 200 {
				sent = true
				break
			}
			return evidence, fmt.Errorf("pair OTLP HTTP %d", response.StatusCode)
		}
		select {
		case <-ctx.Done():
			return evidence, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	if !sent {
		return evidence, errors.New("pair collector did not accept synthetic logs")
	}
	metricSearch := `| mstats latest(_value) AS value WHERE index=openbao_metrics metric_name=vault_core_active BY openbao_namespace __scheme__ __metrics_path__ | sort openbao_namespace`
	logSearch := `search index=openbao_audit "synthetic-record-" | stats count AS count dc(_raw) AS distinct`
	var metrics, logs []byte
	passed := false
	for range 60 {
		metrics, err = read("/services/search/jobs/export", url.Values{"search": {metricSearch}, "output_mode": {"json"}, "earliest_time": {"-10m"}})
		if err != nil {
			return evidence, err
		}
		logs, err = read("/services/search/jobs/export", url.Values{"search": {logSearch}, "output_mode": {"json"}, "earliest_time": {"-10m"}})
		if err != nil {
			return evidence, err
		}
		if validateIndexed(metrics, logs) == nil {
			passed = true
			break
		}
		select {
		case <-ctx.Done():
			return evidence, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if err = f.write("splunk-metrics-search.jsonl", metrics); err != nil {
		return evidence, err
	}
	if err = f.write("splunk-logs-search.jsonl", logs); err != nil {
		return evidence, err
	}
	if !passed {
		return evidence, errors.New("indexed synthetic metrics/logs failed value/dimension/count assertions")
	}
	evidence["metrics"] = "two namespaces, exact values and both receiver dimensions"
	evidence["logs"] = "eight distinct synthetic records, each indexed once"
	evidence["collector_config_sha256"] = digest(config)
	evidence["outcome"] = "passed"
	return evidence, nil
}

func validateIndexed(metrics, logs []byte) error {
	decode := func(data []byte) ([]map[string]string, error) {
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
	rows, err := decode(metrics)
	if err != nil {
		return err
	}
	if len(rows) != 2 {
		return errors.New("expected two metric namespaces")
	}
	for i, namespace := range []string{"team-a", "team-b"} {
		want := "1"
		if i == 1 {
			want = "0"
		}
		if rows[i]["openbao_namespace"] != namespace || rows[i]["value"] != want || rows[i]["__scheme__"] != "http" || rows[i]["__metrics_path__"] != "/v1/sys/metrics" {
			return errors.New("indexed metric value or dimensions changed")
		}
	}
	rows, err = decode(logs)
	if err != nil {
		return err
	}
	if len(rows) != 1 || rows[0]["count"] != "8" || rows[0]["distinct"] != "8" {
		return errors.New("logs missing or duplicated")
	}
	return nil
}

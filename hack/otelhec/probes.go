package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	positiveJob    = "openbao-health"
	negativeJob    = "qualification-negative"
	probeCase      = "labelled-candidate"
	healthPath     = "/v1/sys/health"
	missingPath    = "/v1/qualification-missing-endpoint"
	healthQuery    = "standbyok=true"
	escapedQuery   = "value=one%2Ftwo%26three%25+four"
	blackboxConfig = "examples/splunk/local/blackbox.yaml"
)

func probeResponse(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if r.URL.Path == healthPath {
		if r.URL.RawQuery != healthQuery && r.URL.RawQuery != escapedQuery {
			http.Error(w, "unexpected probe query", http.StatusBadRequest)
			return true
		}
		w.WriteHeader(http.StatusOK)
		return true
	}
	if r.URL.Path == missingPath {
		http.NotFound(w, r)
		return true
	}
	return false
}

// Use both real scrape jobs. Replace only the target host and the interval for the disposable network.
func addProbes(source, config []byte, target string) ([]byte, error) {
	var profile, candidate yaml.Node
	if err := yaml.Unmarshal(source, &profile); err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(config, &candidate); err != nil {
		return nil, err
	}
	if len(profile.Content) != 1 || len(candidate.Content) != 1 {
		return nil, errors.New("missing probe configuration")
	}
	path := []string{"receivers", "prometheus", "config", "scrape_configs"}
	jobs, err := lookup(profile.Content[0], path...)
	if err != nil {
		return nil, err
	}
	selected, err := lookup(candidate.Content[0], path...)
	if err != nil {
		return nil, err
	}
	wanted := map[string]string{positiveJob: healthPath + "?" + healthQuery, negativeJob: missingPath}
	for _, job := range jobs.Content {
		name, err := lookup(job, "job_name")
		if err != nil {
			return nil, err
		}
		suffix, ok := wanted[name.Value]
		if !ok {
			continue
		}
		if err = redirectProbe(job, suffix, target); err != nil {
			return nil, err
		}
		selected.Content = append(selected.Content, job)
		delete(wanted, name.Value)
	}
	if len(wanted) != 0 {
		return nil, errors.New("profile must include both probe jobs")
	}
	return yaml.Marshal(candidate.Content[0])
}

func redirectProbe(job *yaml.Node, suffix, target string) error {
	statics, err := lookup(job, "static_configs")
	if err != nil || len(statics.Content) != 1 {
		return errors.New("expected one static probe configuration")
	}
	urls, err := lookup(statics.Content[0], "targets")
	if err != nil || len(urls.Content) != 1 || urls.Content[0].Value != "http://openbao-node0:8200"+suffix {
		return errors.New("unreviewed probe URL")
	}
	urls.Content[0].Value = "http://" + target + suffix
	put(job, "scrape_interval", scalar("2s"))
	put(job, "scrape_timeout", scalar("2s"))
	return nil
}

func (f *fixture) startProbes(ctx context.Context, container string) error {
	path, err := filepath.Abs(blackboxConfig)
	if err != nil {
		return err
	}
	config, err := os.ReadFile(blackboxConfig)
	if err != nil {
		return err
	}
	if _, err = docker(ctx, "pull", blackboxImage); err != nil {
		return err
	}
	if err = f.recordImage(ctx, blackboxImage, "blackbox-image.json"); err != nil {
		return err
	}
	version, err := docker(ctx, "run", "--rm", "--network=none", blackboxImage, "--version")
	if err != nil {
		return err
	}
	if !strings.Contains(string(version), "version 0.30.0 ") {
		return errors.New("unexpected Blackbox Exporter binary")
	}
	version = append(version, []byte("\nconfig sha256 "+digest(config)+"\n")...)
	if err = f.write("blackbox-version.txt", version); err != nil {
		return err
	}
	_, err = docker(ctx, "run", "--detach", "--name", container, "--pull=never", "--network", f.network,
		"--network-alias", "splunk-blackbox", "--add-host", "host.docker.internal:"+f.gateway,
		"--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
		"--mount", "type=bind,source="+path+",target=/config/blackbox.yaml,readonly",
		blackboxImage, "--config.file=/config/blackbox.yaml")
	if err != nil {
		return err
	}
	address, err := f.containerIP(ctx, container)
	if err != nil {
		return err
	}
	return f.checkEscapedTarget(ctx, "http://"+address+":9115")
}

func (f *fixture) stopProbes(name string) error {
	cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err := docker(cleanup, "rm", "--force", "--volumes", name)
	return err
}

// The exporter must preserve the target query after the outer /probe query is decoded.
func (f *fixture) checkEscapedTarget(ctx context.Context, base string) error {
	client := &http.Client{
		Timeout: 7 * time.Second, Transport: &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	if err := awaitTelemetry(ctx, client, base+"/metrics"); err != nil {
		return err
	}
	target := "http://" + f.target + healthPath + "?" + escapedQuery
	query := url.Values{"target": {target}, "module": {"http_2xx"}}
	body, err := getTelemetry(ctx, client, base+"/probe?"+query.Encode())
	if err != nil {
		return err
	}
	if err = f.write("escaped-probe.prom", body); err != nil {
		return err
	}
	for _, want := range []string{"probe_success 1", "probe_http_status_code 200"} {
		if !strings.Contains("\n"+string(body)+"\n", "\n"+want+"\n") {
			return fmt.Errorf("escaped probe missing %s", want)
		}
	}
	return nil
}

func checkProbes(events []hecEvent) (bool, error) {
	wanted := map[string]float64{positiveJob: 1, negativeJob: 0}
	seen := make(map[string]bool)
	for _, event := range events {
		sample, err := parseSample(event)
		if err != nil {
			return false, err
		}
		job := sample.Dimensions["job"]
		if !strings.HasPrefix(sample.Name, "probe_") {
			continue
		}
		want, ok := wanted[job]
		if !ok || sample.Index != "openbao_metrics" || sample.SourceType != "openbao:metrics" ||
			sample.Dimensions["cluster"] != "compose" || sample.Dimensions["scrape_profile"] != "external" {
			return false, errors.New("probe identity or destination changed")
		}
		switch sample.Name {
		case "probe_success":
			if sample.Value != want {
				return false, fmt.Errorf("unexpected probe result for %s", job)
			}
		case "probe_duration_seconds":
			if sample.Value < 0 {
				return false, errors.New("negative probe duration")
			}
		default:
			return false, fmt.Errorf("unexpected metric passed the probe filter: %s", sample.Name)
		}
		seen[job+"/"+sample.Name] = true
	}
	return len(seen) == 4, nil
}

func checkIndexedProbes(body []byte) error {
	rows, err := indexedResults(body)
	if err != nil {
		return err
	}
	if len(rows) != 2 || rows[0]["job"] != positiveJob || rows[0]["value"] != "1" ||
		rows[1]["job"] != negativeJob || rows[1]["value"] != "0" {
		return errors.New("indexed probe results must distinguish a healthy target from a missing target")
	}
	return nil
}

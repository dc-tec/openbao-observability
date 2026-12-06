package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

type responseAttempt struct {
	Status int        `json:"http_status"`
	Code   int        `json:"splunk_code"`
	Events []hecEvent `json:"events"`
}

type responseCapture struct {
	mu       sync.Mutex
	mode     string
	attempts []responseAttempt
	failure  string
}

func (c *responseCapture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var events []hecEvent
	if err := readHEC(r, func(event hecEvent) { events = append(events, event) }); err != nil {
		c.mu.Lock()
		c.failure = err.Error()
		c.mu.Unlock()
		http.Error(w, "malformed synthetic HEC request", http.StatusBadRequest)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	status, code := http.StatusOK, 0
	switch c.mode {
	case "split-413":
		if len(events) > 2 {
			status, code = http.StatusRequestEntityTooLarge, 6
		}
	case "single-413":
		status, code = http.StatusRequestEntityTooLarge, 6
	case "capacity-24":
		code = 24
	case "capacity-25":
		code = 25
	case "retry-26", "retry-27":
		if len(c.attempts) == 0 {
			status = http.StatusTooManyRequests
			code = 26
			if c.mode == "retry-27" {
				code = 27
			}
			w.Header().Set("Retry-After", "1")
		}
	default:
		c.failure = "unrecognized response scenario"
	}
	c.attempts = append(c.attempts, responseAttempt{Status: status, Code: code, Events: events})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"text": "synthetic response", "code": code})
}

func responseConfig(source []byte, endpoint string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(source, &doc); err != nil {
		return nil, err
	}
	exporter, err := lookup(doc.Content[0], "exporters", "splunk_hec/audit")
	if err != nil {
		return nil, err
	}
	put(exporter, "endpoint", scalar(endpoint))
	put(exporter, "token", scalar(fixtureToken))
	put(exporter, "sending_queue", mapping(scalar("enabled"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "false"}))
	// Keep actual HEC conversion and HTTP code handling; bound retries for the fixture.
	put(exporter, "retry_on_failure", mapping(scalar("enabled"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"},
		scalar("initial_interval"), scalar("100ms"), scalar("max_interval"), scalar("1s"), scalar("max_elapsed_time"), scalar("10s")))
	var fixture yaml.Node
	err = yaml.Unmarshal([]byte(`receivers:
  otlp:
    protocols:
      http:
        endpoint: 0.0.0.0:4318
service:
  telemetry:
    metrics:
      readers:
        - pull:
            exporter:
              prometheus:
                host: 0.0.0.0
                port: 8888
  pipelines:
    logs:
      receivers: [otlp]
      exporters: [splunk_hec/audit]
`), &fixture)
	if err != nil {
		return nil, err
	}
	put(fixture.Content[0], "exporters", mapping(scalar("splunk_hec/audit"), exporter))
	return yaml.Marshal(fixture.Content[0])
}

func otlpLogs(count int) []byte {
	records := make([]any, count)
	for i := range count {
		records[i] = map[string]any{"timeUnixNano": strconv.FormatInt(time.Now().UnixNano(), 10), "body": map[string]any{"stringValue": fmt.Sprintf("synthetic-record-%d", i)}}
	}
	body, _ := json.Marshal(map[string]any{"resourceLogs": []any{map[string]any{"scopeLogs": []any{map[string]any{"logRecords": records}}}}})
	return body
}

func validateResponses(mode string, attempts []responseAttempt, telemetry, logs string) error {
	wantRecords := 8
	if mode == "single-413" {
		wantRecords = 1
	}
	accepted := make(map[string]int)
	for _, attempt := range attempts {
		if attempt.Status != http.StatusOK {
			continue
		}
		for _, event := range attempt.Events {
			accepted[event.Event]++
		}
	}
	if mode == "single-413" {
		if len(attempts) != 1 || attempts[0].Status != 413 || len(accepted) != 0 || !strings.Contains(logs, "Dropping a log record that Splunk rejected as too large") {
			return errors.New("single oversized log was not dropped once as permanent")
		}
		return nil
	}
	if len(accepted) != wantRecords {
		return fmt.Errorf("%s: accepted %d distinct records, want %d", mode, len(accepted), wantRecords)
	}
	for i := range wantRecords {
		if accepted[fmt.Sprintf("synthetic-record-%d", i)] != 1 {
			return errors.New("missing or duplicated accepted synthetic log")
		}
	}
	switch mode {
	case "split-413":
		if len(attempts) != 7 || attempts[0].Status != 413 || len(attempts[0].Events) != 8 {
			return errors.New("oversized batch was not recursively split from eight records")
		}
		for _, attempt := range attempts {
			if (len(attempt.Events) > 2) != (attempt.Status == 413) {
				return errors.New("unexpected split acceptance")
			}
		}
	case "capacity-24", "capacity-25":
		code := strings.TrimPrefix(mode, "capacity-")
		if len(attempts) != 1 || attempts[0].Code != mustInt(code) {
			return errors.New("accepted capacity response was resent")
		}
		found := false
		for _, line := range strings.Split(telemetry, "\n") {
			if strings.HasPrefix(line, "otelcol_exporter_splunkhec_approaching_capacity") && strings.Contains(line, `splunk_response_code="`+code+`"`) {
				fields := strings.Fields(line)
				value, err := strconv.ParseFloat(fields[len(fields)-1], 64)
				if err == nil && value == 1 {
					found = true
				}
			}
		}
		if !found {
			return errors.New("accepted capacity response counter missing or incorrect")
		}
	case "retry-26", "retry-27":
		if len(attempts) != 2 || attempts[0].Status != 429 || attempts[1].Status != 200 {
			return errors.New("at-capacity request did not retry exactly once")
		}
	default:
		return errors.New("unrecognized response scenario")
	}
	return nil
}

func mustInt(s string) int { n, _ := strconv.Atoi(s); return n }

func (f *fixture) responseCases(ctx context.Context, image string) error {
	// Each scenario gets a fresh collector and telemetry counters.
	for _, mode := range []string{"split-413", "single-413", "capacity-24", "capacity-25", "retry-26", "retry-27"} {
		if err := f.responseCase(ctx, image, mode); err != nil {
			return fmt.Errorf("%s: %w", mode, err)
		}
	}
	return nil
}

func (f *fixture) responseCase(ctx context.Context, image, mode string) (caseErr error) {
	capture := &responseCapture{mode: mode}
	// Bind the synthetic sink to the owned runner bridge address, as for metrics.
	server, err := bridgeServer(f.gateway, capture)
	if err != nil {
		return err
	}
	defer server.Close()
	endpoint := strings.Replace(server.URL, f.gateway, "host.docker.internal", 1) + "/services/collector"
	config, err := responseConfig(f.source, endpoint)
	if err != nil {
		return err
	}
	if err = f.write(mode+".yaml", config); err != nil {
		return err
	}
	name := f.name + "-" + mode
	var responseTelemetry []byte
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, stopErr := docker(cleanup, "stop", "--time=5", name)
		logs, logErr := docker(cleanup, "logs", name)
		_, removeErr := docker(cleanup, "rm", "--force", name)
		capture.mu.Lock()
		defer capture.mu.Unlock()
		data, encodeErr := json.MarshalIndent(capture.attempts, "", "  ")
		if capture.failure != "" {
			caseErr = errors.Join(caseErr, errors.New(capture.failure))
		}
		var validErr error
		if caseErr == nil {
			validErr = validateResponses(mode, capture.attempts, string(responseTelemetry), string(logs))
		}
		caseErr = errors.Join(caseErr, stopErr, logErr, removeErr, encodeErr, f.write(mode+"-hec.json", data), f.write(mode+".log", logs), validErr)
	}()
	// The fixture uses no real credentials and publishes only random loopback ports.
	_, err = docker(ctx, "run", "--detach", "--name", name, "--network="+f.network, "--add-host", "host.docker.internal:"+f.gateway,
		"--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--user", strconv.Itoa(os.Getuid())+":"+strconv.Itoa(os.Getgid()),
		"--volume", filepath.Join(f.directory, mode+".yaml")+":/qualification.yaml:ro", image, "--config=/qualification.yaml")
	if err != nil {
		return err
	}
	address := func(port string) (string, error) {
		data, err := docker(ctx, "inspect", "--format", `{{(index .NetworkSettings.Networks "`+f.network+`").IPAddress}}`, name)
		return "http://" + strings.TrimSpace(string(data)) + ":" + port, err
	}
	otlp, err := address("4318")
	if err != nil {
		return err
	}
	metrics, err := address("8888")
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 20 * time.Second}
	ready := false
	for range 60 {
		request, _ := http.NewRequestWithContext(ctx, http.MethodGet, metrics+"/metrics", nil)
		response, getErr := client.Do(request)
		if getErr == nil {
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			if response.StatusCode == 200 {
				ready = true
				break
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	if !ready {
		return errors.New("collector telemetry did not become ready")
	}
	count := 8
	if mode == "single-413" {
		count = 1
	}
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, otlp+"/v1/logs", bytes.NewReader(otlpLogs(count)))
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	body, readErr := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err = f.write(mode+"-otlp.json", body); err != nil {
		return err
	}
	if readErr != nil {
		return readErr
	}
	if mode != "single-413" && response.StatusCode != 200 {
		return fmt.Errorf("OTLP response HTTP %d", response.StatusCode)
	}
	// Observe longer than the configured maximum retry interval to detect duplicates.
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(2 * time.Second):
	}
	request, _ = http.NewRequestWithContext(ctx, http.MethodGet, metrics+"/metrics", nil)
	response, err = client.Do(request)
	if err != nil {
		return err
	}
	responseTelemetry, err = io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil {
		return err
	}
	return f.write(mode+"-telemetry.prom", responseTelemetry)
}

func bridgeServer(gateway string, handler http.Handler) (*httptest.Server, error) {
	listener, err := net.Listen("tcp", net.JoinHostPort(gateway, "0"))
	if err != nil {
		return nil, err
	}
	server := httptest.NewUnstartedServer(handler)
	if err = server.Listener.Close(); err != nil {
		_ = listener.Close()
		return nil, err
	}
	server.Listener = listener
	server.Config.ReadHeaderTimeout = 2 * time.Second
	server.Config.ReadTimeout = 5 * time.Second
	server.Config.WriteTimeout = 5 * time.Second
	server.Start()
	return server, nil
}

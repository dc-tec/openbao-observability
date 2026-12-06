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
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	responseSplit       = "split-413"
	responseSingle      = "single-413"
	responseCapacity24  = "capacity-24"
	responseCapacity25  = "capacity-25"
	responseRetry26     = "retry-26"
	responseRetry27     = "retry-27"
	oversizedLogMessage = "Dropping a log record that Splunk rejected as too large"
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

type hecResponse struct {
	Text string `json:"text"`
	Code int    `json:"code"`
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
	case responseSplit:
		if len(events) > 2 {
			status, code = http.StatusRequestEntityTooLarge, 6
		}
	case responseSingle:
		status, code = http.StatusRequestEntityTooLarge, 6
	case responseCapacity24:
		code = 24
	case responseCapacity25:
		code = 25
	case responseRetry26, responseRetry27:
		if len(c.attempts) == 0 {
			status, code = http.StatusTooManyRequests, 26
			if c.mode == responseRetry27 {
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
	_ = json.NewEncoder(w).Encode(hecResponse{Text: "synthetic response", Code: code})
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
	put(exporter, "sending_queue", mapping(
		scalar("enabled"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "false"},
	))
	// Keep actual HEC conversion and HTTP code handling; bound retries for the fixture.
	put(exporter, "retry_on_failure", mapping(
		scalar("enabled"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"},
		scalar("initial_interval"), scalar("100ms"),
		scalar("max_interval"), scalar("1s"),
		scalar("max_elapsed_time"), scalar("10s"),
	))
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

type otlpRecord struct {
	TimeUnixNano string `json:"timeUnixNano"`
	Body         struct {
		StringValue string `json:"stringValue"`
	} `json:"body"`
}

type (
	otlpScope struct {
		LogRecords []otlpRecord `json:"logRecords"`
	}
	otlpResource struct {
		ScopeLogs []otlpScope `json:"scopeLogs"`
	}
	otlpRequest struct {
		ResourceLogs []otlpResource `json:"resourceLogs"`
	}
)

func otlpLogs(count int) []byte {
	records := make([]otlpRecord, count)
	for i := range count {
		records[i].TimeUnixNano = strconv.FormatInt(time.Now().UnixNano(), 10)
		records[i].Body.StringValue = fmt.Sprintf("synthetic-record-%d", i)
	}
	body, _ := json.Marshal(otlpRequest{ResourceLogs: []otlpResource{{
		ScopeLogs: []otlpScope{{LogRecords: records}},
	}}})
	return body
}

func acceptedRecords(attempts []responseAttempt) map[string]int {
	accepted := make(map[string]int)
	for _, attempt := range attempts {
		if attempt.Status != http.StatusOK {
			continue
		}
		for _, event := range attempt.Events {
			accepted[event.Event]++
		}
	}
	return accepted
}

func validateAccepted(accepted map[string]int) error {
	if len(accepted) != 8 {
		return fmt.Errorf("accepted %d distinct records, want 8", len(accepted))
	}
	for i := range 8 {
		if accepted[fmt.Sprintf("synthetic-record-%d", i)] != 1 {
			return errors.New("missing or duplicated accepted synthetic log")
		}
	}
	return nil
}

func validateSplit(attempts []responseAttempt) error {
	if len(attempts) != 7 || attempts[0].Status != 413 || len(attempts[0].Events) != 8 {
		return errors.New("oversized batch was not recursively split from eight records")
	}
	for _, attempt := range attempts {
		if (len(attempt.Events) > 2) != (attempt.Status == 413) {
			return errors.New("unexpected split acceptance")
		}
	}
	return nil
}

func capacityCounter(telemetry, code string) bool {
	for _, line := range strings.Split(telemetry, "\n") {
		if !strings.HasPrefix(line, "otelcol_exporter_splunkhec_approaching_capacity") ||
			!strings.Contains(line, `splunk_response_code="`+code+`"`) {
			continue
		}
		fields := strings.Fields(line)
		value, err := strconv.ParseFloat(fields[len(fields)-1], 64)
		if err == nil && value == 1 {
			return true
		}
	}
	return false
}

func validateCapacity(mode string, attempts []responseAttempt, telemetry string) error {
	code := strings.TrimPrefix(mode, "capacity-")
	if len(attempts) != 1 || attempts[0].Code != mustInt(code) {
		return errors.New("accepted capacity response was resent")
	}
	if !capacityCounter(telemetry, code) {
		return errors.New("accepted capacity response counter missing or incorrect")
	}
	return nil
}

func validateResponses(mode string, attempts []responseAttempt, telemetry, logs string) error {
	accepted := acceptedRecords(attempts)
	if mode == responseSingle {
		if len(attempts) != 1 || attempts[0].Status != 413 || len(accepted) != 0 ||
			!strings.Contains(logs, oversizedLogMessage) {
			return errors.New("single oversized log was not dropped once as permanent")
		}
		return nil
	}
	if err := validateAccepted(accepted); err != nil {
		return fmt.Errorf("%s: %w", mode, err)
	}
	switch mode {
	case responseSplit:
		return validateSplit(attempts)
	case responseCapacity24, responseCapacity25:
		return validateCapacity(mode, attempts, telemetry)
	case responseRetry26, responseRetry27:
		if len(attempts) != 2 || attempts[0].Status != 429 || attempts[1].Status != 200 {
			return errors.New("at-capacity request did not retry exactly once")
		}
		return nil
	default:
		return errors.New("unrecognized response scenario")
	}
}

func mustInt(s string) int { n, _ := strconv.Atoi(s); return n }

func (f *fixture) responseCases(ctx context.Context, image string) error {
	// Each scenario gets a fresh collector and telemetry counters.
	for _, mode := range []string{
		responseSplit, responseSingle, responseCapacity24, responseCapacity25, responseRetry26, responseRetry27,
	} {
		if err := f.responseCase(ctx, image, mode); err != nil {
			return fmt.Errorf("%s: %w", mode, err)
		}
	}
	return nil
}

func (f *fixture) finishResponse(name, mode string, captured *responseCapture, telemetry []byte, validate bool) error {
	cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, stopErr := docker(cleanup, "stop", "--time=5", name)
	logs, logErr := docker(cleanup, "logs", name)
	_, removeErr := docker(cleanup, "rm", "--force", name)
	captured.mu.Lock()
	defer captured.mu.Unlock()
	data, encodeErr := json.MarshalIndent(captured.attempts, "", "  ")
	var captureErr, validErr error
	if captured.failure != "" {
		captureErr = errors.New(captured.failure)
	}
	if validate && captureErr == nil {
		validErr = validateResponses(mode, captured.attempts, string(telemetry), string(logs))
	}
	return errors.Join(stopErr, logErr, removeErr, encodeErr, captureErr, validErr,
		f.write(mode+"-hec.json", data), f.write(mode+".log", logs))
}

func getTelemetry(ctx context.Context, client *http.Client, endpoint string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("collector telemetry HTTP %d", response.StatusCode)
	}
	return io.ReadAll(response.Body)
}

func awaitTelemetry(ctx context.Context, client *http.Client, endpoint string) error {
	for range 60 {
		if _, err := getTelemetry(ctx, client, endpoint); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return errors.New("collector telemetry did not become ready")
}

func postOTLP(ctx context.Context, client *http.Client, endpoint string, count int) (int, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(otlpLogs(count)))
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	return response.StatusCode, body, err
}

func (f *fixture) responseCase(ctx context.Context, image, mode string) (caseErr error) {
	captured := &responseCapture{mode: mode}
	server, err := bridgeServer(f.gateway, captured)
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
	var telemetry []byte
	defer func() {
		caseErr = errors.Join(caseErr, f.finishResponse(name, mode, captured, telemetry, caseErr == nil))
	}()
	// The fixture uses no real credentials and binds only the owned internal bridge.
	address, err := f.startCollector(ctx, name, image, mode+".yaml")
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 20 * time.Second}
	metrics := "http://" + address + ":8888/metrics"
	if err = awaitTelemetry(ctx, client, metrics); err != nil {
		return err
	}
	count := 8
	if mode == responseSingle {
		count = 1
	}
	status, body, sendErr := postOTLP(ctx, client, "http://"+address+":4318/v1/logs", count)
	if err = errors.Join(sendErr, f.write(mode+"-otlp.json", body)); err != nil {
		return err
	}
	if mode != responseSingle && status != http.StatusOK {
		return fmt.Errorf("OTLP response HTTP %d", status)
	}
	// Observe longer than the configured maximum retry interval to detect duplicates.
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(2 * time.Second):
	}
	telemetry, err = getTelemetry(ctx, client, metrics)
	if err != nil {
		return err
	}
	return f.write(mode+"-telemetry.prom", telemetry)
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

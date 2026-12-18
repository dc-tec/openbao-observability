package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func logEvents(first, last int) []hecEvent {
	var events []hecEvent
	for i := first; i < last; i++ {
		events = append(events, hecEvent{Event: fmt.Sprintf("synthetic-record-%d", i)})
	}
	return events
}

func TestResponseSemanticsAndNegativeControls(t *testing.T) {
	split := []responseAttempt{
		{Status: 413, Events: logEvents(0, 8)},
		{Status: 413, Events: logEvents(0, 4)},
		{Status: 200, Events: logEvents(0, 2)},
		{Status: 200, Events: logEvents(2, 4)},
		{Status: 413, Events: logEvents(4, 8)},
		{Status: 200, Events: logEvents(4, 6)},
		{Status: 200, Events: logEvents(6, 8)},
	}
	if err := validateResponses(responseSplit, split, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := validateResponses(responseSplit, split[:1], "", ""); err == nil {
		t.Fatal("dropped split payload passed")
	}
	for _, code := range []int{24, 25} {
		mode := fmt.Sprintf("capacity-%d", code)
		accepted := []responseAttempt{{Status: 200, Code: code, Events: logEvents(0, 8)}}
		telemetry := fmt.Sprintf("otelcol_exporter_splunkhec_approaching_capacity_total"+
			"{splunk_response_code=\"%d\"} 1\n", code)
		if err := validateResponses(mode, accepted, telemetry, ""); err != nil {
			t.Fatal(err)
		}
		if err := validateResponses(mode, accepted, "", ""); err == nil {
			t.Fatal("missing capacity counter passed")
		}
		if err := validateResponses(mode, append(accepted, accepted...), telemetry, ""); err == nil {
			t.Fatal("accepted data was resent")
		}
	}
	for _, code := range []int{26, 27} {
		attempts := []responseAttempt{
			{Status: 429, Code: code, Events: logEvents(0, 8)},
			{Status: 200, Events: logEvents(0, 8)},
		}
		if err := validateResponses(fmt.Sprintf("retry-%d", code), attempts, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	single := []responseAttempt{{Status: 413, Events: logEvents(0, 1)}}
	if err := validateResponses(responseSingle, single, "", oversizedLogMessage); err != nil {
		t.Fatal(err)
	}
	if err := validateResponses(responseSingle, append(single, single...), "", oversizedLogMessage); err == nil {
		t.Fatal("permanent oversized event retried")
	}
}

func TestResponseConfigRetainsRealAuditExporter(t *testing.T) {
	source, err := os.ReadFile("../../" + profilePath)
	if err != nil {
		t.Fatal(err)
	}
	generated, err := responseConfig(source, "http://fixture/services/collector")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = yaml.Unmarshal(generated, &doc); err != nil {
		t.Fatal(err)
	}
	exporter := doc["exporters"].(map[string]any)["splunk_hec/audit"].(map[string]any)
	if exporter["index"] != "openbao_audit" || exporter["sourcetype"] != "openbao:audit" {
		t.Fatal("real HEC identity changed")
	}
	if exporter["sending_queue"].(map[string]any)["enabled"] != false ||
		exporter["retry_on_failure"].(map[string]any)["enabled"] != true {
		t.Fatal("retry settings must be typed booleans")
	}
	if strings.Contains(string(generated), "filelog") {
		t.Fatal("finite OTLP injection must not tail local files")
	}
	var input map[string]any
	if err = json.Unmarshal(otlpLogs(8), &input); err != nil {
		t.Fatal(err)
	}
	resources := input["resourceLogs"].([]any)
	scopes := resources[0].(map[string]any)["scopeLogs"].([]any)
	records := scopes[0].(map[string]any)["logRecords"].([]any)
	if len(records) != 8 {
		t.Fatal("synthetic OTLP batch has the wrong record count")
	}
	for i, record := range records {
		body := record.(map[string]any)["body"].(map[string]any)
		if body["stringValue"] != fmt.Sprintf("synthetic-record-%d", i) {
			t.Fatal("synthetic OTLP record identity changed")
		}
	}
}

func TestIndexedPairAssertionsRejectDuplicatesAndDimensions(t *testing.T) {
	metrics := []byte(
		`{"result":{"openbao_namespace":"team-a","value":"1",` +
			`"scrape_scheme":"http","scrape_metrics_path":"/v1/sys/metrics"}}` + "\n" +
			`{"result":{"openbao_namespace":"team-b","value":"0",` +
			`"scrape_scheme":"http","scrape_metrics_path":"/v1/sys/metrics"}}`,
	)
	logs := []byte(`{"result":{"count":"8","distinct":"8"}}`)
	if err := validateIndexed(metrics, logs); err != nil {
		t.Fatal(err)
	}
	if err := validateIndexed(metrics, []byte(`{"result":{"count":"16","distinct":"8"}}`)); err == nil {
		t.Fatal("duplicate indexed logs passed")
	}
	if err := validateIndexed([]byte(strings.ReplaceAll(string(metrics), "scrape_scheme", "missing")), logs); err == nil {
		t.Fatal("missing metric dimension passed")
	}
}

func TestTelemetryRejectsUnsuccessfulHTTPResponse(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = fmt.Fprint(w, "otelcol_exporter_splunkhec_approaching_capacity_total 1\n")
			}))
			defer server.Close()
			_, err := getTelemetry(t.Context(), server.Client(), server.URL)
			if (err == nil) != (status == http.StatusOK) {
				t.Fatalf("telemetry HTTP %d: unexpected result: %v", status, err)
			}
		})
	}
}

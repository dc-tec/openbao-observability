package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestReviewedDefaultsOnly(t *testing.T) {
	source, err := os.ReadFile("../../examples/splunk/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, pin := range []string{qualifiedImage, blackboxImage, splunkImage} {
		if strings.Count(string(source), pin) != 1 {
			t.Fatalf("expected one default for %s", pin)
		}
		corrupt := pin[:len(pin)-64] + strings.Repeat("0", 64)
		for _, wrong := range []string{corrupt, strings.Split(pin, "@")[0], baselineImage} {
			if _, err = candidateImage(bytes.Replace(source, []byte(pin), []byte(wrong), 1)); err == nil {
				t.Fatalf("unreviewed default passed for %s", pin)
			}
		}
	}
}

func TestImageEvidenceUsesOnlyIdentity(t *testing.T) {
	_, digest, _ := strings.Cut(splunkImage, "@")
	raw := `[{"Id":"` + digest + `","Os":"linux","Architecture":"amd64","RepoDigests":["docker.io/splunk/splunk@` +
		digest + `"],"Config":{"Env":["do-not-keep"]}}]`
	result, err := imageIdentity([]byte(raw), splunkImage)
	if err != nil || bytes.Contains(result, []byte("do-not-keep")) || !bytes.Contains(result, []byte(splunkImage)) {
		t.Fatalf("wrong image receipt: %v", err)
	}
	wrongPlatform := strings.ReplaceAll(raw, "amd64", "arm64")
	for _, bad := range []string{"[]", wrongPlatform, strings.ReplaceAll(raw, digest, "wrong")} {
		if _, err = imageIdentity([]byte(bad), splunkImage); err == nil {
			t.Fatal("unreviewed image passed")
		}
	}
	info := `{"entry":[{"content":{"version":"10.4.6","build":"9074c80013a8"}}]}`
	if _, err = splunkVersion([]byte(info)); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"10.4.6", splunkBuild} {
		if _, err = splunkVersion([]byte(strings.ReplaceAll(info, field, "different"))); err == nil {
			t.Fatal("unreviewed Splunk build passed")
		}
	}
	text := redactFixture(splunkPassword + " " + fixtureToken)
	if strings.Contains(text, splunkPassword) || strings.Contains(text, fixtureToken) {
		t.Fatal("fixture value in output")
	}
}

func TestProbeConfiguration(t *testing.T) {
	src, err := os.ReadFile("../../" + profilePath)
	if err != nil {
		t.Fatal(err)
	}
	generated, err := pairCollectorConfig(src, testTarget)
	if err != nil {
		t.Fatal(err)
	}
	var fixture, source yaml.Node
	if err = yaml.Unmarshal(generated, &fixture); err != nil {
		t.Fatal(err)
	}
	if err = yaml.Unmarshal(src, &source); err != nil {
		t.Fatal(err)
	}
	path := []string{"receivers", "prometheus", "config", "scrape_configs"}
	jobs := nodeAt(t, fixture.Content[0], path...).Content
	original := nodeAt(t, source.Content[0], path...).Content
	if len(jobs) != 3 {
		t.Fatalf("expected OpenBao and two probe jobs, got %d", len(jobs))
	}
	for i, job := range jobs[1:] {
		for _, name := range []string{"job_name", "metrics_path", "params", "relabel_configs", "metric_relabel_configs"} {
			assertNodeEqual(t, nodeAt(t, original[i+1], name), nodeAt(t, job, name))
		}
		cfg := nodeAt(t, job, "static_configs").Content[0]
		suffix := []string{healthPath + "?" + healthQuery, missingPath}[i]
		if nodeAt(t, cfg, "targets").Content[0].Value != "http://"+testTarget+suffix {
			t.Fatal("wrong probe target")
		}
	}
	for _, field := range []string{positiveJob, negativeJob, "openbao-node0:8200"} {
		bad := bytes.ReplaceAll(src, []byte(field), []byte("unexpected"))
		if _, err = pairCollectorConfig(bad, testTarget); err == nil {
			t.Fatal("unreviewed probe passed: " + field)
		}
	}
}

func TestProbeTargetsAndEscaping(t *testing.T) {
	for route, want := range map[string]int{
		healthPath + "?" + healthQuery: 200, healthPath + "?" + escapedQuery: 200,
		healthPath + "?value=one/two": 400, missingPath: 404,
	} {
		w := httptest.NewRecorder()
		newCapture().ServeHTTP(w, httptest.NewRequest(http.MethodGet, route, nil))
		if w.Code != want {
			t.Errorf("%s returned %d, want %d", route, w.Code, want)
		}
	}
}

func TestProbeSeriesControls(t *testing.T) {
	events := make([]hecEvent, 0, 4)
	for job, value := range map[string]float64{positiveJob: 1, negativeJob: 0} {
		for name, val := range map[string]float64{"probe_success": value, "probe_duration_seconds": 0.001} {
			events = append(events, eventFor(t, metricSample{
				Name: name, Value: val, Index: "openbao_metrics", SourceType: "openbao:metrics",
				Dimensions: map[string]string{"job": job, "cluster": "compose", "scrape_profile": "external"},
			}))
		}
	}
	if ok, err := checkProbes(events); !ok || err != nil {
		t.Fatalf("valid probes rejected: %v", err)
	}
	if ok, _ := checkProbes(events[:3]); ok {
		t.Fatal("missing probe result passed")
	}
	for _, event := range events {
		for _, name := range []string{"metric_name:probe_success", "metric_name:probe_duration_seconds"} {
			if before, ok := event.Fields[name]; ok {
				event.Fields[name] = json.RawMessage("-1")
				if _, err := checkProbes(events); err == nil {
					t.Fatal("wrong probe measurement passed")
				}
				event.Fields[name] = json.RawMessage("null")
				if _, err := checkProbes(events); err == nil {
					t.Fatal("null probe measurement passed")
				}
				event.Fields[name] = before
			}
		}
	}
	data := `{"result":{"job":"openbao-health","value":"1"}} {"result":{"job":"qualification-negative","value":"0"}}`
	if err := checkIndexedProbes([]byte(data)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", data + data, strings.ReplaceAll(data, `"0"`, `"1"`)} {
		if checkIndexedProbes([]byte(bad)) == nil {
			t.Fatal("incorrect indexed results passed")
		}
	}
}

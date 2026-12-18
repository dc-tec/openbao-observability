// Command otelhec tests the local metrics profile on CI. Splunk ingestion is opt-in.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type caseResult struct {
	Image        string                  `json:"image"`
	Version      string                  `json:"version_output"`
	ConfigSHA256 string                  `json:"config_sha256"`
	Samples      map[string]metricSample `json:"samples"`
}

type comparison struct {
	Name          string     `json:"name"`
	ExposedLabels bool       `json:"exposed_labels"`
	Baseline      caseResult `json:"baseline"`
	Candidate     caseResult `json:"candidate"`
	Added         []string   `json:"added_dimensions"`
}

type qualification struct {
	ProfileSHA256 string              `json:"profile_sha256"`
	Comparisons   []comparison        `json:"comparisons"`
	SplunkPair    *splunkPairEvidence `json:"splunk_pair,omitempty"`
	Commit        string              `json:"commit"`
	Outcome       string              `json:"outcome"`
}

type fixture struct {
	directory string
	gateway   string
	network   string
	target    string
	capture   *capture
	name      string
	source    []byte
}

func main() {
	artifacts := flag.String("artifacts", "tmp/otel-hec-qualification", "qualification evidence directory")
	pair := flag.Bool("splunk-10.4.6", false, "also qualify exact Splunk 10.4.6 ingestion")
	accept := flag.Bool("accept-splunk-10.4.6-terms", false, "confirm acceptance for this disposable exact Splunk test")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	if err := runQualified(ctx, *artifacts, *pair, *accept); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, artifacts string) error {
	return runQualified(ctx, artifacts, false, false)
}

func runQualified(ctx context.Context, artifacts string, pair, accept bool) (runErr error) {
	inputs, err := qualificationInputs(artifacts, pair, accept)
	if err != nil {
		return err
	}
	directory, source, image := inputs.directory, inputs.source, inputs.image
	state, server, err := startFixture(ctx, directory, source)
	if err != nil {
		return err
	}
	defer func() {
		server.Close()
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = docker(cleanup, "network", "rm", state.network)
	}()
	report := qualification{ProfileSHA256: digest(source), Outcome: "failed", Commit: os.Getenv("GITHUB_SHA")}
	defer func() {
		runErr = errors.Join(runErr, state.writeReport(report))
	}()
	probeName := state.name + "-probes"
	defer func() { runErr = errors.Join(runErr, state.stopProbes(probeName)) }()
	if err = state.startProbes(ctx, probeName); err != nil {
		return err
	}
	for _, variant := range []struct {
		name    string
		exposed bool
	}{{"plain", false}, {"labelled", true}} {
		result, compareErr := state.compareCase(ctx, variant.name, image, variant.exposed)
		report.Comparisons = append(report.Comparisons, result)
		if compareErr != nil {
			return fmt.Errorf("%s source: %w", variant.name, compareErr)
		}
	}
	if err := state.responseCases(ctx, image); err != nil {
		return err
	}
	if pair {
		report.SplunkPair, err = state.splunkPair(ctx, image)
		if err != nil {
			return err
		}
	}
	report.Outcome = "passed"
	log.Print("Qualified ordinary and explicitly labelled source samples across both collector images")
	return nil
}

type qualificationInput struct {
	directory string
	source    []byte
	image     string
}

func qualificationInputs(artifacts string, pair, accept bool) (qualificationInput, error) {
	if runtime.GOOS != "linux" || os.Getenv("CI") != "true" {
		return qualificationInput{}, errors.New("collector qualification runs only on a dedicated Linux CI runner")
	}
	directory, err := filepath.Abs(artifacts)
	if err != nil {
		return qualificationInput{}, err
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return qualificationInput{}, err
	}
	// Paths are fixed repository inputs, not paths received from a scrape or HEC request.
	source, err := os.ReadFile(profilePath)
	if err != nil {
		return qualificationInput{}, err
	}
	compose, err := os.ReadFile("examples/splunk/compose.yaml")
	if err != nil {
		return qualificationInput{}, err
	}
	image, err := candidateImage(compose)
	if err != nil {
		return qualificationInput{}, err
	}
	if pair && !accept {
		return qualificationInput{}, errors.New("acceptance of the Splunk 10.4.6 terms is required for this run")
	}
	return qualificationInput{directory: directory, source: source, image: image}, nil
}

func (f *fixture) compareCase(ctx context.Context, name, image string, exposed bool) (comparison, error) {
	result := comparison{Name: name, ExposedLabels: exposed}
	f.capture.exposed.Store(exposed)
	var err error
	result.Baseline, err = f.runCase(ctx, name+"-baseline", baselineImage, false)
	if err != nil {
		return result, fmt.Errorf("baseline qualification: %w", err)
	}
	result.Candidate, err = f.runCase(ctx, name+"-candidate", image, exposed)
	if err != nil {
		return result, fmt.Errorf("candidate qualification: %w", err)
	}
	if err := compareSeries(result.Baseline.Samples, result.Candidate.Samples); err != nil {
		return result, err
	}
	if exposed {
		result.Added = []string{"__scheme__", "__metrics_path__", "scrape_scheme", "scrape_metrics_path"}
	}
	return result, nil
}

func startFixture(ctx context.Context, directory string, source []byte) (*fixture, *httptest.Server, error) {
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return nil, nil, err
	}
	network := "otel-hec-" + hex.EncodeToString(random)
	if _, err := docker(ctx, "network", "create", "--internal", network); err != nil {
		return nil, nil, err
	}
	cleanupNetwork := true
	defer func() {
		if cleanupNetwork {
			cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, _ = docker(cleanup, "network", "rm", network)
		}
	}()
	output, err := docker(ctx, "network", "inspect", network, "--format", "{{(index .IPAM.Config 0).Gateway}}")
	if err != nil {
		return nil, nil, err
	}
	gateway := strings.TrimSpace(string(output))
	if net.ParseIP(gateway) == nil {
		return nil, nil, errors.New("bridge gateway is not an IP address")
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(gateway, "0"))
	if err != nil {
		return nil, nil, err
	}
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		_ = listener.Close()
		return nil, nil, err
	}
	captured := newCapture()
	server := httptest.NewUnstartedServer(captured)
	if err := server.Listener.Close(); err != nil {
		_ = listener.Close()
		return nil, nil, err
	}
	server.Listener = listener
	server.Config.ReadHeaderTimeout = 2 * time.Second
	server.Config.ReadTimeout = 5 * time.Second
	server.Config.WriteTimeout = 5 * time.Second
	server.Start()
	cleanupNetwork = false
	return &fixture{
		directory: directory, gateway: gateway, network: network, target: net.JoinHostPort("host.docker.internal", port),
		capture: captured, name: "otel-hec-" + hex.EncodeToString(random), source: source,
	}, server, nil
}

func (f *fixture) runCase(ctx context.Context, name, image string, added bool) (result caseResult, caseErr error) {
	result.Image = image
	if err := f.write(name+"-input.prom", []byte(scrapeSamples(f.capture.exposed.Load()))); err != nil {
		return result, err
	}
	if _, err := docker(ctx, "pull", image); err != nil {
		return result, err
	}
	if err := f.recordImage(ctx, image, name+"-image.json"); err != nil {
		return result, err
	}
	version, err := docker(ctx, "run", "--rm", "--network=none", image, "--version")
	if err != nil {
		return result, err
	}
	match := imagePattern.FindStringSubmatch(image)
	if len(match) != 2 || !strings.Contains(string(version), "version "+match[1]) {
		return result, fmt.Errorf("collector binary version does not match image: %s", version)
	}
	result.Version = strings.TrimSpace(string(version))
	config, err := fixtureConfig(f.source, f.target, "http://"+f.target+"/"+name+"/services/collector")
	if err != nil {
		return result, err
	}
	if name == probeCase {
		config, err = addProbes(f.source, config, f.target)
		if err != nil {
			return result, err
		}
	}
	result.ConfigSHA256 = digest(config)
	if err := f.write(name+"-collector.yaml", config); err != nil {
		return result, err
	}
	container := f.name + "-" + name
	defer func() {
		caseErr = errors.Join(caseErr, f.finishCase(container, name, &result, added))
	}()
	uid := strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid())
	_, err = docker(ctx, "run", "--detach", "--pull=never", "--name", container,
		"--network="+f.network, "--add-host", "host.docker.internal:"+f.gateway,
		"--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--user", uid,
		"--volume", filepath.Join(f.directory, name+"-collector.yaml")+":/qualification.yaml:ro",
		image, "--config=/qualification.yaml")
	if err != nil {
		return result, err
	}
	result.Samples, err = f.awaitSamples(ctx, name, added)
	return result, err
}

func (f *fixture) awaitSamples(ctx context.Context, name string, added bool) (map[string]metricSample, error) {
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	firstScrape := f.capture.scrapes.Load()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return nil, errors.New("timed out waiting for all synthetic namespace series and repeated scrapes")
		case <-ticker.C:
			series, err := f.capture.snapshot(name)
			if err != nil {
				return nil, err
			}
			if name == probeCase {
				f.capture.mu.Lock()
				ready, probeErr := checkProbes(f.capture.events[name])
				f.capture.mu.Unlock()
				if probeErr != nil {
					return nil, probeErr
				}
				if !ready {
					continue
				}
			}
			if len(series) == len(expectedMetrics)*2 && f.capture.scrapes.Load()-firstScrape >= 2 {
				return series, validateSeries(series, f.target, added)
			}
		}
	}
}

func (f *fixture) finishCase(container, name string, result *caseResult, added bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, stopErr := docker(ctx, "stop", "--time=5", container)
	logs, logErr := docker(ctx, "logs", container)
	_, removeErr := docker(ctx, "rm", "--force", container)
	f.capture.mu.Lock()
	evidenceErr := f.writeEvents(name+"-hec.json", f.capture.events[name])
	if name == probeCase {
		ready, err := checkProbes(f.capture.events[name])
		if !ready {
			evidenceErr = errors.Join(evidenceErr, err, errors.New("incomplete probe measurements"))
		}
	}
	f.capture.mu.Unlock()
	var validationErr error
	if result.Samples != nil {
		result.Samples, validationErr = f.capture.snapshot(name)
		if validationErr == nil {
			validationErr = validateSeries(result.Samples, f.target, added)
		}
	}
	return errors.Join(stopErr, logErr, removeErr, f.write(name+".log", logs), evidenceErr, validationErr)
}

func docker(ctx context.Context, args ...string) ([]byte, error) {
	// #nosec G204 -- The executable is fixed; arguments are separate values, and collector images are digest-pinned.
	output, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		return output, fmt.Errorf("docker %s: %w: %s", args[0], err, redactFixture(string(output)))
	}
	return output, nil
}

func (f *fixture) write(name string, data []byte) error {
	root, err := os.OpenRoot(f.directory)
	if err != nil {
		return err
	}
	return errors.Join(root.WriteFile(name, data, 0o600), root.Close())
}

func (f *fixture) writeReport(report qualification) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return f.write("qualification.json", append(data, '\n'))
}

func (f *fixture) writeEvents(name string, events []hecEvent) error {
	data, err := json.MarshalIndent(events, "", "  ")
	if err != nil {
		return err
	}
	return f.write(name, append(data, '\n'))
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

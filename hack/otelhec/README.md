# Hosted Splunk and collector qualification

The separate **Splunk and OTel qualification** workflow compares the
previous Collector Contrib 0.164.0 image with 0.167.0. It also checks
Blackbox Exporter 0.30.0 and the Splunk 10.4 image that contains 10.4.6
build `9074c80013a8`. The harness rejects a different Compose default or
SHA-256 digest for any of the three images.

Run the assertion tests without Docker:

```shell
go test -race ./hack/otelhec
```

Runtime commands require a Linux CI runner with `CI=true`. Do not bypass this
guard on a workstation. Containers use a uniquely named internal Docker
network. The driver binds synthetic HTTP sources and sinks to that network's
bridge address. It removes only its containers, their anonymous volumes, and
that network. It does not publish images or contact an external test provider.

## Pull request qualification

The workflow derives the metrics pipeline from
`examples/splunk/local/otel.yaml`. It preserves the OpenBao metric selection,
relabeling, identity transform, batching, and HEC exporter. It changes the
scrape target, cadence, HEC endpoint, token, and synthetic deployment namespace.
The labelled candidate run also uses the two profile probe jobs.
The harness sends requests to a synthetic HTTP server on the internal
network. It checks the probe result and duration for both a healthy endpoint
and a missing endpoint. A separate probe verifies URL escaping. The fixture
keeps the profile's Blackbox module, relabeling and metric filter.

Each collector receives ordinary samples and samples that expose
`__scheme__` and `__metrics_path__`. Four gauges produce eight selected series
across two logical namespaces. Assertions check names, values, HEC identity,
deployment labels, namespace separation, repeated-scrape stability, conflicting
labels, and exclusion of an unselected control metric. Only the two exposed
source dimensions and their searchable aliases may differ. Scrape settings
alone must not create those dimensions. One input has both destination labels
set. The test requires the original values on that series in both runs.

Finite synthetic OTLP logs exercise the candidate's actual HEC audit exporter
against controlled response cases:

- HTTP 413: recursively split an eight-record batch until each two-record
  request is accepted. Verify every record is accepted once.
- HTTP 413 for a single record: drop it as a permanent error without retry.
- HTTP 200 with code 24 or 25: accept the data once and increment the
  approaching-capacity counter with the corresponding response code.
- HTTP 429 with code 26 or 27: retry once after the fixture accepts data again.

The response fixture replaces the file receiver with finite OTLP injection,
disables the sending queue, and bounds retry delays. It retains the profile's
HEC index, sourcetype, transport, and conversion. These checks cover exporter
semantics, not production throughput or Splunk's own capacity limits.

## Opt-in Splunk ingestion test

After this workflow reaches the default branch, dispatch it at the exact
commit to qualify. Set `accept_splunk_10_4_6_terms` only after accepting the
[Splunk General Terms](https://www.splunk.com/en_us/legal/splunk-general-terms.html)
for that disposable run. A false input fails the licensed job. Pull request
events do not start Splunk.

The manual job runs all three pinned images. Docker creates a new anonymous
volume for `/opt/splunk/var` without copying image contents. The storage
check refuses symlinks, missing mounts and populated volumes. It sets
ownership on the empty mount only, then drops privileges to the Splunk
account to create and test the log and runtime directories. The startup
log records numeric ownership, modes and the access result. If the container
exits before readiness, check `splunk-startup.log` in the workflow artifact.
The job removes its anonymous volumes during cleanup.

The job checks the Splunk version and build, seeds the generated app and
disposable indexes, and sends synthetic metrics and eight finite log records
through the collector. Native searches
must find both metric namespaces with their original values, both exposed
searchable aliases, both probe results and exactly eight distinct log records.
The test also checks the namespace values without alias grouping, the metric
dimension catalog and the series with pre-existing destination labels. Only the owned
local endpoint uses a self-signed certificate. No real credentials, existing
volumes, audit records, or external provider are used.

This test does not qualify production upgrades, Cloud Platform, dashboard
behavior, historical continuity, external probes, production TLS, storage
recovery, or throughput. A new Splunk version or digest requires review and a
new terms decision before running its licensed test.

## Evidence

The workflow retains `tmp/otel-hec-qualification/` for seven days, including
available failure evidence. It contains the source commit, profile and
collector configuration hashes, image IDs and digests, binary versions,
synthetic HEC requests and responses, internal telemetry, collector logs, and
the final outcome. The manual test records the Splunk build, a hash of the
server response and native search results. It excludes the full server
metadata and Docker environment variables. Review downloadable artifacts and exact source/base identities
before treating a run as qualification.

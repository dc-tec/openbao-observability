"""Qualify the Compose writer, exporter, and log pipeline on a hosted runner."""

import base64
import hashlib
import ipaddress
import json
import os
import time
from pathlib import Path
from urllib.error import URLError
from urllib.parse import urlencode
from urllib.request import Request, urlopen

from exporter_builder import DOCKERFILE, docker, inspect_image, verify_recipe
from postgres19 import GRAFANA, Fixture, image_identity, require_equal

COMPOSE = Path("examples/docker-compose")
WRITER = "audit-archive-status-writer"
EXPORTER = "audit-archive-health"
PINS = {
    WRITER: "alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e",
    "alloy": "grafana/alloy:v1.22.1@sha256:74a1164f67d9ca7aa08e2d83cbe757bfcc1347376f89b90ac41ab1b668881ee9",
    "loki": "grafana/loki:3.7.11@sha256:4c86f2ad5003304c8da84d29da2279b04eb999d716f8089c88e4fa4a44b0781e",
    "grafana": GRAFANA,
}
LABELS = '{backend="compose-demo",pipeline="openbao-audit-archive"}'
PREFIX = "openbao_audit_archive_"


def services():
    config = docker(
        "compose",
        "--project-directory",
        str(COMPOSE),
        "-f",
        str(COMPOSE / "compose.yaml"),
        "-f",
        str(COMPOSE / "compose.audit-archive.yaml"),
        "--profile",
        "audit-archive",
        "config",
        "--format",
        "json",
    )
    items = json.loads(config.stdout)["services"]
    for service, image in PINS.items():
        require_equal(items[service]["image"], image.split("@")[0])
    for service, readonly in ((WRITER, False), (EXPORTER, True)):
        (mount,) = items[service]["volumes"]
        require_equal(
            (mount["source"], mount["target"], mount.get("read_only", False)),
            ("audit-archive-health-status", "/archive", readonly),
        )
    require_equal(items[EXPORTER]["build"]["dockerfile"], str(DOCKERFILE))
    return items


def endpoint(fixture, name, port):
    state = json.loads(docker("inspect", name).stdout)[0]
    require_equal(state["State"]["Running"], True)
    address = state["NetworkSettings"]["Networks"][fixture.network]["IPAddress"]
    return f"http://{ipaddress.IPv4Address(address)}:{port}"


def start(fixture, name, image, options, command):
    container = fixture.prefix + "-" + name
    fixture.containers.append(container)
    docker(
        "run",
        "--detach",
        "--name",
        container,
        "--network",
        fixture.network,
        "--network-alias",
        name,
        *options,
        image,
        *command,
    )
    state = json.loads(docker("inspect", container).stdout)[0]
    require_equal(state["Image"], image_identity(image)["Id"])
    return container


def wait_ready(check, description, seconds=60):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        try:
            if check():
                return
        except (URLError, TimeoutError, ConnectionError):
            pass
        time.sleep(1)
    raise RuntimeError(f"Timed out waiting for {description}")


def fetch(url, headers=None):
    with urlopen(Request(url, headers=headers or {}), timeout=5) as response:
        return response.read().decode()


def metrics(text):
    values = {}
    for line in text.splitlines():
        if line.startswith("#") or not line:
            continue
        name, value = line.rsplit(" ", 1)
        if not name.startswith(PREFIX) or not name.endswith(LABELS):
            raise AssertionError("archive metric names or labels changed")
        key = name.removeprefix(PREFIX).removesuffix(LABELS)
        if key in values:
            raise AssertionError("duplicate archive metric")
        values[key] = float(value)
    return values


def archive(fixture, items, image):
    volume = fixture.prefix + "-status"
    docker("volume", "create", volume)
    fixture.volumes.append(volume)
    mount = f"type=volume,source={volume},target=/archive"
    exporter = start(
        fixture,
        EXPORTER,
        image,
        ["--mount", mount + ",readonly"],
        items[EXPORTER]["command"],
    )
    state = json.loads(docker("inspect", exporter).stdout)[0]
    require_equal(state["Config"]["User"], "65532:65532")
    require_equal(
        [(m["Destination"], m["RW"]) for m in state["Mounts"]], [("/archive", False)]
    )
    address = endpoint(fixture, exporter, 19110)
    wait_ready(lambda: fetch(address + "/healthz") == "ok\n", "archive exporter")

    def read():
        return metrics(fetch(address + "/metrics"))

    def edit(script):
        return docker(
            "run",
            "--rm",
            "--network",
            "none",
            "--mount",
            mount,
            PINS[WRITER],
            "sh",
            "-ec",
            script,
        ).stdout

    failed = {
        "enabled": 1,
        "delivery_success": 0,
        "delivery_failures_total": 0,
        "dead_letter_records_total": 0,
    }
    require_equal(read(), failed)
    edit("echo '{' > /archive/status.json")
    require_equal(read(), failed)
    # Freshness is computed from this timestamp by the alert, not the exporter.
    old = '{"enabled":true,"delivery_success":true,"last_success_timestamp_seconds":1}'
    edit("cd /archive; echo '" + old + "' > status.json; ln status.json original")
    good = dict(failed, delivery_success=1)
    require_equal(read(), dict(good, last_success_timestamp_seconds=1))
    # Compose JSON re-escapes dollars so that its output can be parsed again.
    command = [part.replace("$$", "$") for part in items[WRITER]["command"]]
    require_equal(command[:2], ["sh", "-ec"])
    if "mv /archive/status.json.tmp /archive/status.json" not in command[2]:
        raise AssertionError("status publication must use rename")
    start(
        fixture,
        WRITER,
        PINS[WRITER],
        ["--mount", mount, "--env", "AUDIT_ARCHIVE_STATUS_INTERVAL_SECONDS=1"],
        command,
    )

    def fresh(after):
        values = read()
        timestamp = values.pop("last_success_timestamp_seconds")
        require_equal(values, good)
        return timestamp > after and 0 <= time.time() - timestamp < 30

    wait_ready(lambda: fresh(1), "first status publication", 20)
    read_time = read()["last_success_timestamp_seconds"]
    wait_ready(lambda: fresh(read_time), "next status publication", 20)
    require_equal(edit("cat /archive/original").decode().strip(), old)
    return [
        "missing",
        "malformed",
        "stale",
        "read-only",
        "atomic replacement",
        "updated timestamp",
    ]


def bind(path, target):
    return ["--mount", f"type=bind,source={path.resolve()},target={target},readonly"]


def query_expression():
    path = Path("generated/grafana/openbao-audit-investigation.json")
    dashboard = json.loads(path.read_text())
    (target,) = [
        panel
        for panel in dashboard["panels"]
        if panel["title"] == "Request ID drilldown"
    ]
    expr = target["targets"][0]["expr"]
    for key, value in {
        "cluster": "compose",
        "kubernetes_namespace": ".*",
        "node_id": "node[0-2]",
        "request_id": "qualification-[0-2]",
        "request_path": "secret/test",
        "operation": "read",
    }.items():
        expr = expr.replace("$" + "{" + key + ":raw}", value)
    if "$" in expr or 'log_stream="openbao.audit"' not in expr:
        raise AssertionError("unrecognized dashboard query")
    return expr


def records(directory):
    expected = {}
    for i in range(3):
        node = f"node{i}"
        for stream, suffix in (
            ("audit", "audit/audit.jsonl"),
            ("operational", "logs/openbao.log"),
        ):
            event = {"message": f"synthetic-{node}-{stream}"}
            if stream == "audit":
                event["request"] = {
                    "operation": "read",
                    "path": "secret/test",
                    "id": f"qualification-{i}",
                }
            path = directory / node / suffix
            path.parent.mkdir(parents=True, exist_ok=True)
            line = json.dumps(event)
            path.write_text(line + "\n")
            path.chmod(0o644)
            expected[(node, "openbao." + stream)] = line
    return expected


def matches(payload, expected):
    require_equal(payload["status"], "success")
    require_equal(payload["data"]["resultType"], "streams")
    observed = {}
    for stream in payload["data"]["result"]:
        labels = stream["stream"]
        key = labels["node_id"], labels["log_stream"]
        if key in observed or key not in expected:
            raise AssertionError("duplicate or unexpected stream")
        require_equal(labels["pod"], "openbao-" + key[0])
        require_equal(labels["component"], "openbao")
        require_equal(labels["cluster"], "compose")
        require_equal(labels["deployment_profile"], "docker-compose")
        require_equal(labels["environment"], "local")
        ((timestamp, line, *_),) = stream["values"]
        require_equal(line, expected[key])
        observed[key] = int(timestamp)
    return observed.keys() == expected.keys()


def logs(fixture, items):
    source = Path(fixture.directory.name) / "openbao"
    expected = records(source)
    loki = start(
        fixture,
        "loki",
        PINS["loki"],
        bind(COMPOSE / "loki/loki.yaml", "/etc/loki/loki.yaml") + ["--volume", "/loki"],
        items["loki"]["command"],
    )
    address = endpoint(fixture, loki, 3100)
    wait_ready(lambda: fetch(address + "/ready").strip() == "ready", "Loki", 90)
    start(
        fixture,
        "alloy",
        PINS["alloy"],
        bind(COMPOSE / "alloy/config.alloy", "/etc/alloy/config.alloy")
        + bind(source, "/var/lib/openbao")
        + ["--volume", "/var/lib/alloy/data"],
        items["alloy"]["command"],
    )

    def query(url, expression, headers=None):
        params = urlencode({"query": expression, "since": "15m", "limit": 30})
        return json.loads(fetch(url + "/loki/api/v1/query_range?" + params, headers))

    selector = '{cluster="compose",component="openbao"}'
    wait_ready(
        lambda: matches(query(address, selector), expected),
        "six Alloy file streams",
        90,
    )
    provisioned = fixture.grafana()
    proxy = (
        endpoint(fixture, fixture.prefix + "-grafana", 3000)
        + "/api/datasources/proxy/uid/loki"
    )
    auth = "Basic " + base64.b64encode(b"qualification:synthetic-grafana-only").decode()
    expression = query_expression()
    audit = {k: v for k, v in expected.items() if k[1] == "openbao.audit"}
    require_equal(
        matches(query(proxy, expression, {"Authorization": auth}), audit), True
    )
    return {
        "streams": len(expected),
        "dashboard_matches": len(audit),
        "grafana": provisioned,
        "query_sha256": hashlib.sha256(expression.encode()).hexdigest(),
    }


def main():
    if (
        os.getenv("GITHUB_ACTIONS") != "true"
        or os.getenv("QUALIFICATION_RUNNER") != "github-hosted"
    ):
        raise SystemExit("Run only on a GitHub-hosted runner")
    output = Path("tmp/qualification/compose-images.json")
    output.parent.mkdir(exist_ok=True, parents=True)
    evidence = {"commit": os.environ["GITHUB_SHA"], "images": {}}
    items = services()
    try:
        for image in PINS.values():
            docker("pull", "--platform", "linux/amd64", image)
            identity = image_identity(image)
            require_equal(
                (identity["Os"], identity["Architecture"]), ("linux", "amd64")
            )
            if not any(
                d.endswith("@" + image.split("@")[1]) for d in identity["RepoDigests"]
            ):
                raise AssertionError("unexpected image digest")
            evidence["images"][image] = identity
        fixture = Fixture()
        image = fixture.prefix + ":exporter"
        try:
            with fixture:
                evidence["recipe"] = verify_recipe(DOCKERFILE.read_bytes())
                docker("build", "--file", str(DOCKERFILE), "--tag", image, ".")
                require_equal(inspect_image(image)["Config"]["User"], "65532:65532")
                evidence["archive"] = archive(fixture, items, image)
                evidence["logs"] = logs(fixture, items)
        finally:
            docker("image", "rm", image, check=False)
        evidence["result"] = "passed"
    finally:
        output.write_text(json.dumps(evidence, indent=2) + "\n")


if __name__ == "__main__":
    main()

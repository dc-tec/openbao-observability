# Run the Docker Compose stack

Use this how-to to run a local OpenBao Observability reference stack with a
three-node OpenBao Raft cluster, PostgreSQL, Prometheus, Loki, Grafana Alloy,
and Grafana. The stack is for local evaluation and contract validation.

> [!WARNING]
> This stack uses HTTP, a local static seal key, deterministic local credentials,
> and unauthenticated metrics access inside the Compose network. You must not
> use it for production, shared environments, or sensitive data.

## Before you begin

- Install Docker with Docker Compose.
- Run commands from the repository root.
- Generate the latest rule artifacts before you start the stack.
- Reset the Compose volumes when you switch from an older single-node stack.
- The PostgreSQL 19 image stores data under `/var/lib/postgresql/19/docker`.
  The volume mounts at `/var/lib/postgresql`. Changing the image does not migrate
  an older database. Follow [the database upgrade procedure](#upgrade-an-existing-postgresql-database)
  when you need to preserve data. A reset deletes all data in the Compose volumes.

## Start the stack

1. Generate Prometheus Operator and native Prometheus rule files.

   ```shell
   make generate
   ```

2. If the existing evaluation data is disposable, remove old Compose volumes
   when you change the OpenBao topology. A PostgreSQL major upgrade requires
   the database upgrade procedure below, without resetting the other volumes.

   ```shell
   make compose-reset
   ```

3. Start the Compose services.

   ```shell
   make compose-up
   ```

4. Check that the services are running.

   ```shell
   docker compose --project-directory examples/docker-compose -f examples/docker-compose/compose.yaml ps -a
   ```

   Expected services:

   - `openbao-seal-init`
   - `openbao-node0`
   - `openbao-node1`
   - `openbao-node2`
   - `openbao-audit-canary`
   - `postgres`
   - `prometheus`
   - `loki`
   - `alloy`
   - `grafana`

## Upgrade an existing PostgreSQL database

The default database image is now PostgreSQL 19. PostgreSQL 18 and 19 use
separate version directories beneath the volume mount. Starting the newer image
can initialize an empty database alongside the old directory; it does not
transfer existing rows, roles, passwords, or grants.

Use these steps when evaluation data must survive the major upgrade. Keep the
current Compose project name, OpenBao Raft volumes, and static seal volume.
Do not run `make compose-reset` or `docker compose down --volumes`.

1. Before starting the updated profile, keep the old database image selected in
   `examples/docker-compose/.env`, for example `POSTGRES_IMAGE=postgres:18-alpine`.
   Check the running server version and record the actual database volume name.
   An existing image override remains effective until you change it.
2. Stop application writes and all OpenBao nodes to quiesce database leases.
   Keep the old PostgreSQL server running while you create a consistent logical
   backup. Use PostgreSQL 19 client tools to capture roles with
   `pg_dumpall --globals-only` and the application database with
   `pg_dump -Fc --create`. Preserve role passwords, ownership, grants, and any
   required extension configuration. Store the dumps privately.
3. Stop the old database and retain its volume unchanged. Initialize PostgreSQL
   19 on a separate, empty volume with a distinct bootstrap administrator. Use a
   Compose override that replaces only the `postgres` service's volume at
   `/var/lib/postgresql`; keep other service volumes unchanged. Restore roles
   with `psql -X -v ON_ERROR_STOP=1`, then restore the database with
   `pg_restore --exit-on-error --create`. Verify the restored rows, role
   passwords, ownership, and grants before resuming writes.
4. Select `POSTGRES_IMAGE=postgres:19-alpine` and the new database volume for the
   existing `postgres` service. Keep its hostname and database credentials
   consistent with OpenBao's connection configuration. Restart the preserved
   OpenBao cluster, reset the database connection with
   `bao write -f database/reset/postgres`, and verify credential issuance,
   database authentication, lease renewal, and revocation.
5. Retain the old image, volume, and logical backups until validation finishes.
   To roll back, stop clients and OpenBao, stop the target database, select the
   original image and volume, and restart the original database and OpenBao.
   Reset the database connection and repeat the credential checks. Writes and
   lease changes made after cutover are absent from the old database; reconcile
   them before resuming clients.

The hosted qualification checks role and database dump/restore with synthetic
rows and separate PostgreSQL 18 and 19 volumes. It also restarts the retained
source and verifies its original credentials and data.
It does not qualify application-specific extensions, arbitrary databases, or
production recovery. Review the PostgreSQL 19
[migration notes](https://www.postgresql.org/docs/19/release-19.html#RELEASE-19-MIGRATION)
and [major upgrade procedure](https://www.postgresql.org/docs/19/upgrading.html)
for the database you need to migrate.

## Start the audit archive profile

Use this optional profile when you want to exercise the
`OpenBaoAuditArchiveDegraded` alert end to end in the local stack.

1. Start the stack with the audit archive health exporter.

   ```shell
   make compose-audit-archive-up
   ```

   This command uses `examples/docker-compose/compose.audit-archive.yaml`,
   builds the example exporter, starts a local status writer, and runs
   Prometheus with `prometheus.audit-archive.yml`.

2. Check the exporter endpoint.

   ```shell
   curl -fsS http://127.0.0.1:19110/metrics
   ```

   Expected output includes:

   ```text
   openbao_audit_archive_enabled{backend="compose-demo",pipeline="openbao-audit-archive"} 1
   openbao_audit_archive_delivery_success{backend="compose-demo",pipeline="openbao-audit-archive"} 1
   ```

3. Check that Prometheus sees the archive health target.

   ```shell
   curl -fsS -G http://127.0.0.1:19090/api/v1/query \
     --data-urlencode 'query=up{job="openbao-audit-archive-health"}'
   ```

4. Stop the profile with the matching target when you no longer need it.

   ```shell
   make compose-audit-archive-down
   ```

## Open the local endpoints

| Service | URL | Purpose |
| ------- | --- | ------- |
| OpenBao node 0 | `http://127.0.0.1:18200` | Raft bootstrap node and expected active node. |
| OpenBao node 1 | `http://127.0.0.1:18201` | Raft follower. |
| OpenBao node 2 | `http://127.0.0.1:18202` | Raft follower. |
| PostgreSQL | `127.0.0.1:15432` | Dynamic database secret backend for local lease activity. |
| Prometheus | `http://127.0.0.1:19090` | Metrics, recording rules, and alerts. |
| Loki | `http://127.0.0.1:13100` | Local log backend. |
| Alloy | `http://127.0.0.1:12345` | Collector status UI. |
| Audit archive health | `http://127.0.0.1:19110` | Optional archive health exporter profile. |
| Grafana | `http://127.0.0.1:13000` | Explore metrics, logs, and dashboards. |

Grafana uses `admin` / `admin` by default. Change the local password in
`examples/docker-compose/.env` when you need a different local credential.
The stack provisions the generated dashboards in the `OpenBao` folder. Start
with `OpenBao overview`, then use the focused HA/Raft, audit, operational
logs, auth and identity, token and lease lifecycle, database secrets, Transit,
PKI, secret engines and mounts, runtime and storage, namespaces and scale,
Kubernetes platform, and SLO and availability dashboards when you need deeper
context.

## Understand the local OpenBao setup

The stack starts `openbao-seal-init` first. That one-shot container writes a
32-byte static seal key into a named Docker volume if the key does not already
exist.

`openbao-node0` starts next and performs self-initialization. Only node 0 has
an `initialize` block. The self-initialization creates:

- the `userpass` auth method,
- the `approle` auth method,
- a KV v2 `secret/` mount,
- a KV v1 `kv-v1/` mount,
- a database secrets `database/` mount backed by the local PostgreSQL service,
- a Transit `transit/` mount and local `payments` key,
- a PKI `pki/` mount, local root CA, and `observability-dot-local` role,
- a local `compose-admin` policy,
- local `app-reader`, `app-writer`, and `identity-auditor` policies,
- a local `openbao-metrics` policy,
- a local `audit-canary` policy,
- the `demo-admin`, `demo-reader`, and `demo-writer` users,
- an `observability-app` AppRole and secret ID,
- a PostgreSQL `readonly` dynamic credential role,
- demo identity entities, entity aliases, and internal identity groups,
- a sample `secret/data/observability/audit-canary` secret,
- a sample `secret/data/apps/payments/api` secret, and
- a deterministic local audit canary token named
  `openbao-observability-audit-canary-token`, and
- a deterministic local metrics token named
  `openbao-observability-metrics-token`.

`openbao-node1` and `openbao-node2` use `retry_join` to join node 0. They do
not initialize OpenBao, and they unseal through the shared local static seal
key.

Prometheus scrapes all three OpenBao nodes. The local OpenBao listener enables
`unauthenticated_metrics_access` so standby nodes expose metrics in this local
profile. Use a private metrics-only listener or equivalent network controls for
production all-node scraping.

`openbao-audit-canary` reads `secret/data/observability/audit-canary` every 60
seconds with a token that only has the `audit-canary` policy. This creates a
known audited request for the `OpenBaoAuditCanaryMissing` alert.

The optional audit archive profile starts a local status writer and the audit
archive health exporter. The status writer updates a demo archive status file
every 30 seconds. The exporter exposes the reference
`openbao_audit_archive_*` metrics that drive the
`OpenBaoAuditArchiveDegraded` alert.

## Verify the result

1. Check OpenBao health on each node.

   ```shell
   curl -sS http://127.0.0.1:18200/v1/sys/health
   curl -sS http://127.0.0.1:18201/v1/sys/health
   curl -sS http://127.0.0.1:18202/v1/sys/health
   ```

   This check does not use `-f` because standby nodes return a standby health
   status code while still reporting an initialized and unsealed node.

   Expected output includes:

   ```json
   {
     "initialized": true,
     "sealed": false,
     "version": "2.7.3"
   }
   ```

2. Log in with the local demo user.

   ```shell
   export BAO_ADDR=http://127.0.0.1:18200
   bao login -method=userpass username=demo-admin password=openbao-observability
   ```

3. Inspect the local auth and identity demo data.

   ```shell
   bao auth list
   bao list identity/entity/name
   bao list identity/group/name
   bao read auth/approle/role/observability-app/role-id
   ```

   Expected output includes the `userpass/` and `approle/` auth methods,
   `demo-admin`, `demo-reader`, `demo-writer`, `platform-team`, and
   `payments-team`.

4. Read a local dynamic database credential and inspect its lease.

   ```shell
   bao read database/creds/readonly
   bao list sys/leases/lookup/database/creds/readonly
   ```

   Expected output includes a lease ID under `database/creds/readonly/`.

5. Run the production-like fixture scenario.

   ```shell
   make fixtures-scenarios
   ```

   The scenario performs userpass and AppRole logins, KV v1 and KV v2
   activity, identity activity, token create/lookup/renew/revoke operations,
   root and namespace database credential lease lookup/renew/revoke operations,
   Transit encrypt/decrypt operations, PKI certificate issue/revoke operations,
   minimal nested namespace KV activity, and expected denied requests.

6. Check Raft peers.

   ```shell
   bao operator raft list-peers
   ```

   Expected output includes `node0`, `node1`, and `node2` as voters.

7. Check Autopilot state.

   ```shell
   bao operator raft autopilot state
   ```

   Expected output includes a healthy cluster and a failure tolerance of `1`
   after Autopilot converges.

8. Check Prometheus readiness.

   ```shell
   curl -fsS http://127.0.0.1:19090/-/ready
   ```

   Expected output:

   ```text
   Prometheus Server is Ready.
   ```

9. Check the OpenBao scrape targets.

   ```shell
   curl -fsS -G http://127.0.0.1:19090/api/v1/query \
     --data-urlencode 'query=up{job="openbao"}'
   ```

   Expected output includes three `up` series with value `1`.

10. Check Raft recording rules.

   ```shell
   curl -fsS -G http://127.0.0.1:19090/api/v1/query \
     --data-urlencode 'query=openbao:raft_peers:max'

   curl -fsS -G http://127.0.0.1:19090/api/v1/query \
     --data-urlencode 'query=openbao:autopilot_failure_tolerance:max'
   ```

   Expected output includes peer count `3` and failure tolerance `1` after the
   rule evaluation interval passes.

11. Check Loki stream labels.

   ```shell
   curl -fsS http://127.0.0.1:13100/loki/api/v1/label/log_stream/values
   ```

   Expected output includes:

   ```json
   ["openbao.audit","openbao.operational"]
   ```

12. Check the audit canary event.

   ```shell
   curl -fsS -G http://127.0.0.1:13100/loki/api/v1/query \
     --data-urlencode 'query=count_over_time({log_stream="openbao.audit"} | json request_path="request.path" | request_path="secret/data/observability/audit-canary" [5m])'
   ```

   Expected output includes at least one canary event after the
   `openbao-audit-canary` service has completed a read.

13. Check Grafana health.

   ```shell
   curl -fsS -u admin:admin http://127.0.0.1:13000/api/health
   ```

   Expected output includes `"database": "ok"`.

14. Validate dashboard queries against the local backends.

    ```shell
    make validate-dashboard-queries
    ```

    Expected output confirms that dashboard PromQL and LogQL queries validate
    against Prometheus and Loki.

## Query the data

In Grafana, open **Dashboards**, select the `OpenBao` folder, and open
`OpenBao overview`, `OpenBao HA/Raft`, `OpenBao audit overview`,
`OpenBao operational logs`, `OpenBao audit investigation`, or
`OpenBao auth and identity`, `OpenBao token and lease lifecycle`,
`OpenBao database secrets`, or `OpenBao secret engines and mounts`.

Use the provisioned `Prometheus` data source to run these PromQL queries:

```promql
up{job="openbao"}
```

```promql
openbao:core_in_flight_requests:max
```

```promql
openbao:core_handle_request:rate5m
```

```promql
openbao:core_handle_request:avg5m
```

```promql
openbao:core_handle_login_request:avg5m
```

```promql
openbao:core_check_token:avg5m
```

```promql
openbao:raft_peers:max
```

```promql
openbao:autopilot_node_healthy:min
```

```promql
openbao:token_count:max30m
```

```promql
openbao:expire_num_irrevocable_leases:max
```

Use the provisioned `Loki` data source to run these LogQL queries:

```logql
{log_stream="openbao.operational"}
```

```logql
{log_stream="openbao.operational"} |~ "\"@level\":\"(warn|error)\""
```

```logql
{log_stream="openbao.audit"}
```

Use this query when you need auth and identity audit events:

```logql
{log_stream="openbao.audit"} | json request_path="request.path" | request_path=~"(auth/.*|sys/auth/.*|identity/.*)"
```

Use this query when you need token and lease lifecycle audit events:

```logql
{log_stream="openbao.audit"} | json request_path="request.path" | request_path=~"(auth/token/.*|sys/leases/.*)"
```

Use this query when you need secret engine and mount activity:

```logql
{log_stream="openbao.audit"} | json request_path="request.path" | request_path=~"(secret|kv-v1|database|transit|pki|sys/mounts)(/.*)?"
```

Use this query when you need the audit canary event:

```logql
{log_stream="openbao.audit"} | json request_path="request.path" | request_path="secret/data/observability/audit-canary"
```

Use this query when you need an audit request ID drilldown:

```logql
{log_stream="openbao.audit"} | json request_id="request.id" | request_id=~"<request_id>"
```

Use this query when you need audit event volume by Raft node:

```logql
sum by (node_id) (count_over_time({log_stream="openbao.audit"}[5m]))
```

Filter by Raft node when you need one node's logs:

```logql
{log_stream="openbao.operational", node_id="node1"}
```

## Change local settings

Create a local environment override when you need different ports, images, or
Grafana credentials.

```shell
cp examples/docker-compose/.env.example examples/docker-compose/.env
```

Then edit `examples/docker-compose/.env` and restart the stack.

```shell
make compose-down
make compose-up
```

The `.env` file is ignored by Git.

## Stop the stack

Stop containers and keep named volumes:

```shell
make compose-down
```

Stop containers and remove named volumes, including the local Raft data and
static seal key:

```shell
make compose-reset
```

Stop containers and remove volumes for the optional audit archive profile:

```shell
make compose-audit-archive-reset
```

## Troubleshooting

### Prometheus has no OpenBao targets

Regenerate the rule files and restart the stack.

```shell
make generate
make compose-down
make compose-up
```

Check the OpenBao node logs if Prometheus still does not scrape the nodes.

```shell
docker compose --project-directory examples/docker-compose -f examples/docker-compose/compose.yaml logs openbao-node0
docker compose --project-directory examples/docker-compose -f examples/docker-compose/compose.yaml logs openbao-node1
docker compose --project-directory examples/docker-compose -f examples/docker-compose/compose.yaml logs openbao-node2
```

### The Raft cluster does not reach three voters

Check that node 0 initialized before node 1 and node 2 started.

```shell
docker compose --project-directory examples/docker-compose -f examples/docker-compose/compose.yaml logs openbao-node0
```

Then inspect the follower logs for retry join errors.

```shell
docker compose --project-directory examples/docker-compose -f examples/docker-compose/compose.yaml logs openbao-node1 openbao-node2
```

Run `make compose-reset` when a local Raft volume contains a failed or stale
test cluster.

### Loki has no OpenBao streams

Check that Alloy is tailing the per-node OpenBao files.

```shell
docker compose --project-directory examples/docker-compose -f examples/docker-compose/compose.yaml logs alloy
```

The Alloy logs include `start tailing file` for audit and operational log files
when collection is active.

### Grafana has no data sources

Check Grafana provisioning logs.

```shell
docker compose --project-directory examples/docker-compose -f examples/docker-compose/compose.yaml logs grafana
```

The stack mounts provisioning files from
`examples/docker-compose/grafana/provisioning`.

### The audit archive health target is down

Use the audit archive profile targets when you start and stop the stack.

```shell
make compose-audit-archive-up
```

Then check the status writer and exporter logs.

```shell
docker compose --project-directory examples/docker-compose \
  -f examples/docker-compose/compose.yaml \
  -f examples/docker-compose/compose.audit-archive.yaml \
  --profile audit-archive logs audit-archive-status-writer audit-archive-health
```

## Related pages

- Inspect generated rule files in `generated/prometheus/`.
- Inspect prefix-specific rule variants in
  `generated/prometheus/vault-prefix/` and
  `generated/prometheus/openbao-prefix/`.
- Inspect Prometheus Operator rule artifacts in `generated/prometheusrules/`.
- Use `contracts/alerts/` as the source of truth for local alert changes.
- Use [OpenBao Raft and Autopilot health](./runbooks/raft-autopilot-health.md)
  when a Raft or Autopilot alert fires.
- Use [Audit archive degraded](./runbooks/audit-archive-degraded.md) when the
  optional archive health profile reports degraded delivery.

Source: OpenBao documents static seal configuration in the
[OpenBao static seal documentation][openbao-static-seal]. OpenBao documents
self-initialization in the
[OpenBao self-initialization documentation][openbao-self-init]. OpenBao
documents integrated storage and Raft join behavior in the
[OpenBao integrated storage documentation][openbao-integrated-storage]. OpenBao
documents the Prometheus metrics endpoint in the
[OpenBao telemetry documentation][openbao-telemetry]. OpenBao documents
configuration-defined audit devices in the
[OpenBao declarative audit documentation][openbao-audit]. Grafana documents
local file collection in the
[Alloy file source documentation][alloy-file-source].

[alloy-file-source]: https://grafana.com/docs/alloy/latest/reference/components/loki/loki.source.file/
[openbao-audit]: https://openbao.org/docs/configuration/audit/
[openbao-integrated-storage]: https://openbao.org/docs/concepts/integrated-storage/
[openbao-self-init]: https://openbao.org/docs/configuration/self-init/
[openbao-static-seal]: https://openbao.org/docs/configuration/seal/static/
[openbao-telemetry]: https://openbao.org/docs/configuration/telemetry/

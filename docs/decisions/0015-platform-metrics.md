# 0015. Expose platform metrics in Prometheus format on a separate local listener

- Status: Proposed
- Date: 2026-11-30
- Deciders: project owner (pending), agent Claude Code

## Context
The profile lists "Platform metrics format and observability scope" as OPEN, needed by v0.2. GoOps must observe itself, not only the devices it monitors:
- ADR 0014 (Proposed) states targets that are verified by measurement: results written/s, skipped runs, scheduling delay, API p95/p99 latency, freshness.
- ADR 0008 (Proposed) asks for partitions missing ahead, last successful run per maintenance task, rows dropped/deleted and rollup lag.
- The project-architecture guidance requires alerting on the platform through a channel that does not depend on the platform's own database.
Today the server has structured logs (`log/slog` with `requestId`) and `/healthz`/`/readyz`, but no metrics. It is one process (ADR 0003), so cross-service tracing has nothing to trace.

## Options
1. **Prometheus text format at `/metrics` with `github.com/prometheus/client_golang`** - pros: the de facto format, read by Prometheus, VictoriaMetrics, Grafana Agent/Alloy, Datadog and others; standard histograms for p95/p99; built-in Go runtime and process collectors; maintained by the Prometheus project (Apache-2.0). Cons: one direct dependency that compiles in 8 modules (client_golang, client_model, common, protobuf, xxhash, perks, goautoneg, x/sys).
2. **Same format via `github.com/VictoriaMetrics/metrics`** - pros: 4 modules, tiny API. Cons: its default histograms use VictoriaMetrics-specific `vmrange` buckets, smaller community, less familiar to reviewers.
3. **Hand-written exposition (stdlib only)** - pros: zero dependencies. Cons: we would own counters, histograms, escaping and runtime stats: a few hundred lines of code that is easy to get subtly wrong and is not the project's subject.
4. **Internal PostgreSQL tables** - pros: queryable from the API and dashboard. Cons: the platform's health would depend on the database it is diagnosing, adds write load against the ADR 0014 storage budget, and no external tool can alert on it.
5. **OpenTelemetry metrics SDK** - pros: vendor neutral, future tracing. Cons: much larger dependency tree and usually a collector process; no distributed system to trace yet.

## Decision
Option 1.
- **Endpoint and exposure.**
  - `/metrics` is served on a separate listener configured by `GOOPS_METRICS_ADDR`, default `127.0.0.1:8081`; the value `off` disables it.
  - It is not under `/api/v1`, has no auth, and never shares the API port, so the API's public exposure cannot leak it.
  - In containers it listens on the internal network only and its port is not published.
  - `pprof` is not exposed; that needs its own decision.
- **Naming.** Prefix `goops_`, base units (`_seconds`, `_bytes`), counters end in `_total`, following Prometheus naming conventions.
- **Cardinality rule.**
  - Labels take only bounded, enumerated values: route pattern (`r.Pattern` from the stdlib mux, `unmatched` when empty), method, status class, check type, outcome, task name, table name.
  - Never device/check/user ids, hosts, IPs, e-mails, raw URL paths or error strings. Per-device data belongs to check results, not platform metrics.
- **Initial metric set.** Each metric is added together with the code it measures.

| Area | Metrics |
|---|---|
| HTTP API (v0.2) | `goops_http_requests_total{route,method,code_class}`; `goops_http_request_duration_seconds{route,method}` histogram, buckets 5 ms .. 2.5 s including 0.2 s and 0.5 s (ADR 0014 p95/p99) |
| Engine (v0.2) | `goops_check_runs_total{type,outcome}`; `goops_check_run_duration_seconds{type}`; `goops_check_runs_skipped_total{reason}`; `goops_check_schedule_delay_seconds`; `goops_scheduler_queue_depth`; `goops_check_results_written_total`; `goops_check_result_write_errors_total{reason}` (includes `no_partition`) |
| Maintenance (v0.2, ADR 0008) | `goops_maintenance_runs_total{task,result}`; `goops_maintenance_last_success_timestamp_seconds{task}`; `goops_partitions_ahead{table}`; `goops_retention_rows_removed_total{table}`; `goops_rollup_lag_seconds` |
| Database | pgxpool stats (acquired, idle, total connections, acquire wait) via a collector over `pgxpool.Stat()` |
| Process | Go runtime and process collectors; `goops_build_info{version}` |
| Later | WebSocket connections (v0.3); agents connected, versions, ingest batch size and lag, clock skew (v0.5) |

- **No tracing.** Logs keep `requestId` (and later `checkId`/`agentId`) for correlation. OpenTelemetry needs a new ADR when there is more than one process.
- **No bundled monitoring stack.** GoOps does not ship Prometheus or Grafana. Alerting on the platform is done by an external scraper or an uptime check on `/readyz`. An optional Compose profile for local Prometheus can be proposed later.

## Consequences
- New runtime dependency `github.com/prometheus/client_golang` (plus its 7 transitive modules), added in the v0.2 PR that first uses it. govulncheck reported no vulnerabilities for v1.25.0 on 2026-11-30; Dependabot tracks it.
- The registry is created in `cmd/goops-server` and passed to modules through `internal/platform/metrics`. Modules depend on that small package, not on client_golang directly, so swapping the library later touches one package.
- HTTP metrics come from one middleware in `internal/platform/httpserver` that reads `r.Pattern` after routing. A probe on Go 1.27.4 confirmed it: outer middleware sees `GET /api/v1/devices/{id}` for a matched path and `""` for an unmatched one.
- Tests: a unit test scrapes the handler and checks names, labels and that no id/path label exists; middleware tests check the route label and status class; engine and maintenance tests assert counters with an injected clock.
- Config gains `GOOPS_METRICS_ADDR` (documented in `.env.example` and the README); the threat model notes the unauthenticated local listener.
- The ADR 0014 load test reads latency and throughput from these metrics.
- Revisit trigger: a second process or service (tracing becomes useful), a need to expose metrics remotely (then add auth or mTLS), or a metric with unbounded cardinality being requested.

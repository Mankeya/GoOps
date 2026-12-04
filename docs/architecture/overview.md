# GoOps architecture overview

Level: container view (C4). Code references are relative to the repository root.

## Containers

```mermaid
flowchart TB
  subgraph client [GoOps Client - Flutter]
    web[Web]
    desktop[Desktop: Windows, Linux]
    mobile[Mobile: Android]
  end

  subgraph server [GoOps Server - cmd/goops-server, one process ADR 0003]
    api["API module (transport → service → store)"]
    engine["Monitor Engine: scheduler + workers"]
    gw["Agent Gateway: /agent/v1"]
    api --> store[(stores)]
    engine --> store
    gw --> store
  end

  agent[GoOps Agent - cmd/goops-agent] -->|metrics, heartbeat| gw
  client -->|REST /api/v1, same origin; polling in v0.3, WebSocket /ws planned| api
  webui["Web client: Flutter build embedded (internal/platform/webui)"] -.->|served by| server
  engine -->|ICMP, TCP, HTTP probes| targets[(Monitored devices)]
  store --> db[(PostgreSQL 17)]
```

## Modules

| Module | Owns tables | Endpoints | Notes |
|---|---|---|---|
| `internal/auth` | `users`, `refresh_tokens` | `/api/v1/auth/*` | bootstrap-only register, login, refresh rotation, logout, me (ADR 0007) |
| `internal/networks` | `networks` | `/api/v1/networks` | seeded `default` network with a well-known id (ADR 0013) |
| `internal/devices` | `devices` | `/api/v1/devices` | unique `(network_id, host)`; `status` is engine-owned |
| `internal/checks` | `checks`, `check_state` (config side), `check_results`, `check_results_hourly` | `/api/v1/devices/{id}/checks`, `/api/v1/checks/{id}` | CRUD with limits and outbound policy; pure state machine and device aggregation (ADR 0017); partition, rollup and retention tasks (ADR 0008) |
| `internal/platform/audit` | `audit_events` | - | append-only log of security and admin actions; kept 1 year |
| `internal/platform/maintenance` | `maintenance_state` | - | runs upkeep tasks registered by modules under per-task advisory locks: partitions, rollups, retention (ADR 0008) |
| `internal/engine` | `check_results`, `check_state` (writes), `check_transitions`, `device_transitions`, `engine_lease`, `engine_gaps`, `devices.status` | - | Monitor Engine: leader lease, scheduler, worker pool, state evaluation, batched writes (ADR 0018) |

Request path: generated router (`internal/api/gen`, from `api/openapi.yaml`) → middleware (request id → recover → logging → security headers → client IP → authenticate) → module handler → service (`principal.Authorize`, deny by default) → store (pgx, parameterized SQL). `cmd/goops-server` composes the module handlers into `gen.ServerInterface`, so a route missing from the code does not compile.

Authentication never rejects in middleware: it only attaches the principal from a valid `access_token` cookie. Every service method authorizes first, so an operation without a principal returns 401 and a `user` calling a write returns 403. The end-to-end test `cmd/goops-server/main_integration_test.go` checks that matrix for every protected route.

## Module rules (enforced, not aspirational)

- Dependency direction: `transport → service → store`. Lower layers never import higher ones.
- A module owns its tables; no cross-module SQL. Cross-module calls go through interfaces defined by the caller.
- `cmd/goops-agent` imports neither database nor HTTP-router packages (profile isolation rule).
- Cross-cutting code only in `internal/platform/` (config, db, httpserver, metrics, maintenance, principal, audit, page, validation, id, version); no business rules there.
- File set per module: `model.go`, `service.go`, `store.go`, `store_pg.go`, `http.go`, `module.go` + tests (ADR 0002).

## Surfaces

| Surface | Path | Audience | Versioning |
|---|---|---|---|
| Client API | `/api/v1` | Flutter client | additive within v1; breaking = new version |
| Agent API | `/agent/v1` | GoOps Agent | negotiated at handshake |
| Realtime | `/ws` | Flutter client | event envelope, REST is truth after reconnect |
| Health | `/healthz`, `/readyz` | orchestrator, humans | unversioned |

## Monitoring data flow (v0.2)

The Monitor Engine (`internal/engine`, ADR 0018) runs only in the process that holds the leader advisory lock; its lease epoch fences every write, so a former leader cannot write after a takeover.

```mermaid
sequenceDiagram
  participant R as Reconcile (60 s + on check writes)
  participant C as Core goroutine (schedule + state)
  participant W as Worker pool (256)
  participant P as Prober (TCP / ICMP / HTTP)
  participant B as Batch writer
  participant DB as PostgreSQL
  R->>C: checks, devices, stored state
  C->>W: due run (bounded queue; overlap / queue_full skipped and counted)
  W->>P: probe(job, timeout)
  P-->>W: result (ok / fail / timeout / error + reason)
  W-->>C: result
  C->>C: guards (ADR 0019), state machine, device status (ADR 0017)
  C->>B: every 1 s or 500 results
  B->>DB: one tx: epoch check, COPY results, UPDATE check_state, transitions, device status
```

- One goroutine owns all check states, the schedule and the pending batch: no locks, results applied in arrival order.
- Engine downtime is recorded once in `engine_gaps` (from `stopped_at`, or the last heartbeat after a crash); states keep up/down across it and the stale sweep measures from the gap end.
- The prober (`internal/engine/probe`) resolves the host itself, applies the outbound policy to the resolved address and probes only that IP literal; the TCP dialer (also used by HTTP checks) re-checks it right before connect. HTTP checks send one GET to the device host with no proxy, redirects, cookies or body read; HTTPS verifies the certificate unless the check opts out (ADR 0020). The probe health loop runs the ICMP self-test and the 30 s canary rounds that drive the DNS and ICMP breakers (ADR 0019). Network requirements: [probe-network runbook](../runbooks/probe-network.md).
- History is read through `/api/v1/checks/{id}/results` (raw, 48 h windows), `/rollups` (hourly, 31-day windows) and `/transitions`; `/api/v1/probe` shows leadership, the ICMP self-test and breaker states of the answering process.
- Load test (`GOOPS_LOAD_TEST=1`, 3,000 checks at 10 s with a fake prober, 2026-12-02 on the dev machine): about 290 results/s written, 0 skipped, 0 dropped, freshness p95 1.3 s (target 5 s, ADR 0014).

## Related decisions

ADR 0002 (layout), 0003 (process topology), 0004 (router), 0005 (DB), 0006 (contract), 0007 (auth), 0008 (partitioning), 0012 (toolchain), 0013 (device identity), 0015 (platform metrics), 0016 (ICMP), 0017 (checks and state), 0018 (engine runtime), 0019 (probe health guards), 0020 (HTTP checks) — see [docs/decisions/README.md](../decisions/README.md).
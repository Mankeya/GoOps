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
  client -->|REST /api/v1 + WebSocket /ws| api
  engine -->|ICMP, TCP, HTTP probes| targets[(Monitored devices)]
  store --> db[(PostgreSQL 17)]
```

## Modules in v0.1

| Module | Owns tables | Endpoints | Notes |
|---|---|---|---|
| `internal/auth` | `users`, `refresh_tokens` | `/api/v1/auth/*` | bootstrap-only register, login, refresh rotation, logout, me (ADR 0007) |
| `internal/networks` | `networks` | `/api/v1/networks` | seeded `default` network with a well-known id (ADR 0013) |
| `internal/devices` | `devices` | `/api/v1/devices` | unique `(network_id, host)`; `status` is engine-owned |
| `internal/platform/audit` | `audit_events` | - | append-only log of security and admin actions; kept 1 year |
| `internal/platform/maintenance` | `maintenance_state` | - | runs upkeep tasks registered by modules under per-task advisory locks: partitions, rollups, retention (ADR 0008) |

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

## Monitoring data flow (v0.2 onward)

```mermaid
sequenceDiagram
  participant S as Scheduler
  participant P as Prober (agentless or agent)
  participant E as State evaluator
  participant DB as Database
  S->>P: run check (timeout)
  P-->>S: result
  S->>E: result
  E->>DB: update state / open incident
```

## Related decisions

ADR 0002 (layout), 0003 (process topology), 0004 (router), 0005 (DB), 0006 (contract), 0007 (auth), 0012 (toolchain), 0013 (device identity) — see [docs/decisions/README.md](../decisions/README.md).
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/design/logo/goops-logo-dark-bg.svg">
    <img src="docs/design/logo/goops-logo.svg" alt="GoOps" width="260">
  </picture>
</p>

<p align="center">
  <strong>Unified network management: devices, services and availability across every site, in one place.</strong>
</p>

<p align="center">
  <a href="https://github.com/Mankeya/GoOps/actions/workflows/backend.yml"><img alt="Backend" src="https://github.com/Mankeya/GoOps/actions/workflows/backend.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/Mankeya/GoOps/actions/workflows/database.yml"><img alt="Database" src="https://github.com/Mankeya/GoOps/actions/workflows/database.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/Mankeya/GoOps/actions/workflows/api.yml"><img alt="API" src="https://github.com/Mankeya/GoOps/actions/workflows/api.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/Mankeya/GoOps/actions/workflows/webclient.yml"><img alt="Web client" src="https://github.com/Mankeya/GoOps/actions/workflows/webclient.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/Mankeya/GoOps/actions/workflows/security.yml"><img alt="Security" src="https://github.com/Mankeya/GoOps/actions/workflows/security.yml/badge.svg?branch=main"></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screenshots/overview-dark.png">
    <img src="docs/assets/screenshots/overview-light.png" alt="GoOps overview: KPIs, devices that need attention, status by network and probe health" width="900">
  </picture>
</p>

GoOps watches the devices and services of several sites (headquarters, branches, data centers) and answers one question fast: **is anything down right now, where, and since when?** Operators register devices per network, attach ICMP, TCP or HTTP(S) checks, and get confirmed up/down state, latency history and a log of every state change, in a web dashboard served by the same Go binary that runs the probes.

It is a study and portfolio project built the way a production system would be: contract-first API, decisions recorded as ADRs, a design system with written specs before any screen, and CI split by area with every check reproducible locally through `make`.

## Features

| Area | What works today | Status |
|---|---|---|
| Inventory | Networks (sites) that scope device identity; device registration with type, group and per-device check defaults | Done (v0.1) |
| Access | First-admin bootstrap, login, rotating refresh tokens in httpOnly cookies, admin and read-only roles | Done (v0.1) |
| Monitoring | ICMP (latency, jitter, loss), TCP connect and HTTP(S) status checks; confirmed state with flapping detection; device status from all its checks | Done (v0.2) |
| History | Raw results (48 h window), hourly rollups (31 days), state transitions kept for SLA | Done (v0.2) |
| Probe health | Single leader engine, ICMP self-test, DNS and ICMP breakers that mark results `unknown` instead of raising false alarms | Done (v0.2) |
| Dashboard | Flutter Web: overview, devices, device detail with latency chart, networks, monitoring; light and dark themes | Done (v0.3) |
| Desktop and Android apps | Same Flutter code on more platforms | Planned (v0.4) |
| Go agent | CPU, memory, disks and services from inside each host | Planned (v0.5) |
| Remote agents per network | Probes that run inside each site | Planned (v0.6) |
| Topology and incidents | Link map, incidents and alerts | Planned (v0.7) |
| SLA reports, advanced auth | Availability reports, user management | Planned (v1.0) |

## Screens

| Device detail (dark) | Devices |
|---|---|
| ![Device detail: status, checks, latency chart and recent state changes](docs/assets/screenshots/device-dark.png) | ![Device list with search, network and status filters](docs/assets/screenshots/devices-light.png) |
| **Monitoring** | **Networks (dark)** |
| ![Monitoring: engine leadership, ICMP self-test, breakers and coverage](docs/assets/screenshots/monitoring-light.png) | ![Networks with device health per site](docs/assets/screenshots/networks-dark.png) |

The screenshots come from a real run: public DNS resolvers and a local host are probed live, and the `branch-poa` devices use the documentation range `192.0.2.0/24`, which never answers, so they show what an outage looks like.

How the dashboard behaves:
- **Problems first.** The overview lists offline devices, then devices without a recent result; a healthy fleet is quiet.
- **Honest freshness.** Data refreshes every 10 s (paused while the tab is hidden); "Updated N s ago" is always visible, and after three failed refreshes a banner says the server is unreachable while the last data stays on screen.
- **Status is never color alone.** Every state has an icon and a word; contrast meets WCAG 2.2 AA in both themes.
- **Every view is a link.** Filters live in the URL (`/devices?network=…&status=offline`), the browser tab names the page, and deep links survive a reload.

## How it works

```mermaid
flowchart LR
  user([Operator]) -->|browser| server
  subgraph server [goops-server: one process]
    web[Web client<br/>Flutter build, embedded]
    api[REST API /api/v1]
    engine[Monitor Engine<br/>scheduler, workers, state machine]
    maint[Maintenance<br/>partitions, rollups, retention]
  end
  web -->|same origin, cookies| api
  engine -->|ICMP, TCP, HTTP| targets[(Devices in every network)]
  api --> db[(PostgreSQL 17)]
  engine --> db
  maint --> db
```

1. An admin registers a device in a network and adds checks (interval from 10 s).
2. The Monitor Engine (one leader per cluster, PostgreSQL advisory lock) schedules every check with jitter and runs probes on a bounded worker pool.
3. Each result goes through a pure state machine: a state changes only after consecutive confirmations, flapping is detected, and probe-side failures (no ICMP privilege, DNS outage) become `unknown`, never `down`.
4. Results, states and transitions are written in batches to time-partitioned tables; hourly rollups and retention run as background tasks.
5. The dashboard reads the REST API on the same origin and polls every 10 s.

More: [architecture overview](docs/architecture/overview.md), [decision records](docs/decisions/README.md), [probe network runbook](docs/runbooks/probe-network.md).

## Quickstart

Requires Go 1.27+, GNU Make, Docker Desktop and, for the dashboard, Flutter 3.50.1 (Windows notes: [ADR 0012](docs/decisions/0012-windows-toolchain.md)).

```bash
git clone https://github.com/Mankeya/GoOps.git && cd GoOps
cp .env.example .env        # set POSTGRES_PASSWORD (also in DATABASE_URL) and JWT_SECRET
make up migrate             # PostgreSQL 17 in Docker, then apply the migrations
make web                    # build the dashboard into the server (skip for API only)
make run                    # http://127.0.0.1:8080, metrics on http://127.0.0.1:8081/metrics
```

Open http://127.0.0.1:8080. The first account is created through the API (registration closes after it):

```bash
curl -s -X POST http://127.0.0.1:8080/api/v1/auth/register \
  -H 'Content-Type: application/json' -d '{"email":"admin@example.com","password":"a-long-password"}'
```

<details>
<summary>Use the API directly</summary>

Sessions use httpOnly cookies, so keep a cookie jar.

```bash
B=http://127.0.0.1:8080; J=(-b jar.txt -c jar.txt -H 'Content-Type: application/json')
curl -s "${J[@]}" -X POST $B/api/v1/auth/login -d '{"email":"admin@example.com","password":"a-long-password"}'
# The seeded "default" network has a well-known id.
curl -s "${J[@]}" -X POST $B/api/v1/devices \
  -d '{"networkId":"00000000-0000-7000-8000-000000000001","name":"core-sw-01","host":"10.0.0.1","type":"switch","method":"agentless"}'
curl -s "${J[@]}" "$B/api/v1/devices?limit=50"
# Monitor it (any device id from above); state, results and transitions follow.
curl -s "${J[@]}" -X POST $B/api/v1/devices/$DEVICE_ID/checks -d '{"type":"tcp","port":22,"intervalSeconds":30}'
curl -s "${J[@]}" -X POST $B/api/v1/devices/$DEVICE_ID/checks -d '{"type":"http","scheme":"https","path":"/health"}'
curl -s "${J[@]}" "$B/api/v1/checks/$CHECK_ID/results"
curl -s "${J[@]}" "$B/api/v1/probe"
```

Full contract: [api/openapi.yaml](api/openapi.yaml). Errors are RFC 9457 `application/problem+json` with a stable `code`.
</details>

## Design system

<p align="center">
  <img src="docs/design/logo/goops-brand-sheet.png" alt="GoOps Loop logo: symbol, wordmark, app icon sizes, construction grid and color variations" width="820">
</p>

The interface was designed before it was built: a [UX brief](docs/design/ux-brief.md) (users, tasks, navigation, flows), one [spec per screen](docs/design/screens/) with its loading, empty, error and stale states, and [design tokens](docs/design/tokens.md) that are the only source of colors, type and spacing in the code. Warm gray neutrals, one blue accent and muted status shades; Inter for the interface and JetBrains Mono for addresses, both bundled. The "Loop" mark (two interlocked rings, G and O) is drawn from the same geometry in the app, the favicon and the app icons.

## Tech stack

| Technology | Role | Decision |
|---|---|---|
| Go (standard library `net/http`) | REST API, Monitor Engine, maintenance, one deployable | [ADR 0003](docs/decisions/0003-process-topology.md), [ADR 0004](docs/decisions/0004-http-router.md) |
| PostgreSQL 17, pgx, goose | State, time-partitioned results, migrations | [ADR 0005](docs/decisions/0005-postgres-driver-and-migrations.md), [ADR 0008](docs/decisions/0008-metrics-retention-and-partitioning.md) |
| OpenAPI 3, Redocly, oapi-codegen, swagger_parser | Contract-first API; Go server and Dart client generated from one file | [ADR 0006](docs/decisions/0006-openapi-tooling.md), [ADR 0009](docs/decisions/0009-flutter-stack.md) |
| pro-bing | ICMP without root on Linux (unprivileged sockets) | [ADR 0016](docs/decisions/0016-icmp-probe.md) |
| golang-jwt, bcrypt | Access tokens, password hashing | [ADR 0007](docs/decisions/0007-authentication.md) |
| Flutter, Riverpod, go_router, fl_chart | Dashboard for Web (Desktop and Android next) | [ADR 0001](docs/decisions/0001-initial-decisions.md), [ADR 0009](docs/decisions/0009-flutter-stack.md) |
| Prometheus client_golang | Platform metrics on a separate local listener | [ADR 0015](docs/decisions/0015-platform-metrics.md) |
| Docker Compose, GitHub Actions | Local stack, CI per area | [ADR 0012](docs/decisions/0012-windows-toolchain.md), [CI runbook](docs/runbooks/ci-cd.md) |

## Design decisions and trade-offs

- **One binary** hosts the API, the engine and the web client until measurement proves otherwise ([ADR 0003](docs/decisions/0003-process-topology.md)); the dashboard is embedded with `go:embed` and served on the API origin, so there is no CORS and the session cookies stay `SameSite=Strict` ([ADR 0009](docs/decisions/0009-flutter-stack.md)).
- **Contract first.** Every API change starts in `api/openapi.yaml`; the Go server interface and the Dart client are generated from it and CI fails when either is stale.
- **Down means confirmed down.** State changes need consecutive results, flapping is tracked, and probe failures become `unknown` instead of a false outage ([ADR 0017](docs/decisions/0017-checks-and-state.md), [ADR 0019](docs/decisions/0019-probe-health-guards.md)).
- **Outbound safety.** Probes reach only registered devices; link-local, metadata and multicast targets are refused and the policy is re-checked when connecting, so a DNS answer cannot redirect a probe.
- **Device identity is `(network, host)`**, because branches reuse private ranges ([ADR 0013](docs/decisions/0013-device-identity.md)).
- **Polling before push.** The dashboard polls every 10 s, which is simple to make correct; WebSocket push arrives with incidents (v0.7).
- **Auth:** 15-minute JWT access token and a rotating refresh token in httpOnly cookies; reuse of a rotated token revokes the whole session family ([ADR 0007](docs/decisions/0007-authentication.md)).

## Limitations

- In the dashboard, admins add and remove devices; checks and networks are still created through the API. There are no alerts or incidents yet (v0.7).
- Probes run from the server only (agents and remote probes come in v0.5/v0.6), so the firewall must let the server reach every target: see the [probe network runbook](docs/runbooks/probe-network.md).
- HTTP checks do not follow redirects, match body keywords or alert on certificate expiry yet ([ADR 0020](docs/decisions/0020-http-checks.md)).
- One admin from bootstrap registration; user management comes later. Rate limits are in-memory (single instance).
- An access token stays valid up to 15 minutes after logout (stateless JWT trade-off).
- SNMP, auto-discovery, Redis and Kubernetes are out of scope without an ADR.

## Quality and CI

Every CI job runs the same `make` target a developer runs locally; the [CI runbook](docs/runbooks/ci-cd.md) lists each check, what it proves and how to reproduce it.

| Workflow | Checks |
|---|---|
| Backend | gofmt, go vet, golangci-lint, tidy modules; unit tests with the race detector; static builds for linux and windows on amd64 and arm64 |
| Database | every migration plus integration tests on PostgreSQL 17, with an 80 % coverage floor on domain packages |
| API | OpenAPI lint and generated Go code current |
| Web client | `dart format`, `flutter analyze`, unit and widget tests (360 px width, 200 % text), generated Dart client current, release web build |
| Docker | compose file valid |
| Security | govulncheck, gitleaks over the full history |
| Docs | every PR with a visible effect adds a `CHANGELOG.md` line |

## Development

```bash
make check            # Go: fmt-check + vet + golangci-lint + unit tests
make test-integration # real PostgreSQL (make up), fresh migrated schema per test
make api-check        # OpenAPI lint + generated Go code is current (fix: make gen)
make client-check     # dashboard: format, analyze, tests, generated Dart client current (fix: make client-gen)
make web              # release web build embedded into goops-server
make run              # run the server (reads .env)
```

```text
cmd/goops-server      server: API, Monitor Engine, maintenance, web client
cmd/goops-agent       agent binary (v0.5)
internal/             modules (auth, networks, devices, checks, engine) and platform packages
api/openapi.yaml      the API contract
db/migrations/        PostgreSQL migrations (goose)
client/               Flutter dashboard
docs/                 architecture, decisions, design, runbooks
```

Rules for contributors and coding agents: [AGENTS.md](AGENTS.md). Project status, glossary and open questions: [docs/project-profile.md](docs/project-profile.md). Changes: [CHANGELOG.md](CHANGELOG.md).

## Roadmap

| Version | Scope | Status |
|---|---|---|
| v0.1 | API, database, device registration | Done |
| v0.2 | ICMP, TCP and HTTP(S) monitoring | Done |
| v0.3 | Flutter Web dashboard | Done |
| v0.4 | Desktop and Android apps | Next |
| v0.5 | Go agent | Planned |
| v0.6 | Multiple networks and remote agents | Planned |
| v0.7 | Topology and incidents | Planned |
| v1.0 | Advanced authentication, SLA reports, complete documentation | Planned |

## License

Undecided (tracked in [docs/project-profile.md](docs/project-profile.md), OPEN table).

# GoOps

Unified Network Management Platform: monitor devices, services and metrics across multiple sites from one place — for network and system operators who need availability, incidents and SLA in a single view.

## Features

| Feature | Status |
|---|---|
| Device registration and management, networks (sites), authentication | Done (v0.1) |
| ICMP / TCP / HTTP(S) monitoring: state, history, hourly rollups | Done (v0.2, unreleased) |
| Dashboard (Flutter Web): overview, devices, device history, networks, probe status | In progress (v0.3) |
| Desktop and mobile apps | Planned (v0.4) |
| Go agent (CPU, RAM, disk, services) | Planned (v0.5) |
| Multiple networks, remote agents | Planned (v0.6) |
| Topology and incidents | Planned (v0.7) |
| Advanced auth, SLA reports, docs | Planned (v1.0) |

v0.1 delivers the REST API with authentication, networks (sites) and device registration on PostgreSQL. v0.2 adds agentless monitoring: ICMP, TCP and HTTP(S) checks per device, confirmed up/down state, result and transition history and hourly rollups, served by the API. v0.3 adds the Flutter Web dashboard, served by `goops-server` itself on the API origin.

## Architecture

```mermaid
flowchart LR
  user([Operator]) -->|uses| client[GoOps Client<br/>Flutter: Web, Desktop, Android]
  client -->|REST + WebSocket| server[GoOps Server<br/>API + Monitor Engine + Agent Gateway]
  agent[GoOps Agent<br/>on monitored hosts] -->|metrics, heartbeat| server
  server --> db[(PostgreSQL)]
  server -->|ICMP / TCP / HTTP probes| targets[(Monitored devices)]
```

One deployable (`cmd/goops-server`) hosts the REST API, the Monitor Engine (scheduler + workers) and the Agent Gateway as internal modules; `cmd/goops-agent` is a separate lightweight service installed on monitored machines. Agentless (ICMP/TCP/HTTP) and agent-based monitoring coexist. Details: [docs/architecture/overview.md](docs/architecture/overview.md), decisions: [docs/decisions/](docs/decisions/README.md).

## Quickstart

```bash
git clone https://github.com/Mankeya/goops.git
cd goops
cp .env.example .env        # set POSTGRES_PASSWORD (also in DATABASE_URL) and JWT_SECRET
make up                     # PostgreSQL 17 in Docker
make migrate                # apply db/migrations
make web                    # optional: build the web dashboard into the server (needs Flutter 3.50.1)
make run                    # API on http://127.0.0.1:8080, metrics on http://127.0.0.1:8081/metrics
```

Requires: Go 1.27+, GNU Make, Docker Desktop, Node (for `api-check`), Flutter 3.50.1 (only for the web client). With `make web`, open http://127.0.0.1:8080 and sign in with the admin you registered. Windows notes: see [ADR 0012](docs/decisions/0012-windows-toolchain.md).

### Try the API

Sessions use httpOnly cookies, so keep a cookie jar. The first registration creates the admin; afterwards registration is closed.

```bash
B=http://127.0.0.1:8080; J=(-b jar.txt -c jar.txt -H 'Content-Type: application/json')
curl -s "${J[@]}" -X POST $B/api/v1/auth/register -d '{"email":"admin@example.com","password":"a-long-password"}'
curl -s "${J[@]}" -X POST $B/api/v1/auth/login    -d '{"email":"admin@example.com","password":"a-long-password"}'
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

## Tech stack and why

| Technology | Role | Decision |
|---|---|---|
| Flutter + Dart, Riverpod, go_router, fl_chart | One client for Web, Desktop, Android; web build served by the Go server | [ADR 0001](docs/decisions/0001-initial-decisions.md), [ADR 0009](docs/decisions/0009-flutter-stack.md) |
| Go (stdlib net/http) | REST + WebSocket server, modular monolith | [ADR 0003](docs/decisions/0003-process-topology.md), [ADR 0004](docs/decisions/0004-http-router.md) |
| PostgreSQL 17 + pgx + goose | State, metrics, events, migrations | [ADR 0005](docs/decisions/0005-postgres-driver-and-migrations.md) |
| OpenAPI + Redocly + oapi-codegen | Contract-first API | [ADR 0006](docs/decisions/0006-openapi-tooling.md) |
| golang-jwt + bcrypt (x/crypto) | Access tokens, password hashing | [ADR 0007](docs/decisions/0007-authentication.md) |
| Prometheus client_golang | Platform metrics at `/metrics` on a separate local listener | [ADR 0015](docs/decisions/0015-platform-metrics.md) |
| Docker Compose, GitHub Actions | Local stack, CI | [ADR 0001](docs/decisions/0001-initial-decisions.md), [ADR 0012](docs/decisions/0012-windows-toolchain.md) |

## Design decisions and trade-offs

- One binary instead of microservices until measurement proves otherwise ([ADR 0003](docs/decisions/0003-process-topology.md)).
- Standard library router; add a dependency only when the stdlib runs out ([ADR 0004](docs/decisions/0004-http-router.md)).
- Single Go module with fixed layout; module boundaries enforced by review and tests, not by the toolchain ([ADR 0002](docs/decisions/0002-repository-layout.md)).
- Contract first: every API change starts in `api/openapi.yaml`, every schema change in a migration. Handlers are composed into the oapi-codegen `ServerInterface`, so spec and server drift is a compile error.
- Auth: 15-minute JWT access token + rotating refresh token in httpOnly SameSite=Strict cookies; reuse of a rotated refresh token revokes the whole session family ([ADR 0007](docs/decisions/0007-authentication.md)). Authorization is deny-by-default in the service layer.
- Device identity is `(network, host)`, because branches reuse private ranges ([ADR 0013](docs/decisions/0013-device-identity.md)).

## Limitations

- The web dashboard (v0.3) reads and adds/removes devices; checks and networks are still created through the API. Updates by polling every 10 s (no push yet). No alerts or incidents yet (v0.7). HTTP checks do not follow redirects, match body keywords or alert on certificate expiry yet (ADR 0020).
- Probes run from the server only (agents and remote probes come in v0.5/v0.6), so the firewall must let the server reach every target: see [docs/runbooks/probe-network.md](docs/runbooks/probe-network.md).
- One admin from bootstrap registration; user management comes later. Rate limits are in-memory (single instance).
- An access token stays valid up to 15 minutes after logout (stateless JWT trade-off).
- SNMP, auto-discovery, Redis, Kubernetes are out of scope without an ADR.

## Development

```bash
make check            # fmt-check + vet + golangci-lint + go test -race
make test-integration # real PostgreSQL (make up), fresh migrated schema per test
make api-check        # Redocly lint + generated code is current
make gen              # regenerate internal/api/gen from the contract (oapi-codegen)
make client-check     # web client: dart format, flutter analyze, flutter test, generated client current
make client-gen       # regenerate client/lib/api from the contract (swagger_parser)
make web              # release web build embedded into goops-server
make migrate / run    # apply migrations / run the server (reads .env)
make up / make down   # local PostgreSQL
```

Rules for agents and contributors: [AGENTS.md](AGENTS.md). Skills live in the separate `dev-skills` repo and are installed into `.agents/skills/`.

## Roadmap

| Version | Scope |
|---|---|
| v0.1 | API, database, device registration |
| v0.2 | ICMP, TCP and HTTP(S) monitoring |
| v0.3 | Flutter Web dashboard |
| v0.4 | Desktop and Mobile apps |
| v0.5 | Go agent |
| v0.6 | Multiple networks and agents |
| v0.7 | Topology and incidents |
| v1.0 | Advanced authentication, SLA, complete documentation |

## License

Undecided (tracked in [docs/project-profile.md](docs/project-profile.md), OPEN table).
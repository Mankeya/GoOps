# Project profile: GoOps

Single source of truth for GoOps-specific facts. Skills are generic; this file is not.
If a skill needs a choice that is not under "Decided", it is OPEN: propose an ADR, do not assume.

## Identity
- Purpose: professional platform to monitor and manage network infrastructure; portfolio/study project showing software engineering, cross-platform development, systems and networking knowledge.
- Users: network/sysadmins operating one or many sites; managers reading SLA reports.
- Phase: v0.1 complete (2026-11-29): auth (ADR 0007), networks + device registration (ADR 0013), PostgreSQL migrations, unit + integration + end-to-end tests, CI with PostgreSQL. v0.2 (ICMP and TCP monitoring) started 2026-11-30 after ADRs 0008, 0014 and 0015 were accepted; the probe, check and engine design (ADRs 0016-0019) was accepted on 2026-12-01; HTTP/HTTPS checks (ADR 0020) were added to v0.2 on 2026-12-03. v0.2 complete (2026-12-03, #18 and #19; manual ICMP run on Linux without privileges passed, see the probe runbook). v0.3 (Flutter Web dashboard) started 2026-12-03 with ADR 0009 (Flutter client stack); CI split by area on 2026-12-04 (#24). v0.3 complete (2026-12-04): design checkpoint (UX brief, screen specs, final tokens in `docs/design/`), the "Loop" logo, and the web client (`client/`) served by `goops-server`. Next: v0.4 (Desktop; Android deferred by the owner on 2026-12-10). First production host decided (ADR 0021), not deployed yet.
- Quality bar (owner requirement): front-end must be polished, clean, easy to navigate and must not look AI-generated; back-end must be clean, precise and token-efficient to build with agents.

## Decided (source: owner brief)
| Area | Decision |
|---|---|
| Frontend | Flutter + Dart, one shared UI for Web, Desktop (Windows, Linux) and Android; iOS possible later |
| Backend | Go, REST API, WebSocket for realtime, modular monolith (no microservices for now) |
| Agents | Go, lightweight services on monitored machines, secure communication with the server |
| Database | PostgreSQL (devices, users, metrics, events, incidents) |
| Infrastructure | Docker, Docker Compose (development), GitHub Actions CI/CD |
| Production host | Small shared VPS (Oracle Cloud Always Free, Ubuntu, ~2 GB): `goops-server` as a native binary under systemd, native PostgreSQL 17 on localhost, Caddy for TLS, GoOps reachable only over the VPN (ADR 0021) |
| Monitoring modes | Agentless (ICMP/ping, latency, packet loss, TCP ports, HTTP/HTTPS availability) and agent-based (CPU, RAM, storage, OS info, running services, extra metrics). Both coexist; agents are optional per device |
| Topology | Central server + agents in different networks (HQ, branches, remote) |
| Components | GoOps Client, GoOps API, GoOps Monitor Engine (scheduler + workers), GoOps Database, GoOps Agent Gateway, GoOps Agent |
| Process topology | One binary `goops-server`: API + Monitor Engine + Agent Gateway as internal modules; split only with measured evidence (ADR 0003) |
| Repository layout | Single root Go module `github.com/Mankeya/goops`; `cmd/`, `internal/` fixed file set, `client/`, `api/`, `db/`, `deploy/` (ADR 0002) |
| HTTP router | stdlib `net/http` Go 1.22+ patterns (ADR 0004) |
| DB driver and migrations | pgx v5 + pgxpool, goose SQL migrations (ADR 0005) |
| OpenAPI tooling | `api/openapi.yaml` contract; Redocly lint + oapi-codegen for Go (ADR 0006); Dart client generated with `swagger_parser` (ADR 0009) |
| Authentication | JWT access (15 min) + rotating refresh tokens in httpOnly cookies, bcrypt cost 12, bootstrap-only registration (ADR 0007) |
| Device identity | Unique per `(network_id, host)`; `networks` table with seeded `default` network (ADR 0013) |
| Non-functional targets | v1.0 on a reference host (4 vCPU, 8 GB, 100 GB SSD): 1,000 devices / 3,000 checks, 50 results/s sustained (300/s limit), API p95 <= 200 ms, freshness <= 5 s, 99.5 %/month, RPO 24 h / RTO 4 h, DB <= 60 GB; retention per table (ADR 0014) |
| Time-series storage | Native PostgreSQL range partitioning (daily raw results, monthly hourly rollups), no extension; partitions, rollups and retention run by an in-process maintenance task (`internal/platform/maintenance`) (ADR 0008) |
| Platform metrics | Prometheus text format at `/metrics` via `client_golang`, separate local listener `GOOPS_METRICS_ADDR` (default `127.0.0.1:8081`), bounded-cardinality labels only; no tracing (ADR 0015) |
| ICMP probe | `github.com/prometheus-community/pro-bing` behind a `Prober` interface; unprivileged on Linux/macOS (no `NET_RAW`, `ping_group_range`), privileged only on Windows dev; per-run privilege errors are `error`/`icmp_unavailable` (ADR 0016) |
| Checks and state | Checks per device (icmp/tcp, http per ADR 0020), device interval/timeout are defaults for new checks; confirmed up/down (fail 3 / recover 2), `error` never means down, flapping, `check_transitions` + `device_transitions` for SLA; outbound policy on the resolved IP (link-local, metadata, mapped/NAT64 denied; loopback only in development) (ADR 0017) |
| Monitor Engine runtime | One active engine (advisory lock + fencing epoch), in-memory evaluator, batched writes (1 s / 500 results, bounded buffer), 256 workers default, engine downtime as one `engine_gaps` row (ADR 0018) |
| Probe health guards | Serve-stale DNS up to 24 h; DNS/ICMP circuit breakers (canaries + ICMP-vs-TCP evidence) hold state 5 min, then `unknown`, never down; firewall rules in the deploy runbook (ADR 0019) |
| HTTP checks | Type `http` against the device host only: `scheme`, `port` (default 80/443), `path`, status range (default 200-399), one GET, no redirects/proxy/cookies/body read; TLS verified unless an admin sets `tlsVerify: false`; handshake or certificate failure is `fail`/`tls`; certificate expiry recorded (ADR 0020) |
| Flutter client stack | Flutter stable 3.50.1 pinned; Riverpod (no codegen), go_router, fl_chart, generated plain-Dart `dio` client from the contract (`swagger_parser`, no `build_runner`, committed, regen check); Lucide icons, Inter + JetBrains Mono bundled; web build served by `goops-server` on the API origin (embedded, no CORS, no CDN, own CSP); cookies only; polling every 10 s with stale banner in v0.3 (ADR 0009) |
| Dev toolchain | Windows native (winget Go, GNU Make 4.4.1, Git Bash), portable POSIX-sh `make` targets, Postgres only in Docker Compose (ADR 0012) |
| Technology policy | Redis, Kubernetes, microservices and others only with documented technical justification (ADR) |
| Process | Skills live in a separate `dev-skills` repo; agents used: Claude Code, GPT, MiMo (via OpenCode) |
| Delivery | Protected `main`: branch -> PR (with "How it was verified" and a CHANGELOG line) -> required CI checks + `docs (changelog)` -> owner (code owner) approval -> squash merge. Doc comments on every exported Go identifier (revive). Agents own CI/CD (`docs/runbooks/ci-cd.md`) but never merge, bypass or change repo settings; an implementing agent that does not commit hands off via `.handoff/<topic>.md`; CD not built yet |

## Planned features (from the brief; scope per version below)
Dashboard (online/offline, availability, latency charts, history); device management (IP, hostname, type, OS, group/location, monitoring method); network and server monitoring; incident management (detection, history, duration, resolution); interactive topology (devices, relations, subnets, agents/networks); alerting (real-time, future mobile push); SLA (availability, per-device reports, per-period history); security (authn, authz, permissions, secure agent comms, admin activity log).

## Roadmap (initial, refinable)
| Version | Scope |
|---|---|
| v0.1 | API, database, device registration |
| v0.2 | ICMP, TCP and HTTP(S) monitoring |
| v0.3 | Flutter Web dashboard |
| v0.4 | Desktop app (Android deferred) |
| v0.5 | Go agent |
| v0.6 | Multiple networks and agents |
| v0.7 | Topology and incidents |
| v1.0 | Advanced authentication, SLA, complete documentation |

## OPEN (do not implement before an ADR)
| Area | Options to consider | Needed by |
|---|---|---|
| Topology rendering (Flutter) | custom painter + `InteractiveViewer` vs graph package (check license) | v0.7 |
| Agent <-> server transport and identity | HTTPS + per-agent token vs mTLS with private CA vs gRPC (see app-security `crypto-pki.md`) | v0.5 |
| Agent delivery semantics and late-data policy | at-least-once + idempotent ingest (proposed); late data stored without re-evaluating incidents vs re-evaluation | v0.5 |
| Agent behind HTTP proxy / TLS-inspecting networks | supported or not; impact on mTLS | v0.6 |
| Agent service installation and update strategy | systemd/Windows service; self-update (signed) or manual | v0.5 |
| Mobile notifications | FCM / others | after v0.7 |
| iOS support | timing and constraints | future |
| Project license (root LICENSE file) | MIT vs Apache-2.0 (dev-skills also undecided) | before publishing |

## Glossary (one name per concept in code, API and UI)
| Term | Meaning |
|---|---|
| Device | A monitored host or network equipment (server, switch, router, firewall...) |
| Group | Logical or physical grouping of devices (site, location, role) |
| Check | Configured measurement against a device: type (icmp/tcp/http), target, interval, timeout, thresholds |
| Check result | One execution outcome: ok/fail/timeout/error + measurements |
| Probe | The place a check runs from: the server engine or a remote agent |
| Agent | GoOps Agent installed on a machine; collects host metrics and may run local probes |
| Agent Gateway | Server component that authenticates agents and ingests their data |
| Monitor Engine | Scheduler + workers that run checks and evaluate state |
| Status | up / down / unknown (device status = worst of its checks) |
| Incident | Interval during which a check/device was down, with start, end, duration, resolution |
| Alert | Notification triggered by an incident event or rule |
| SLA | Availability over a period, with coverage and excluded maintenance |
| Site / Network | A monitored network location (HQ, branch) that may host an agent |
| Topology | Graph of devices, subnets, sites and agents with typed relations |

## Conventions (decided in ADR 0002; API shape from api-design skill)
- Layout: root `go.mod` (`github.com/Mankeya/goops`); `cmd/goops-server`, `cmd/goops-agent`; `internal/{networks,devices,checks,engine,incidents,agents,auth,sla}` with fixed file set `model.go, service.go, store.go, store_pg.go, http.go, module.go`; `internal/platform/*`; `client/` (Flutter); `api/openapi.yaml`; `db/migrations/`; `deploy/` (compose, Dockerfiles); `docs/`; `.agents/skills/`.
- API: `/api/v1` (client), `/agent/v1` (agents), `/ws`; JSON `camelCase`; UUID ids; RFC 3339 UTC times.
- Device identity is scoped to a network/site, not to the IP alone (branches reuse private ranges). Device status is never derived from ICMP alone when other checks exist.
- Agent import rule: `cmd/goops-agent` must not depend on database or HTTP-router packages.
- IDs are UUIDv7 generated in the app (`internal/platform/id`); lists use keyset pagination by id with opaque cursors (`internal/platform/page`).
- Errors: RFC 9457 problem + stable `code` + `requestId` (`internal/platform/httpserver`). Authorization: `principal.Authorize` in every service method (admin = read+write, user = read).
- Migrations: goose single-file format (`-- +goose Up` / `-- +goose Down`, `NNNN_name.sql`), embedded via `db/migrations/embed.go`; this replaces the `.up.sql` naming noted in ADR 0005 consequences.
- Generated code: `internal/api/gen/api.gen.go` (oapi-codegen, `go tool`), never edited by hand.

## Commands (all verified green on 2026-11-29)
| Purpose | Command |
|---|---|
| Format + lint + fast tests | `make check` |
| Integration tests (needs `make up`; schema per test) | `make test-integration` |
| Run stack (PostgreSQL 17) | `make up` / `make down` |
| API contract lint + generated code current | `make api-check` |
| Regenerate from contract | `make gen` (Go), `make client-gen` (Dart) |
| Web client: format, analyze, test, generated client current (Flutter 3.50.1) | `make client-check` |
| Web client release build embedded into `goops-server` (before `make build`/`make run`) | `make web` |
| Apply migrations / run server (read `.env`) | `make migrate` / `make run` |

## Constraints and non-goals
- No product code before the foundation (skills, profile, first ADRs) is accepted.
- No auto-discovery/scanning, SNMP, Redis, Kubernetes or microservices without an ADR.
- Never probe addresses that were not registered as devices by an authorized user.

## Skills in use
All 12 skills from `dev-skills` (lives outside this repo at `E:\dev-skills`; installed into `.agents/skills/`, re-run `install/install.sh <repo> --name GoOps --copy-claude` to update): project-architecture, api-design, app-security, software-testing, devops-delivery, technical-docs, go-backend, postgres-engineering, ux-design, ui-design, flutter-development, network-monitoring. Smoke test 2026-11-28: routes resolve on both agents (MiMo/OpenCode validated; Claude Code validated by owner).

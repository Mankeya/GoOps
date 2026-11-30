# 0014. Set non-functional targets for v0.2 to v1.0

- Status: Proposed
- Date: 2026-11-30
- Deciders: project owner (pending), agent Claude Code

## Context
The profile lists non-functional targets (scale, freshness, availability, RPO/RTO, retention) as OPEN and needed by v0.1; v0.1 shipped without them. v0.2 (ICMP/TCP checks) creates the first high-volume table, so ADR 0008 (metrics retention and partitioning) and the platform metrics format need numbers to size against. Today nothing bounds growth: `audit_events` and `refresh_tokens` (refresh TTL 7 days, `internal/auth/service.go`) only grow, and the postgres-engineering skill requires a retention rule for every append-only table.

Facts this builds on: one `goops-server` process with PostgreSQL (ADR 0003), single install per organisation, devices scoped to networks (ADR 0013), check interval allowed 10 s to 24 h with default 60 s (`db/migrations/0002_devices.sql`). The project is a study/portfolio platform for small and medium environments, not a hosted multi-tenant service.

## Options
1. **Modest, measurable targets for one install on one host** (table below) - pros: sized for what one binary and one PostgreSQL can do without new technology; every number has a way to measure it; small enough to load-test on a laptop. Cons: an install beyond the reference scale needs a new ADR.
2. **Enterprise targets** (10k+ devices, HA, multi-node) - pros: impressive on paper. Cons: forces Redis/replicas/partition managers now, against ADR 0003 and the technology policy; unverifiable on the hardware available.
3. **Defer until measured** - pros: no guessing. Cons: ADR 0008 and v0.2 schema cannot be sized; growth stays unbounded; this ADR is already overdue.

## Decision
Option 1. Targets apply to v1.0 on the **reference host**: 4 vCPU, 8 GB RAM, SSD with 100 GB free, `goops-server` and PostgreSQL 17 on the same host (Docker Compose). Earlier versions must not regress them.

| Attribute | Target | How it is measured |
|---|---|---|
| Scale | 1,000 devices, 3,000 checks, 50 networks, 200 agents (v0.5+), 20 concurrent UI sessions | seeded load-test dataset |
| Check ingest | sustain 50 results/s (3,000 checks at 60 s); design limit 300 results/s (3,000 at the 10 s floor) | engine metrics: results written/s, skipped runs = 0 at 50/s |
| Agent ingest | 270 samples/s (200 agents x 20 metrics / 15 s) | gateway metrics, v0.5 |
| Scheduling | a check starts within its interval + 10 % jitter; skipped runs counted, never silent | engine metric, scheduler test with injected clock |
| API latency | p95 <= 200 ms, p99 <= 500 ms for list (page <= 200) and detail endpoints at target scale | load test against the seeded dataset |
| Freshness | probe result to state change visible in the API <= 5 s p95; to the UI over WebSocket <= 5 s p95 (v0.3) | timestamp diff in an end-to-end test |
| Availability | single instance, no HA; 99.5 % monthly for the API (about 3.6 h/month); planned upgrades <= 15 min and excluded | uptime of `/readyz`; platform downtime shows as an SLA coverage gap (`unknown`), never as devices down |
| Durability | RPO 24 h (daily `pg_dump`), RTO 4 h (restore on a fresh host following a runbook) | restore drill before each release from v0.2 on |
| Storage | database <= 60 GB at target scale | `pg_database_size` on the load-test dataset |
| Agent budget | <= 1 % CPU average, <= 50 MB RSS, <= 10 kbit/s average per agent | measurement on a reference host, v0.5 |
| Security ops | critical vulnerabilities fixed within 7 days of a govulncheck/Dependabot alert; every auth event and admin write audited (already true) | CI `security` job, Dependabot, audit tests |

Retention (every append-only table has a rule; mechanism per table in ADR 0008 or the implementing PR):

| Data | Kept | Why / volume at target |
|---|---|---|
| Raw check results (v0.2) | 14 days | 3,000 x 1,440/day = 4.3 M rows/day, about 0.45 GB/day at ~100 B/row: about 6 GB |
| Hourly check rollups (v0.2) | 400 days | year-over-year views; 3,000 x 24 x 400 = 29 M rows, about 3 GB |
| Incidents / state intervals (v0.7) | 2 years | SLA reports are computed from intervals, not raw samples |
| Raw agent metrics (v0.5) | 7 days | 23 M samples/day; rollups 90 days, revisit in ADR 0010/0011 |
| `audit_events` | 1 year | security investigation window; low volume (auth and admin writes) |
| `refresh_tokens` | delete 7 days after `expires_at` | rows past expiry cannot be used; reuse detection only needs live families |

## Consequences
- ADR 0008 sizes partitioning against 4.3 M raw rows/day and 14-day retention; the platform-metrics ADR must expose at least: results written/s, skipped runs, scheduler queue depth, ingest lag, API latency histogram.
- New work, each in its own PR after acceptance: a retention job for `audit_events` and `refresh_tokens` (v0.2, with integration tests); a seeded load-test dataset and a load test (tool choice needs an ADR or a plain Go program in the repo); a backup/restore runbook with a tested restore (`docs/runbooks/`).
- The profile gets an NFR section with this table and the OPEN row "Non-functional targets" is closed.
- Revisit trigger: an install above 1,000 devices or 300 results/s, a need for HA or RPO under 24 h (WAL archiving or replicas, new ADR), or a load test that misses a target on the reference host.

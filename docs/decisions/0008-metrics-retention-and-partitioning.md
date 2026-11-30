# 0008. Partition time-series tables in plain PostgreSQL and enforce retention in-process

- Status: Proposed
- Date: 2026-11-30
- Deciders: project owner (pending), agent Claude Code

## Context
v0.2 adds ICMP/TCP checks and the first high-volume table, check results. ADR 0014 (Proposed) sizes it: 3,000 checks at 60 s = 4.3 M rows/day (about 0.45 GB/day of data), up to 300 results/s at the 10 s floor; retention 14 days raw, 400 days of hourly rollups; agent metrics (v0.5) 23 M samples/day kept 7 days; `audit_events` 1 year; `refresh_tokens` deleted 7 days after expiry. Database budget: 60 GB on the reference host.
Constraints: PostgreSQL 17 from the official `postgres:17` image (no extensions installed); one `goops-server` process (ADR 0003); new technology needs an ADR (ADR 0001); the postgres-engineering skill requires range partitioning by time, retention by dropping partitions (never mass `DELETE`) and a retention rule per append-only table.

## Options
1. **Native declarative range partitioning, managed by a maintenance task inside `goops-server`** - pros: no extension, works on any PostgreSQL 14+ (managed services included), everything is plain SQL and Go that the project already tests; cons: we write and test partition creation, dropping and rollups ourselves (about a few hundred lines).
2. **pg_partman** - pros: mature partition creation and retention; cons: needs a custom database image and an extension on every install, a background worker or cron to configure, one more thing to upgrade; saves little code at this scale.
3. **TimescaleDB** - pros: hypertables, compression, continuous aggregates, retention policies; cons: custom image, compression and continuous aggregates are under the Timescale License (not OSI), not available on most managed PostgreSQL, ties the schema to an extension; ADR 0014 volumes do not need it.
4. **No partitioning, batched `DELETE`** - pros: simplest schema; cons: deleting 4.3 M rows/day causes bloat and constant vacuum load, slower queries over time; rejected by the skill rules.

## Decision
Option 1.

| Table | Partitioned by | Partition size | Retention | Created ahead |
|---|---|---|---|---|
| `check_results` (raw, v0.2) | `ts` (UTC) | 1 day | drop partitions whose whole range is older than 14 days | 7 days |
| `check_results_hourly` (v0.2) | `bucket` (UTC) | 1 month | drop months entirely older than 400 days | 2 months |
| agent samples raw / rollups (v0.5) | same pattern | 1 day / 1 month | 7 days / 90 days | 7 days / 2 months |
| `audit_events`, `refresh_tokens`, incidents (v0.7) | not partitioned (low volume) | - | batched `DELETE` (<= 10,000 rows per statement) of rows past retention | - |

- **Keys and indexes.** Primary keys include the partition key: `(check_id, ts)` and `(check_id, bucket)`. They serve "latest N" and per-check range scans; no other index until a query plan needs it. Every time-series query takes a bounded range so the planner prunes partitions.
- **No default partition.** A row outside existing partitions fails the insert instead of landing in a catch-all that later blocks creating the real partition. The engine counts such failures as a metric; with 7 days created ahead this only happens if maintenance is broken for a week.
- **Dropping.** `ALTER TABLE ... DETACH PARTITION ... CONCURRENTLY` then `DROP TABLE`, so readers of the parent are not blocked. Partition names are derived from dates (`check_results_p20261130`, `check_results_hourly_p202611`) and quoted with `pgx.Identifier`.
- **Rollups.** A task upserts closed hours (`insert ... on conflict (check_id, bucket) do update`), so re-running is harmless. It keeps a watermark (last processed hour) in a small `maintenance_state` table, processes every closed hour after it, and reprocesses the previous hour once to absorb results that arrived late. Ranges over 48 h are served from rollups. No daily rollup table for now: a year view reads 8,760 hourly rows per check.
- **Where the code lives.** A generic helper in `internal/platform/db` (create/drop range partitions for a parent table, batched delete) and a small scheduler in `internal/platform/maintenance` that runs tasks registered by their owning modules: `checks` (partitions, rollups), `auth` (refresh tokens), `platform/audit` (audit events). Partition creation runs hourly, rollups every 5 minutes, deletes daily. Each run takes `pg_try_advisory_lock`, so two processes (for example during a restart) never run the same task twice.
- **Startup and health.** On startup the server runs partition creation once before the engine starts; `/readyz` reports not ready while the partitions for today and tomorrow are missing.
- **Retention values** come from ADR 0014 as named defaults in code; making them configurable waits until an operator needs it.

## Consequences
- v0.2 migration creates the partitioned parents (no partitions); the maintenance task creates them. The column set of `check_results` is decided in the v0.2 contract/migration, not here.
- Storage at ADR 0014 scale: raw about 6 GB of data plus primary-key index (roughly 9 GB in total), rollups about 3 GB plus index, inside the 60 GB budget with room for v0.5 agent data.
- Integration tests with an injected clock must cover: partitions created ahead across day and month boundaries, expired partitions dropped and recent ones kept, insert outside partitions fails, rollup re-run is idempotent and absorbs a late result, `EXPLAIN` of a bounded range touches only the expected partitions, batched deletes leave rows inside retention.
- Platform metrics (separate ADR) must expose: partitions missing ahead, last successful run per task, rows dropped/deleted, rollup lag.
- Backups (`pg_dump`, ADR 0014 RPO 24 h): raw partitions dominate dump time; the backup runbook may exclude raw result data (`--exclude-table-data`) if dump or restore time breaks the 4 h RTO, since rollups keep history.
- ADR 0002's layout gains `internal/platform/maintenance` (platform package, not a domain module).
- Revisit trigger: sustained ingest above 300 results/s, database above 60 GB at target scale, a need for compression or continuous aggregates (then reconsider TimescaleDB in a new ADR), or ADR 0014 accepted with different volumes.

---
name: postgres-engineering
description: "Use for PostgreSQL work: designing schemas and tables, writing migrations, queries, indexes, constraints, transactions, partitioning, retention and downsampling of time-series or metrics data, availability/SLA queries, query performance and EXPLAIN analysis, database roles and test databases. Use whenever a task adds or changes a table, a migration, a SQL query, or stores network addresses, events, or large append-only data."
---

# PostgreSQL engineering

Check the profile for: migration tool, Postgres major version, driver, whether any time-series extension is approved. Those are decisions, not defaults.

## 1. Migrations
- Versioned SQL files in the migrations directory, one logical change per file, numbered (`0007_add_checks.up.sql`; add `.down.sql` only if the tool and policy use them).
- **Never edit an applied migration.** Fix forward with a new one.
- Safe changes on live data use expand -> backfill -> contract: add nullable column, backfill in batches, then add constraint/NOT NULL, then remove the old one in a later release.
- Set `lock_timeout` for DDL; add indexes on big tables with `CREATE INDEX CONCURRENTLY` (outside a transaction block).
- The migration runner uses a role with DDL rights; the application role does not.
- CI applies all migrations to an empty database and runs tests on the result.

## 2. Schema conventions
- Names: `snake_case`, plural tables, singular columns; FK columns `<entity>_id`; indexes `idx_<table>_<cols>`; constraints named explicitly.
- Primary key `id uuid primary key default gen_random_uuid()` unless a natural key fits better. Time columns are `timestamptz` (never `timestamp` without zone), `created_at`/`updated_at` `not null default now()`.
- `NOT NULL` by default; use `CHECK` constraints for invariants and `UNIQUE` for business uniqueness. The database enforces integrity; application checks are a convenience.
- `text` rather than `varchar(n)`; enumerations as `text` + `CHECK (... IN (...))` or a lookup table (easier to evolve than native enums).
- Network data: use native `inet` (host address), `cidr` (network), `macaddr`. They validate input and support containment operators (`<<=`) and indexing; do not store IPs as text.
- Foreign keys always declare `ON DELETE` behavior deliberately. **Index every FK column** (Postgres does not do it automatically).
- JSONB only for genuinely variable data (e.g. per-check-type options), validated by the app, never as a way to avoid modelling.

## 3. Queries
- Always parameterized; explicit column lists (no `SELECT *`).
- Keyset (cursor) pagination for large or growing tables; `OFFSET` only for tiny, static sets.
- Bound everything: row limits, time ranges required on time-series queries.
- Set `statement_timeout` for the API role; keep transactions short; never hold a transaction open across network calls to other systems.
- Batch writes: multi-row `INSERT`, `COPY`, or driver batch APIs. No per-row round trips in loops.
- Verify with `EXPLAIN (ANALYZE, BUFFERS)` on realistic data volume before adding an index. An index without a query that needs it is not allowed.

## 4. Time-series and event data (metrics, check results)
Summary here; details and SQL in `references/timeseries.md`.
- Narrow, append-only rows; composite key `(series_id, ts)`; no updates.
- Declarative **range partitioning by time**; BRIN or `(series_id, ts)` btree indexes; retention by dropping old partitions (never mass `DELETE`).
- Keep a small **current-state** table (latest status/value per series) updated on write or on transition; dashboards read it, not history.
- Roll up into hourly/daily aggregate tables by a scheduled job; serve long ranges from rollups.
- Interval-based availability (from state-change intervals) instead of scanning raw samples.
- A time-series extension (e.g. TimescaleDB) is an ADR, not a default.

## 5. Roles, backups, tests
- Roles: owner/migrator, app (DML only), read-only reporting. Least privilege; no superuser in the app.
- Backups: document `pg_dump` and/or WAL-based strategy and **test a restore**; the procedure lives in a runbook (technical-docs).
- Tests run against a real PostgreSQL (container), not mocks. Store tests are tagged `integration` (software-testing).

## Quality criteria (verifiable)
- [ ] Migration applies on an empty DB and on the previous schema version.
- [ ] Every FK column has an index; every table has a primary key.
- [ ] No `timestamp without time zone`, no IPs as `text`, no `SELECT *`.
- [ ] Time-series queries require a bounded range and have a plan with index/partition pruning (checked with EXPLAIN).
- [ ] No unbounded growth: each append-only table has a retention rule.

## References
- `references/timeseries.md`, `references/examples-goops.md`.
- Docs: https://www.postgresql.org/docs/current/ddl-partitioning.html - https://www.postgresql.org/docs/current/indexes.html - https://www.postgresql.org/docs/current/using-explain.html - https://www.postgresql.org/docs/current/datatype-net-types.html - https://www.postgresql.org/docs/current/sql-createindex.html

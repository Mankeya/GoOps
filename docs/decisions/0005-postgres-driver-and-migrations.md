# 0005. Use pgx v5 with goose migrations

- Status: Accepted
- Date: 2026-11-28
- Deciders: project owner, agent MiMo

## Context
v0.1 needs a PostgreSQL driver and a migration tool (profile OPEN table). The database is decided (PostgreSQL); tests must run against a real container (postgres-engineering skill), and migrations are the contract start for every schema change (AGENTS.md hard rule).

## Options
1. **`pgx/v5` + `pgxpool` with SQL migrations via `pressly/goose`** - pros: pgx is the actively maintained, PostgreSQL-native driver (type-safe, context support, pool); goose runs as CLI and as a library, plain SQL files, simple up/down; cons: file naming convention must be fixed by us.
2. `database/sql` + `lib/pq` + `golang-migrate` - pros: classic, widely known; cons: lib/pq is in maintenance mode (no new features), golang-migrate had supply-chain scrutiny and an unmaintained period.
3. `sqlx` + `atlas` - pros: struct scanning, schema-as-code; cons: sqlx adds a layer pgx already covers for our style (explicit columns), atlas is a bigger tool with its own DSL - more than v0.1 needs.

## Decision
Option 1. pgx v5 is the default modern PostgreSQL driver and supports everything we need (parameterized queries, `inet` types, batch inserts, transactions with context). goose keeps migrations as plain versioned SQL (contract-readable by both agents), works in CI and locally, and needs no daemon or external service. Driver and tool are runtime/project-critical, hence this ADR.

## Consequences
- All SQL lives in `internal/<module>/store_pg.go`; stores take `ctx` and use explicit column lists.
- Migration files: `db/migrations/NNNN_name.up.sql` (+ `.down.sql` when meaningful); never edit an applied file.
- Postgres runs in Docker Compose (`make up`); tests use a throwaway container, not mocks.
- Revisit trigger: need for schema DSL or multi-DB support (unlikely), or pgxpool sizing issues under load.

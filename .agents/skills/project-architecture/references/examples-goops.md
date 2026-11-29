# Examples (GoOps) - replace this file in other projects

- Modular monolith: one Go server with modules `devices`, `checks`, `incidents`, `agents`, `auth`, `sla`. The Monitor Engine is a module run by the same binary, not a separate service. The agent is a second binary.
- ADR needed: choosing the state-management library in Flutter; choosing the agent<->server transport; adding TimescaleDB; adding Redis. Not needed: adding a new check type inside `checks`.
- Boundary example: `incidents` reads check results through an interface defined in `incidents` and implemented by `checks`; it never queries the `check_results` table directly.
- Handoff example: "Done: devices CRUD (internal/devices). Next: write migration 0002 for checks. Verify: make check."
- NFR (illustrative, to confirm): a demo target of ~500 devices / ~2,000 checks at 30 s / ~200 agents; UI freshness within a few seconds of a state change; ingest idempotent via `(series_id, ts)`. Agents offline longer than 3 heartbeats -> their devices become `unknown`, with an "agent offline" incident.
- Boundary test: `internal/agentcore` must not import pgx/`database/sql`; `incidents` must not import `checks/store_pg`.

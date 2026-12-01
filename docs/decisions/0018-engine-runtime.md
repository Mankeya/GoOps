# 0018. Run one active Monitor Engine with in-memory state and batched writes

- Status: Proposed
- Date: 2026-12-01
- Deciders: project owner (pending), agent Claude Code

## Context
ADR 0017 defines what a check result means; this ADR decides how the engine produces and stores results, which the state model depends on for correctness under load.
- ADR 0003: one `goops-server` process. During an upgrade or a container restart two processes can overlap; two engines would run every check twice and race on `check_state`.
- ADR 0014: 50 results/s sustained, 300 results/s design limit; a check starts within its interval + 10 % jitter; skipped runs are counted, never silent; probe result to API <= 5 s p95; engine downtime is a coverage gap, never up or down.
- A run lasts from milliseconds up to its timeout (1..60 s): an unreachable target holds a worker for the whole timeout. By Little's law, workers needed = run rate x average run duration (300/s x 0.5 s = 150).
- Checks are created and edited through the API in the same process (ADR 0017).

## Options
1. **One active engine (PostgreSQL advisory lock plus a fencing epoch), state evaluated in memory by one goroutine, results written in batches.** Pros: no lock contention on `check_state`, one transaction per second at the design limit, deterministic state order, no new technology. Cons: we write the leader/fencing logic (small, testable against PostgreSQL).
2. **Stateless engine, one transaction per result** (`SELECT ... FOR UPDATE` on `check_state`, insert, update). Pros: simple, safe with several engines through row locks. Cons: about 900 statements/s at the design limit, row-lock waits, two overlapping engines still produce duplicate runs and results.
3. **Defer to the implementation PR.** Cons: leadership, ordering and backpressure are invariants every later feature (incidents, SLA, agents) builds on; leaving them implicit is how they get broken.

## Decision
Option 1.
- **Leadership.** The engine runs only while it holds `pg_try_advisory_lock` on a fixed key, taken on a dedicated connection kept for its lifetime (retry every 5 s). On taking it, the engine increments `engine_lease.epoch`. Every batch transaction first reads the lease row `FOR SHARE` and aborts if the epoch changed, so a former leader can never write after a takeover. If the dedicated connection fails, the engine stops scheduling, drops its buffer (counted) and re-runs the leader loop, reloading state from the database. Metric `goops_engine_leader` (0/1).
- **Scheduling.** A min-heap ordered by next run time; each check's first run is placed at a random offset inside its interval (staggered start), then every interval plus 0..10 % random jitter. A check is never queued while a run of it is in flight (`skipped{reason="overlap"}`). The job queue is bounded (1,000); when full, the run is skipped (`skipped{reason="queue_full"}`).
- **Workers.** A fixed pool, default 256 (`GOOPS_ENGINE_WORKERS`, 16..2048): it covers the design limit at 0.85 s average run time, and the 50 results/s target even if every run hits the 5 s default timeout. Each run gets a context bounded by the check timeout and cancelled on shutdown.
- **State.** One evaluator goroutine owns all check states (loaded from `check_state` when leadership starts) and applies ADR 0017's pure state machine to results in arrival order, with no locks. It also runs the `stale` sweep every 10 s and the probe circuit breakers of ADR 0019.
- **Write path.** Results, changed check states, transitions and changed device statuses are buffered and flushed every 1 s or 500 results, whichever comes first, in one transaction: fencing check, `CopyFrom` into `check_results`, set-based `UPDATE ... FROM unnest(...)` of changed `check_state` rows, inserts into the transitions logs, `devices.status` only when it changes. Connection and serialization errors are retried with exponential backoff (max 5 s). Other errors (bad data, missing partition) drop the batch, logged and counted with `goops_check_result_write_errors_total{reason}`. The buffer holds 10,000 results (about 33 s at the design limit); while it is full, new results are dropped and counted (`reason="buffer_full"`).
- **Configuration changes.** After commit, the checks service calls a `Notifier` interface that it defines and the engine implements (in process; the caller owns the interface, per the project-architecture module rule). The engine also reconciles all enabled checks from the database every 60 s, which covers missed notifications and writes made by another process during an overlap.
- **Downtime as coverage gap.** The leader updates `engine_lease.heartbeat_at` every 10 s. Graceful shutdown stops scheduling, waits up to 10 s for in-flight runs, flushes, records `stopped_at` and releases the lock. A new leader inserts one `engine_gaps(started_at, ended_at)` row: from `stopped_at`, or from the last heartbeat after a crash, to its own start. Check states keep up/down across the gap; the `stale` sweep measures from the gap end, so a restart creates no per-check transitions.

## Consequences
- Migrations (v0.2 contract PR): `engine_lease` (single row: epoch, holder, heartbeat, stopped_at) and `engine_gaps`, 2-year retention with batched delete like the transitions logs.
- New metrics, added with the code (ADR 0015 naming): `goops_engine_leader`, `goops_probe_icmp_available`, `goops_check_result_buffer_size`; `skipped` and `write_errors` reasons as listed above.
- Tests: leader loop and fencing against PostgreSQL (two engines, takeover mid-batch, the former leader's batch is rejected); scheduler, jitter, overlap and queue-full with an injected clock; evaluator and sweep with a fake clock; write path idempotence and drop-on-bad-data; graceful shutdown and crash gap from the heartbeat. A load test seeds 3,000 checks at the 10 s floor with a fake prober and asserts 0 skipped runs and freshness <= 5 s p95 (ADR 0014).
- Single active engine: scaling the server probe means more workers, not more engines. Agents (v0.5) add probes elsewhere without changing this.
- Revisit trigger: sustained load above 300 results/s, a missed freshness target in the load test, or a need for several active server probes.

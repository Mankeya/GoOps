# Quality attributes, distributed behavior and architecture tests

Everything marked OPEN here is a proposal for an ADR, not a decision. Numbers in examples are illustrative: measure before committing.

## 1. Non-functional requirements (NFRs)
Without numbers, "scalable" and "reliable" cannot be verified. Fill this table in the project profile (or `docs/architecture/nfr.md`) and revisit per version.

| Attribute | Question to answer | How to measure |
|---|---|---|
| Scale | How many devices, checks, agents, concurrent users in v1.0? | counts in profile |
| Ingest rate | Results/s and samples/s at target scale | checks x 86400/interval; agents x metrics/interval |
| API latency | Target p95 for list/detail endpoints | load test, histogram |
| Freshness | Max delay from probe result to UI | timestamp diff in a test run |
| Availability | Platform uptime target and acceptable maintenance | uptime record |
| Durability | RPO (data you can lose) and RTO (time to restore) | restore drill |
| Retention | Raw vs rollup history periods | policy + storage estimate |
| Agent budget | Max CPU/RAM/network of the agent | measurement on a reference host |
| Security | Authn strength, audit coverage, patch time | security skill checklist |

Worked example (illustrative): 500 devices x 4 checks every 30 s = 2,000 checks = ~67 results/s = ~5.8 M rows/day. At roughly 100 bytes/row including overhead that is on the order of 0.6 GB/day before rollups. 200 agents x 10 metrics every 15 s = ~133 samples/s. Derive retention, partitioning and hardware from numbers like these.

Rule: a feature that changes any of these numbers by an order of magnitude needs an ADR.

## 2. Delivery semantics: agent -> server (OPEN, proposal)
Agents go offline, retry and have wrong clocks. Define behavior explicitly.

- **At-least-once delivery, idempotent ingest.** Agent keeps batches until the server acknowledges the batch id. Server de-duplicates: samples are keyed by `(series_id, ts)` and inserted with `ON CONFLICT DO NOTHING`, so retries are harmless (matches the primary key in `postgres-engineering/references/timeseries.md`).
- **No ordering guarantee between batches.** Storage is keyed by timestamp, so order does not matter; evaluators must handle late data.
- **Heartbeat is separate from metrics.** The server marks an agent `offline` after N missed heartbeats (default 3 intervals). Devices that only that agent monitors become `unknown`, never `down`; "agent offline" is its own incident type.
- **Offline buffer is bounded** (count, bytes, age; drop oldest) and a gap marker is sent after recovery so the server knows data is missing, not zero.
- **Backpressure:** server answers 429 with `Retry-After` or 413 for oversized batches; the agent obeys and backs off with jitter.
- **Clock skew:** every batch carries agent send time; server records receive time; skew = receive - send (minus a network allowance). Beyond tolerance (start at 120 s, configurable) flag the agent and surface it. Store both agent time and receive time.
- **Late data policy (OPEN):** (A) store late samples but do not alter incidents already evaluated - simplest, default recommendation; (B) re-evaluate state for the late window - accurate but complex. Choose by ADR; document in the SLA definition.
- **Version negotiation:** handshake includes agent version and supported protocol version; server rejects unsupported versions with a clear error code.

## 3. Platform observability (keep it minimal)
- Structured logs (`log/slog`) with `requestId`, `agentId`, `checkId` fields. Correlate by id; distributed tracing is not needed for one binary (adding OpenTelemetry requires an ADR).
- Health: `/healthz` (alive), `/readyz` (DB reachable, migrations current, engine running).
- Internal metrics worth exposing (format is OPEN: e.g. Prometheus text format via `/metrics`, or an internal table): check run duration, scheduler queue depth and skipped runs, probe errors by reason, results written per second, ingest batch size and lag, DB query latency, WebSocket connections, goroutine count, agent versions and last-seen.
- Dogfooding: the engine records its own heartbeat; SLA coverage uses it to distinguish "device unknown" from "platform down".
- Alert on the platform itself (queue growing, writes failing, engine heartbeat missing) through a channel that does not depend on the platform's own DB.

## 4. Automated architecture tests
Rules that live only in prose get broken. Enforce boundaries in CI.

Go sketch (a normal test, runs under `go test`):
```go
func TestImportBoundaries(t *testing.T) {
	out, err := exec.Command("go", "list", "-test=false",
		"-f", "{{.ImportPath}} {{join .Imports \" \"}}", "./...").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line)
		pkg, imports := f[0], f[1:]
		for _, imp := range imports {
			for _, r := range forbidden { // e.g. {from: "/internal/agentcore", to: "jackc/pgx"}
				if strings.Contains(pkg, r.from) && strings.Contains(imp, r.to) {
					t.Errorf("%s must not import %s", pkg, imp)
				}
			}
		}
	}
}
```
Typical rules: agent code does not import database or router packages; a module does not import another module's `store_pg` or internals; `transport` is not imported by `service`; no cycles (the compiler already forbids package cycles).

Flutter sketch (shell check in `make check`): fail if any file outside `features/<x>/` imports `features/<x>/data/` or `features/<x>/presentation/`:
`grep -rEn "features/[a-z_]+/(data|presentation)/" lib --include=*.dart` then filter matches where the importing file's own feature differs. Dedicated lint packages exist for Go and Dart; evaluate them via ADR before adding a dependency.

## 5. Checklist for architecture changes
- [ ] NFR table still true, or updated with the new numbers.
- [ ] Delivery semantics unchanged, or ADR written.
- [ ] Boundary test updated for new modules.
- [ ] New failure modes listed (what happens when X is down, slow, or wrong).

# 0017. Model checks per device with confirmed up/down state

- Status: Proposed
- Date: 2026-11-30 (revised 2026-12-01 after a security and performance review)
- Deciders: project owner (pending), agent Claude Code

## Context
v0.2 introduces checks (ICMP and TCP) and must define when a check, and therefore a device, counts as down. Most monitoring bugs are wrong definitions of "down" (network-monitoring skill).

Facts:
- v0.1 devices already carry `interval_seconds` (10..86400, default 60), `timeout_seconds` (1..60, below the interval, default 5) and an engine-owned `status` (`db/migrations/0002_devices.sql`). No code reads the interval or timeout yet.
- The profile says device status is the worst of its checks, but is never derived from ICMP alone when other checks exist.
- ADR 0014 sets a design limit of 300 results/s, retains state intervals 2 years for SLA and requires engine downtime to show as a coverage gap, never as up or down. ADR 0008 partitions results.
- Only admins create devices and checks, but a hostname's DNS is controlled by whoever owns the zone, so the resolved address is untrusted (app-security §5).

## Options
For the device-level interval and timeout:
1. **They become defaults copied into a new check** when the request omits them; changing them later does not touch existing checks. Pros: no breaking change to the v0.1 API, one source of truth per check. Cons: two places with similar fields (documented).
2. **Drop them from devices.** Pros: cleanest model. Cons: breaking API and schema change only to save two columns.
3. **Checks inherit dynamically** while their own value is null. Pros: bulk edits. Cons: hidden coupling; a device edit silently changes every check's load.

For state: (a) the state machine from the network-monitoring skill (confirmation streaks, flapping, `error` never means down); (b) status = last outcome. (b) turns every lost packet into an incident and is rejected.

## Decision
Option 1 and state model (a).
- **Check.** Belongs to one device (`ON DELETE CASCADE`). Fields: `type` (`icmp`, `tcp`; `http` later); `port` (tcp only, 1..65535); `echoes` (icmp only, 1..10, default 3, see ADR 0016); `interval_seconds`/`timeout_seconds` (device limits, defaults copied from the device); `fail_threshold` (1..10, default 3); `recover_threshold` (1..10, default 2); `enabled` (default true). Unique `(device_id, type, port)`.
- **Limits.** At most 20 checks per device, and the enabled checks may not plan more than 300 results/s in total (sum of 1/interval, ADR 0014): 422 `capacity_exceeded`. Both are checked inside the write transaction after `pg_advisory_xact_lock` on a fixed checks key, so concurrent writes cannot pass the limits together.
- **Results.** Check id, `ts`, outcome (`ok`, `fail`, `timeout`, `error`), reason, latency/loss fields, resolved IP and `probe = 'server'` (agent ids from v0.5). No FK to `checks` (insert cost on the partitioned table); results of a deleted check expire with retention (ADR 0008) and are unreachable through the API.
- **Reasons** (stable enum in the contract): `no_reply`, `refused`, `unreachable`, `timeout`, `dns`, `dns_unavailable`, `icmp_unavailable`, `target_denied`, `probe_error`, `probe_degraded`, `stale`, `other`. Results also carry `dns_stale` (ADR 0019).
- **DNS.** Resolved on every run. The first address returned is used; if the policy denies it, the run is denied (no fallback, so the result is predictable). Name not found is `fail`/`dns`. A resolver timeout or temporary failure uses the last good address for up to 24 h, then is `error`/`dns_unavailable` (ADR 0019), so a broken server resolver cannot mark every hostname device down.
- **Check state** (`check_state`, one row per check, written only by the engine): status `unknown`/`up`/`down`, reason, fail and ok streaks, streak start, `since`, last result time, outcome and latency, `resolved_ip`/`resolved_at` (ADR 0019), `flapping`, timestamps of the last 5 transitions.
- **State machine** (pure function, table-driven tests with a fake clock):
  - A new check starts `unknown`. Its first `ok` makes it `up`; `fail_threshold` consecutive `fail`/`timeout` make it `down`.
  - From `up`: `fail_threshold` consecutive `fail`/`timeout` -> `down`. From `down`: `recover_threshold` consecutive `ok` -> `up`.
  - A transition is stamped at the first result of the confirming streak, never earlier than the previous transition.
  - `error` never moves a check between up and down. After 3 consecutive errors it becomes `unknown` (`probe_error`); from `unknown` the rules for a new check apply. While a probe circuit breaker is open, ADR 0019's hold applies instead.
  - While the engine runs, a check with no result for 3 intervals becomes `unknown` (`stale`), stamped at the last result + 1 interval (when the missing result was due). Time the engine itself was down is recorded once in `engine_gaps` (ADR 0018): up/down is kept across the gap, and SLA counts the gap as no coverage, never as up or down.
  - Flapping: 5 transitions within 10 minutes set `flapping`, cleared after 10 quiet minutes.
  - Threshold changes apply from the next result; past transitions are never rewritten.
- **Transitions logs** `check_transitions` and `device_transitions` (id, at, from, to, reason): the source for SLA intervals, 2 years with batched delete (ADR 0014/0008). Deleting a check or device deletes its history; disabling keeps it.
- **Device status** = worst of its enabled checks (down > unknown > up), recomputed when one of its checks transitions. Exception: an `icmp` check that is down while any `tcp` check of the device is up counts as up, and the device gets the warning `icmp_blocked`. No enabled checks -> `unknown`.
- **Read-time staleness.** The API reports a check whose last result is older than 3 intervals as `unknown`/`stale` even if the engine has not written it yet (for example while the engine is down).
- **Outbound policy** (`internal/engine/probe`), applied to the resolved address after `Unmap()`; IPv4-mapped and NAT64 `64:ff9b::/96` addresses are judged by their embedded IPv4:
  - always denied: unspecified (`0.0.0.0/8`, `::`), link-local `169.254.0.0/16` and `fe80::/10`, multicast, broadcast, metadata/platform addresses `169.254.169.254`, `fd00:ec2::254`, `100.100.100.200`, `168.63.129.16`;
  - loopback (`127.0.0.0/8`, `::1`) allowed only when `GOOPS_ENV=development`; unset or any other value denies it;
  - a denied run is `error`/`target_denied` (never down). A check whose device host is an IP literal that the policy denies is rejected at create/update with 422 `target_denied`;
  - TCP dials the validated IP literal and re-checks the address in `net.Dialer.Control` (defense in depth). It connects and closes; no payload, no banner read.
  - Private ranges stay allowed (monitoring targets them); allow/deny CIDR lists from config wait until someone needs them.
- **Code layout.** `internal/checks` (ADR 0002 file set: CRUD, store, pure state machine, device aggregation); `internal/engine` (runtime, ADR 0018); `internal/engine/probe` (ICMP per ADR 0016, TCP, outbound policy). A new device gets no checks automatically.

## Consequences
- v0.2 contract: `/api/v1/devices/{deviceId}/checks` (list, create), `/api/v1/checks/{checkId}` (get, patch, delete), state fields in check and device responses. Admin writes, user reads (`principal.Authorize`); check writes are audit-logged.
- Migrations: `checks`, `check_state` (`fillfactor = 70`, primary key only, so per-result updates stay HOT), `check_transitions`, `device_transitions`, partitioned `check_results`/`check_results_hourly` and `maintenance_state` (ADR 0008), `engine_lease` and `engine_gaps` (ADR 0018). `devices.status` stays, written only by the engine.
- `Device*` descriptions of `intervalSeconds`/`timeoutSeconds` become "default for new checks"; behavior unchanged.
- The policy has a table-driven test per denied range, including mapped/NAT64 forms and a rebinding case (resolver returns an allowed address, then a denied one).
- Incidents (v0.7) are built from the transitions logs; parent/child dependency (`unreachable`) waits for topology (v0.7).
- Revisit trigger: a check target that differs from its device host, per-network probes (v0.5 agents), maintenance windows, or an operator needing CIDR allow/deny lists.

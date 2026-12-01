# 0017. Model checks per device with confirmed up/down state

- Status: Proposed
- Date: 2026-11-30
- Deciders: project owner (pending), agent Claude Code

## Context
v0.2 introduces checks (ICMP and TCP) and must define when a check, and therefore a device, counts as down. Most monitoring bugs are wrong definitions of "down" (network-monitoring skill).

Facts:
- v0.1 devices already carry `interval_seconds` (10..86400, default 60), `timeout_seconds` (1..60, below the interval, default 5) and an engine-owned `status` (`db/migrations/0002_devices.sql`). No code reads the interval or timeout yet.
- The profile says device status is the worst of its checks, but is never derived from ICMP alone when other checks exist.
- ADR 0014 sets a design limit of 300 results/s and retains state intervals 2 years for SLA. ADR 0008 partitions results.
- The app-security skill requires an outbound policy that blocks link-local and cloud-metadata ranges by default.

## Options
For the device-level interval and timeout:
1. **They become defaults copied into a new check** when the request omits them; changing them later does not touch existing checks.
   - pros: no breaking change to the v0.1 API, one source of truth per check.
   - cons: two places with similar fields (documented).
2. **Drop them from devices.**
   - pros: cleanest model.
   - cons: breaking API and schema change only to save two columns.
3. **Checks inherit dynamically** while their own value is null.
   - pros: bulk edits.
   - cons: hidden coupling; a device edit silently changes every check's load.

For state: 
- (a) the state machine from the network-monitoring skill (confirmation streaks, flapping, `error` never means down);
- (b) status = last outcome.

(b) turns every lost packet into an incident and is rejected.

## Decision
Option 1 and state model (a).
- **Check.** A check belongs to one device (`ON DELETE CASCADE`). Its fields:
  - `type`: `icmp` or `tcp` in v0.2 (`http` later);
  - `port`: required for tcp, 1..65535;
  - `echoes`: icmp only, 1..10, default 3;
  - `interval_seconds` and `timeout_seconds`: same limits as devices, default copied from the device;
  - `fail_threshold`: 1..10, default 3;
  - `recover_threshold`: 1..10, default 2;
  - `enabled`: default true.
  
  At most 20 checks per device. The API rejects a create or update that would raise the total planned load above 300 results/s (sum of 1/interval over enabled checks) with 422 `capacity_exceeded` (ADR 0014 design limit).
- **Results.** Each result stores check id, timestamp, outcome (`ok`, `fail`, `timeout`, `error`), reason, latency/loss fields, the resolved IP and `probe = 'server'` (agent ids from v0.5). There is no FK from `check_results` to `checks` because of insert cost on the partitioned table. Results of a deleted check expire with retention (ADR 0008).
- **Check state** (`check_state`, one row per check):
  - status `unknown`/`up`/`down`, fail and ok streaks, streak start, `since`, last result time, outcome and latency;
  - `flapping`, plus the timestamps of the last 5 transitions so the flapping window survives restarts.
- **State machine** (pure function, table-driven tests with a fake clock):
  - A new check starts `unknown`. Its first `ok` makes it `up`, and `fail_threshold` consecutive `fail`/`timeout` results make it `down`.
  - From `up`: `fail_threshold` consecutive `fail`/`timeout` results make it `down`. From `down`: `recover_threshold` consecutive `ok` results make it `up`.
  - A transition is stamped at the first result of the confirming streak, so durations are not delayed by confirmation.
  - `error` never changes up/down. After 3 consecutive errors the check becomes `unknown` (reason `probe_error`).
  - A check with no result for 3 intervals becomes `unknown` (reason `stale`, for example when the engine was down).
  - Flapping: 5 transitions within 10 minutes set `flapping`, which clears after 10 quiet minutes.
  - Threshold changes apply from the next result; past transitions are never rewritten.
- **Transitions log** (`check_transitions`: check, at, from, to, reason): this is the source for SLA intervals. Retention is 2 years with batched delete (ADR 0014/0008).
- **Device status** is recomputed on each check transition as the worst of its enabled checks (down > unknown > up), with one exception: an `icmp` check that is down while any `tcp` check of the same device is up counts as up, and the device gets the warning flag `icmp_blocked`. A device with no enabled checks is `unknown`.
- **Outbound policy** for every probe, checked on the resolved IP right before connecting:
  - Always deny link-local `169.254.0.0/16` and `fe80::/10`, the metadata addresses `169.254.169.254` and `fd00:ec2::254`, multicast, broadcast and unspecified addresses.
  - Loopback is allowed only when `GOOPS_ENV=development`.
  - A denied target records `error` with reason `target_denied`; it never counts as down.
  - TCP checks connect and close, and never send payload.
  - Optional allow/deny CIDR lists from config wait until someone needs them.
- **Code layout:**
  - `internal/checks`: module with the ADR 0002 file set, CRUD, store, the pure state machine and device-status aggregation;
  - `internal/engine`: scheduler and worker pool;
  - `internal/engine/probe`: ICMP (ADR 0016), TCP and the outbound policy.
  
  A new device does not get checks automatically; checks are explicit.

## Consequences
- v0.2 contract: `/api/v1/devices/{deviceId}/checks` (list, create), `/api/v1/checks/{checkId}` (get, patch, delete), and state fields in check and device responses. Admin writes and user reads, following the `principal.Authorize` matrix; check writes are audit-logged.
- Migrations: `checks`, `check_state`, `check_transitions`, plus the partitioned `check_results`/`check_results_hourly` and `maintenance_state` (ADR 0008). `devices.status` stays and is written only by the engine.
- The `Device`, `DeviceCreate` and `DeviceUpdate` descriptions of `intervalSeconds`/`timeoutSeconds` change to "default for new checks"; the API behavior is unchanged.
- Incidents (v0.7) are built from `check_transitions`; parent/child dependency (`unreachable`) waits for topology (v0.7).
- Revisit trigger: users needing a check's target to differ from its device host, per-network probes (v0.5 agents), or maintenance windows.

# 0016. Run ICMP checks with pro-bing in unprivileged mode

- Status: Proposed
- Date: 2026-11-30
- Deciders: project owner (pending), agent Claude Code

## Context
v0.2 adds ICMP checks from the server probe. Go's standard library has no ping, and the profile requires a decision on which library to use (network-monitoring `references/probes.md` names `golang.org/x/net/icmp` and `pro-bing` as candidates). The constraints are:
- The server runs as a distroless non-root container (devops-delivery) and as a native binary on the Windows dev machine (ADR 0012).
- ADR 0014 caps the design load at 300 results/s.
- ICMP failing for lack of privilege must never make every device look down (network-monitoring §2).

Measured on 2026-11-30:
- Docker 29.5.2, non-root user `65532` with zero effective capabilities: `/proc/sys/net/ipv4/ping_group_range` is `0 2147483647`, so unprivileged ICMP datagram sockets are allowed without `NET_RAW`.
- `github.com/prometheus-community/pro-bing` v0.9.1 compiles in `google/uuid` (already a dependency), `golang.org/x/net`, `golang.org/x/sync` (already indirect) and `golang.org/x/sys`. govulncheck found no vulnerabilities reachable from it.
- A throwaway probe (pro-bing v0.9.1, 3 echoes to loopback only, run by the owner on 2026-11-30; the program and output were deleted after being transcribed here):

| Environment | Unprivileged mode | Privileged mode |
|---|---|---|
| Windows 11, normal (non-elevated) user, `127.0.0.1` and `::1` | error: protocol not configured | ok, 3/3 received |
| Linux container (Docker on the WSL2 kernel), uid 65532, `--cap-drop ALL`, Docker defaults | ok, 3/3, avg 1.49 ms | error: `listen ip4:icmp: operation not permitted` |
| Same container with `ping_group_range=1 0` (unprivileged ICMP disabled) | error: `permission denied` | error: operation not permitted |

  On Windows, loopback RTTs read as `0s` to a few hundred microseconds, at the resolution limit of the timer.

## Options
1. **`pro-bing`** (prometheus-community, MIT):
   - pros: unprivileged UDP mode on Linux/macOS and a privileged switch for Windows; echo id/sequence matching; per-run count, interval and timeout; IPv4 and IPv6; maintained; small dependency set.
   - cons: one more direct dependency; it opens a socket per run (acceptable at 300 runs/s, revisit above).
2. **`golang.org/x/net/icmp` directly**:
   - pros: lowest level, full control, one shared socket possible.
   - cons: we own echo matching, sequence wrap, timeouts, IPv6 and per-OS socket differences (a few hundred lines of subtle code).
3. **Exec the system `ping`**:
   - pros: no Go dependency.
   - cons: output is localized and differs per OS, there is no `ping` in distroless, it costs a process per run, and it adds a command-injection surface.

## Decision
Option 1, behind a small `Prober` interface in `internal/engine/probe` so the library can be swapped in one place.
- **Mode.** Unprivileged on Linux and macOS (`SetPrivileged(false)`), privileged on Windows, where pro-bing requires it. Containers run with `cap_drop: [ALL]` and no `NET_RAW`; they rely on the runtime's `ping_group_range` (Docker default above). Hosts outside Docker must allow the service group in `net.ipv4.ping_group_range`, documented in the deploy runbook.
- **Self-test.** At startup, and every 10 minutes, the probe pings `127.0.0.1` (and `::1` when IPv6 is available). While the test fails, ICMP checks record outcome `error` with reason `icmp_unavailable`. Device and check state do not change (ADR 0017 rules), `/readyz` stays ready, and a metric plus a log line report it.
- **Per run.** 3 echoes by default (per-check 1..10), 200 ms apart, the whole run bounded by the check timeout.
  - Measured: loss %, min/avg/max RTT and jitter (mean absolute difference between consecutive RTTs, computed by us).
  - Outcome: `ok` when at least one echo returns, `fail` when all are lost.
  - The hostname is resolved each run and the resolved IP is stored with the result. A DNS failure is `fail` with reason `dns`.
- **Target.** Only the registered device host, after the outbound policy in ADR 0017; no ICMP to anything else.

## Consequences
- New direct dependency `github.com/prometheus-community/pro-bing`, added in the v0.2 probe PR. At that point `golang.org/x/net` goes to its latest release (govulncheck lists 8 non-reachable advisories against older required versions).
- Tests: the outcome/statistics mapping is unit-tested through the `Prober` interface with a fake. A real ICMP integration test runs against `127.0.0.1` in CI and skips with an explicit message when the self-test reports `icmp_unavailable`.
- **Verified (table above).**
  - Unprivileged mode works for a non-root container with no capabilities. Privileged mode is wrong there, so production must never use it on Linux.
  - Windows works in privileged mode without elevation.
  - With ICMP disabled, the failure comes back as a clean error at socket creation, which is exactly what the self-test needs to detect to report `icmp_unavailable`.
  - Sub-millisecond loopback RTTs on Windows are not meaningful; latency tests must not assert exact values.
- Revisit trigger: sustained ICMP load above 300 runs/s (move to a shared socket via `x/net/icmp`), or pro-bing unmaintained or unpatched for a security advisory.

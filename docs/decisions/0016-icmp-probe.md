# 0016. Run ICMP checks with pro-bing in unprivileged mode

- Status: Proposed
- Date: 2026-11-30 (revised 2026-12-01 after a security and performance review)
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
   - pros: unprivileged UDP mode on Linux/macOS and a privileged switch for Windows; echo id/sequence matching plus a per-run tracker in the payload; per-run count, interval and timeout; IPv4 and IPv6; maintained; small dependency set.
   - cons: one more direct dependency; it opens one socket per run (bounded by the worker pool, see Decision).
2. **`golang.org/x/net/icmp` directly**:
   - pros: lowest level, full control, one shared socket possible.
   - cons: we own echo matching, sequence wrap, timeouts, IPv6 and per-OS socket differences (a few hundred lines of subtle code).
3. **Exec the system `ping`**:
   - pros: no Go dependency.
   - cons: output is localized and differs per OS, there is no `ping` in distroless, it costs a process per run, and it adds a command-injection surface.

## Decision
Option 1, behind a small `Prober` interface in `internal/engine/probe` so the library can be swapped in one place.
- **Mode is fixed by OS, not by config.** Unprivileged on Linux and macOS (`SetPrivileged(false)`), privileged on Windows (dev machine only, ADR 0012). No setting can turn on privileged mode on Linux. Containers run with `cap_drop: [ALL]`, no `NET_RAW`, and rely on the runtime's `ping_group_range` (Docker default above). Hosts outside Docker must allow the service group in `net.ipv4.ping_group_range` (deploy runbook).
- **Target address.** The probe never passes a hostname to pro-bing. The engine resolves the device host once per run, applies the outbound policy (ADR 0017) to the resolved address and hands pro-bing that IP literal, so DNS cannot change the target between check and use (rebinding).
- **Per run.** 3 echoes by default (per-check 1..10), 200 ms apart; the whole run, DNS included, is bounded by the check timeout. The API rejects `(echoes - 1) x 200 ms >= timeout` (422 `validation`), so the last echo always gets time to answer.
  - Measured: loss %, min/avg/max RTT and jitter (mean absolute difference between consecutive RTTs, computed by us).
  - Outcome: `ok` when at least one echo returns, `fail` with reason `no_reply` when all are lost.
- **Privilege errors are classified per run.** A socket that cannot be opened (permission denied, operation not permitted, protocol not configured) is `error` with reason `icmp_unavailable` on that run, not `fail`. It therefore never moves a check to down (ADR 0017).
- **Self-test** at startup and every 10 minutes pings `127.0.0.1` (and `::1` when IPv6 is available). It does not gate results (classification above does); it drives a gauge `goops_probe_icmp_available`, a log line on each change and the probe status. `/readyz` stays ready while ICMP is unavailable.
- **Concurrency.** Open ICMP sockets are bounded by the engine worker pool (ADR 0018), not by the check count; at the design limit this is at most the pool size, far below the default file-descriptor limit.
- **Trust.** ICMP replies are not authenticated. The kernel filters replies per datagram socket and pro-bing matches the payload tracker, which defeats off-path spoofing; an on-path attacker can still fake replies. This is accepted for reachability monitoring and documented in the threat model.

## Consequences
- New direct dependency `github.com/prometheus-community/pro-bing` (exact version pinned), added in the v0.2 probe PR. At that point `golang.org/x/net` goes to its latest release (govulncheck lists 8 non-reachable advisories against older required versions).
- Tests: the outcome/statistics/error mapping is unit-tested through the `Prober` interface with a fake (including every privilege error string above). A real ICMP integration test runs against `127.0.0.1` in CI and skips with an explicit message when the self-test reports `icmp_unavailable`.
- **Verified (table above).** Unprivileged mode works for a non-root container with no capabilities; privileged mode is wrong there. Windows works in privileged mode without elevation. With ICMP disabled the failure is a clean socket error, which the per-run classification turns into `icmp_unavailable`. Sub-millisecond loopback RTTs on Windows are not meaningful; latency tests must not assert exact values.
- An egress firewall that drops all ICMP leaves the loopback self-test green while every ICMP check fails. ADR 0019 handles it with an `icmp` circuit breaker (canary addresses and ICMP-vs-TCP evidence) that ends as `unknown`, never down.
- `docs/security/threat-model.md` gains the "server -> monitored target" boundary in the probe PR.
- Revisit trigger: sustained ICMP load above 300 runs/s (move to a shared socket via `x/net/icmp`), or pro-bing unmaintained or unpatched for a security advisory.

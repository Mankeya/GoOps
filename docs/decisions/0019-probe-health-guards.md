# 0019. Guard check state against failures of the probe itself

- Status: Accepted
- Date: 2026-12-01
- Deciders: project owner (also decided the values below on 2026-12-01), agent Claude Code

## Context
ADRs 0016 and 0017 keep single probe-side errors from marking a target down, but two whole-probe failures still give wrong answers at scale:
- **Server resolver down.** Every hostname device returns resolver errors. With ADR 0017 alone, every hostname check becomes `unknown` after 3 errors, so real outages of those devices go unseen while DNS is out.
- **ICMP blocked on the way out** (egress firewall, security group). The loopback self-test stays green while every ICMP check fails, so ICMP-only devices all go down (0016 "known limitation").
Monitoring sees these as many devices failing at once, but the network is fine: the fault is in the probe's own path. Network-monitoring §4 requires probe self-health with a canary and no incident storms. The owner decided that a probe failure must never end as down, only as `unknown`, after a 5-minute hold, and that a cached address stays usable for 24 h. Canaries apply the same way in production and staging (`GOOPS_ENV` only has `development` and `production`, staging runs as `production`).

## Options
1. **Serve-stale DNS plus a per-dependency circuit breaker with a 5-minute hold.** Pros: hostname devices keep being measured for real during a DNS outage, ICMP blocks become one probe alert, no new technology. Cons: more state in the evaluator; the breaker needs careful tests so it never hides a real outage.
2. **Breaker only, no DNS cache.** Pros: less code. Cons: every hostname device is blind for the whole DNS outage.
3. **Do nothing (rely on ADR 0017's `error` rules and firewall discipline).** Cons: ICMP-only devices storm to down on a firewall mistake; DNS outages blind all hostname devices.

## Decision
Option 1.
- **Serve-stale DNS (RFC 8767).** The engine keeps the last successful resolution per check (`check_state.resolved_ip`, `resolved_at`, so it survives restarts). On a resolver timeout or temporary failure it probes the cached address if `resolved_at` is less than **24 h** old; the outcome is real (`ok`/`fail`/`timeout`) and the result carries `dns_stale = true`. The cached address passes the outbound policy again on every run. Past 24 h, or with no cached address, the run is `error`/`dns_unavailable`. NXDOMAIN is authoritative: `fail`/`dns` and the cache entry is dropped.
- **Circuit breaker per probe dependency** (`dns`, `icmp`), run by the evaluator goroutine (ADR 0018):
  - *closed* (normal) -> *open* when the dependency's signal fails (below); -> *expired* when still open after a **5-minute hold**; back to *closed* after the signal is healthy for 2 consecutive rounds.
  - While open, only negative outcomes (`fail`, `timeout`) of affected checks are turned into `error`/`probe_degraded`; `ok` still applies, because a reply is never false. Affected checks keep their up/down state and their error counters do not advance.
  - On expiry, affected checks still without a recent `ok` become `unknown`/`probe_degraded`, stamped at the time the breaker opened (the state was not known from then on). Never `down`.
  - Affected checks: `dns` = hostname checks without a valid cached address; `icmp` = all ICMP checks.
- **Signals** (checked every 30 s):
  - `dns` opens when all configured canary names (`GOOPS_PROBE_DNS_CANARIES`) fail with a temporary error in 2 consecutive rounds, or, with no canaries, when at least 5 distinct hosts got temporary resolver errors in the last 60 s and no resolution succeeded.
  - `icmp` opens when all configured canary addresses (`GOOPS_PROBE_ICMP_CANARIES`, for example the gateway; they must pass the outbound policy) fail in 2 consecutive rounds, or when, over the last 2 minutes, at least 5 devices and at least 80 % of the devices that have both ICMP and TCP checks show ICMP failing while TCP is up. It closes below 50 % (hysteresis).
  - A plain share of devices down is never a trigger: a whole branch going down is a real outage and must stay visible. Two or more canaries are recommended so one rebooting gateway does not open the breaker.
- **Visibility.** Breaker state and ICMP availability appear in the probe status of the v0.2 status API, in logs on every change and as metrics `goops_probe_breaker_state{dependency}` (0 closed, 1 open, 2 expired) and `goops_dns_stale_results_total`. `/readyz` stays ready.
- **Firewall stays the primary control.** The deploy runbook lists the rules the probe needs: ICMP echo request/reply between the server and monitored networks, DNS to the resolver (53/udp and 53/tcp), and the TCP ports checked. The breaker makes a wrong rule show up as a probe alert, not as an outage.
- Values (24 h, 5 min, 30 s, 5 devices, 80/50 %) are named defaults in code, like ADR 0008 retention; only the canary lists are configuration.

## Consequences
- ADR 0016's known limitation is resolved here; 0017 gains the reason `probe_degraded`, the result flag `dns_stale` and the `resolved_ip`/`resolved_at` columns; ADR 0018's evaluator owns the breakers.
- Tests (fake clock and fake prober/resolver): breaker transitions in a table (open, hold, expire, recover, flapping canary); `ok` applied while open; expiry stamps `unknown` at the opening time; serve-stale used under 24 h and refused after; NXDOMAIN drops the cache; cached address denied by the policy; a branch outage with healthy canaries does not open the breaker.
- ICMP-only installs without canaries and without TCP checks have no `icmp` signal; the runbook recommends configuring a canary.
- Revisit trigger: per-network probes (v0.5 agents need their own breakers), topology parent/child dependencies (v0.7), or a false open/close seen in operation.

---
name: network-monitoring
description: "Use when building or reviewing network or infrastructure monitoring logic: ICMP/ping, TCP port and HTTP/HTTPS checks, latency, jitter and packet loss, probe scheduling, up/down state and incident detection, flapping and alert noise, uptime/SLA calculations, IP addresses and subnets (CIDR), agent-collected host metrics (CPU, RAM, disk), and network topology models. Use it whenever a task defines what a check measures, when a device counts as down, or how availability is computed."
---

# Network monitoring (domain skill)

Only for projects that monitor networks/hosts. Correct semantics matter more than code volume: most monitoring bugs are wrong definitions of "down".

## 1. Check model
- A **check** = target + type + interval + timeout + thresholds. A **result** = timestamp + outcome + measurements + the probe that measured it.
- Outcomes: `ok`, `fail` (target answered negatively or not at all within timeout), `timeout`, `error` (probe-side problem: no permission, local resource exhaustion, probe misconfiguration).
- Only `ok`/`fail`/`timeout` drive up/down state. `error` never marks a target down; it marks the check **unknown/stale** and raises a probe-health event.
- Every result records **where it was measured from** (server probe or remote agent id). A target can look different from different networks.
- `timeout` < `interval`, always. Defaults are named, documented and configurable per check.

## 2. ICMP
- Send several echoes per run (default 3-5), unique id/sequence per request, per-echo timeout. Compute loss % and min/avg/max RTT; jitter = mean absolute difference between consecutive RTTs.
- One lost echo is not "down". Decide at the state-machine level.
- Privileges differ by OS (raw sockets vs unprivileged datagram ICMP). Run a **startup self-test**; if ICMP is unavailable, report `icmp_unavailable` for the probe instead of marking every device down. Matrix in `references/probes.md`.
- Resolve hostnames per run, record the resolved IP, treat DNS failure as `fail` with reason `dns`.

## 3. TCP and HTTP(S)
- TCP: dial with context timeout; connect time = latency. Connection refused = host reachable, service closed; timeout = filtered/unreachable. Never send payload, never read banners (out of scope). Always close.
- HTTP(S): reuse a tuned client; request timeout; cap redirects; read at most N bytes and always close the body; accept an **expected status set** (default 2xx/3xx per check) and optional keyword match.
- Measure phases with `net/http/httptrace` (DNS, connect, TLS, first byte). Record TLS certificate days-to-expiry as a metric.
- Certificate verification is on. Skipping it is an explicit per-check option, flagged in the UI and audit-logged. Outbound policy (SSRF) from app-security applies.

## 4. State machine and incidents
Full table in `references/state-machine.md`. Rules:
- States: `unknown`, `up`, `down`. `down` after **N consecutive failures** (default 3), `up` after **M consecutive successes** (default 2). Thresholds are per-check config.
- Incident `started_at` = timestamp of the **first** failure in the confirming streak; `ended_at` = first success of the recovery streak. Durations must be accurate, not delayed by confirmation.
- Flapping: more than F transitions in window W (defaults 5 in 10 min) -> flag `flapping`, suppress repeat notifications, keep recording.
- Dependency awareness: if a parent (gateway, site link) is down, mark children `unreachable` rather than raising N independent incidents.
- One notification per incident open and per resolve; reminders are explicit rules.

## 5. Scheduling
Interval + random jitter; staggered start; bounded concurrency; never two overlapping runs of the same check; skip and count when the queue is full; batch result writes. Pool and scheduler code patterns: `go-backend/references/concurrency.md`.

## 6. Availability and SLA
- availability = up_time / (period - excluded_time). Excluded: planned maintenance windows.
- **Unknown time (engine down, agent offline, no data) is neither up nor down.** Report coverage % next to availability; never silently count gaps as uptime or downtime.
- Compute from state intervals, not by averaging raw samples. State the period and timezone in every report. Query pattern: `postgres-engineering/references/timeseries.md`.

## 7. Addresses and subnets
- Parse and validate with `net/netip` (`ParseAddr`, `ParsePrefix`); never regex. Support IPv4 and IPv6; normalize before storing (`inet`/`cidr`).
- Subnet membership: `prefix.Contains(addr)`. Handle /31, /32 and IPv6 prefixes explicitly. Reject host bits set where a network is required (`prefix.Masked() == prefix`).
- Never probe addresses the user did not register. No range scanning or auto-discovery without an ADR, authorization checks and rate limits.

## 8. Host metrics from agents
CPU % (0-100, averaged over the interval), memory (define "used" as total - available on Linux, not total - free), disk per mount with pseudo-filesystems excluded, uptime, OS/version, service states. Document units; sample interval has a floor (default >= 10 s). A collector that cannot read a value reports "unsupported", not 0.

## 9. Topology model
Graph of nodes (device, subnet, site/network, agent) and typed edges (`member_of`, `uplink`, `peer`, `monitored_by`). Store nodes and edges in tables; compute layout on the client. Edges carry no live state; status comes from the nodes. Discovery protocols (LLDP, SNMP, ARP) are future work behind an ADR.

## 10. Network engineering basics
Interpreting ICMP/TCP/HTTP together, DNS and dual-stack behavior, NAT and overlapping private ranges (device identity must be scoped to a network/site), and the network requirements of a deployment: `references/network-fundamentals.md`.

## Quality criteria (verifiable)
- [ ] Device status is never decided from ICMP alone when other checks exist.
- [ ] `error` outcomes never open incidents (test with a fake prober returning errors).
- [ ] State machine has table-driven tests for every transition, including flapping and recovery.
- [ ] Every probe has an explicit timeout < interval and uses a cancellable context.
- [ ] A report always includes period, timezone, availability and coverage.
- [ ] Logic is testable with a fake prober and fake clock (no real network, no sleeps).

## References
- `references/state-machine.md`, `references/probes.md`, `references/network-fundamentals.md` (layered diagnosis, NAT/firewall/VPN effects, address reference, deployment network requirements, future check types), `references/examples-goops.md`.
- Docs: https://pkg.go.dev/net/netip - https://pkg.go.dev/net/http/httptrace - https://pkg.go.dev/golang.org/x/net/icmp - https://www.rfc-editor.org/rfc/rfc792 - https://www.rfc-editor.org/rfc/rfc4443 - https://www.rfc-editor.org/rfc/rfc3550 (jitter definition)

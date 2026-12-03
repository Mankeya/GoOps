# Runbook: network requirements of the server probe (v0.2)

Owner: project owner · Applies to: `goops-server` with the Monitor Engine (ADR 0016, 0017, 0018, 0019).

The server probes ICMP, TCP and HTTP(S) from its own network position. A wrong firewall rule must show up as a probe alert, not as an outage: the breakers of ADR 0019 hold state and then mark affected checks `unknown` (never `down`). The firewall is still the primary control.

## Firewall rules the probe needs

| Direction | Protocol / port | Peer | Why |
|---|---|---|---|
| server -> monitored networks | ICMP echo request (type 8; ICMPv6 128) | every device with an `icmp` check | ICMP checks |
| monitored networks -> server | ICMP echo reply (type 0; ICMPv6 129) | same | replies (stateful firewalls allow them with the request) |
| server -> monitored networks | TCP to each port that a `tcp` check names | devices with `tcp` checks | TCP checks (connect and close; no payload) |
| server -> monitored networks | TCP to each port that an `http` check names (default 80 or 443) | devices with `http` checks | HTTP checks (one GET to the device host; no proxy, so a forward proxy in between is not used) |
| server -> resolver | 53/udp and 53/tcp | the server's DNS resolver | resolving device hostnames on every run |
| server -> canaries | ICMP echo, DNS lookups | `GOOPS_PROBE_ICMP_CANARIES`, `GOOPS_PROBE_DNS_CANARIES` | breaker signals (recommended: 2 or more of each) |

The probe never contacts link-local, cloud-metadata (`169.254.169.254`, `fd00:ec2::254`, `100.100.100.200`, `168.63.129.16`), multicast, broadcast or unspecified addresses, nor loopback outside `GOOPS_ENV=development` (outbound policy, ADR 0017). Results for those are `error/target_denied`.

## ICMP without privileges

- Linux and macOS use unprivileged ICMP datagram sockets; the process needs no capability. Docker's default `net.ipv4.ping_group_range` (`0 2147483647`) allows it for any user; run containers with `cap_drop: [ALL]`.
- A host outside Docker must allow the service's group: `sysctl -w net.ipv4.ping_group_range="0 2147483647"` (or the service gid range), persisted in `/etc/sysctl.d/`.
- Windows (development only) uses privileged sockets, which work for a normal user.
- Check: `goops_probe_icmp_available` is `1`. When it is `0`, every ICMP check reports `error/icmp_unavailable` and becomes `unknown` after 3 runs; devices are never marked down because of it.

Verified on 2026-12-02 with `go test -tags=integration -run RealLoopback ./internal/engine/probe`: Windows 11 normal user (privileged mode) 3/3 replies; Linux container as uid 65532 with `--cap-drop ALL` 3/3 replies; same container with `--sysctl net.ipv4.ping_group_range="1 0"` reports `socket: permission denied`, classified `icmp_unavailable`.

Verified end to end on 2026-12-03 with `goops-server` in a `debian:bookworm-slim` container as uid 65534 with `--cap-drop ALL` and `no-new-privileges` (`CapEff` 0): self-test `ICMP available`, checks to loopback, a LAN router, `1.1.1.1` and a hostname up with RTT, jitter and 0 % loss, `192.0.2.1` `fail/no_reply` with 100 % loss and the device down. With `ping_group_range="1 0"` the self-test logs `ICMP unavailable`, results are `error/icmp_unavailable`, checks become `unknown` after 3 runs and no device goes down.

## Configuration

| Variable | Default | Meaning |
|---|---|---|
| `GOOPS_ENGINE_WORKERS` | `256` | probe pool size, 16..2048 (ADR 0018) |
| `GOOPS_PROBE_DNS_CANARIES` | empty | comma-separated names resolved every 30 s; all failing (temporary errors) for 2 rounds opens the `dns` breaker |
| `GOOPS_PROBE_ICMP_CANARIES` | empty | comma-separated IPs (for example the gateway) pinged every 30 s; must pass the outbound policy (checked at startup) |

Without canaries the breakers use evidence from results: `dns` opens when 5 or more hostnames got temporary resolver errors in 60 s with no successful resolution (an NXDOMAIN answer counts as success); `icmp` opens when 5 or more devices and 80 % of the devices with both ICMP and TCP checks show ICMP failing (no reply or timeout; `icmp_unavailable` is not counted) while TCP is up (closes below 50 %). ICMP-only installs without canaries have no `icmp` signal: configure a canary.

## What to watch

| Metric | Healthy | When not |
|---|---|---|
| `goops_engine_leader` | exactly one process at `1` | none: the engine is not running (coverage gap is recorded) |
| `goops_probe_icmp_available` | `1` | ICMP sockets not allowed: see above |
| `goops_probe_breaker_state{dependency}` | `0` | `1` open, `2` expired: fix the resolver or firewall; affected checks are held, then `unknown/probe_degraded` |
| `goops_dns_stale_results_total` | flat | rising: the resolver fails and cached addresses (up to 24 h) are in use |
| `goops_check_runs_skipped_total{reason}` | flat | `queue_full`: raise `GOOPS_ENGINE_WORKERS`; `overlap`: timeouts close to intervals |
| `goops_check_result_write_errors_total{reason}` | flat | `no_partition`: maintenance is not creating partitions (`/readyz` also fails) |

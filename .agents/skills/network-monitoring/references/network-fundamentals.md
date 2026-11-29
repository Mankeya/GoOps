# Network fundamentals for monitoring

## 1. Layered diagnosis (what each check tells you)
| Layer | Check | Success means | Failure may mean |
|---|---|---|---|
| L3 | ICMP echo | IP path works and host answers ICMP | host down, route problem, **or ICMP filtered by a firewall** |
| L4 | TCP connect | port open and reachable | refused = host up, nothing listening; timeout = filtered or unreachable |
| L7 | HTTP(S) | app answers expected status/content | app error, TLS problem, wrong content, upstream failure |

Combined interpretation (use for device-level status and incident hints):
| ICMP | TCP | HTTP | Likely situation |
|---|---|---|---|
| ok | ok | ok | healthy |
| ok | ok | fail | application layer problem (status, TLS, content) |
| ok | refused | - | service not listening |
| ok | timeout | - | port filtered by a firewall |
| fail | ok | ok | ICMP is blocked; host is up |
| fail | fail | fail | host down, link/route problem, or the **probe's own network** is down (check the canary) |
Rule: never decide "device down" from ICMP alone if other checks exist; make the device status policy explicit and configurable.

## 2. Concepts agents must get right
- **TCP connect time** is about one round trip plus accept handling; it is not ICMP RTT and not application latency.
- **RST vs silence:** connection refused (RST) proves reachability; no answer within the timeout does not distinguish drop, loss or outage.
- **ICMP details:** echo request/reply, destination unreachable, time exceeded (TTL). Keep default payload small, space echoes (about 1 per second per target) and cap concurrency; flooding targets is both rude and a trigger for rate limiting.
- **Loss resolution:** with 3-5 packets per run, loss moves in 20-33 % steps. Report loss over a sliding window (e.g. last 20 echoes) for charts and thresholds.
- **DNS:** results vary by resolver and TTL; a dual-stack name may return both A and AAAA records. Go's dialer tries addresses with a fallback delay; record the address family and IP actually used. Separate "name did not resolve" from "host did not answer".
- **NAT, firewalls, VPN:** a device behind NAT cannot be probed from outside; run the probe inside (agent) or via the VPN. Stateful firewalls may allow established traffic only. VPN adds latency and a failure domain: tag probes with their location.
- **Asymmetric routing, load balancers, anycast:** different probes can see different truths; do not merge results across probe locations without saying so.
- **Overlapping private ranges:** two sites may both use `10.0.0.0/24`. **Device identity must be scoped to a network/site, not the IP alone**: key devices by (network_id, address), and store IPs per network. This affects schema, API and UI (propose via ADR).

## 2b. Address reference
- IPv4 usable hosts in a /n: 2^(32-n) - 2; /31 = 2 hosts (point-to-point, RFC 3021); /32 = single host.
- IPv6: /64 is the standard subnet; do not count hosts.
- Private/special ranges: 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16 (RFC 1918); 100.64.0.0/10 shared/CGNAT (RFC 6598); 169.254.0.0/16 and fe80::/10 link-local; 127.0.0.0/8 and ::1 loopback; fc00::/7 unique local (RFC 4193).
- `net/netip`: `Addr.IsPrivate`, `IsLoopback`, `IsLinkLocalUnicast`, `IsMulticast`, `IsUnspecified`, `Prefix.Contains`, `Prefix.Masked`. CGNAT (100.64/10) is not covered by `IsPrivate`: check it explicitly.

## 3. Network requirements to document for deployments
| Flow | Direction | Port / protocol | Notes |
|---|---|---|---|
| Client -> server | inbound to server | 443 HTTPS + WSS | reverse proxy must pass WebSocket upgrades; proxy idle timeout must exceed the heartbeat interval |
| Agent -> server | outbound from agent | 443 (or chosen port) | outbound-only; works through NAT; TLS-inspecting proxies can break mTLS |
| Server -> targets | outbound from server | ICMP, configured TCP ports, HTTP(S) | firewall rules must allow the checks configured |
| Server -> database | internal | 5432 | never exposed publicly |
| DNS, NTP | outbound | 53, 123 | clock sync matters for certificates and incident times |
Placement: server in a central, reachable network (not behind the networks it monitors); one agent per remote site/segment that the server cannot reach directly. Agent behind an HTTP proxy is an OPEN decision.

## 4. Future check types (each needs an ADR)
- **DNS check:** resolve a name through a chosen resolver, compare to expected answers, record latency.
- **Traceroute / path analysis:** on-demand diagnostic, privileged, rate-limited; not scheduled by default.
- **SNMP:** v3 preferred (v1/v2c community strings are weak, plaintext); stored credentials follow app-security rules; polling interval and OID selection are project decisions.
- **On-demand diagnostics (ping/traceroute from a chosen probe):** authenticated, authorized, rate-limited, restricted to registered devices.

## 5. Checklist when adding a check or network feature
- [ ] Outcome classification covers fail / timeout / error with probe-side errors separated.
- [ ] Interpretation in the combined table still holds; device status policy is stated.
- [ ] Probe location recorded; overlapping address spaces handled.
- [ ] Rate and concurrency limits protect targets and the probe.
- [ ] Network requirements for the new flow documented.

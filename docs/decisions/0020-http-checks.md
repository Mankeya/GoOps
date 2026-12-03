# 0020. Add HTTP and HTTPS checks against the device host

- Status: Accepted
- Date: 2026-12-03
- Deciders: project owner (chose the options below on 2026-12-03), agent Claude Code

## Context
The owner brief lists HTTP/HTTPS availability as an agentless monitoring mode, and the README plans it for v0.2. ADR 0017 limits checks to `icmp` and `tcp` and leaves `http` for later. HTTP is the probe with the most attack surface: a server-side HTTP client aimed at admin-chosen targets is a classic SSRF tool (app-security §5). Redirects, proxies, cookies and large responses can all take it somewhere it should not go. The network-monitoring skill (§3) asks for a tuned client, a timeout, capped redirects and body size, and an expected status set (default 2xx/3xx).

The probe rules already in place: never probe an address that is not a registered device (profile constraints), resolve on every run with serve-stale (ADR 0019), apply the outbound policy to the resolved IP and dial only that literal, re-checking it in the dialer (ADR 0017).

## Options
Target:
1. **Device host plus scheme, port and path on the check.** Pros: the "registered devices only" rule holds by construction; DNS, serve-stale and the policy work exactly as for TCP. Cons: a URL on another host needs its own device.
2. **Free-form URL per check.** Pros: flexible. Cons: breaks "registered devices only" and makes the outbound policy per URL; rejected.

Status and redirects:
- (a) **No redirects; ok when the status is inside a per-check range (default 200-399).** Pros: one request to one validated address, no hop to re-validate. Cons: a redirect to a broken page still counts as ok.
- (b) Follow up to 3 redirects to the same host, re-validating each hop. More code and SSRF surface for little gain in v0.2.
- (c) (a) plus a keyword match on the body. Can come later without schema changes to existing rows.

TLS:
- (i) **Verify by default, admin opt-out per check.** Pros: correct by default; network equipment with self-signed web UIs can still be watched. Cons: an opt-out exists and must be visible.
- (ii) Always verify: self-signed devices could only be watched with TCP checks.
- (iii) Never verify: hides real certificate failures; rejected.

## Decision
Option 1, (a) and (i).
- **Check fields** (type `http`): `scheme` (`http` or `https`, required), `port` (1..65535, default 80 or 443 from the scheme), `path` (default `/`, at most 1024 characters, must start with `/`, printable ASCII without spaces or `#`; a query string is allowed), `tlsVerify` (https only, default true), `expectedStatusMin`/`expectedStatusMax` (100..599, min <= max, default 200/399). Unique `(device_id, type, port, path)`, so one device can have several paths on one port. Interval, timeout, thresholds and the load limits are those of ADR 0017.
- **Request.** One `GET` to `scheme://<device host>[:port]<path>`. The port is left out of the Host header when it is the default for the scheme. The connection goes to the policy-checked IP literal only, through the same dialer as TCP (policy re-checked before connect). TLS uses the device host as server name, TLS 1.2 or newer. No proxy (environment proxies ignored), no cookies, no credentials, no compression, no keep-alive (each run measures a fresh connection), HTTP/1.1 only, response headers capped at 64 KiB, the body is never read. Redirects are not followed: a 3xx is the answer and is judged by the status range. User agent `GoOps-Probe`.
- **Outcomes.**
  - Status inside the range: `ok`. Outside: `fail`/`http_status`. Both record the status code and latency (connect + TLS + time to response headers).
  - Certificate or handshake failure: `fail`/`tls`. An expired certificate makes the service unusable for its clients, so it counts toward down.
  - Connection errors, timeouts, DNS, denied targets and probe errors map exactly as for TCP (`refused`, `unreachable`, `timeout`, `dns`, `target_denied`, `probe_error`...).
  - HTTPS results record the certificate expiry (`tls_cert_expires_at`), also when verification failed or is off.
- **TLS opt-out.** `tlsVerify: false` is admin-only like every check write, audit-logged with the check update, and shown on the check. It disables chain and name verification only; the request is still HTTPS.
- **Device status.** An `http` check counts like `tcp` for the ICMP exception of ADR 0017: an `icmp` check that is down while an `http` or `tcp` check of the device is up counts as up, with warning `icmp_blocked`. The ICMP breaker evidence of ADR 0019 stays ICMP versus TCP.
- **Schema and contract.** Migration 0009 adds `http` to `checks.type`, the columns `scheme`, `path`, `tls_verify`, `status_min`, `status_max` (NULL for other types), the new unique key, the reasons `http_status` and `tls` on `check_state` and `check_results`, and `http_status`/`tls_cert_expires_at` on `check_results`. The contract adds the same fields to `Check`, `CheckCreate`, `CheckUpdate` and `CheckResult`.

## Consequences
- The probe adds no dependency: `net/http` and `crypto/tls` from the standard library.
- Changing `scheme` on an existing check keeps its port; the default port applies only on create. Switching to `http` resets `tlsVerify` to true, so a later switch back to `https` cannot bring back a hidden opt-out.
- Tests: the probe is tested against local `httptest` servers (status range, 3xx not followed, Host header and server name, self-signed TLS with and without verification, refused, timeout, denied target); the model and store tests cover the new fields and constraints.
- Not in v0.2: keyword match, redirects, request headers or methods, client certificates, certificate expiry alerts (incidents and alerts are v0.7), per-phase timings.
- Revisit trigger: an operator needs redirects or a keyword, a target behind an HTTP proxy, or certificate expiry alerting.

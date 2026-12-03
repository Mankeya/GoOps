# Threat model (v0.1, checks API from v0.2)

Scope: `goops-server` client API (`/api/v1`) and PostgreSQL. Agents (`/agent/v1`), probes and the Flutter client are not built yet; update this file when they add a trust boundary.

## Assets
User credentials (password hashes, refresh tokens), JWT signing secret, device inventory (hosts and addresses of the operator's network), audit log.

## Trust boundaries and controls
| Boundary | Threat | Control |
|---|---|---|
| Browser/app -> API | Credential stuffing, brute force | bcrypt cost 12; rate limit per IP and lockout per e-mail on login; uniform `auth.invalid_credentials`; dummy bcrypt compare for unknown e-mails |
| Browser/app -> API | Token theft (XSS, logs) | Tokens only in httpOnly, SameSite=Strict, Secure (outside dev) cookies, never in bodies or logs; access token 15 min |
| Browser/app -> API | Refresh token replay | Rotation on every refresh; reuse of a rotated token revokes the whole family; only SHA-256 hashes stored |
| Browser/app -> API | CSRF | SameSite=Strict cookies + JSON bodies must be `application/json` (no simple form posts) |
| Browser/app -> API | Privilege escalation | Bootstrap-only registration; `principal.Authorize` deny-by-default in every service method; role matrix tested end to end |
| Browser/app -> API | Injection, malformed input | Contract-shaped decoding (unknown fields rejected, 1 MiB cap), field validation, parameterized SQL only |
| Browser/app -> API | Information disclosure | RFC 9457 problems with stable codes; 500 never carries internals; `Cache-Control: no-store`, `nosniff`, restrictive CSP |
| Browser/app -> API | DoS | Server read/write/idle timeouts, header and body caps, bounded rate-limiter memory |
| Browser/app -> API | Checks used to reach internal or cloud-metadata services (SSRF), or to flood targets | Check writes are admin-only and audited; a device whose host is an IP literal denied by the outbound policy (link-local, metadata, multicast, broadcast, unspecified, loopback outside development; mapped/NAT64 forms unwrapped) gets no checks (`internal/engine/probe`, ADR 0017); at most 20 checks per device and 300 planned results/s, enforced under an advisory lock. The probe re-applies the policy to the resolved address on every run (probe slice, ADR 0016/0017) |
| Local network -> `/metrics` listener | Reconnaissance of internals, scrape flooding | Separate listener (`GOOPS_METRICS_ADDR`, default `127.0.0.1:8081`, `off` disables), never the API port; no auth by design (ADR 0015), so it must stay on loopback or an internal network (port not published in containers); labels carry only bounded values (no ids, hosts, IPs, paths, errors); no `pprof` |
| API -> PostgreSQL | Data tampering, leaks | Constraints mirror domain rules; `statement_timeout` 5 s; secrets only from environment |

## Known gaps (tracked)
- Rate limits are per process (Redis needs an ADR when there is more than one instance).
- Peer IP is `RemoteAddr`; forwarding headers are ignored until a reverse proxy is part of the deployment.
- Revoked sessions keep a valid access token for up to 15 minutes.
- Same role for migrations and the app in development; split roles before a production deployment.
- Audit log retention waits for the non-functional targets ADR (profile OPEN table).
- Changing a device host to a denied address does not disable its checks; the probe denies each run (`target_denied`) once the engine lands (v0.2 probe slice).

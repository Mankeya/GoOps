---
name: app-security
description: "Use for any change that touches authentication, authorization, sessions or tokens, passwords, secrets, user input handling, CORS/TLS, outbound requests to user-supplied targets, remote agents or devices that call the server, file handling, audit logs, container hardening, or dependencies. Also use as a mandatory review gate before finishing work on those areas, and when threat-modelling a new feature. Use it even if the user did not say 'security'."
---

# Application security

Acts as a **review gate** and a rule set. Apply the rules while building; run section 9 before declaring done.

## 1. Threat model first (10 minutes, in `docs/security/threat-model.md`)
List assets (credentials, device inventory, metrics), entry points (REST, WebSocket, agent API, admin UI), trust boundaries (browser/app -> server, agent -> server, server -> monitored target, server -> database). For each boundary write the top threats (spoofing, tampering, info disclosure, DoS, privilege escalation) and the control that addresses it. Update when a boundary changes.

## 2. Authentication
- Passwords: Argon2id (OWASP minimum m=19 MiB, t=2, p=1) or bcrypt cost >= 12 if Argon2 is unavailable. Never log, return or store plaintext; constant-time comparison.
- Access tokens short-lived (<= 15 min). Refresh tokens rotate on use, stored hashed server-side, revocable. Reuse of a rotated refresh token revokes the whole family.
- Client storage: platform secure storage on mobile/desktop; on web prefer httpOnly + Secure + SameSite cookies over script-readable storage. The concrete mechanism is an ADR if the profile marks it OPEN.
- Rate-limit and lock out login, token refresh and enrollment endpoints; uniform error messages (no user enumeration).

## 3. Authorization
- Deny by default. Enforce in the **service layer**, not only in handlers or UI.
- Roles/permissions are data, checked by one function (`can(user, action, resource)`), not scattered `if role ==`.
- Every query for user-owned or scoped data includes the scope condition. Test object-level access (IDOR/BOLA): user A cannot read or change user B's resources by guessing ids.
- Admin and destructive actions require re-auth or confirmation and are audit-logged.

## 4. Input and output
- Validate at the boundary: type, length, range, enum, format. Reject, do not "fix". Limit request body size and array lengths.
- SQL only parameterized. No string-built queries, no dynamic identifiers from input.
- Encode output for its context; never reflect raw input into HTML, logs or shell. Never build shell commands from input; avoid `exec` entirely.
- Server timeouts everywhere (read header, read, write, idle); client timeouts on every outbound call.

## 5. Outbound requests (SSRF) - critical in monitoring tools
Any feature where the server connects to a user-supplied host/URL (HTTP checks, webhooks, import by URL) must:
- allow only expected schemes (`http`, `https`) and ports policy; no `file:`, `gopher:` etc.;
- resolve DNS, then validate the **resolved IP** against a policy and connect to that IP (prevents DNS rebinding);
- cap redirects (and re-validate each hop), response size and duration; never forward credentials or cookies across hosts.
Monitoring legitimately targets private networks, so the policy is an explicit, configurable allow/deny list with a safe default (block link-local and cloud metadata ranges like `169.254.169.254`), documented in the profile.

## 6. Transport, headers, CORS
TLS 1.2+ for everything that leaves the host (TLS terminated at a reverse proxy is fine; internal plaintext only on an isolated network). HSTS in production. CORS: explicit origin allowlist, never `*` with credentials. Add `X-Content-Type-Options: nosniff`, a restrictive `Content-Security-Policy` for any served web content, and `Cache-Control: no-store` on authenticated API responses.

## 7. Secrets, logging, audit
- No secrets in git, images, build args or logs. `.env` ignored, `.env.example` committed with placeholders. Secret scanning in CI.
- Logs: redact tokens, passwords, API keys, authorization headers. Log security events (login failures, permission denials, enrollment).
- Audit log: append-only, records actor, action, target, time, source IP, result; never contains secrets; covers all admin changes.

## 8. Remote agents and containers
- Agents: see `references/agent-security.md` (enrollment, per-agent credentials, least privilege, no remote command execution by default, untrusted input on ingest).
- Containers: non-root user, minimal base image, pinned versions, read-only root filesystem where possible, drop all capabilities and add back only what is needed, no `--privileged`, no secrets in layers.
- Dependencies: vulnerability scan in CI (`govulncheck`, dependency audit for Dart/Flutter packages), automated update PRs, review new dependencies for maintenance and license.

Keys, certificates, rate limiting, security event logging and vulnerability handling: `references/crypto-pki.md`. Use standard-library cryptography only.

## 9. Review gate (run before "done")
Use `references/review-checklist.md`. Report findings as: `severity | file:line | issue | fix`. Severity: critical (exploitable now), high, medium, low. Do not finish with open critical/high findings.

## Quality criteria (verifiable)
- [ ] No endpoint lacks an authorization rule; an authz test exists per role for each new endpoint.
- [ ] `grep` for string-built SQL and `exec.Command` with input finds nothing.
- [ ] No secret-like strings in the diff; secret scan passes.
- [ ] Every outbound client has timeout, redirect limit and size cap.
- [ ] Threat model updated if a trust boundary changed.

## References
- `references/agent-security.md`, `references/review-checklist.md`, `references/crypto-pki.md` (identity options, certificates, secrets, rate limiting, security logs, vulnerability handling), `references/examples-goops.md`.
- Docs: https://owasp.org/www-project-application-security-verification-standard/ - https://owasp.org/API-Security/ - https://cheatsheetseries.owasp.org/ - https://go.dev/security/

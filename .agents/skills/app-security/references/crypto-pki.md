# Keys, certificates, DoS and vulnerability handling

Options below are for ADRs; the profile decides. Use the standard library for cryptography (`crypto/*`, `crypto/tls`, `crypto/x509`); never invent algorithms or protocols.

## 1. Agent identity: options (OPEN)
| Option | How | Pros | Cons |
|---|---|---|---|
| A. HTTPS + per-agent bearer token | 256-bit random token from `crypto/rand`, issued at enrollment, stored **hashed** (SHA-256 is fine for high-entropy tokens) | simple, no PKI, easy revoke/rotate | token theft = impersonation until rotated; relies on server TLS only |
| B. mTLS with a private CA | agent has a client certificate; server verifies chain | strong identity, no secret on the wire, standard tooling | CA operations, renewal, middlebox TLS inspection can break it |
| C. A, plus short-lived tokens refreshed with a long-lived key | access token minutes, refresh key stored on agent | limits stolen-token window | more moving parts |
Selection criteria: operational burden for a small project, revocation speed, behavior behind corporate proxies, Windows and Linux support, how much you want to demonstrate. A is a reasonable smallest-sufficient start; B is the stronger design if you accept the CA work.

## 2. If mTLS is chosen
- Hierarchy: offline root CA (key not on any server) -> online intermediate used by the enrollment service. A small project may start with one CA but must keep its key out of the repo and the image.
- **Agent generates its key pair and sends a CSR**; the private key never leaves the host. Key file permissions limited to the service account.
- Certificate content: agent id in SAN (URI or DNS-style name) or subject; EKU `clientAuth`; short lifetime (e.g. 30-90 days) with automatic renewal authenticated by the current certificate.
- Server: `tls.Config{ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool, MinVersion: tls.VersionTLS12}`, then map the verified certificate to an agent record and check it is not revoked.
- Revocation: since the server is the only verifier, a server-side denylist (serial/fingerprint) is simpler and faster than CRL/OCSP.
- Agent trusts the server via a configured CA bundle or pinned CA; never `InsecureSkipVerify`.
- CA rotation: distribute the new CA alongside the old one, overlap, then retire the old. Document in a runbook.
- Clock sync matters: validity windows break with skewed clocks; allow small tolerance and surface skew (see project-architecture `references/quality-attributes.md`).
- Public server names can use ACME certificates; internal names use the private CA.

## 3. Secrets and keys
- Inventory every secret (DB password, token-signing key, CA key, SMTP/webhook credentials, any stored device credentials). Minimize: do not store what you can avoid storing.
- Provide via environment or mounted secret files; rotation procedure documented; separate per environment.
- Token signing (if JWT): asymmetric keys or HMAC with >= 256-bit secrets, `kid` header for rotation, strict algorithm allowlist, short expiry.
- Secrets stored by the app (e.g. credentials a user enters for a device): encrypt with AES-GCM from the standard library using a key from the environment; keep key and data separate; never log or return them after creation.

## 4. Rate limiting and DoS controls
Layer them; none alone is enough.
- Reverse proxy: connection limits, request size, timeouts.
- App: per-IP and per-account throttling on login, refresh and enrollment (prefer delay/backoff over permanent lockout, which attackers can abuse to lock real users out); per-agent token bucket on ingest (`golang.org/x/time/rate` is a candidate); global concurrency caps.
- Cost limits on queries: max time range, max page size, bounded aggregation; reject, do not truncate silently.
- WebSocket: max connections per user and per IP, message size, bounded send queue.
- Responses: 429 with `Retry-After`; log the event (section 5).

## 5. Security event logging (distinct from the admin audit log)
Audit log = who changed what. Security log = suspicious or failed events. Record as structured events with actor/IP/agent id and no secrets:
failed logins and bursts, token refresh reuse, enrollment failures, agent identity mismatches, rate-limit hits, authorization denials, extreme clock skew, unexpected agent version, config changes to security settings.
Surface these in the platform (alert rules on bursts), keep retention aligned with the profile, and test that they are emitted.

## 6. Vulnerability handling
- Add `SECURITY.md`: supported versions, private reporting channel (e.g. GitHub private vulnerability reporting), response targets.
- Dependencies: automated update PRs; `govulncheck` in CI; for each finding decide: reachable? -> upgrade now; not reachable -> record reason and schedule.
- Patch release process: fix on `main`, tag a patch version, add a "Security" entry in `CHANGELOG.md`, note upgrade steps.
- Optional: produce an SBOM at release time.

## 7. Added review checks
- [ ] Identity option chosen by ADR; revocation path tested.
- [ ] No private keys or CA material in repo, images or logs.
- [ ] Rate limits exist on auth, enrollment and ingest; tests assert 429.
- [ ] Security events emitted and visible.
- [ ] `SECURITY.md` present; CI scans dependencies.

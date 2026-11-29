# Remote agent security

Applies to any small program installed on third-party machines that reports to a central server.

## Enrollment
1. Admin creates a **one-time enrollment token** (short TTL, single use, scoped to a site/network, shown once, stored hashed).
2. Agent presents it over TLS; server returns a **per-agent credential** (client certificate for mTLS, or a signed/rotating token). The enrollment token is then dead.
3. Credentials are per agent, individually revocable, rotated on a schedule, stored with file permissions limited to the agent's service account.
4. Agent verifies the server certificate against a configured CA/pin. It never disables verification.

## Runtime
- Outbound-only connections by default (agent dials server). No listening ports unless an ADR says otherwise.
- Runs as a dedicated unprivileged service account. Extra privilege only for a named need (e.g. raw ICMP) with the narrowest mechanism.
- **No remote command execution.** The server may send configuration (what to collect, intervals), never code or shell commands. If a feature needs it, ADR + signed, allow-listed actions only.
- Updates, if supported: signed artifacts verified by the agent (signature, not just checksum), rollback on failure.
- Local state/queue is bounded (size, age) and not world-readable.

## Server side (treat agents as untrusted input)
- Authenticate every request; bind data to the agent identity (an agent can only write its own device's data).
- Validate and size-limit payloads; reject future/ancient timestamps beyond tolerance; rate-limit per agent.
- Do not trust agent-reported hostname/identity for authorization decisions.
- Revoked agent: connection refused immediately; surfaced in UI.

## Logging
Agent logs never contain credentials. Include agent version and id in every server-bound request for diagnostics.

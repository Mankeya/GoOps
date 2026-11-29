# Examples (GoOps) - replace this file in other projects

- Assets: device inventory, agent credentials, admin accounts, metric history. Boundaries: Flutter client -> API, agent -> Agent Gateway, Monitor Engine -> monitored hosts, API -> PostgreSQL.
- SSRF: HTTP/HTTPS checks and webhooks use one shared `safedial` policy; default blocks cloud metadata and link-local; private ranges are allowed per deployment because monitoring needs them.
- Active probing safety: the engine only probes targets registered as devices by an authorized user; there is no "scan this range" feature without an ADR and rate limits.
- Agent Gateway: enrollment token per site; agent can only submit metrics for its own device ids; ingest batches capped; clock skew tolerance recorded.
- Audit events: device created/deleted, check changed, user/role changed, agent enrolled/revoked, login failure bursts.
- Open (needs ADR): web token storage strategy, agent transport (mTLS vs signed tokens over HTTPS).
- Agent identity decision (ADR 0003 candidate): per-agent bearer token over HTTPS (start) vs mTLS with a private CA (stronger, more ops). Either way: one-time enrollment token, per-agent revocation, no remote command execution.
- Security events surfaced in GoOps itself: failed-login bursts, enrollment failures, token reuse, rate-limit hits, agent skew. `SECURITY.md` and `govulncheck` in CI from v0.1.

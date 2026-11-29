# Security review checklist

Mark each as pass / fail / n.a. Any fail needs a finding.

## Authn/z
- [ ] New endpoints require authentication unless explicitly public (list why).
- [ ] Authorization enforced in service layer; role matrix tested.
- [ ] Object-level access checks (IDOR) tested.
- [ ] Tokens: expiry, rotation, revocation behave as designed.

## Input/output
- [ ] All inputs validated with limits; body size capped.
- [ ] All SQL parameterized; no dynamic identifiers.
- [ ] No shell/exec/template injection paths.
- [ ] Error responses leak nothing internal.

## Network
- [ ] Outbound calls have timeout, redirect cap, size cap; SSRF policy applied.
- [ ] CORS allowlist; TLS config; security headers where HTML/JS is served.
- [ ] WebSocket: handshake auth, origin check, per-message authorization, size/queue limits.

## Secrets and logs
- [ ] No secrets in diff, config examples, logs or images.
- [ ] Audit log entries for admin/security actions.

## Agents/containers
- [ ] Agent credentials per agent, revocable; no remote exec; least privilege.
- [ ] Container: non-root, minimal capabilities, pinned image versions.

## Supply chain
- [ ] New dependencies justified (ADR if runtime-critical), license ok, vuln scan clean.

Output: table `severity | file:line | issue | fix`, then verdict: BLOCK (critical/high open) or PASS.

---
name: api-design
description: "Use whenever creating or changing HTTP endpoints, request/response payloads, error formats, pagination, filtering, API versioning, OpenAPI files, WebSocket or other realtime events, or the contract between a backend and its clients. Use it before writing handler code or client code, and when generating or checking API clients. Also use when a client and a server disagree about a payload."
---

# API design

The contract is the source of truth; code follows it. Two kinds of agents depend on this skill (server and client), so keep it literal.

## 1. Contract-first workflow
1. Edit the OpenAPI file (path in the profile, default `api/openapi.yaml`) first.
2. Run the contract lint/validate target (`make api-check` if present).
3. Implement server handlers, then regenerate/update the client.
4. Add contract tests (see software-testing). A change is done only when spec, server and client agree.

## 2. Resource and URL rules
- Plural nouns, lowercase, hyphen-separated: `/api/v1/devices`, `/api/v1/devices/{id}/checks`.
- Max nesting depth 2. Deeper relations use query filters: `/checks?deviceId=...`.
- Verbs only for non-CRUD actions, as sub-resource: `POST /incidents/{id}/acknowledge`.
- IDs are opaque strings (UUID by default). Never expose sequential database ids.
- JSON field casing: one style across the whole API (profile decides; default `camelCase`). Enums are lowercase strings.
- Time: RFC 3339 UTC (`2026-05-01T12:00:00Z`). Durations as integers with the unit in the name (`latencyMs`, `intervalSeconds`). Money/percent: numbers, never strings. Percent range documented (0-100 or 0-1, pick one).
- Unknown request fields: reject (400) for writes; ignore unknown fields on reads in clients.

## 3. Methods and status codes
| Case | Status |
|---|---|
| Read ok / update ok | 200 |
| Created (return `Location` + body) | 201 |
| Accepted for async work | 202 |
| Deleted / no body | 204 |
| Malformed or invalid input | 400 (validation details in error body) |
| Not authenticated | 401 |
| Authenticated but not allowed | 403 |
| Not found (also when the caller must not learn it exists) | 404 |
| State conflict / duplicate / version mismatch | 409 |
| Rate limited (`Retry-After`) | 429 |
| Unexpected server error (no internals leaked) | 500 |
- GET and HEAD are safe and cacheable; PUT and DELETE are idempotent; use PATCH (JSON Merge Patch) for partial update; POST create may accept `Idempotency-Key`.

## 4. Errors
- One format everywhere: `application/problem+json` (RFC 9457) with an extra stable `code` (machine key, e.g. `device.ip_conflict`) and `errors[]` for field problems.
- Messages for humans in `detail`; clients branch on `code`, never on text.
- Never return stack traces, SQL, file paths or internal hostnames. Always include a `requestId` for correlation with logs.

## 5. Collections
- Cursor pagination for anything that grows: `?limit=50&cursor=...` -> `{ "items": [...], "nextCursor": "..." | null }`. Default limit 50, max 200, enforced server-side.
- Filtering by explicit query params; sorting `?sort=-createdAt`; time ranges `?from=&to=` (half-open `[from, to)`).
- Time-series endpoints return downsampled points chosen by the server for the requested range (`?resolution=`), never raw rows by default.

## 6. Versioning and compatibility
- Version in the path: `/api/v1`. Within a version, only additive changes: new optional fields, new endpoints, new enum values (clients must tolerate unknown values).
- Breaking: removing/renaming fields, changing types or semantics, tightening validation, changing error codes. Breaking = new version.
- Deprecation: mark in OpenAPI (`deprecated: true`), add `Deprecation` and `Sunset` response headers, keep for at least one minor release cycle.
- Machine clients (agents) get their own surface and version, negotiated in handshake; server supports the previous agent version for a documented window.

## 7. Realtime (WebSocket)
Rules here; sketches in `references/websocket.md`.
- One endpoint, authenticate at handshake with a short-lived ticket or header; never put long-lived tokens in the URL.
- Every message is an envelope: `{ "type", "version", "id", "ts", "data" }`. Event types and payloads are documented in the repo (AsyncAPI or `api/events.md`).
- Server sends heartbeat; client reconnects with exponential backoff + jitter and **resyncs state via REST** after reconnect (events are hints, REST is truth).
- Limit message size and per-connection send queue; drop or close slow consumers.
- Check `Origin` on browser handshakes.

## Quality criteria (verifiable)
- [ ] Every operation has `operationId`, request/response schemas, and error responses.
- [ ] Every collection endpoint paginates and caps `limit`.
- [ ] Spec lint passes; generated client is current (`make api-check` shows no diff).
- [ ] Error responses validate against the problem schema in tests.
- [ ] No endpoint returns unbounded data.

## References
- `references/conventions.md` (examples), `references/websocket.md`, `references/examples-goops.md`.
- Docs: https://spec.openapis.org/oas/latest.html - https://www.rfc-editor.org/rfc/rfc9457 - https://www.rfc-editor.org/rfc/rfc6455 - https://www.rfc-editor.org/rfc/rfc9110 - https://owasp.org/API-Security/

# Conventions with examples

## Error (RFC 9457 + project extensions)
```json
{
  "type": "https://example.com/problems/validation",
  "title": "Validation failed",
  "status": 400,
  "detail": "One or more fields are invalid.",
  "code": "validation.failed",
  "requestId": "01HZX...",
  "errors": [{ "field": "ipAddress", "code": "ip.invalid", "message": "Not a valid IPv4 or IPv6 address." }]
}
```

## Paginated list
```json
{ "items": [ { "id": "7c1e...", "name": "core-sw-01" } ], "nextCursor": "eyJ0IjoiMjAyNi0wNS0wMVQxMjowMDowMFoifQ" }
```
Cursor is opaque (base64 of keyset values); clients never parse it.

## Partial update (JSON Merge Patch)
`PATCH /api/v1/devices/{id}` with `Content-Type: application/merge-patch+json`: `{ "name": "core-sw-02", "groupId": null }` (null clears).

## Optimistic concurrency
Return `ETag` on GET; require `If-Match` on PUT/PATCH for contended resources; mismatch -> 412 or 409 (pick one per project, document it).

## OpenAPI skeleton rules
- `components/schemas` for every body; no inline anonymous schemas for reuse.
- Shared `Problem`, `Page`, `Id` schemas; `securitySchemes` declared; every operation lists `security`.
- Examples for each request and response (they double as test fixtures).
- Servers and base path declared once; version in `info.version` follows the API, not the app.

## Checklist for a new endpoint
1. Spec written and linted. 2. AuthZ rule stated (who may call). 3. Inputs validated with limits. 4. Errors mapped to codes. 5. Pagination if list. 6. Test: success, validation error, 401, 403, 404.

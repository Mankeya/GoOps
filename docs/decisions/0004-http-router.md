# 0004. Use the standard library net/http router

- Status: Accepted
- Date: 2026-11-28
- Deciders: project owner, agent MiMo

## Context
v0.1 needs an HTTP router for the REST API. The profile lists this as OPEN. Go 1.27 is installed; the skill policy prefers the standard library and requires justification for third-party dependencies. The API surface planned for v0.x is modest (CRUD + actions, one WebSocket upgrade).

## Options
1. **stdlib `net/http.ServeMux` (Go 1.22+ patterns)** - pros: zero dependencies, method+path patterns (`GET /api/v1/devices/{id}`), `http.Request.PathValue` extraction, full control of middleware order; cons: no built-in router params validation helpers, middleware written by hand (small, reusable).
2. `go-chi/chi` - pros: lightweight, stdlib-compatible, mature middleware; cons: one dependency and an abstraction to learn when stdlib already covers the routing need.
3. `gin` / `echo` - pros: fast, batteries included; cons: own context type, departs from stdlib handler contract, larger dependency surface than a monitoring API requires.

## Decision
Option 1. The stdlib router is sufficient for `/api/v1`, `/agent/v1` and `/ws`, keeps the dependency surface at zero (policy), and forces explicit middleware composition (request id, recover, logging, auth) that the app-security checklist requires anyway.

## Consequences
- A small internal `platform/httpserver` package owns timeouts, middleware chain and problem+json error encoding.
- If routing needs outgrow stdlib (per-route validation middleware, generated subrouters from OpenAPI), moving to chi is cheap and requires a new ADR only if it introduces a dependency beyond a drop-in router.
- Revisit trigger: three or more hand-rolled middlewares duplicated across servers, or OpenAPI codegen that assumes a chi-like router.

# 0002. Adopt repository layout and single Go module

- Status: Accepted
- Date: 2026-11-28
- Deciders: project owner, agent MiMo

## Context
v0.1 starts the Go backend. The profile lists a proposed layout that was never confirmed; both agents (Claude, MiMo) need one fixed structure so code lands in the same place without searching. Flutter client and backend share the repo.

## Options
1. **Single root `go.mod`** with `cmd/`, `internal/`, plus `client/` (Flutter), `api/`, `db/`, `deploy/` - pros: one `go test ./...`, simple imports, matches go.dev layout guide; cons: root builds also compile nothing for Flutter (harmless).
2. Multiple Go modules (`server`, `agent`, `libs`) - pros: strict import boundaries; cons: `go.work` overhead, cross-module refactors slower, premature for one team.
3. Polyrepo (backend / client / agent separate) - pros: independent versioning; cons: loses single-repo contract-first workflow, CI and docs split, no benefit at current scale.

## Decision
Option 1. Root module `github.com/Mankeya/goops` (GitHub owner confirmed via `gh auth status`). Layout: `cmd/goops-server`, `cmd/goops-agent`, `internal/<module>/` (fixed file set: `model.go`, `service.go`, `store.go`, `store_pg.go`, `http.go`, `module.go`), `internal/platform/{config,db,log,httpserver,clock}`, `client/` (Flutter), `api/openapi.yaml`, `db/migrations/`, `deploy/{docker,compose}/`, `docs/`, `.agents/skills/`, `.github/workflows/`. `cmd/goops-agent` must not import database or router packages (isolation rule from the profile).

## Consequences
- One `make check` covers the whole Go tree; CI is a single workflow.
- Module boundaries enforced by review + an import-lint test, not by the module system; revisit multi-module only with measured pain (recorded in a new ADR).
- `internal/platform/*` must stay free of business rules; violating it is a review blocker.

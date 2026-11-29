---
name: go-backend
description: "Use for any Go code: HTTP APIs, services, background workers, schedulers, worker pools, CLI or daemon binaries, and small agent programs installed on remote machines. Use when structuring Go modules and packages, handling errors and contexts, logging, configuration, graceful shutdown, concurrency, linting, or building and cross-compiling Go binaries. Use it whenever the task creates or edits .go files, even for 'small' changes."
---

# Go backend

Goal: precise, boring, testable Go. Check the project profile first for module path, layout and chosen libraries (router, DB driver, migration tool are decisions, not defaults).

## 1. Layout
- Follow https://go.dev/doc/modules/layout: `cmd/<binary>/main.go` (wiring only) and `internal/` for everything else.
- Modules live in `internal/<module>/` with a fixed file set (see `references/module-template.md`): `model.go`, `service.go`, `store.go`, `store_pg.go`, `http.go`, `module.go`, tests.
- Cross-cutting infrastructure in `internal/platform/<thing>` (config, logging, db, httpserver, clock). No `util`, `common`, `helpers`, `models` packages.
- A file over ~400 lines or a package over ~15 files is a split signal.

## 2. Dependencies and wiring
- Constructor injection in `main`/`module.go`. No globals, no `init()` side effects, no DI frameworks, no service locators.
- **Interfaces are defined by the consumer**, small (1-3 methods), next to the code that uses them. Return concrete types.
- Prefer the standard library; each third-party dependency needs a justification line and (if runtime-critical) an ADR. Honor decisions in the profile.

## 3. Context and errors
- `ctx context.Context` is the first parameter of every function that does I/O, waits, or may be cancelled. Never store a context in a struct; never pass `nil`.
- Every outbound call has a deadline (`context.WithTimeout`) and the timeout value is a named config, not a magic number.
- Wrap with `%w` and add the operation: `fmt.Errorf("create device: %w", err)`. Match with `errors.Is/As`.
- Domain errors are sentinel or typed values in the module (`ErrNotFound`). Translate to HTTP status only in the transport layer.
- Log **or** return an error, never both. Log once at the boundary with context. No `panic` for expected failures; `recover` only in the HTTP middleware and worker top-level.

## 4. Concurrency
- Every goroutine has an owner, a stop condition (context) and is waited for (`errgroup` or `sync.WaitGroup`). No fire-and-forget goroutines.
- Bounded worker pools; never one unbounded goroutine per job. The sender closes channels. Protect shared state with a mutex or confine it to one goroutine.
- Time comes from an injected clock when logic depends on it (schedulers, state machines), so tests do not sleep.
- Patterns (pool, graceful shutdown, scheduler loop) in `references/concurrency.md`.

## 5. HTTP service
- Set `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout` on `http.Server`; limit bodies with `http.MaxBytesReader`.
- Graceful shutdown: `signal.NotifyContext` + `Server.Shutdown` with a deadline; stop accepting work, drain, then close the DB.
- Middleware order: request id -> recover -> logging -> auth -> handler. Handlers only decode, call the service, encode; no business logic, no SQL.
- Provide `/healthz` (process alive) and `/readyz` (dependencies ready).
- Handlers implement the OpenAPI contract; see api-design.

## 6. Config and logging
- Config from environment (optionally file for agents), parsed once into a typed struct, validated at startup, fail fast with a clear message. Secrets never logged.
- Logging with `log/slog`, structured key/value, levels used consistently: `info` lifecycle, `warn` recoverable, `error` needs attention. No `fmt.Println`/`log.Printf` in non-main code.

## 7. Database access
- All SQL lives in the store files, parameterized, explicit columns, `ctx` passed. Transactions are opened in the service layer through a small helper, kept short. See postgres-engineering.

## 8. Agent binary (small daemon on remote hosts)
Read `references/agent-binary.md` before touching agent code: static cross-compiled build, service installation, bounded queues, reconnect with backoff, import hygiene.

## 9. Tooling and commands
`gofmt`/`goimports`, `go vet`, `golangci-lint run` (config committed), `go test -race ./...`, `govulncheck ./...`. All behind `make check`. Warnings are errors in CI.

## Quality criteria (verifiable)
- [ ] `grep -rn "context.Background()" internal/` appears only in `main`, tests, or documented detached work.
- [ ] No `init()` besides registering static data; no package-level mutable variables.
- [ ] Every `go` statement has a visible stop/wait mechanism.
- [ ] `go test -race ./...` passes; new logic has table-driven tests.
- [ ] No handler imports a store implementation; services depend on interfaces they define.

## References
- `references/module-template.md`, `references/concurrency.md`, `references/agent-binary.md`, `references/examples-goops.md`.
- Docs: https://go.dev/doc/effective_go - https://go.dev/wiki/CodeReviewComments - https://go.dev/blog/context - https://pkg.go.dev/log/slog - https://pkg.go.dev/net/http - https://go.dev/doc/articles/race_detector

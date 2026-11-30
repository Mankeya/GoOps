---
name: devops-delivery
description: "Use for Docker and Docker Compose, container images, environment configuration, CI/CD with GitHub Actions, release builds and artifacts (binaries, images, desktop/mobile/web bundles), versioning, git workflow (branches, Conventional Commits, pull requests, tags, changelog), Makefile task contracts, health checks, backups and deployment runbooks. Use it whenever a task touches Dockerfile, compose files, .github/workflows, Makefile, release process, or commit/PR conventions."
---

# DevOps and delivery

Goal: anyone (or any agent) can build, test, run and release with a few commands, and `main` is always green.

## 1. Task contract: Makefile
Provide these targets (names fixed so agents never guess); quiet on success, details on failure. Skeleton in `references/makefile.md`.
`make check` (format check + lint + fast tests, all components) - `make test` - `make test-integration` - `make lint` - `make fmt` - `make build` - `make run` / `make up` - `make down` - `make api-check` - `make migrate` - `make clean`.
Windows contributors use WSL or Git Bash; do not rely on GNU-only tricks beyond that.

## 2. Docker images
- Multi-stage builds: build stage with toolchain, final stage minimal (distroless or small base). Pin base images to a specific version (digest in production).
- Run as a non-root user; no secrets in layers or build args; `.dockerignore` mandatory; cache-friendly order (`go.mod`/`go.sum` before source).
- Go: `CGO_ENABLED=0`, version via `-ldflags`. Flutter web: build in CI, serve static files from a small web server image or the reverse proxy. Template: `references/dockerfile-go.md`.
- Every service image defines a `HEALTHCHECK` or relies on compose health checks calling `/healthz` or `/readyz`.
- Capabilities: drop all, add back only what is required (e.g. `NET_RAW` for the ICMP prober; see `network-monitoring/references/probes.md`).

## 3. Docker Compose
- `compose.yaml` base + `compose.dev.yaml` overrides (ports, bind mounts, debug). Do not hardcode secrets; read from `.env` (ignored) with `.env.example` committed.
- `depends_on` with `condition: service_healthy`; named volumes for database data; do not publish the database port outside dev.
- One command to run the stack: `make up`. Document ports and default dev credentials only for dev.
- Backups: scripted `pg_dump` (or WAL strategy) documented in a runbook with a tested restore.

## 4. CI (GitHub Actions)
- Workflows: `ci.yml` (PR: lint, test, build for changed components using path filters), `release.yml` (tag `v*`: build artifacts, publish), optional scheduled dependency/vuln scan.
- Security: top-level `permissions: contents: read` and widen per job only when needed; pin third-party actions to a full commit SHA (official `actions/*` may use a major tag); never echo secrets; use environments for release secrets.
- Speed: dependency caching, `concurrency` group cancelling superseded runs, parallel jobs per component, service container for PostgreSQL in integration tests.
- Required checks on `main`: format, lint, tests with `-race`, API contract check, secret scan, vulnerability scan (`govulncheck`), build. Skeletons: `references/ci-templates.md`.
- Release artifacts: cross-compiled agent/server binaries (linux, windows; amd64, arm64) with `sha256sum` checksums; container image to a registry; Flutter desktop builds on matching OS runners; Android needs signing secrets in the release environment; web bundle as artifact.

## 5. Git workflow
- Trunk-based: short-lived branches `type/short-description` (`feat/device-crud`, `fix/ping-timeout`), squash-merge into `main`, `main` protected and green.
- **Conventional Commits**: `type(scope): summary` with types `feat fix docs refactor test build ci perf chore`; scope = module or component; imperative, <= 72 chars; `!` or `BREAKING CHANGE:` footer for breaking changes. Atomic commits.
- Delivering another agent's uncommitted work: start from its `.handoff/<topic>.md` (format and steps in `project-architecture/references/delivery-handoff-template.md`); re-verify before committing.
- PR template checklist: contract/migration updated, tests added, docs updated, security gate run if applicable, screenshots for UI. Details: `references/git-conventions.md`.
- Versioning: SemVer tags `vX.Y.Z` (pre-1.0: minor may break). Changelog in Keep a Changelog format, generated from commit history and curated.
- Agent/server compatibility: version exposed in handshake; server supports N-1 agents; policy written in the profile.

## 6. Configuration and environments
12-factor config via environment; typed and validated at startup (go-backend). Same image for all environments. Environments: dev (compose), CI, production (decided later; Kubernetes and others need an ADR with justification).

## Quality criteria (verifiable)
- [ ] `docker build` produces a non-root image; `docker run` of the image starts and passes the health check.
- [ ] `make up` brings the stack to healthy from a clean checkout; `make check` passes.
- [ ] Workflows declare minimal `permissions`, pinned third-party actions, caching and concurrency.
- [ ] No secret appears in repo, image layers (`docker history`), or CI logs.
- [ ] Commit messages in the PR match Conventional Commits.

## References
- `references/makefile.md`, `references/dockerfile-go.md`, `references/ci-templates.md`, `references/git-conventions.md`, `references/examples-goops.md`.
- Docs: https://docs.docker.com/build/building/best-practices/ - https://docs.docker.com/compose/ - https://docs.github.com/actions - https://docs.github.com/actions/security-for-github-actions/security-guides/security-hardening-for-github-actions - https://www.conventionalcommits.org/ - https://semver.org/ - https://keepachangelog.com/

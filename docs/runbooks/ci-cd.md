# Runbook: CI/CD

Owner of the pipeline: the coding agents (Claude Code, GPT, MiMo), under the rules in `AGENTS.md`.
Owner of `main`, repository settings and releases: the project owner (@Mankeya).

## How CI works
Workflow: `.github/workflows/ci.yml`, on every PR and on push to `main`. Each job calls a `make` target, so a failure reproduces locally with the same command.

| Required check (exact job name) | Make target | Reproduce locally |
|---|---|---|
| `lint (fmt, vet, golangci-lint, go.mod tidy)` | `fmt-check vet lint tidy-check` | `make fmt-check vet lint tidy-check` |
| `unit tests (race, shuffle)` | `test` | `make test` |
| `integration tests (PostgreSQL 17) + coverage floor` | `test-integration` | `make up && make test-integration` |
| `API contract (Redocly lint + generated code current)` | `api-check` | `make api-check` (fix: `make gen`) |
| `security (govulncheck, gitleaks)` | `vuln`, `secrets` | `make vuln secrets` |
| `build linux/amd64`, `build linux/arm64`, `build windows/amd64`, `build windows/arm64` | - | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/...` |
| `web client (format, analyze, test, generated client, web build)` (proposed as required; the owner adds it to protection) | `client-check`, `web` | `make client-check web` (fix a stale client: `make client-gen`) |

`make ci` runs the Go checks above in one go (needs `make up`); the client job needs the Flutter SDK, so it is not part of `make ci`.

Documentation gate (`.github/workflows/changelog.yml`, PRs only):

| Check (exact job name) | Make target | Reproduce locally |
|---|---|---|
| `docs (changelog)` | `changelog-check` | `make changelog-check BASE=main` on your branch |

It fails when the PR does not touch `CHANGELOG.md`. It is skipped (and counts as passing) for Dependabot PRs and for PRs labelled `skip-changelog`; use the label only for changes with no visible effect (typo fixes, internal refactors with unchanged behavior) and say why in the PR. It lives in its own workflow so adding or removing the label re-runs only this check. Not part of `make ci`, because it needs a branch to compare.

## Branch protection on `main` (set by the owner)
PR required; the 9 checks above required and the branch must be up to date; 1 code-owner approval (`.github/CODEOWNERS`), stale approvals dismissed, last push approved; conversations resolved; linear history; squash merge only; no force push or deletion. `GITHUB_TOKEN` is read-only by default; workflows from outside contributors need owner approval.

## Agent bot identity (push and PRs)
GitHub never lets a user approve their own PR, and protection also requires the last pusher to differ from the approver. A PR opened as @Mankeya therefore stays `REVIEW_REQUIRED` forever and forces an admin bypass. All agent pushes and PRs use the bot account **`Mankeya-bot`** (Push role on the repo); @Mankeya stays the only code owner and approver.

- **Pre-flight:** before every push or `gh pr create`, `gh api user --jq .login` must print `Mankeya-bot` (if not: `gh auth switch -u Mankeya-bot`). This machine keeps the bot active by default; `gh auth switch -u Mankeya` is only for admin-only API reads (e.g. branch protection), and switch back afterwards.
- **Token:** classic PAT of the bot account in the `gh` keyring (system credential store) with `repo`, `workflow`, `read:org`, `gist`. Fine-grained PATs cannot act on a repository where the account is an outside collaborator, so classic is required. Never store it in `.env`, a commit, a log or the chat.
- **Rotation (90 days):** a `403` on push or `gh` means the PAT expired. Create a new classic PAT on the bot account (same scopes, 90-day expiry), then `gh auth login --hostname github.com --with-token` (paste it, Ctrl+Z Enter) and `gh auth switch -u Mankeya-bot`. Record the new expiry date here.
- **Pitfalls:** a PR's author cannot be changed — if a PR went out as @Mankeya, close it and re-open it as the bot. If @Mankeya pushes to a PR branch himself, his own approval stops counting (`require_last_push_approval`): the bot must do the final push before he approves.

## Changing the pipeline
- **Job names are part of branch protection.** Renaming, removing, or splitting a required job leaves `main` waiting for a check that never reports. In the PR, list the new exact names and ask the owner to update the required checks before merging.
- **Adding a job** is safe; it becomes required only when the owner adds it to protection.
- **Parity:** new checks go into a `make` target first, then CI calls that target. No logic only in YAML.
- **Pin versions:** Go tools via the variables at the top of the `Makefile` (`GOVULNCHECK_VERSION`, `GITLEAKS_VERSION`) and `GOLANGCI_LINT_VERSION` in `ci.yml`; Flutter via `FLUTTER_VERSION` in `ci.yml` (a tag of the official repository, cloned without a third-party action), kept equal to `client/pubspec.yaml` and ADR 0009; official `actions/*` by major tag; third-party actions only pinned to a full commit SHA (prefer `go run`/CLI over new actions).
- **Permissions:** keep `permissions: contents: read` at the top; widen only in the job that needs it, with a comment saying why.
- **Coverage floor:** `COVER_FLOOR` and `DOMAIN_PKGS` in the `Makefile`. Lowering the floor needs the owner's approval in the PR; new domain modules are added to `DOMAIN_PKGS`.
- **Secrets:** never add repository secrets yourself and never print them in a step; ask the owner.

## When CI fails
1. Read the failing job log (`gh run view <id> --log-failed`).
2. Reproduce with the make target in the table; fix the cause in the same PR.
3. Flaky test: do not retry until green; fix it or open an issue and tell the owner.
4. Coverage below the floor: add behavior tests; do not exclude code.
5. gitleaks finding: if real, stop and tell the owner (rotate the secret); if a test fixture, build the value at runtime instead of allowlisting.

## Dependabot
Weekly PRs for Go modules (`build:` prefix) and GitHub Actions (`ci:` prefix). Agents may review them: check the changelog for breaking changes, make sure CI is green, then summarize for the owner, who merges. Major bumps of runtime dependencies (pgx, jwt, goose, oapi-codegen) need a note in the PR on what changed.

## CD (not built yet)
There is no release workflow. Before building one, propose the design in a PR (tag-driven `release.yml`: cross-compiled binaries + checksums on a GitHub Release, distroless non-root image on GHCR; see `devops-delivery` skill). Creating tags, releases or pushing images always needs the owner's explicit approval.

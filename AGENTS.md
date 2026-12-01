# GoOps - Agent Guide

GoOps - Unified Network Management Platform: multi-site network and server monitoring with a Flutter client, Go backend and Go agents. Study/portfolio project.

## Start here (in this order)
1. Read `docs/project-profile.md`: decided stack, OPEN questions, glossary, layout, commands.
2. Pick the skills for your task from the table below. Read each `SKILL.md` fully.
   Open a skill's `references/` files only when its SKILL.md tells you to.
3. Make the smallest change that satisfies the task.
4. Run `make check`. Fix failures before saying "done".

## Skill routing
| If the task involves... | Read |
|---|---|
| New project/module/feature, where code lives, new dependency, ADR | `.agents/skills/project-architecture/SKILL.md` |
| Endpoints, payloads, errors, WebSocket events, API versioning | `.agents/skills/api-design/SKILL.md` |
| Auth, tokens, secrets, user input, agents/remote clients, outbound requests, containers | `.agents/skills/app-security/SKILL.md` |
| Go services, workers, schedulers, agent binary | `.agents/skills/go-backend/SKILL.md` |
| Schema, migrations, queries, indexes, time-series data | `.agents/skills/postgres-engineering/SKILL.md` |
| Probes, latency/loss, state/incident logic, SLA math, IP/subnets, topology | `.agents/skills/network-monitoring/SKILL.md` |
| Flows, navigation, screen behavior, states, copy | `.agents/skills/ux-design/SKILL.md` |
| Visual design, tokens, typography, color, components | `.agents/skills/ui-design/SKILL.md` |
| Any Flutter/Dart code | `.agents/skills/flutter-development/SKILL.md` |
| Writing or running tests, test strategy | `.agents/skills/software-testing/SKILL.md` |
| Docker, Compose, CI/CD, releases, git/PR conventions | `.agents/skills/devops-delivery/SKILL.md` |
| README, diagrams, runbooks, changelog, docs updates | `.agents/skills/technical-docs/SKILL.md` |

Typical combinations: new endpoint = api-design + go-backend (+ postgres-engineering, app-security).
New screen = ux-design -> ui-design -> flutter-development. Every code change also follows software-testing.

## Hard rules
- Technology marked OPEN in the profile is not decided. Propose it in an ADR; do not implement it.
- No new dependency or technology without an ADR entry (see project-architecture).
- Contracts first: API changes start in the OpenAPI file; DB changes start in a migration.
- Change touches auth, secrets, agents, network exposure or containers: also run the app-security review checklist.
- No screen code without a UX spec and design tokens in `docs/design/`.
- Never commit secrets. Never print secrets in logs or output.

## Delivery workflow (main is protected)
1. Branch from an up-to-date `main`: `type/short-description` (`feat/`, `fix/`, `docs/`, `ci/`, `chore/`...).
2. Commit with Conventional Commits; run `make check` (plus `make test-integration` for store/SQL changes).
3. Push the branch, open a PR with the template, then watch CI until all required checks are green.
4. Stop there: the owner reviews, approves and squash-merges. Report the PR link and check status.
- Push and open PRs as the delivery bot: pre-flight `gh api user --jq .login` must print
  `Mankeya-bot` (`gh auth switch -u Mankeya-bot` if not); the owner cannot approve his own PR.
- Split roles: an agent that implements without committing leaves `.handoff/<topic>.md` (git-ignored;
  template `project-architecture/references/delivery-handoff-template.md`). The delivery agent checks
  `git status` against it, re-runs the verification, commits and opens the PR from it, then deletes it.
- One handoff/PR in flight at a time: start the next change only after the previous PR is merged, from an
  up-to-date `main` (parallel PRs all insert into `CHANGELOG.md` and shared files, and conflict).
- Never push to `main`, force-push shared branches, merge PRs, or use `--admin`/bypass.
- Never change branch protection, repository settings, secrets or required checks; propose it to the owner.
- CI/CD changes: follow `docs/runbooks/ci-cd.md` (make-target parity, pinned versions, required check names).
- Publishing (tags, releases, container images) needs explicit owner approval each time.

## Verification and documentation (every change, every line)
- Before the PR: review the whole diff line by line (`git diff main...`); remove anything not intended.
- The PR's "How it was verified" lists the commands run and their results; "CI is green" alone is not enough.
- Documentation ships in the same PR, so what the owner approves is already documented:
  `CHANGELOG.md` line under [Unreleased], README/docs/runbook/ADR when behavior or workflow changes,
  doc comments on every exported Go identifier (lint enforces), comments that explain *why*, not *what*.

## Token rules
- Search before reading (grep / ranges). Do not open whole large files or generated code.
- Read contracts (OpenAPI, SQL migrations) instead of inferring behavior from code.
- Keep command output short: use `make` targets that are quiet on success.
- If you run out of context mid-task, write `docs/handoff.md` (template in project-architecture references).

## Definition of done
- `make check` passes (format, lint, tests).
- New behavior has tests; bug fixes have a regression test.
- Contract, migration, docs and `CHANGELOG.md` updated in the same change.
- Commit messages follow Conventional Commits.
- Work is on a branch with an open PR whose required checks are green (owner merges).

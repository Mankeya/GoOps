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

## Token rules
- Search before reading (grep / ranges). Do not open whole large files or generated code.
- Read contracts (OpenAPI, SQL migrations) instead of inferring behavior from code.
- Keep command output short: use `make` targets that are quiet on success.
- If you run out of context mid-task, write `docs/handoff.md` (template in project-architecture references).

## Definition of done
- `make check` passes (format, lint, tests).
- New behavior has tests; bug fixes have a regression test.
- Contract, migration and docs updated in the same change.
- Commit messages follow Conventional Commits.

---
name: project-architecture
description: "Use at the start of any project, feature or module, and whenever deciding where code should live, whether to add a technology or dependency, how modules talk to each other, or how to record a decision (ADR). Also use to bootstrap a new project (AGENTS.md, project profile), to keep agent context and token usage small, and to write a handoff note when stopping mid-task. Use it even when the request is only 'plan this', 'structure this', 'design the system' or 'should we use X'."
---

# Project architecture

Keeps the project coherent across many agents and sessions: one place for facts, explicit decisions, small context.

## 1. Operating loop (every task)
1. Read `AGENTS.md`, then `docs/project-profile.md`.
2. Classify each fact you need: **Decided** (in profile or an ADR), **OPEN** (listed as open), or **Unknown** (not written anywhere).
3. Decided -> follow it. OPEN or Unknown -> do not choose silently: propose options and write an ADR (see `references/adr-template.md`), or ask.
4. Implement the smallest change. Verify with the project's check command.

## 2. Decision discipline
- An ADR is required for: a new technology category (database, cache, queue, framework, state-management library), any new third-party dependency with runtime impact, a change to a module boundary, a wire-protocol or auth change, a breaking contract change, splitting a service.
- No ADR needed for: bug fixes, new code inside an existing module, test additions, refactors that keep public contracts.
- An ADR has: context, options (at least 2, including "do nothing"), decision, consequences, status. One page maximum.
- Superseding: never edit an accepted ADR's decision; add a new ADR and mark the old one `Superseded by`.
- Do not add technology "for later". Add it when a current requirement cannot be met without it.

## 3. Modular monolith rules (default shape)
- One deployable per runtime role; inside it, modules with explicit boundaries.
- A module owns its data (tables) and exposes a small Go-style interface or service; other modules never touch its tables or import its internals.
- Dependency direction is one-way: `transport -> service -> store`. Lower layers never import higher layers. Cycles between modules are a design bug: extract an interface or move the shared concept.
- Cross-module calls go through interfaces defined by the caller; in-process events are allowed, a message broker is not (ADR first).
- Splitting into services needs measured evidence (independent scaling, deploy cadence or ownership) recorded in an ADR.

## 4. Repository contract
- Predictable layout (declared in the profile). Every module has the same internal file set, so an agent never needs to list directories to find things.
- Contracts live in files: `api/openapi.yaml`, `db/migrations/*.sql`, `docs/design/tokens.*`. Read the contract, not the implementation.
- One command verifies everything: `make check`. It prints little on success and details only on failure.
- Generated code is marked, lives in a known directory, and is never edited by hand.

## 5. Token economy (hard limits)
- `AGENTS.md` <= 80 lines. Each `SKILL.md` <= 150 lines. References loaded on demand only.
- Search before reading: use grep / line ranges; never open a whole file over ~300 lines without need.
- Skip generated code, lockfiles, vendored code and build output unless the task is about them.
- Load only the skills the routing table names for the task; do not "read everything first".
- Summaries over transcripts: put state in files (profile, ADRs, handoff), not in long chat history.
- Details in `references/token-economy.md`.

## 6. Bootstrapping a new project
Run `install/install.sh <dir>` from the skills repo, then fill `docs/project-profile.md`: purpose, decided stack with sources, OPEN list, glossary, layout, commands. Create `docs/decisions/0001-initial-decisions.md` from what the owner already decided. Do not invent decisions to fill blanks; leave them OPEN.

## 7. Handoff (multi-agent work)
When stopping before the task is complete, write `docs/handoff.md` using `references/handoff-template.md` (<= 25 lines). The next agent starts from it.
When the change is finished but another agent commits it and opens the PR, write `.handoff/<topic>.md` (git-ignored) using `references/delivery-handoff-template.md`: commit plan, files, why, verification evidence, docs.

## 8. Non-functional requirements and boundaries
Scale, availability, durability and freshness targets are numbers in the profile, not adjectives. Module boundaries are enforced by an automated test, not only by this text. Details: `references/quality-attributes.md`.

## Quality criteria (verifiable)
- [ ] NFR numbers exist for scale and ingest rate; a boundary test runs in CI.
- [ ] Every technology you used appears under Decided in the profile or in an ADR.
- [ ] No import crosses a module boundary into another module's internals (grep the import paths).
- [ ] New module follows the module template declared in the profile.
- [ ] `AGENTS.md` and each `SKILL.md` stay within their line limits.
- [ ] Open questions you hit are recorded, not guessed.

## References
- `references/quality-attributes.md` - NFR table, agent->server delivery semantics, platform observability, architecture tests (read when defining scale, reliability, distributed behavior or boundaries).
- `references/adr-template.md` - ADR format. `references/token-economy.md` - tactics and anti-patterns.
- `references/handoff-template.md` - handoff note. `references/delivery-handoff-template.md` - finished change for the delivery agent. `references/examples-goops.md` - worked example.
- Docs: https://adr.github.io/ - https://c4model.com/ - https://go.dev/doc/modules/layout

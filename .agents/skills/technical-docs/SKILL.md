---
name: technical-docs
description: "Use for writing or updating project documentation: README, architecture overview and diagrams (C4/Mermaid), ADR indexes, API docs, runbooks, setup/contributing guides, changelogs and release notes, and keeping docs in sync with code. Use when a feature is finished, a version is released, a decision is made, or when a repository must look professional for a portfolio. Use it whenever someone asks to 'document', 'write the README', or 'explain how this works'."
---

# Technical documentation

Docs are a product. They are short, true, task-oriented and updated in the same change as the code.

## 1. Documentation set (locations)
| Doc | Path | Updated when |
|---|---|---|
| README | `README.md` | features, install, status change |
| Project profile | `docs/project-profile.md` | decisions, layout, commands change |
| Architecture | `docs/architecture/` (C4 context + container diagrams, module map) | module or boundary changes |
| ADRs | `docs/decisions/NNNN-*.md` + `README.md` index | each decision (format: project-architecture) |
| API | generated from OpenAPI (`api/`), linked from README | contract changes |
| Design | `docs/design/` (UX brief, tokens, screens) | design changes |
| Runbooks | `docs/runbooks/` (deploy, backup/restore, incident handling) | ops procedures change |
| Security | `docs/security/threat-model.md` | boundary changes |
| Contributing | `CONTRIBUTING.md` | workflow changes |
| Changelog | `CHANGELOG.md` | each release |

## 2. Rules
- **One source of truth.** Link, never copy. Generated docs are generated, not hand-edited.
- **Docs change with code:** a PR that changes behavior, contract, config, commands or architecture updates the matching doc (PR checklist item).
- **Every command is run before it is written.** Quickstart must work from a clean clone in <= 5 commands; re-verify at each release.
- Use the Diataxis split: tutorial (learn), how-to (do a task), reference (look up), explanation (understand why). One purpose per page.
- Style: short sentences, active voice, present tense, task-first headings, code blocks with language tags, no marketing words, no emoji, no unexplained acronyms. Truthful status: say what is planned versus done.
- Diagrams are text in the repo (Mermaid) so they diff and review; one idea per diagram; update them with the code. Screenshots in `docs/assets/` with fixed window size and realistic data.

## 3. README for a portfolio-grade repository
Order: name + one-line value; screenshot or short demo; what it does (truthful feature/status table); architecture diagram; quickstart (<= 5 commands); tech stack with links to ADRs explaining key choices; roadmap with version status; testing and quality (how to run checks, CI badge); project layout; contributing; license. Template: `references/readme-template.md`.
Show engineering judgment: a "Design decisions and trade-offs" section and an honest "Limitations" section.

## 4. Architecture docs
C4 levels 1 (context) and 2 (containers) are mandatory; level 3 (components) only for complex modules. Include module responsibilities, data ownership, request and data flows (sequence diagrams for the 2-3 key flows), and a pointer to relevant ADRs. Snippets: `references/diagrams.md`.

## 5. Runbooks
Each runbook: purpose, prerequisites, numbered steps with exact commands and expected output, verification, rollback, owner/escalation. Template in `references/runbook-template.md`. Backup runbooks must include a tested restore.

## 6. Changelog and releases
Keep a Changelog format; entries written for users, grouped (Added, Changed, Deprecated, Removed, Fixed, Security); link versions to tags; breaking changes called out first. Release notes summarize highlights and upgrade steps.

## 7. Code comments and API docs
Comment *why*, not *what*. Exported Go identifiers have doc comments starting with the identifier name; Dart public APIs use `///`. OpenAPI descriptions explain semantics and edge cases; examples are real.

## Quality criteria (verifiable)
- [ ] README quickstart executed from a clean clone successfully.
- [ ] Links valid (run a link checker); diagrams render; no placeholder text left.
- [ ] Every ADR is in the index; superseded ADRs are marked.
- [ ] Docs touched in every PR that changes behavior, contract, config or architecture.
- [ ] No doc contradicts the project profile or the OpenAPI file.

## References
- `references/readme-template.md`, `references/diagrams.md`, `references/runbook-template.md`, `references/examples-goops.md`.
- Docs: https://diataxis.fr/ - https://c4model.com/ - https://mermaid.js.org/ - https://keepachangelog.com/ - https://adr.github.io/ - https://go.dev/doc/comment

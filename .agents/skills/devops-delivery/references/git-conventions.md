# Git conventions

## Branches
`feat/<short>`, `fix/<short>`, `docs/<short>`, `refactor/<short>`, `chore/<short>`. Delete after merge. Rebase on `main` before opening a PR; squash-merge.

## Commits (Conventional Commits)
```
feat(checks): add TCP probe with context timeout
fix(incidents): backdate incident start to first failure
docs(api): document pagination cursor
feat(api)!: rename deviceId to device_id   # breaking
```
Body explains why, not what. Footer: `Refs #12`, `BREAKING CHANGE: ...`.

## PR template (`.github/pull_request_template.md`)
```markdown
## What and why
## Checklist
- [ ] Tests added/updated; `make check` passes
- [ ] OpenAPI / migration updated if applicable
- [ ] Docs / ADR updated if applicable
- [ ] Security review (auth, secrets, agents, network exposure) if applicable
- [ ] Screenshots for UI changes
```

## Releases
Tag `vX.Y.Z` on `main`. Changelog sections: Added, Changed, Deprecated, Removed, Fixed, Security. Pre-releases `v0.5.0-rc.1`. Roadmap versions (v0.1...) map to tags.

## Repo hygiene files
`.gitignore` (build output, `.env`, IDE files), `.editorconfig`, `.gitattributes` (`* text=auto eol=lf`), `CODEOWNERS` (optional), `SECURITY.md` for published repos.

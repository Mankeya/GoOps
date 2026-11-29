## What and why
<!-- The problem, the decision taken and its trade-offs. Link the ADR/issue. -->

## How it was verified
<!-- Mandatory. Commands you ran and what they showed: tests (unit/integration/e2e),
     smoke run (curl/output), lint/contract checks. "CI is green" alone is not verification. -->

## Documentation
<!-- What was documented and where: CHANGELOG line, README, docs/, ADR, runbook, doc comments. -->

## Checklist
- [ ] I reviewed the full diff line by line (`git diff main...`) and every line is intended
- [ ] Tests prove the new behavior (bug fix: a regression test that fails before and passes after)
- [ ] `make check` passes (and `make test-integration` for store/SQL changes)
- [ ] OpenAPI contract / migration updated first if applicable (`make api-check`)
- [ ] `CHANGELOG.md` has a line under [Unreleased] (or the PR is labelled `skip-changelog`)
- [ ] Docs / ADR / runbook updated; every exported Go identifier has a doc comment
- [ ] Security review (auth, secrets, agents, network exposure, containers) if applicable
- [ ] Commits follow Conventional Commits

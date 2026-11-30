# Delivery handoff (.handoff/<topic>.md, git-ignored)

Used when one agent implements a change without committing and another agent (the delivery
agent) commits it and opens the PR. Unlike `docs/handoff.md` (unfinished work), this note
describes a finished change set. It is the PR body draft plus the commit plan.
Only one note may be open at a time: the implementing agent starts the next change after the previous PR
is merged, from an up-to-date `main`, so shared files (`CHANGELOG.md`, indexes, `main.go`) never conflict.

```markdown
# Handoff: <topic> - YYYY-MM-DD
Status: ready for PR | in progress (do not commit)
Author agent: <name>. Branch: `type/short-description`.

## Commits (Conventional Commits, in order)
1. `type(scope): summary` - files: `path/a`, `path/b`
2. ...
Files NOT part of this change (leave alone): `path/x` (or "none").

## What and why
<problem, decision, trade-offs, alternatives rejected; link ADR/issue>

## How it was verified
<exact commands and the result each one showed (exit code, test counts, key output lines)>

## Documentation
<CHANGELOG line added (section), docs/ADR/runbook touched, doc comments>

## Open questions for the owner
<bullets, or "none">
```

Delivery agent:
1. Read the note; check `git status` matches the listed files exactly. Mismatch or
   "in progress": stop and ask, do not commit.
2. Re-run the "How it was verified" commands (at least `make check`); never trust them blindly.
3. Branch, commit as planned, open the PR using the three sections as the PR body.
4. Delete the note once the PR is open. History lives in git and the PR, not here.

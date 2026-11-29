# Security policy

GoOps is a study/portfolio project; there are no supported production releases yet. The latest commit on `main` is the only supported version.

## Reporting a vulnerability

Please do **not** open a public issue. Use GitHub's private vulnerability reporting:
**Security → Report a vulnerability** on this repository.

Include what is affected, steps to reproduce and the impact you expect. You will get an acknowledgement within 7 days. Fixes land on `main` with a `fix(...)` commit and a note in the advisory.

## Scope

The server API (`/api/v1`), database migrations and CI workflows in this repository. The threat model lives in [docs/security/threat-model.md](docs/security/threat-model.md).

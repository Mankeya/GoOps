# 0012. Fix the Windows development toolchain

- Status: Accepted
- Date: 2026-11-28
- Deciders: project owner, agent MiMo

## Context
Development happens on Windows while CI (GitHub Actions) runs on Linux. AGENTS.md mandates `make check`, so `make` must work on the dev machine. The dev machine (measured 2026-11-28): Go 1.27.4 (winget), GNU Make 4.4.1 (ezwinports via winget), Git for Windows (bash), Docker Desktop 29.5.2, WSL2 Ubuntu present but unused, PostgreSQL NOT installed natively.

## Options
1. **Native Windows tools: winget Go + ezwinports make, Git Bash for shell scripts, Postgres only in Docker** - pros: same paths/commands as CI targets, no WSL filesystem overhead, already installed and working; cons: shell scripts must stay POSIX-sh compatible (Git Bash), machine policy restricts where tool binaries can run from (see consequences).
2. Full WSL dev environment - pros: identical to CI; cons: editors/tooling path friction (E:\ drive), two toolchains to maintain, slower file IO on /mnt.
3. Replace make with a cross-platform runner (just, PowerShell scripts) - pros: native Windows; cons: diverges from AGENTS.md/profile command table and CI, rewrites every target twice.

## Decision
Option 1. Keep `make` as the single command surface on all platforms; targets must be POSIX-sh compatible (no bashisms, no Windows-only commands) so `make check` behaves identically in Git Bash and ubuntu-latest CI. Postgres runs only via Docker Compose (no native service). Tool bootstrap is documented in the README: `winget install GoLang.Go ezwinports.make GolangCI.golangci-lint`; other Go-based tools via `go install` pinned by version, unless the machine policy blocks them (see consequences).

## Consequences
- Makefile is written to the lowest common denominator (`sh`); anything needing bash is a separate `*.sh` invoked explicitly.
- Measured on the dev machine: Windows Defender Application Control is enforced (`CodeIntegrityPolicyEnforcementStatus = 2`) and blocks executables running out of `%TEMP%`, which is where Go links cgo test binaries (`-race`). Consequence: `golangci-lint` comes from the winget package `GolangCI.golangci-lint` (the PATH entry for `go\bin` was removed to avoid shadowing); `make test/test-integration` run with `TMP/TEMP` pointing inside the project (`.gotmp`) so test binaries land in an allowed path; `go test`/`go vet` pure-Go builds are unaffected; any new tool must be verified to execute after install.
- WSL remains available for occasional parity checks but is not part of the documented workflow.
- Revisit trigger: a target cannot be made portable (e.g., path-length or service-management limits) - then move that target, not the whole workflow, to WSL or a script.

# Agent binary guidelines (small daemon on remote machines)

Defaults below are recommendations; the project profile decides.

## Build
- `CGO_ENABLED=0` for static, portable binaries. Cross-compile with `GOOS`/`GOARCH` (linux/amd64, linux/arm64, windows/amd64 at least).
- Embed version info: `-ldflags "-s -w -X main.version=$(VERSION)"`. Expose `agent --version`.
- Binary size and memory are features: avoid heavy dependencies; watch `go build` size in CI.

## Import hygiene
The agent must not import server-only packages (database drivers, HTTP routers, admin code). Enforce in CI:
`go list -deps ./cmd/<agent> | grep -E 'pgx|database/sql'` must print nothing (adapt the pattern to your project).

## Runtime
- Runs as a service: systemd unit on Linux; Windows service via `golang.org/x/sys/windows/svc` (decision for the profile). One code path, small platform-specific files named `*_linux.go` / `*_windows.go`.
- Config: file at a per-OS standard path + env overrides; validated at start. No credentials on the command line.
- Connectivity: outbound only; reconnect with exponential backoff + jitter; send a heartbeat; include agent version and id.
- Offline buffer: bounded queue (count and bytes, oldest dropped first), optionally persisted; flush in batches on reconnect.
- Self-protection: cap CPU and memory use; collection intervals have a floor; never block the host (timeouts on every collector).
- Collectors behind an interface (`Collect(ctx) ([]Sample, error)`); one failing collector never stops the others. Platform differences hidden in the implementation; report "unsupported" explicitly instead of zeros.
- Timestamps: send agent-local UTC time and let the server also record receive time.

## Security
Follow `app-security/references/agent-security.md`: enrollment, per-agent credential, no remote exec, signed updates only.

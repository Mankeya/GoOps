# 0021. Run production on a small shared VPS as a native binary under systemd

- Status: Accepted
- Date: 2026-12-10
- Deciders: project owner, agent Claude Code

## Context
The first production host is an Oracle Cloud Always Free VM running Ubuntu, with about 2 GB of RAM (shape to confirm; the Always Free shapes are AMD `E2.1.Micro` with 1 GB, or Ampere `A1` arm64). The same host also runs Caddy (HTTPS and the domain), a private VPN (Headscale or plain WireGuard), Uptime Kuma and optionally RustDesk. Memory is the scarce resource. No domain exists yet and nothing is deployed.
The profile lists Docker and Compose as infrastructure, but only for development so far (ADR 0012). The devops-delivery skill leaves the production environment to an ADR. `goops-server` is one static Go binary that embeds the migrations and the web client (ADR 0003, 0009).
A code review on 2026-12-10 found gaps that matter on any internet-facing host. The web client is served on the API origin, so the API is exposed wherever the web client is:
- Registration stays open until the first user exists (ADR 0007).
- The client IP is the TCP peer, which behind a proxy is the proxy itself, so the per-IP login limit becomes global.
- An empty `GOOPS_ENV` means `development`.
- The pool size is the pgx default (`max(4, CPUs)`).
- `migrate` runs under the 5 s API statement timeout.
- Nothing ensures migrations ran before `serve`.

The ADR 0014 targets (1,000 devices, 3,000 checks on a 4 vCPU / 8 GB host) are not the goal of this host.

## Options
1. **Native binary under systemd; PostgreSQL 17 native from apt (PGDG); Caddy in front; GoOps reachable only over the VPN.** Pros: no container runtime for GoOps; one PostgreSQL shared with nothing else heavy; the binary already holds everything it serves. Cons: the release artifact is a binary plus a unit file, not an image; host setup is documented in a runbook instead of a compose file.
2. Docker Compose with GoOps and PostgreSQL containers. Pros: the same tool as development; the image would be reusable. Cons: the daemon and per-container overhead on a 2 GB host shared with four other services; Docker-published ports bypass the host firewall (UFW and iptables), a known source of exposed databases.
3. Defer: run only on the development machine. Cons: no real environment to test the v0.4 desktop client, the VPN probes or retention against.

## Decision
Option 1, because RAM is the constraint and GoOps needs nothing a container adds here.
- **Process:** `goops-server` runs as an unprivileged `goops` user under systemd (`NoNewPrivileges`, `ProtectSystem=strict`, `MemoryMax`, `GOMEMLIMIT`, `Restart=on-failure`). `goops-server migrate` runs as `ExecStartPre`.
- **Configuration:** comes from a root-owned `/etc/goops/goops.env` with mode `0600`.
- **Exposure:** GoOps listens on `127.0.0.1`. Caddy terminates TLS and serves GoOps only to the VPN address range, not to the public internet. The probes reach private sites through the same VPN (subnet routes).
- **PostgreSQL:** listens on localhost only, sized for the host (`shared_buffers` 128 MB, low `max_connections`), with GoOps as its own database and role. A daily `pg_dump` is copied off the host.
- **Host firewall:** only the ports of Caddy, the VPN and SSH are open, in both the Oracle security list and the host iptables.
- **Runtime:** `GOOPS_ENGINE_WORKERS=16`; metrics off unless scraped.

Docker Compose stays the development setup (ADR 0012).

## Consequences
- **Follow-up before the first deploy (implementation PRs):**
  - require `GOOPS_ENV` to be set;
  - make the pool size explicit and configurable;
  - run migrations without the API statement timeout;
  - add trusted proxies for the client IP;
  - add a release build for `linux/arm64` and `linux/amd64` with the web client embedded;
  - write a runbook `docs/runbooks/deploy-vps.md` with the unit file, the env file, the Caddy site, the firewall steps, the backup and a tested restore.
- **The first admin** is registered over the VPN or an SSH tunnel before the Caddy site is enabled. A bootstrap that does not depend on that ordering is a separate change.
- **The dev compose file** publishes PostgreSQL on all interfaces; it moves to `127.0.0.1`.
- **Capacity on this host** is not the ADR 0014 target; retention stays as in ADR 0008 until disk or memory measurements say otherwise.
- **Uptime Kuma on the same host** cannot report an outage of the host itself; an external check is a later addition.
- **Revisit when:**
  - the host has to serve users outside the VPN;
  - memory measured under load leaves less than 20 % free;
  - a second host or a container registry becomes available.

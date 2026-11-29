# Examples (GoOps) - replace this file in other projects

- Compose services (dev): `db` (PostgreSQL), `server` (API + engine + gateway in one binary), `web` (static Flutter web via small web server or reverse proxy). Agent runs on monitored hosts, not in this stack (a sample agent container may exist for demos).
- ICMP: `server` service gets `NET_RAW` or the `ping_group_range` sysctl; everything else drops all capabilities.
- CI components: Go (server + agent), Flutter (web, desktop, Android builds on release only), API contract check.
- Releases: agent binaries for linux/windows (amd64/arm64) + checksums; server image on GHCR; desktop installers per OS; Android APK/AAB; web bundle. Roadmap v0.1-v1.0 map to tags.
- Commit scopes: `devices`, `checks`, `engine`, `incidents`, `agents`, `auth`, `sla`, `api`, `client`, `deploy`, `docs`.

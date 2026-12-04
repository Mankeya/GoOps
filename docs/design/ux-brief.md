# UX brief: GoOps web client (v0.3)

Input: the owner's reference mock-up `docs/design/goops-ui-reference.html` (v2) and the design checkpoint of 2026-12-03/04. Visual tokens: [tokens.md](tokens.md). Screen specs: [screens/](screens/). Stack: [ADR 0009](../decisions/0009-flutter-stack.md).

## Users and top tasks

**Admin** (network/system operator who set GoOps up; read + write):
1. See at a glance whether anything is down and where (overview).
2. Find a device and check its state, checks, latency and recent changes (devices, device).
3. Add a device to a network, or remove one (devices).
4. Trust the data: know whether the probe is running and ICMP works (monitoring).

**User** (read only): tasks 1, 2 and 4. Write actions are hidden, and the account menu shows "Read only".

## Information architecture

Sidebar groups, in this order. Labels are the glossary terms of `docs/project-profile.md`.

| Group | Item | Route | Task | v0.3 |
|---|---|---|---|---|
| Workspace | Overview | `/` | 1 | built |
| Workspace | Devices | `/devices` (`?network=`, `?status=`), `/devices/:id` | 2, 3 | built |
| Workspace | Networks | `/networks` | 1 | built |
| Workspace | Agents | `/agents` | - | planned page (v0.5) |
| Operations | Monitoring | `/monitoring` | 4 | built |
| Operations | Incidents | `/incidents` | - | planned page (v0.7) |
| Operations | Topology | `/topology` | - | planned page (v0.7) |
| Operations | Reports | `/reports` | - | planned page (v1.0) |
| (sidebar footer) | Settings | `/settings` | - | planned page |
| (sidebar footer) | Design tokens | `/design` | - | token sheet for review |

Eight items in the two groups is one more than the ux-design limit of 7: the four planned pages (Agents, Incidents, Topology, Reports) are kept so the roadmap is visible and each says when it arrives and where the data already lives. They are removed or filled as their versions land.

Drill-down: Overview -> Devices (filtered by network or status) -> Device. Every state worth sharing is a URL (path strategy, deep links served by `goops-server`). A signed-out visit to any URL goes to `/login?from=<url>` and returns there after sign-in.

## Flows

- **Is anything down?** Open GoOps -> Overview shows KPIs and "Needs attention" (offline first, then unknown, most recently changed first) -> click a row -> Device. Healthy state is quiet: "Every device with checks is up."
- **Check a device.** Devices -> type in search (`/` focuses it) or filter by network/status -> click the row -> Device: status, checks, latency (1h / 24h / 7d), recent changes. Back via breadcrumb.
- **Add a device (admin).** Overview or Devices -> "Add device" -> dialog: host (IP or DNS name) + network -> "Add device" -> toast, the list refreshes. Validation errors from the API (problem+json) are shown on the field, input is kept. Checks are added through the API in v0.3 (the device page says so).
- **Remove a device (admin).** Row menu -> "Remove device…" -> dialog names the device and the consequence ("Its checks stop and its results and state history are deleted. This cannot be undone.") -> "Remove device".
- **Server unreachable.** After 3 failed polls in a row a warning banner says "Cannot reach the GoOps server; retrying every 10 s. Showing data from HH:MM." and the last data stays on screen.

## Cross-cutting behavior

- **Updates:** polling every 10 s (ADR 0009), paused while the tab is hidden, immediate refresh on return. The top bar shows "Updated N s ago"; the Monitoring item shows a count of offline devices; Alt+R or the refresh button refreshes now.
- **Session:** cookies only; a 401 triggers one shared refresh and one retry; a failed refresh returns to `/login`.
- **Errors:** problem+json `detail` is shown in plain words with a retry; never a raw exception.
- **Responsive:** expanded (≥ 840) sidebar; compact and medium use a top bar with a menu button opening the same navigation as a drawer. Tables drop low-priority columns by size class (each spec lists them).
- **Accessibility:** WCAG 2.2 AA targets, visible focus ring, keyboard path for every action, tooltips and semantics labels on icon buttons, status = icon + text, text scale to 200 %, reduced motion turns every animation off.
- **Theme:** light and dark, toggled in the sidebar footer, default from the system setting.

## Out of scope for v0.3

Check create/edit forms, network create form, user management, alerts and incidents, WebSocket push, desktop and Android builds (v0.4).

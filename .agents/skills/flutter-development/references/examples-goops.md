# Examples (GoOps) - replace this file in other projects

- One Flutter codebase for Web, Windows, Linux and Android (iOS later). Features: `dashboard`, `devices`, `incidents`, `topology`, `alerts`, `reports`, `settings`, `auth`.
- Open decisions needing ADRs: state management, chart library, topology rendering (custom painter + `InteractiveViewer` vs a graph package), router, token storage per platform, generated-client generator.
- Dashboard: device list reads `/devices` + live `device.status_changed`; chart points come from `resolution`-parameterized endpoints; stale banner when realtime is down.
- Topology: layout computed in a pure Dart function in `domain/` (unit-testable), painted by a `CustomPainter`; pan/zoom via `InteractiveViewer`; hit-testing for nodes.
- Web specifics: path URLs for deep links (`/devices/123`), no `dart:io`; Desktop: minimum window 900x600, keyboard shortcuts for search and refresh.

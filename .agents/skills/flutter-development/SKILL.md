---
name: flutter-development
description: "Use for any Flutter or Dart code: app structure, state management, theming from design tokens, responsive and adaptive layouts, routing, API clients, WebSocket/realtime updates, charts, custom painting (graphs, topology), platform-specific behavior for web, desktop and Android, performance, accessibility, Dart style and analysis rules, and widget/integration tests. Use whenever the task creates or edits .dart files or pubspec.yaml, even for small changes."
---

# Flutter and Dart development

Implements UX and UI specs faithfully. **Gate:** before writing a screen, the UX spec (`docs/design/screens/`) and tokens (`docs/design/tokens.md`) must exist. If they do not, stop and run ux-design / ui-design first. Libraries marked "open" in the profile are not chosen yet; propose an ADR.

## 1. Structure (feature-first)
```
lib/
  main.dart, app.dart
  core/            # theme, router, network, errors, platform, l10n
  design_system/   # tokens, themed primitives and components (no business logic)
  features/<feature>/{data,domain,presentation}
  api/             # generated from OpenAPI; never edited by hand
```
- Dependency direction: `presentation -> domain <- data`. A feature never imports another feature's internals; share via `core/` or `design_system/`.
- File names `snake_case.dart`; one public widget/class per file when it exceeds ~150 lines; widget files end in `_screen`, `_view`, `_tile` etc. consistently. Details: `references/structure.md`.

## 2. State management
- One approach for the whole app, chosen by ADR (profile marks it open until then). Business logic lives outside widgets; widgets render state and send intents.
- State objects are immutable. No shared mutable singletons, no `setState` for state used by more than one widget, no logic in `build`.
- Async state models loading / data / error explicitly (no nullable-plus-bool combos).

## 3. Theme and tokens
- Build `ThemeData` from the tokens; custom tokens (status colors, spacing, radii, density) via `ThemeExtension`. Material 3 is the base, but components are restyled so the app is not stock.
- **Forbidden in `features/`:** literal `Color(0x...)`, `Colors.*`, literal font sizes, literal spacing numbers. Check: `grep -rnE "Color\(0x|Colors\.|fontSize:" lib/features` must print nothing.
- Fonts bundled as assets (declared in `pubspec.yaml`); tabular figures for numeric text via `FontFeature.tabularFigures()`.

## 4. Responsive and adaptive
- Breakpoints from tokens (compact < 600, medium 600-839, expanded >= 840) in one helper (`references/responsive.md`). Adaptive navigation: bottom bar / rail / sidebar.
- Use `LayoutBuilder` or `MediaQuery.sizeOf`, not platform checks, for layout. Use `kIsWeb` / `defaultTargetPlatform` only for behavior. No `dart:io` imports in code compiled for web (use conditional imports or a platform interface).
- Max content width on large screens; tables switch to cards on compact.
- Desktop/web: full keyboard support (`Shortcuts`/`Actions`, `FocusTraversalGroup`), hover states, visible focus. Mobile: touch targets >= 48 dp.

## 5. Networking and realtime
- Client generated from the OpenAPI contract (generator is an open decision). Repositories wrap the client and map DTO -> domain models. Map problem+json errors to typed failures.
- Auth interceptor handles token refresh with a single in-flight refresh (no stampede). All requests have timeouts. No `dynamic` in public APIs.
- WebSocket via `web_socket_channel` (works on web and IO): reconnect with backoff + jitter, resync through REST after reconnect, expose connection status to the UI, batch UI updates (>= 250 ms), cancel subscriptions on dispose. Sketch: `references/realtime.md`.

## 6. Performance
- `const` constructors wherever possible; `ListView.builder`/slivers for lists; narrow rebuild scope (select the field you need).
- Downsample before drawing charts (server resolution parameter + client cap ~1-2k points on screen); wrap charts in `RepaintBoundary`; avoid `Opacity`/clip layers in list items.
- Heavy computation (graph layout, parsing big payloads) off the UI thread (`compute` / isolates) or precomputed.
- Profile in profile mode with DevTools before optimizing; keep a frame budget in mind (16 ms at 60 Hz).
- Chart and graph libraries are open decisions; check license and web/desktop support before proposing one.

## 7. Dart style and analysis
- Effective Dart; `dart format`; `analysis_options.yaml` with `flutter_lints` plus `strict-casts`, `strict-inference`, `strict-raw-types`. Zero analyzer warnings.
- Null safety honest: no `!` without a comment or a preceding check; prefer pattern matching, sealed classes and records (Dart 3) for modelled results.
- Avoid code generation except for the OpenAPI client and what the chosen state library requires (ADR). Decide per profile whether generated files are committed.
- Public APIs documented with `///`; no commented-out code; no `print` (use a logger).

## 8. Accessibility
`Semantics` labels for non-text elements, `Tooltip` for icon buttons, status shown as icon + text, text scale up to 200% without overflow, contrast from tokens, reduced motion honored (`MediaQuery.disableAnimations`).

## 9. Platform notes
Web: URL routing with deep links (e.g. `go_router`, an official flutter.dev package; confirm via ADR), path URL strategy, watch bundle size, no `dart:io`. Desktop: minimum window size, window management plugin (open decision), mouse/keyboard first. Android: back-navigation behavior, minimal permissions; push notifications are future (ADR). Keep notification and secure-storage access behind interfaces so adding iOS later is cheap.

## 10. Tests and commands
`flutter analyze`, `dart format --set-exit-if-changed .`, `flutter test`, `flutter test integration_test` for flows. Rules in software-testing and `references/structure.md`.

## Quality criteria (verifiable)
- [ ] Spec and tokens existed before the screen; the screen matches the spec's states (all six).
- [ ] Token grep (section 3) is empty; analyzer clean; format clean.
- [ ] Screen works at 360, 768 and 1280 px widths and at 200% text scale.
- [ ] No business logic in widgets; repositories are faked in widget tests.
- [ ] Realtime: disconnect and reconnect tested; stale indicator shown.

## References
- `references/structure.md`, `references/responsive.md`, `references/realtime.md`, `references/examples-goops.md`.
- Docs: https://docs.flutter.dev/ - https://docs.flutter.dev/ui/adaptive-responsive - https://dart.dev/effective-dart - https://docs.flutter.dev/perf - https://docs.flutter.dev/testing/overview - https://pub.dev/packages/web_socket_channel

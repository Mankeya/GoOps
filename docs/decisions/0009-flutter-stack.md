# 0009. Flutter client stack: Riverpod, go_router, fl_chart, generated API client, web served by goops-server

- Status: Accepted
- Date: 2026-12-03 (amended 2026-12-04 by the scaffold PR, see Amendments)
- Deciders: project owner (chose state management, hosting, client generation and update model on 2026-12-03), agent Claude Code

## Context
v0.3 is the Flutter Web dashboard (roadmap); v0.4 brings the same code to Desktop and Android. The profile lists as OPEN, needed by v0.3: state management, router and chart library (topology rendering is v0.7 and stays OPEN). ADR 0006 keeps the Dart client hand-written "until ADR 0009". ADR 0007 puts both tokens in `httpOnly` `SameSite=Strict` cookies, so the web app must run on the same origin as the API or open CORS with credentials. The API has no WebSocket yet (`/ws` is planned in the profile).

Versions and licenses were checked on pub.dev and the Flutter release feed on 2026-12-03.

## Options
State management (one approach for the whole app, flutter-development §2):
1. **Riverpod** (`flutter_riverpod`, MIT). Pros: async state as `AsyncValue` (loading/data/error) out of the box, providers overridable in tests without mocks, no code generation needed. Cons: provider lifetimes must be understood (autoDispose, family).
2. Bloc (`flutter_bloc`, MIT). Pros: explicit events and states, very predictable. Cons: more boilerplate per screen for a read-heavy dashboard.

Web hosting and origin:
- (a) **`goops-server` serves the web build** on the API origin. Pros: no CORS, cookies work as ADR 0007 designed them, one artifact to deploy. Cons: the Go binary embeds the web bundle (a few MB).
- (b) Static container (nginx/Caddy) proxying `/api` to Go: same origin too, one more component to operate and harden.
- (c) Separate origin with CORS and credentials: more configuration and attack surface, fights `SameSite=Strict`; rejected.

API client:
- (i) **Generated from `api/openapi.yaml`**, with a "regen produces no diff" check, so the contract, the Go server (ADR 0006) and the Dart client cannot drift.
- (ii) Hand-written client with contract tests: readable, but drift is caught only by tests.

Generators for (i): `openapi-generator` (Java, `dart`/`dart-dio`) was already judged heavy with poor Dart output in ADR 0006; `swagger_parser` (pure Dart, MIT) generates `dio` + `retrofit` clients and `json_serializable` models from OpenAPI 3.0 and runs with `dart run`, no Java.

Status updates in v0.3:
- **Polling** the REST API: works with the current API, simple to make correct, cost bounded by the poll interval.
- WebSocket push: needs an event contract, WebSocket authentication and reconnect logic before the first dashboard.

## Decision
Riverpod, (a), (i) with `swagger_parser`, polling. Router `go_router`, charts `fl_chart`.

- **Toolchain.** Flutter stable 3.50.1 (Dart 3.14), pinned in `client/pubspec.yaml` (`environment`), in CI and in the dev setup docs; upgrades are deliberate PRs. Lints: `flutter_lints` plus `strict-casts`, `strict-inference`, `strict-raw-types`; zero analyzer warnings.
- **Dependencies** (versions at the time of writing; exact pins in `pubspec.lock`, which is committed):
  | Package | Version | License | Why |
  |---|---|---|---|
  | `flutter_riverpod` | 3.5.x | MIT | state management; no `riverpod_generator` |
  | `go_router` | 18.x | BSD-3-Clause (flutter.dev) | URL routing with deep links and path URL strategy, auth redirect |
  | `fl_chart` | 1.3.x | MIT | latency/loss/availability line and bar charts; gaps drawn as gaps |
  | `dio` | 5.x | MIT | HTTP client the generated code uses; interceptors for auth refresh and timeouts |
  | `lucide_icons_flutter` | 4.0.x | MIT (icons ISC) | the one icon set of the design tokens (outline, one stroke weight) |
  | `material_ui` | 1.x | BSD-3-Clause (flutter.dev) | the Material library as a package (Flutter 3.50 moved it out of the SDK import); base widgets, restyled from tokens |
  | `swagger_parser` | 2.4.x | MIT | dev only: client generation (plain Dart + `dio`, no `build_runner`) |
  | `flutter_lints` | 6.x | BSD-3-Clause | dev only: lints |
  Any other dependency needs its own ADR entry (AGENTS.md).
- **Layout** (ADR 0002, flutter-development §1): `client/` is one Flutter app with `lib/{core,design_system,features,api}`; `lib/api/` holds the generated client and is never edited by hand. Features in v0.3: `auth`, `overview`, `devices` (device detail with checks and history).
- **Client generation.** `make client-gen` runs `swagger_parser` on `api/openapi.yaml` (`http_client: dio`, `serializer: plain`: hand-readable DTOs with `fromJson`/`toJson` and `dio` methods, no `retrofit`, `json_serializable` or `build_runner`); generated files are committed (CI and reviewers see them; the app builds without the generators). `make client-check` fails when regeneration changes anything, as `make api-check` does for Go. Repositories in `features/*/data` wrap the generated client and map DTOs to domain models and problem+json errors to typed failures; widgets never see DTOs. Gate: the scaffold PR must show that the generator handles the real contract (string enums, `nullable` fields, `allOf` wrappers around enum refs, `date-time` fields, problem+json errors). If it does not, this ADR is revised before screens are built.
- **Web hosting.** `flutter build web --release --no-web-resources-cdn` (CanvasKit and fonts are served by us, never fetched from a CDN). `goops-server` serves the bundle on the API origin:
  - `/api/*`, `/healthz`, `/readyz` keep their handlers and their headers; every other `GET` serves a file from the bundle, or `index.html` for unknown paths (deep links).
  - The bundle is embedded in the binary with `go:embed` from a fixed directory filled by the build; a binary built without it serves a short page saying the web client is not included. `GOOPS_WEB_DIR` (development) serves a directory from disk instead.
  - Web responses get their own headers: a CSP that allows only `'self'` plus `'wasm-unsafe-eval'` for CanvasKit, `frame-ancestors 'none'`, `nosniff`, `Referrer-Policy: no-referrer`; `index.html` is `no-cache`, hashed assets may be cached. The API keeps `default-src 'none'` and `no-store`.
  - Development: `flutter run -d web-server` with the Flutter dev server proxying `/api` to `127.0.0.1:8080` if the pinned Flutter supports it (checked in the scaffold PR); otherwise `flutter build web` + `GOOPS_WEB_DIR`. CORS stays closed in every mode.
- **Auth in the web client.** Cookies only: nothing stored in `localStorage`, `sessionStorage` or IndexedDB. A `dio` interceptor turns a 401 into one shared `/auth/refresh` call (single in-flight refresh) and retries once; a failed refresh routes to login. Desktop and Android token storage is v0.4 (revisit trigger).
- **Updates.** Polling: the overview and device list every 10 s (the minimum check interval), a device detail every 10 s; polling pauses while the tab or window is hidden and resumes with an immediate refresh. The UI shows "updated N s ago"; after 3 failed polls in a row it shows a stale banner and keeps the last data (ux-design §4). Charts load history on range change, not on every poll.
- **Charts.** History comes from `/results` (up to 48 h, raw) and `/rollups` (hourly, up to 31 days); the client caps points on screen (~1-2k) and draws missing intervals and engine gaps as gaps.
- **Tests.** Unit tests for domain logic, widget tests with providers overridden by fakes (no mocking library), golden tests only for the design-system primitives; `make client-check` = `dart format --set-exit-if-changed`, `flutter analyze`, `flutter test`, the regen check.
- **CI.** One new job, `client`, runs `make client-check` and `flutter build web` with the pinned Flutter. Adding it as a required check is the owner's change (AGENTS.md); the CI runbook is updated with it.

## Consequences
- The profile moves state management, router and chart library to Decided; topology rendering stays OPEN (v0.7). ADR 0006's "Dart client hand-written" no longer applies; the Go side of 0006 is unchanged.
- Developers need the Flutter SDK (Windows: official zip of 3.50.1 or `fvm`; documented with the dev toolchain of ADR 0012). Go-only work does not need it: the embedded bundle is optional.
- Release builds of `goops-server` must run `flutter build web` first; the Dockerfile/CI build order is set in the scaffold PR.
- Screens still need the UX brief, screen specs and final tokens in `docs/design/` (hard rule); the design checkpoint with the owner happens before any screen code.
- No new server endpoint is needed for the first screens; a summary endpoint for the overview may be proposed later if counting from `/devices` gets too heavy.
- Revisit triggers: WebSocket push (incidents and alerts, v0.7), desktop/Android auth storage (v0.4), the generator failing the gate or lagging the contract, bundle size or CanvasKit startup unacceptable on the web.

## Amendments
- **2026-12-04, scaffold PR (owner-approved stack, details found while building).**
  - Generator output: `swagger_parser` 2.4.0 with `serializer: plain` and `http_client: dio` generates plain Dart models and `dio` clients without code generation at build time, so `retrofit`, `retrofit_generator`, `json_annotation`, `json_serializable` and `build_runner` are not used. Fewer dependencies, and `make client-check` runs `dart run swagger_parser --check` instead of a regen diff. The gate passed: string enums, `nullable` fields, `date-time` and problem+json errors work against the real contract.
  - Contract fix the gate surfaced: a nullable `allOf` wrapper around an enum `$ref` needs `type: string` beside it (OpenAPI 3.0.3), otherwise the generated model rejects `reason: null`. `api/openapi.yaml` adds it to `CheckState.reason`, `CheckState.lastOutcome`, `CheckResult.reason` and `CheckTransition.reason` (no wire change; the Go types are unchanged apart from the regenerated file). `CheckCreate.echoes` loses its schema `default: 3` (the server still defaults to 3) so generated clients do not send `echoes` for tcp and http checks, which the server rejects.
  - New dependencies: `lucide_icons_flutter` (the icon set of the owner's design reference, `docs/design/goops-ui-reference.html`) and `material_ui` (Flutter 3.50.1 imports Material from this package). Fonts Inter and JetBrains Mono (SIL OFL 1.1) are bundled as assets, never fetched.
  - Web build: `make web` runs `flutter build web --release --no-web-resources-cdn --csp --web-content-hash --no-source-maps` and copies the CanvasKit build into `internal/platform/webui/dist` (git-ignored except `.keep`); `--csp` keeps the CSP free of `unsafe-eval`, content hashes let hashed assets be cached as immutable. The web CSP also needs `style-src 'unsafe-inline'` (the engine injects inline styles) and `worker-src 'self' blob:`.
  - Development: no `flutter run` dev-server proxy is set up; the client runs on the API origin through `make web` + `make run`, or `flutter build web` + `GOOPS_WEB_DIR=client/build/web` (no rebuild of the server). CORS stays closed.
  - Theme preference is kept for the session only (nothing stored in the browser), default from the platform.

---
name: software-testing
description: "Use whenever writing, running, reviewing or planning tests: unit, integration, contract, widget, golden, end-to-end and load tests, test data and fakes, testing concurrent or time-dependent code, testing network code without a real network, coverage policy, and the definition of done for a change. Use it with any code change, for bug fixes (regression tests), and when tests are flaky, slow or failing."
---

# Software testing

Tests are part of every change. Choose the cheapest test that proves the behavior; keep the suite fast and deterministic.

## 1. Test pyramid and where each goes
| Level | Scope | Speed | Tooling (typical) |
|---|---|---|---|
| Unit | pure logic, services with fake stores, state machines | ms | Go `testing`; Dart `test` |
| Integration | store + real PostgreSQL, HTTP handlers + real router | seconds | build tag `integration`, container DB |
| Contract | server responses and client models vs OpenAPI | seconds | spec validator, regenerated client compiles |
| Widget / golden | Flutter screens with fake repositories, design-system components | seconds | `flutter_test` |
| E2E | few critical journeys across client + server + DB | minutes | integration_test / compose stack |
Most tests are unit; E2E stays under ~10 journeys.

## 2. Rules for every test
- Tests assert **behavior**, not implementation. One reason to fail per test; name says what and when (`TestState_DownAfterThreeFailures`).
- Deterministic: no real time, no sleeps, no randomness without a fixed seed, no dependence on test order, no external internet. Use injected clocks and fake probers.
- Isolated: each test creates its own data; parallel-safe by default.
- Fakes over mocks: write small in-memory implementations of the interfaces; use mocking libraries only for hard-to-fake boundaries.
- A bug fix includes a test that fails before and passes after.
- Do not test generated code or third-party libraries.
- Failure output must be readable: include input and expected/actual.

## 3. Go
- Table-driven tests with `t.Run`; `t.Parallel()` where safe; `t.Helper()` in helpers; `t.Cleanup` for teardown; `t.TempDir()` for files.
- Always `go test -race ./...` in CI; `-shuffle=on` to catch order dependence; `-count=1` when caching hides a problem.
- Network code against local listeners (`net.Listen("tcp", "127.0.0.1:0")`) and `httptest.Server`; no real hosts.
- Concurrency/time: inject a clock; assert with channels and bounded waits (`select` with timeout), never `time.Sleep`.
- Integration tests tagged `//go:build integration`, use a real PostgreSQL started by the test harness or compose, apply migrations, and clean state per test.
- Patterns and snippets: `references/go-testing.md`.

## 4. Flutter and Dart
- Domain logic: plain `test`. Screens: widget tests with fake repositories, `pumpWidget` inside the app theme; avoid `pumpAndSettle` with infinite animations (use bounded `pump`).
- Design-system components get golden tests with bundled test fonts so images are stable across machines.
- Integration tests for: login, create item, see live update, error state. Run on at least one desktop/web target in CI.
- Test responsive layouts at the three window classes and text scale 2.0. Details: `references/flutter-testing.md`.

## 5. Contract and API tests
Validate real responses against the OpenAPI schemas in tests; keep spec examples as fixtures. `make api-check` fails if the generated client differs from the spec. Authorization matrix test: for every endpoint x role, assert allowed/denied (security gate in app-security).

## 6. Coverage policy
Coverage is a signal, not the goal. Require a floor on domain/service packages (default >= 80 %), not a global number. New code in a PR should be covered by tests that assert behavior. Untested branches need a reason.

## 7. Performance smoke
Benchmarks (`go test -bench`) for hot paths (state evaluation, ingest batching). A simple load test for the scheduler and ingest path before releases (N checks at target interval, memory flat, queue bounded).

## 8. Definition of done per change
| Change | Must include |
|---|---|
| New endpoint | spec updated, handler + service tests, authz tests, contract test |
| Migration | applies on empty and previous schema, store integration test |
| Domain logic | table-driven unit tests incl. edge cases |
| Screen | spec states covered by widget tests, responsive checks |
| Bug fix | regression test |
| Refactor | existing tests unchanged and green |

## Quality criteria (verifiable)
- [ ] `make check` green locally; fast suite finishes in well under a minute (target < 30 s).
- [ ] No `Sleep` in tests (`grep -rn "time.Sleep" --include=*_test.go` is empty or justified).
- [ ] Race detector clean; no flaky tests (rerun 3x with `-count=3`).
- [ ] Every new public behavior has at least one failing-first test.

## References
- `references/go-testing.md`, `references/flutter-testing.md`, `references/examples-goops.md`.
- Docs: https://go.dev/doc/tutorial/add-a-test - https://pkg.go.dev/testing - https://pkg.go.dev/net/http/httptest - https://docs.flutter.dev/testing/overview - https://docs.flutter.dev/cookbook/testing/widget/introduction

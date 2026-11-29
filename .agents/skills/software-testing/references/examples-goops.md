# Examples (GoOps) - replace this file in other projects

- State machine: table-driven tests for the 8 cases in `network-monitoring/references/state-machine.md`, using `FakeClock` and a scripted sequence of results.
- Probes: TCP/HTTP against local listeners and `httptest.Server`; ICMP behind an interface with a fake in unit tests, plus a manual or privileged-CI smoke test.
- Scheduler: fake clock + fake prober; assert no overlapping runs per check, bounded queue under load, clean shutdown (no goroutine leak).
- Store: integration tests against PostgreSQL for `check_results` partition insert, retention drop, availability query on known intervals (including open incidents and window clipping).
- E2E journey: start compose stack with a fake TCP target -> login -> add device -> see `up` -> stop the target -> incident appears in the UI within N seconds -> restart -> incident resolves.
- Authz matrix: roles `admin`, `operator`, `viewer` x endpoints.

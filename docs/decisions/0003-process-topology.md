# 0003. Keep API, Monitor Engine and Agent Gateway in one process

- Status: Accepted
- Date: 2026-11-28
- Deciders: project owner, agent MiMo

## Context
The brief lists six conceptual components (Client, API, Monitor Engine, Database, Agent Gateway, Agent) but also forbids premature microservices: "prefer a modular backend, separate processes only with justification". The profile's OPEN table did not list this decision, so it must be settled before the layout (ADR 0002) is built.

## Options
1. **One binary `goops-server`**, API + engine + gateway as internal modules in one process - pros: simplest deploy/ops/test, in-process calls, matches "modular monolith"; cons: one failure domain, engine load shares the API process.
2. Three binaries (`goops-server`, `goops-engine`, `goops-gateway`) sharing `internal/` - pros: independent scaling/restart, gateway could sit on a public interface; cons: three deployables, IPC or DB-queue coordination, more CI/Dockerfiles, premature.
3. One binary with `--role=all|api|engine|gateway` flag - pros: split path without new build targets; cons: lifecycle/config complexity now for a benefit nobody needs yet.

## Decision
Option 1 for the whole roadmap until a measured need appears. Modules communicate through in-process interfaces and, where useful, an in-process event bus; data flows through their own tables. The Agent Gateway is an HTTP surface (`/agent/v1`) of the same binary, structurally separated in `internal/agents/`. Revisit trigger: a documented incident or benchmark showing API/engine contention, or the need to expose the gateway on a separate host.

## Consequences
- Single Docker image, single `make up`, one health endpoint set (`/healthz`, `/readyz`).
- Splitting later is an ADR that mostly moves `main` wiring; module code must therefore never import `cmd/` or reach across modules into another's tables.
- The conceptual six components remain documented as logical components in `docs/architecture/overview.md`.

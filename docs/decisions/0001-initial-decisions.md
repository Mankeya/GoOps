# 0001. Record initial decisions from the owner brief

- Status: Accepted
- Date: 2026-11-28
- Deciders: project owner

## Context
GoOps starts as a portfolio/study project. The owner defined stack, architecture style and roadmap in the initial brief. Agents need these recorded as decided facts so they do not re-decide or invent alternatives.

## Options
1. Keep decisions only in the brief (not versioned with the code).
2. Record them as an ADR and mirror them in `docs/project-profile.md`.
3. Defer recording until code exists.

## Decision
Option 2. The "Decided" table in `docs/project-profile.md` is the authoritative list: Flutter/Dart client for Web, Desktop and Android; Go backend (REST + WebSocket) as a modular monolith; Go agents; PostgreSQL; Docker, Compose and GitHub Actions; agentless and agent-based monitoring coexisting. Redis, Kubernetes and microservices require a separate ADR with technical justification.

## Consequences
- Agents treat every technology outside that table as OPEN.
- Changing any decided item requires a new ADR that supersedes this one.
- Open questions are tracked in the profile's OPEN table and resolved by ADRs 0002+.

# Examples (GoOps) - replace this file in other projects

- README: tagline "Unified network monitoring for multi-site infrastructure"; demo GIF of the dashboard; feature table mapped to roadmap v0.1-v1.0; architecture diagram of Client, API, Monitor Engine, Agent Gateway, Agent and PostgreSQL.
- Design decisions section: why a modular monolith, why Go for server and agent, why Flutter for all platforms, why agentless + agent-based coexist; each links to an ADR.
- Limitations: no auto-discovery, no SNMP, iOS not supported yet (until they change).
- Runbooks: deploy with compose, backup/restore PostgreSQL, enroll and revoke an agent, rotate server secrets.
- Diagrams: C4 context, container, sequence for "check run -> state change -> incident -> notification".

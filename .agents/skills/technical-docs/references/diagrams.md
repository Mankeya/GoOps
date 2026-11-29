# Mermaid snippets

## C4 context (flowchart style)
```mermaid
flowchart LR
  user([Operator]) -->|uses| client[Client app]
  client -->|REST + WebSocket| api[Server]
  agent[Remote agent] -->|metrics, heartbeat| api
  api --> db[(PostgreSQL)]
  api -->|probes| targets[(Monitored devices)]
```

## Container view with module boundaries
```mermaid
flowchart TB
  subgraph Server
    http[HTTP + WS transport] --> svc[Services]
    svc --> store[Stores]
    engine[Scheduler + workers] --> svc
  end
  store --> db[(PostgreSQL)]
```

## Sequence for a key flow
```mermaid
sequenceDiagram
  participant S as Scheduler
  participant P as Prober
  participant E as State evaluator
  participant DB as Database
  S->>P: run check (timeout)
  P-->>S: result
  S->>E: result
  E->>DB: update state / open incident
```
Keep node labels in glossary terms. One diagram per idea; link to the code module paths in the surrounding text.

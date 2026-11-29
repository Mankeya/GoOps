# Examples (GoOps) - replace this file in other projects

- Surfaces: client API `/api/v1/*` (Flutter app, JWT or session per profile), agent API `/agent/v1/*` (enrollment, heartbeat, metrics ingest; separate auth), realtime `/ws`.
- Resources: `devices`, `devices/{id}/checks`, `checks/{id}/results`, `incidents`, `agents`, `groups`, `sla/reports`.
- Time-series: `GET /api/v1/checks/{id}/results?from=...&to=...&resolution=5m` returns `{ points: [{ ts, latencyMs, lossPct, status }] }`, never raw rows.
- Events: `device.status_changed`, `incident.opened`, `incident.resolved`, `check.result` (sampled). After reconnect the client refetches `/devices` and `/incidents?status=open`.
- Agent metrics ingest is batch: `POST /agent/v1/metrics` with up to N samples and the agent's own timestamps; server rejects batches over the size limit with 413.

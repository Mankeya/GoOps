# Examples (GoOps) - replace this file in other projects

- Core tables (proposal): `users`, `roles`, `groups`, `devices` (`ip inet`, `hostname text`, `type`, `os`, `group_id`, `monitoring_mode`), `agents`, `checks`, `check_results` (partitioned), `check_state`, `incidents`, `alert_rules`, `audit_log`, `sla_rollups`.
- `devices.ip` uses `inet`; sub-network membership queries use `ip <<= subnet_cidr` with a GiST/inet index when needed.
- Agent metrics (CPU, RAM, disk) go to a separate narrow `metric_samples` table `(series_id, ts, value)` partitioned the same way; series catalog in `metric_series`.
- SLA reports read `incidents` intervals clipped to the report window; coverage % comes from `check_state` + engine uptime records.
- Open (needs ADR): migration tool, TimescaleDB, retention periods.

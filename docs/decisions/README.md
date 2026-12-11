# Decision log
| ADR | Title | Status |
|---|---|---|
| 0001 | Record initial decisions from the owner brief | Accepted |
| 0002 | Adopt repository layout and single Go module | Accepted |
| 0003 | Keep API, Monitor Engine and Agent Gateway in one process | Accepted |
| 0004 | Use the standard library net/http router | Accepted |
| 0005 | Use pgx v5 with goose migrations | Accepted |
| 0006 | OpenAPI contract with Redocly lint and oapi-codegen for Go | Accepted |
| 0007 | Authentication: JWT access + rotating refresh tokens | Accepted |
| 0008 | Partition time-series tables in plain PostgreSQL and enforce retention in-process | Accepted |
| 0009 | Flutter client stack: Riverpod, go_router, fl_chart, generated API client, web served by goops-server | Accepted |
| 0012 | Fix the Windows development toolchain | Accepted |
| 0013 | Scope device identity to a network | Accepted |
| 0014 | Set non-functional targets for v0.2 to v1.0 | Accepted |
| 0015 | Expose platform metrics in Prometheus format on a separate local listener | Accepted |
| 0016 | Run ICMP checks with pro-bing in unprivileged mode | Accepted |
| 0017 | Model checks per device with confirmed up/down state | Accepted |
| 0018 | Run one active Monitor Engine with in-memory state and batched writes | Accepted |
| 0019 | Guard check state against failures of the probe itself | Accepted |
| 0020 | Add HTTP and HTTPS checks against the device host | Accepted |
| 0021 | Run production on a small shared VPS as a native binary under systemd | Accepted |

Reserved: 0010 agent transport/auth, 0011 agent install/update.

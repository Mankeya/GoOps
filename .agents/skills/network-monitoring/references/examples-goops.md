# Examples (GoOps) - replace this file in other projects

- Check types for v0.2: `icmp`, `tcp`, `http`. Methods: agentless (probe from server or remote agent) and agent-based (host metrics). Both coexist on the same device.
- Probe location: the server probes its own reachable network; an agent in a branch office runs agentless checks for that LAN and reports results tagged with its `agent_id`.
- Incident = a `down` interval of a check; device status = worst status among its checks (severity order down > unknown > up).
- SLA report: per device and period; availability + coverage; maintenance windows excluded; periods when the agent or engine was offline appear as unknown.
- Topology (v0.7): nodes `device`, `subnet`, `site`, `agent`; edges `member_of`, `uplink`, `monitored_by`; parent-down suppression uses `uplink`.
- Device identity: `(network_id, address)`, because branches commonly reuse private ranges (e.g. `10.0.0.0/24`). Device status policy: any L7/L4 check ok means reachable; ICMP failing alone is a warning ("ICMP filtered?"), not down.
- Deployment network doc: client and agents reach the server on 443 (outbound-only for agents); server needs ICMP/TCP/HTTP egress to monitored ranges; database on an internal network only.

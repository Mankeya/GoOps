# Examples (GoOps) - replace this file in other projects

Proposed information architecture (to be confirmed in `ux-brief.md`): Overview (dashboard), Devices, Incidents, Topology, Alerts, Reports (SLA), Settings (users, agents, groups).

- Users: network/sysadmin on duty (top tasks: "what is broken now?", "is this device healthy?", "since when?", "add a device", "show SLA for last month"), manager (SLA reports).
- Overview answers: "Is anything broken right now?" Primary block: open incidents sorted by severity and age; then counts online/offline; then latency/availability trends. Healthy = quiet.
- Drill-down: Overview -> Group -> Device -> Check history. Device screen shows state, since-when, last results, open incident.
- Stale rule: when the WebSocket drops, show a banner "Live updates paused - reconnecting" and timestamps "as of 14:02:11".
- Add device form: IP/hostname with format hint, monitoring method (agentless / agent), check presets (Ping, TCP port, HTTP), group; validates IP with inline message "Enter an IPv4 or IPv6 address".

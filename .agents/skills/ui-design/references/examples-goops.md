# Examples (GoOps) - replace this file in other projects

Direction proposal for the design brief (to confirm with the owner): "calm, precise, instrument-like": dense but quiet, dark theme first-class (NOC use), light theme equal quality.

- Accent: one restrained hue (not purple); status colors carry the meaning: danger and warning are the only saturated colors on a healthy screen's neighbors.
- Type: sans for UI + mono for IP/hostname columns; tabular figures for latency, loss and availability values.
- Overview layout: left sidebar (expanded), top strip with global status + time range, incident list first, then trend panels on an 8 px grid. No hero banner, no illustrations.
- Realistic seed data for design and tests: `fw-edge-01 10.20.4.1`, `sw-core-02 10.20.4.2`, `srv-db-01 10.20.8.15`, branch agents `filial-sp`, `filial-rs`; latencies 0.8-180 ms; availability like 99.94 %.
- KPI tiles: "Offline devices 3" with delta vs. last hour and a sparkline; status chip uses icon + label.

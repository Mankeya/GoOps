# 0013. Scope device identity to a network

- Status: Accepted
- Date: 2026-11-29
- Deciders: project owner, agent Claude Code

## Context
v0.1 registers devices. The profile lists the device identity model as OPEN (needed by v0.1) and already states the convention that identity is scoped to a network/site, because branches reuse private ranges (two sites can both have `192.168.1.10`). The first draft of the schema only had a free-text `group`, which cannot express that two devices with the same address are different.

## Options
1. **`(network_id, host)` unique, with a minimal `networks` table** - pros: models real multi-site topology from day one, the database enforces uniqueness, agents (v0.5/v0.6) attach naturally to a network; cons: one more module and three endpoints now.
2. Globally unique `host` - pros: simplest; cons: wrong as soon as two sites share a private range; fixing it later needs a data migration.
3. Defer (keep only `group`) - pros: no work now; cons: no integrity at all for duplicates, same migration cost later.

## Decision
Option 1. A `networks` table (id, name, description) is seeded with one `default` network so single-site installs need no setup. A device belongs to exactly one network (`devices.network_id`, FK `ON DELETE RESTRICT`) and `UNIQUE (network_id, host)` holds after normalisation (IP addresses in canonical form, hostnames lower-case). `host` is `text` on purpose: it accepts an IP address or a DNS name, validated in the service (`net/netip`, RFC 1123 hostname). `group` stays as a free label for filtering. A new module `internal/networks` (same fixed file set as ADR 0002) owns the table; this amends the module list of ADR 0002.

## Consequences
- API: `GET/POST /api/v1/networks`, `GET /api/v1/networks/{networkId}`; `Device.networkId` is required on create; duplicate host in the same network returns `409`.
- Deleting networks and moving devices between networks are out of scope for v0.1.
- Subnets (`cidr`) per network are a later addition (topology, v0.7) and will use native `cidr`/`inet` columns.
- Revisit trigger: a device that must be reachable from several networks (multi-homed), or agents needing a different scoping unit.

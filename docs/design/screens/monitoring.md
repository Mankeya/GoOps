# Monitoring
Route: `/monitoring`          Roles: admin, user
Question it answers: is the probe running, and can its results be trusted?
Primary action: Open devices.        Secondary actions: none.
Entry points: sidebar (badge with offline count), Overview probe "Details".        Exits: Devices.

## Content (in priority order)
1. Probe status - `GET /probe`: Monitor Engine (Running / "Standby: Another server holds the engine lease; this one serves the API only."), ICMP self-test (Available / Unavailable / Pending; when unavailable: "ICMP checks report error/icmp_unavailable and never mark devices down. See docs/runbooks/probe-network.md."), one row per breaker ("DNS breaker", "ICMP breaker": Closed / Open / Expired).
2. Coverage - Devices, "Without a recent result" ("Devices without checks, or whose checks have not reported for 3 intervals.").

## States
Loading: skeleton rows per panel.  Error: shell error panel + Retry.  Stale: shell banner.  Partial: each panel loads on its own.

## Responsive
Compact/medium: panels stacked. Expanded: side by side.

## Copy
Title "Monitoring"; subtitle "The probe that runs every check, and whether its results can be trusted."

## Acceptance criteria
- With the ICMP self-test unavailable, the panel says so in warning color with icon and text, and links the runbook path.

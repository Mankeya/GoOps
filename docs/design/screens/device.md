# Device
Route: `/devices/:id`          Roles: admin, user
Question it answers: is this device healthy, and since when?
Primary action: Refresh.        Secondary actions: row menu (Copy address, Remove device… for admin), latency range 1h / 24h / 7d.
Entry points: Overview, Devices, deep link.        Exits: breadcrumb "Devices".

## Content (in priority order)
1. Header - breadcrumb, device name, address in mono, status chip ("ICMP blocked" tag when set).
2. Device details - Address, Network, monitoring method ("Agentless checks"), check defaults (interval/timeout), Updated.
3. Latency - line chart of the first check (ICMP first), range 1h / 24h raw (`GET /checks/{id}/results`), 7d hourly (`/rollups`); gaps drawn as gaps.
4. Checks - one row per check: label ("ICMP ping", "TCP 5432", "HTTPS :443 /health"), status (Passing / Warning / Failing / Unknown / Paused), reason, latency, interval, since - `GET /devices/{id}/checks`.
5. Recent changes - state transitions newest first - `GET /checks/{id}/transitions`.

## States
Loading: title skeleton + 6 skeleton rows; chart skeleton 168 px.  Not found (404): "Device not found" - "It may have been removed, or the link is wrong." + Back to devices.  No checks: "No checks yet" - "This device is not monitored. Checks can be added through the API (POST /api/v1/devices/{id}/checks)."  No chart data: "Add a check to this device to see its latency." / "No successful results in this range".  No transitions: "No state changes recorded yet."  Error: shell error panel + Retry.  Stale: shell banner.

## Real-time behavior
Device and checks poll every 10 s; the chart loads on range change, not on every poll (ADR 0009).

## Responsive
Compact: one column, Interval column hidden. Medium: one column. Expanded: details beside chart, checks and changes below.

## Interaction and a11y
Range is a segmented control. The chart has a semantics label; exact value and timestamp in the tooltip.

## Acceptance criteria
- A 404 from the API shows "Device not found", not an error panel.
- Switching to 7d requests rollups, not raw results.
- A missing interval in the results is drawn as a gap.

# Overview
Route: `/`          Roles: admin, user
Question it answers: is anything down right now, and where?
Primary action: open the device that needs attention.        Secondary actions: Add device (admin), All devices, Networks, probe Details.
Entry points: sign-in, logo, sidebar.        Exits: Device, Devices (filtered by network), Networks, Monitoring.

## Content (in priority order)
1. KPI row (4 tiles) - Devices (count, "N networks"), Online ("x / total", "% of devices", "· N ICMP blocked" when any), Offline (danger number when > 0; "Nothing down" / "Confirmed down"), Unknown ("All devices reporting" / "No checks or no recent result") - `GET /devices`, `GET /networks`.
2. Needs attention - offline devices first, then unknown, most recently changed first; each row: status chip, name, address (mono), network, "updated N ago"; row opens the device.
3. Status by network - one bar per network with online/offline/unknown counts; click opens `/devices?network=<id>`.
4. Probe - engine leader or standby, ICMP self-test, breakers - `GET /probe`; Details opens Monitoring.

## States
Loading: skeleton tiles and rows in the final layout.  Empty: no devices -> "Needs attention" says "Every device with checks is up." and the KPIs show 0; no networks -> "No networks yet."  Error: "Could not load this page" + problem detail + Retry.  Stale: shell banner (see ux-brief), data kept.  Partial: the probe panel loads independently; its failure does not hide the fleet panels.  Populated: as above.

## Real-time behavior
Polls every 10 s with the shell; no transitions on value change.

## Responsive
Compact/medium: KPI tiles 2 x 2, panels stacked. Expanded: 4 tiles in a row, "Needs attention" beside "Status by network" and "Probe".

## Interaction and a11y
Tab order: header actions, KPI row (not focusable), attention rows, network bars, links. Alt+R refreshes. Rows have semantics labels "name, status".

## Copy
Title "Overview"; subtitle "N networks · N devices". Panel titles "Needs attention", "Status by network", "Probe".

## Acceptance criteria
- Given an offline and an unknown device, the offline one is listed first in "Needs attention".
- Given no offline devices, the Offline tile reads 0 and "Nothing down" in the normal text color.
- Works at 360 px width and at 200 % text scale without overflow (widget test).

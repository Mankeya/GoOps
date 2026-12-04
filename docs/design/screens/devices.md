# Devices
Route: `/devices?network=<id>&status=online|offline|unknown`          Roles: admin, user
Question it answers: which devices exist, and what state is each in?
Primary action: Add device (admin).        Secondary actions: search, network filter, status filter, row menu (Open details, Copy address, Remove device…).
Entry points: sidebar (with device count), Overview, Networks.        Exits: Device, Add device dialog.

## Content (in priority order)
1. Toolbar - search ("Search by name, address, type or group"; `/` focuses it), network select ("All networks"), status segmented control with counts. Filters live in the URL.
2. Table - Device (name, type/group tags), Address (mono), Network, Method (Agentless; "ICMP blocked" tag when set), Status chip, Updated (relative, absolute on hover), row menu - `GET /devices` (all pages), sorted by name.

## States
Loading: 6 skeleton rows.  Empty: "No devices yet" - "Add a device by IP address or hostname; then add ICMP, TCP or HTTP checks to start monitoring it." + Add device (admin).  No match: "No devices match" - "Try a different name, address or group, or clear the filters." + Clear filters.  Error: shell error panel + Retry.  Stale: shell banner.  Populated: as above.

## Add device dialog (admin)
Fields: "IP address or hostname" (helper "IPv4, IPv6 or DNS name; unique per network.") and "Network". Submit "Add device"; on success a toast and the new device opens. API validation errors (problem+json) show on the field; input is kept.

## Remove device (admin)
Row menu "Remove device…" -> dialog naming the device: "Its checks stop and its results and state history are deleted. This cannot be undone." Confirm button "Remove device" (destructive). Focus returns to the list.

## Responsive
Compact: Device + Status columns only, address shown under the name. Medium: adds Address and Updated. Expanded: all columns, search 320 px wide.

## Interaction and a11y
Keyboard: `/` search, Tab through filters, rows (Enter opens), row menu. Users (read only) never see Add device or Remove device.

## Acceptance criteria
- `/devices?status=offline` shows only offline devices with the filter selected.
- A read-only user sees no Add device button and no Remove action.
- At compact width the Network column is hidden and the address stays visible under the name.

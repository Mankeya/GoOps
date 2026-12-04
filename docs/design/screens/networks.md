# Networks
Route: `/networks`          Roles: admin, user
Question it answers: which sites exist and how healthy is each?
Primary action: open a network's devices.        Secondary actions: none in v0.3 (networks are created through the API).
Entry points: sidebar, Overview "Networks".        Exits: `/devices?network=<id>`.

## Content
Table - Network (name), Description, Devices (status summary: "No devices", "Healthy", or offline/unknown counts), Created - `GET /networks`, device counts from `GET /devices`. Row click opens the network's devices.

## States
Loading: 3 skeleton rows.  Empty: the seeded `default` network always exists, so the table is never empty.  Error: shell error panel + Retry.  Stale: shell banner.

## Responsive
Compact: Network + Devices. Medium: adds Description. Expanded: adds Created.

## Copy
Title "Networks"; subtitle "Sites that scope device identity; a host is unique per network."

## Acceptance criteria
- Clicking a network row opens Devices filtered by that network.

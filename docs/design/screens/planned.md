# Planned sections and not found
Routes: `/agents` (v0.5), `/incidents` (v0.7), `/topology` (v0.7), `/reports` (v1.0), `/settings`, any unknown path.          Roles: admin, user
Question it answers: what will be here, and where is that data today?
Primary action: Incidents -> "Open devices"; not found -> "Go to overview".

## Content
Page header (title + one-line purpose) and one empty state with the version it arrives in and where the data already lives, e.g. "Incidents arrive in v0.7" - "Each state change is already recorded. Open a device to see its recent changes, or Monitoring for the probe." Unknown paths: "Page not found" / "Nothing here" - "The link may be old or mistyped. Go back to the overview."

## States
Static: no loading, error or stale state of its own.

## Acceptance criteria
- An unknown path inside the app renders "Page not found" with a way back to the overview.

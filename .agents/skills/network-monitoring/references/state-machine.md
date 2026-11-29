# Check state machine

Inputs: result outcome. State: `status` (unknown/up/down), `failStreak`, `okStreak`, `streakStartedAt`.
Config (defaults): `failThreshold=3`, `recoverThreshold=2`, flapping `F=5` transitions in `W=10m`.

| Current | Outcome | Action |
|---|---|---|
| unknown | ok | okStreak=1; if recoverThreshold<=1 -> up. (Default: first ok -> `up` immediately.) |
| unknown | fail/timeout | failStreak++; streak start = first failure; reaching failThreshold -> `down` + open incident |
| up | ok | failStreak=0 |
| up | fail/timeout | failStreak++ (streakStartedAt set on first); at threshold -> `down`, open incident with `started_at = streakStartedAt` |
| down | ok | okStreak++ (streakStartedAt set on first); at recoverThreshold -> `up`, close incident with `ended_at = streakStartedAt` |
| down | fail/timeout | okStreak=0 |
| any | error | state unchanged; mark check stale after K consecutive errors; emit probe-error event |

Flapping: count transitions in a sliding window; at F set `flapping=true`; clear after a quiet window of W. While flapping, notify once and then summarize.

Probe self-health: run a canary (e.g. the probe's gateway or a configured known-good target). If the canary fails together with many checks, mark results from that probe `error`/unknown instead of opening a storm of incidents.

## Test cases (write as table-driven tests with a fake clock)
1. up + 2 fails + ok -> still up, counters reset.
2. up + 3 fails -> down; incident start equals first failure time.
3. down + 1 ok + 1 fail -> still down.
4. down + 2 oks -> up; incident end equals first ok time.
5. unknown + error x N -> stays unknown, becomes stale.
6. 5 transitions in 10 min -> flapping flag; notifications suppressed.
7. Parent down -> children `unreachable`, no child incidents.
8. Threshold change at runtime applies from the next result, does not retroactively alter closed incidents.

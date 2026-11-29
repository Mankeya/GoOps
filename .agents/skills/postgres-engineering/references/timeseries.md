# Time-series patterns in plain PostgreSQL

## Partitioned results table
```sql
create table check_results (
  check_id   uuid        not null,
  ts         timestamptz not null,
  outcome    text        not null check (outcome in ('ok','fail','timeout','error')),
  latency_ms integer,
  loss_pct   real,
  primary key (check_id, ts)
) partition by range (ts);

create table check_results_2026_05 partition of check_results
  for values from ('2026-05-01') to ('2026-06-01');
```
- Create future partitions ahead of time (scheduled job or migration helper); alert if the next partition is missing.
- Retention: `drop table check_results_2026_01;` (or detach then archive). Never `delete from` millions of rows.
- The primary key must include the partition key (`ts`).

## Current-state table
```sql
create table check_state (
  check_id uuid primary key,
  status text not null check (status in ('unknown','up','down')),
  since timestamptz not null,
  last_result_at timestamptz,
  last_latency_ms integer
);
```
Updated by the state evaluator; the dashboard lists devices from here.

## Rollups
Hourly table `(check_id, bucket, samples, ok_count, avg_latency_ms, max_latency_ms, loss_avg)` filled by a job that processes closed hours idempotently (`insert ... on conflict (check_id, bucket) do update`). Serve ranges > ~48 h from rollups.

## Interval-based availability
Incidents (or state intervals) store `started_at`, `ended_at` (null = open). Downtime inside a window `[:from, :to)`:
```sql
select check_id,
       sum(least(coalesce(ended_at, :to), :to) - greatest(started_at, :from)) as downtime
from incidents
where started_at < :to and coalesce(ended_at, :to) > :from
group by check_id;
```
availability = `1 - extract(epoch from downtime) / extract(epoch from (:to - :from))`. Periods with no data (engine/agent offline) are **unknown**, not up and not down: report coverage separately.

## Index guidance
- `(check_id, ts desc)` serves "latest N for a check" and range scans; the primary key already provides it.
- BRIN on `ts` is tiny and good for huge append-only tables queried by time only.
- Verify partition pruning: `EXPLAIN` should show only the relevant partitions.

## Volume estimate (do this before choosing intervals)
rows/day = checks x (86400 / interval_seconds). Example: 2,000 checks every 30 s = 5.76 M rows/day. Decide retention and rollup policy from this number, and write it in the profile.

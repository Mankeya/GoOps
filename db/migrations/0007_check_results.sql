-- +goose Up
-- Raw check results and their hourly rollups (ADR 0008, 0017). Both are range
-- partitioned by time; the parents have no partitions here: the maintenance
-- task creates them ahead (7 days / 2 months) and drops expired ones. There is
-- no default partition on purpose, so a row outside every partition fails.
-- No foreign key to checks (insert cost on the partitioned table): results of a
-- deleted check expire with retention and are unreachable through the API.
CREATE TABLE check_results (
    check_id    uuid             NOT NULL,
    ts          timestamptz      NOT NULL,
    outcome     text             NOT NULL,
    reason      text,
    -- Connect time (tcp) or average RTT (icmp); NULL when nothing answered.
    latency_ms  double precision,
    rtt_min_ms  double precision,
    rtt_max_ms  double precision,
    jitter_ms   double precision,
    loss_pct    double precision,
    resolved_ip inet,
    -- The address came from the serve-stale DNS cache (ADR 0019).
    dns_stale   boolean          NOT NULL DEFAULT false,
    -- 'server' until agents probe (v0.5); no CHECK, so agent ids need no rewrite of every partition.
    probe       text             NOT NULL DEFAULT 'server',
    CONSTRAINT check_results_pkey PRIMARY KEY (check_id, ts),
    CONSTRAINT check_results_outcome_check CHECK (outcome IN ('ok', 'fail', 'timeout', 'error')),
    CONSTRAINT check_results_reason_check CHECK (reason IN (
        'no_reply', 'refused', 'unreachable', 'timeout', 'dns', 'dns_unavailable', 'icmp_unavailable',
        'target_denied', 'probe_error', 'probe_degraded', 'stale', 'other')),
    CONSTRAINT check_results_loss_pct_check CHECK (loss_pct BETWEEN 0 AND 100)
) PARTITION BY RANGE (ts);

CREATE TABLE check_results_hourly (
    check_id       uuid             NOT NULL,
    bucket         timestamptz      NOT NULL,
    results        integer          NOT NULL,
    ok             integer          NOT NULL,
    fail           integer          NOT NULL,
    timeouts       integer          NOT NULL,
    errors         integer          NOT NULL,
    latency_avg_ms double precision,
    latency_min_ms double precision,
    latency_max_ms double precision,
    loss_avg_pct   double precision,
    CONSTRAINT check_results_hourly_pkey PRIMARY KEY (check_id, bucket),
    CONSTRAINT check_results_hourly_counts_check CHECK (
        results >= 0 AND ok >= 0 AND fail >= 0 AND timeouts >= 0 AND errors >= 0
        AND ok + fail + timeouts + errors = results)
) PARTITION BY RANGE (bucket);

-- Progress of maintenance tasks that work incrementally (rollup watermark).
CREATE TABLE maintenance_state (
    task       text        NOT NULL,
    watermark  timestamptz NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT maintenance_state_pkey PRIMARY KEY (task)
);

-- +goose Down
DROP TABLE maintenance_state;
DROP TABLE check_results_hourly;
DROP TABLE check_results;

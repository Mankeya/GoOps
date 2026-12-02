-- +goose Up
-- Checks per device and their current state (ADR 0017). The per-device and total
-- load limits span rows, so the service enforces them under an advisory lock;
-- the constraints below guard every single-row rule.
CREATE TABLE checks (
    id                uuid        NOT NULL,
    device_id         uuid        NOT NULL,
    type              text        NOT NULL,
    port              integer,
    echoes            integer,
    interval_seconds  integer     NOT NULL,
    timeout_seconds   integer     NOT NULL,
    fail_threshold    integer     NOT NULL DEFAULT 3,
    recover_threshold integer     NOT NULL DEFAULT 2,
    enabled           boolean     NOT NULL DEFAULT true,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT checks_pkey PRIMARY KEY (id),
    CONSTRAINT checks_device_id_fkey FOREIGN KEY (device_id) REFERENCES devices (id) ON DELETE CASCADE,
    -- One check per (device, type, port); icmp has a NULL port, hence NULLS NOT DISTINCT.
    -- Also serves as the index for the device_id foreign key (leading column).
    CONSTRAINT checks_device_id_type_port_key UNIQUE NULLS NOT DISTINCT (device_id, type, port),
    CONSTRAINT checks_type_check CHECK (type IN ('icmp', 'tcp')),
    CONSTRAINT checks_port_check CHECK (
        (type = 'tcp' AND port BETWEEN 1 AND 65535) OR (type <> 'tcp' AND port IS NULL)),
    CONSTRAINT checks_echoes_check CHECK (
        (type = 'icmp' AND echoes BETWEEN 1 AND 10) OR (type <> 'icmp' AND echoes IS NULL)),
    CONSTRAINT checks_interval_seconds_check CHECK (interval_seconds BETWEEN 10 AND 86400),
    CONSTRAINT checks_timeout_seconds_check CHECK (
        timeout_seconds BETWEEN 1 AND 60 AND timeout_seconds < interval_seconds),
    -- Echoes are sent 200 ms apart; the last one must still get time to answer (ADR 0016).
    CONSTRAINT checks_echoes_timeout_check CHECK (echoes IS NULL OR (echoes - 1) * 200 < timeout_seconds * 1000),
    CONSTRAINT checks_fail_threshold_check CHECK (fail_threshold BETWEEN 1 AND 10),
    CONSTRAINT checks_recover_threshold_check CHECK (recover_threshold BETWEEN 1 AND 10)
);

-- One row per check, created with the check and then written only by the Monitor
-- Engine, once per result (ADR 0018). fillfactor 70 leaves room on each page so
-- those updates stay HOT; no index besides the primary key, for the same reason.
CREATE TABLE check_state (
    check_id           uuid        NOT NULL,
    status             text        NOT NULL DEFAULT 'unknown',
    reason             text,
    since              timestamptz NOT NULL,
    fail_streak        integer     NOT NULL DEFAULT 0,
    ok_streak          integer     NOT NULL DEFAULT 0,
    error_streak       integer     NOT NULL DEFAULT 0,
    streak_started_at  timestamptz,
    last_result_at     timestamptz,
    last_outcome       text,
    last_latency_ms    double precision,
    -- Last good resolution, reused for up to 24 h while the resolver is down (ADR 0019).
    resolved_ip        inet,
    resolved_at        timestamptz,
    flapping           boolean     NOT NULL DEFAULT false,
    -- Timestamps of the last 5 transitions, so the flapping window survives restarts.
    recent_transitions timestamptz[] NOT NULL DEFAULT '{}',
    CONSTRAINT check_state_pkey PRIMARY KEY (check_id),
    CONSTRAINT check_state_check_id_fkey FOREIGN KEY (check_id) REFERENCES checks (id) ON DELETE CASCADE,
    CONSTRAINT check_state_status_check CHECK (status IN ('up', 'down', 'unknown')),
    CONSTRAINT check_state_reason_check CHECK (reason IN (
        'no_reply', 'refused', 'unreachable', 'timeout', 'dns', 'dns_unavailable', 'icmp_unavailable',
        'target_denied', 'probe_error', 'probe_degraded', 'stale', 'other')),
    CONSTRAINT check_state_last_outcome_check CHECK (last_outcome IN ('ok', 'fail', 'timeout', 'error')),
    CONSTRAINT check_state_streaks_check CHECK (fail_streak >= 0 AND ok_streak >= 0 AND error_streak >= 0),
    CONSTRAINT check_state_recent_transitions_check CHECK (cardinality(recent_transitions) <= 5)
) WITH (fillfactor = 70);

-- +goose Down
DROP TABLE check_state;
DROP TABLE checks;

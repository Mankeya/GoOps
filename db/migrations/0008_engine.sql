-- +goose Up
-- Monitor Engine runtime (ADR 0017, 0018). Transitions are the source of SLA
-- intervals and of incidents later; kept 2 years with batched deletes.
CREATE TABLE check_transitions (
    id          uuid        NOT NULL,
    check_id    uuid        NOT NULL,
    at          timestamptz NOT NULL,
    from_status text        NOT NULL,
    to_status   text        NOT NULL,
    reason      text,
    CONSTRAINT check_transitions_pkey PRIMARY KEY (id),
    CONSTRAINT check_transitions_check_id_fkey FOREIGN KEY (check_id) REFERENCES checks (id) ON DELETE CASCADE,
    CONSTRAINT check_transitions_status_check CHECK (
        from_status IN ('up', 'down', 'unknown') AND to_status IN ('up', 'down', 'unknown') AND from_status <> to_status)
);
-- Per-check history in time order; also the index of the foreign key.
CREATE INDEX idx_check_transitions_check_id_at ON check_transitions (check_id, at);

CREATE TABLE device_transitions (
    id          uuid        NOT NULL,
    device_id   uuid        NOT NULL,
    at          timestamptz NOT NULL,
    from_status text        NOT NULL,
    to_status   text        NOT NULL,
    CONSTRAINT device_transitions_pkey PRIMARY KEY (id),
    CONSTRAINT device_transitions_device_id_fkey FOREIGN KEY (device_id) REFERENCES devices (id) ON DELETE CASCADE,
    CONSTRAINT device_transitions_status_check CHECK (
        from_status IN ('up', 'down', 'unknown') AND to_status IN ('up', 'down', 'unknown') AND from_status <> to_status)
);
CREATE INDEX idx_device_transitions_device_id_at ON device_transitions (device_id, at);

-- An icmp check is down while a tcp check of the same device is up: the device
-- counts as up and carries the icmp_blocked warning (ADR 0017). Written by the engine.
ALTER TABLE devices ADD COLUMN icmp_blocked boolean NOT NULL DEFAULT false;

-- Single-row lease of the active engine. epoch fences writes of a former
-- leader; heartbeat_at and stopped_at let the next leader record the gap.
CREATE TABLE engine_lease (
    id           integer     NOT NULL,
    epoch        bigint      NOT NULL DEFAULT 0,
    holder       text        NOT NULL DEFAULT '',
    started_at   timestamptz,
    heartbeat_at timestamptz,
    stopped_at   timestamptz,
    CONSTRAINT engine_lease_pkey PRIMARY KEY (id),
    CONSTRAINT engine_lease_single_row_check CHECK (id = 1)
);
INSERT INTO engine_lease (id) VALUES (1);

-- Time the engine was not running: no coverage, never up or down (ADR 0014/0018).
CREATE TABLE engine_gaps (
    id         uuid        NOT NULL,
    started_at timestamptz NOT NULL,
    ended_at   timestamptz NOT NULL,
    CONSTRAINT engine_gaps_pkey PRIMARY KEY (id),
    CONSTRAINT engine_gaps_range_check CHECK (ended_at >= started_at)
);

-- +goose Down
DROP TABLE engine_gaps;
DROP TABLE engine_lease;
ALTER TABLE devices DROP COLUMN icmp_blocked;
DROP TABLE device_transitions;
DROP TABLE check_transitions;

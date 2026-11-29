-- +goose Up
-- host is text on purpose: IP address (canonical) or DNS hostname (lower-case), see ADR 0013.
CREATE TABLE devices (
    id               uuid        NOT NULL,
    network_id       uuid        NOT NULL,
    name             text        NOT NULL,
    host             text        NOT NULL,
    type             text        NOT NULL,
    group_name       text        NOT NULL DEFAULT '',
    method           text        NOT NULL,
    interval_seconds integer     NOT NULL DEFAULT 60,
    timeout_seconds  integer     NOT NULL DEFAULT 5,
    status           text        NOT NULL DEFAULT 'unknown',
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT devices_pkey PRIMARY KEY (id),
    CONSTRAINT devices_network_id_fkey FOREIGN KEY (network_id) REFERENCES networks (id) ON DELETE RESTRICT,
    -- Also serves as the index for the network_id foreign key (leading column).
    CONSTRAINT devices_network_id_host_key UNIQUE (network_id, host),
    CONSTRAINT devices_name_check CHECK (length(name) BETWEEN 1 AND 100),
    CONSTRAINT devices_host_check CHECK (length(host) BETWEEN 1 AND 253),
    CONSTRAINT devices_type_check CHECK (type IN ('server', 'switch', 'router', 'firewall', 'other')),
    CONSTRAINT devices_group_name_check CHECK (length(group_name) <= 100),
    CONSTRAINT devices_method_check CHECK (method IN ('agentless', 'agent')),
    CONSTRAINT devices_interval_seconds_check CHECK (interval_seconds BETWEEN 10 AND 86400),
    CONSTRAINT devices_timeout_seconds_check CHECK (timeout_seconds BETWEEN 1 AND 60 AND timeout_seconds < interval_seconds),
    CONSTRAINT devices_status_check CHECK (status IN ('up', 'down', 'unknown'))
);

-- +goose Down
DROP TABLE devices;

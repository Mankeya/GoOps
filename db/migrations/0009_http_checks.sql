-- +goose Up
-- HTTP and HTTPS checks against the device host (ADR 0020). The new columns are
-- NULL for icmp and tcp checks; every single-row rule is a constraint, like 0006.
-- A CHECK passes when its expression is NULL, so each rule is wrapped in
-- coalesce(..., false): without it a NULL port or echoes slipped through the
-- 0006 port and echoes rules, which are rewritten here the same way.
ALTER TABLE checks
    ADD COLUMN scheme     text,
    ADD COLUMN path       text,
    ADD COLUMN tls_verify boolean,
    ADD COLUMN status_min integer,
    ADD COLUMN status_max integer,
    DROP CONSTRAINT checks_type_check,
    DROP CONSTRAINT checks_port_check,
    DROP CONSTRAINT checks_echoes_check,
    DROP CONSTRAINT checks_device_id_type_port_key,
    ADD CONSTRAINT checks_type_check CHECK (type IN ('icmp', 'tcp', 'http')),
    ADD CONSTRAINT checks_port_check CHECK (coalesce(
        (type IN ('tcp', 'http') AND port BETWEEN 1 AND 65535) OR (type = 'icmp' AND port IS NULL), false)),
    ADD CONSTRAINT checks_echoes_check CHECK (coalesce(
        (type = 'icmp' AND echoes BETWEEN 1 AND 10) OR (type <> 'icmp' AND echoes IS NULL), false)),
    -- Several paths per port; path and port are NULL where they do not apply.
    ADD CONSTRAINT checks_device_id_type_port_path_key UNIQUE NULLS NOT DISTINCT (device_id, type, port, path),
    ADD CONSTRAINT checks_http_check CHECK (coalesce(
        (type = 'http'
         AND scheme IN ('http', 'https')
         AND length(path) BETWEEN 1 AND 1024 AND left(path, 1) = '/'
         AND tls_verify IS NOT NULL
         AND status_min BETWEEN 100 AND 599 AND status_max BETWEEN 100 AND 599 AND status_min <= status_max)
        OR (type <> 'http'
            AND scheme IS NULL AND path IS NULL AND tls_verify IS NULL
            AND status_min IS NULL AND status_max IS NULL), false));

ALTER TABLE check_state
    DROP CONSTRAINT check_state_reason_check,
    ADD CONSTRAINT check_state_reason_check CHECK (reason IN (
        'no_reply', 'refused', 'unreachable', 'timeout', 'dns', 'dns_unavailable', 'icmp_unavailable',
        'target_denied', 'probe_error', 'probe_degraded', 'stale', 'http_status', 'tls', 'other'));

-- Adding NULL columns to the partitioned parent is a catalog change on every
-- partition, without a rewrite. The reason constraint is re-validated on all
-- partitions (a scan, acceptable before the first release).
ALTER TABLE check_results
    ADD COLUMN http_status         integer,
    -- Expiry of the server certificate, recorded even when verification failed or is off.
    ADD COLUMN tls_cert_expires_at timestamptz,
    DROP CONSTRAINT check_results_reason_check,
    ADD CONSTRAINT check_results_reason_check CHECK (reason IN (
        'no_reply', 'refused', 'unreachable', 'timeout', 'dns', 'dns_unavailable', 'icmp_unavailable',
        'target_denied', 'probe_error', 'probe_degraded', 'stale', 'http_status', 'tls', 'other')),
    ADD CONSTRAINT check_results_http_status_check CHECK (http_status BETWEEN 100 AND 599);

-- +goose Down
-- HTTP checks cannot exist without the columns: they are removed with their
-- state; their results expire with retention. New reasons become 'other'.
DELETE FROM checks WHERE type = 'http';
UPDATE check_results SET reason = 'other' WHERE reason IN ('http_status', 'tls');
UPDATE check_state SET reason = 'other' WHERE reason IN ('http_status', 'tls');
ALTER TABLE check_results
    DROP CONSTRAINT check_results_http_status_check,
    DROP CONSTRAINT check_results_reason_check,
    DROP COLUMN tls_cert_expires_at,
    DROP COLUMN http_status,
    ADD CONSTRAINT check_results_reason_check CHECK (reason IN (
        'no_reply', 'refused', 'unreachable', 'timeout', 'dns', 'dns_unavailable', 'icmp_unavailable',
        'target_denied', 'probe_error', 'probe_degraded', 'stale', 'other'));
ALTER TABLE check_state
    DROP CONSTRAINT check_state_reason_check,
    ADD CONSTRAINT check_state_reason_check CHECK (reason IN (
        'no_reply', 'refused', 'unreachable', 'timeout', 'dns', 'dns_unavailable', 'icmp_unavailable',
        'target_denied', 'probe_error', 'probe_degraded', 'stale', 'other'));
-- The 0006 definitions are restored as they were.
ALTER TABLE checks
    DROP CONSTRAINT checks_http_check,
    DROP CONSTRAINT checks_device_id_type_port_path_key,
    DROP CONSTRAINT checks_echoes_check,
    DROP CONSTRAINT checks_port_check,
    DROP CONSTRAINT checks_type_check,
    DROP COLUMN status_max,
    DROP COLUMN status_min,
    DROP COLUMN tls_verify,
    DROP COLUMN path,
    DROP COLUMN scheme,
    ADD CONSTRAINT checks_type_check CHECK (type IN ('icmp', 'tcp')),
    ADD CONSTRAINT checks_port_check CHECK (
        (type = 'tcp' AND port BETWEEN 1 AND 65535) OR (type <> 'tcp' AND port IS NULL)),
    ADD CONSTRAINT checks_echoes_check CHECK (
        (type = 'icmp' AND echoes BETWEEN 1 AND 10) OR (type <> 'icmp' AND echoes IS NULL)),
    ADD CONSTRAINT checks_device_id_type_port_key UNIQUE NULLS NOT DISTINCT (device_id, type, port);

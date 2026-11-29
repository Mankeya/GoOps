-- +goose Up
-- Append-only security/admin audit log. Never contains secrets.
-- Retention is defined with the non-functional targets ADR (profile OPEN table).
CREATE TABLE audit_events (
    id          uuid        NOT NULL,
    actor_id    uuid,
    action      text        NOT NULL,
    target_type text        NOT NULL DEFAULT '',
    target_id   text        NOT NULL DEFAULT '',
    result      text        NOT NULL,
    source_ip   inet,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT audit_events_pkey PRIMARY KEY (id),
    CONSTRAINT audit_events_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT audit_events_result_check CHECK (result IN ('success', 'failure', 'denied'))
);

CREATE INDEX idx_audit_events_actor_id ON audit_events (actor_id);

-- +goose Down
DROP TABLE audit_events;

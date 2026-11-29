-- +goose Up
-- Networks (sites) scope device identity (ADR 0013).
CREATE TABLE networks (
    id          uuid        NOT NULL,
    name        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT networks_pkey PRIMARY KEY (id),
    CONSTRAINT networks_name_key UNIQUE (name),
    CONSTRAINT networks_name_check CHECK (length(name) BETWEEN 1 AND 100),
    CONSTRAINT networks_description_check CHECK (length(description) <= 500)
);

-- Well-known id (smallest UUIDv7) so single-site installs work without setup.
INSERT INTO networks (id, name, description)
VALUES ('00000000-0000-7000-8000-000000000001', 'default', 'Default network');

-- +goose Down
DROP TABLE networks;

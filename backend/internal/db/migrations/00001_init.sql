-- +goose Up
-- Placeholder baseline. When the schema contract is decided (see the feasibility
-- report, Part 12), replace this with the real baseline migration.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE instance_settings (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO instance_settings (key, value) VALUES ('instance_id', to_jsonb(gen_random_uuid()::text));

-- +goose Down
DROP TABLE instance_settings;

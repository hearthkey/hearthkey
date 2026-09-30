-- +goose Up
-- Two project settings about adding a secret. Which environments a new
-- secret is offered in is a flag on each environment rather than a list on
-- the project, so a renamed environment keeps it and a deleted one takes it
-- along without anything to tidy up. None flagged means the client chooses.
ALTER TABLE environments ADD COLUMN secret_default boolean NOT NULL DEFAULT false;

-- What a write that means to add a key does when the key is already there:
-- refuse it, refuse it until it is repeated acknowledging that, or write a
-- new version as any other write would. A write that does not say it is an
-- add is an upsert whatever this says.
ALTER TABLE projects ADD COLUMN secret_overwrite text NOT NULL DEFAULT 'warn'
    CONSTRAINT projects_secret_overwrite_value CHECK (secret_overwrite IN ('error', 'warn', 'overwrite'));

-- +goose Down
ALTER TABLE projects DROP COLUMN secret_overwrite;
ALTER TABLE environments DROP COLUMN secret_default;

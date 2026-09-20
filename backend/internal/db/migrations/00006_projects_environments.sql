-- +goose Up
-- Projects and environments. A project is the unit of sharing; an environment
-- is a named partition of it, and from here a secret lives in an environment
-- rather than in one flat namespace. Slugs are lowercase letters, digits and
-- hyphens, never parseable as a UUID, so a path segment is unambiguously one
-- or the other; model.ValidateSlug is the same rule in Go and the two must
-- stay in step.
--
-- Nothing is carried over from milestone 1: the flat secrets have no project
-- to belong to, so this migration deletes them. A migrated database and a
-- fresh one both start with no projects at all; nothing creates one on the
-- instance's behalf.

CREATE TABLE projects (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text        NOT NULL,
    slug        text        COLLATE "C" NOT NULL,
    description text        NOT NULL DEFAULT '',
    created_by  uuid        NOT NULL REFERENCES users (id),
    deleted_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT projects_name_length CHECK (char_length(name) BETWEEN 1 AND 64),
    CONSTRAINT projects_description_length CHECK (char_length(description) <= 256),
    CONSTRAINT projects_slug_format CHECK (
        slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND char_length(slug) <= 64
        AND slug !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND slug !~ '^[0-9a-f]{32}$'
    )
);

-- The slug is unique among live rows only, so deleting a project frees it.
CREATE UNIQUE INDEX projects_slug_live_idx ON projects (slug) WHERE deleted_at IS NULL;

CREATE TRIGGER projects_set_updated_at BEFORE UPDATE ON projects
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- position is 1-based and unique per project among live rows. The constraint
-- has to be deferrable, so that a reorder is one transaction rather than a
-- shuffle through spare numbers, and a deferrable constraint cannot be a
-- partial index. deleted_key stands in for the WHERE clause: it is NULL while
-- the row is live and the row's own id once it is deleted, so with NULLS NOT
-- DISTINCT two live rows collide on a position and a deleted row collides
-- with nothing, which is what frees its position the moment it is deleted.
CREATE TABLE environments (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  uuid        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name        text        NOT NULL,
    slug        text        COLLATE "C" NOT NULL,
    position    integer     NOT NULL,
    deleted_at  timestamptz,
    deleted_key uuid        GENERATED ALWAYS AS (CASE WHEN deleted_at IS NULL THEN NULL::uuid ELSE id END) STORED,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT environments_name_length CHECK (char_length(name) BETWEEN 1 AND 64),
    CONSTRAINT environments_slug_format CHECK (
        slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND char_length(slug) <= 64
        AND slug !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND slug !~ '^[0-9a-f]{32}$'
    ),
    CONSTRAINT environments_position_positive CHECK (position >= 1),
    CONSTRAINT environments_position_unique UNIQUE NULLS NOT DISTINCT (project_id, position, deleted_key)
        DEFERRABLE INITIALLY IMMEDIATE
);

CREATE UNIQUE INDEX environments_slug_live_idx ON environments (project_id, slug) WHERE deleted_at IS NULL;

CREATE TRIGGER environments_set_updated_at BEFORE UPDATE ON environments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Milestone 1's secrets belong to no project and are sealed under associated
-- data that no longer describes where they live. They are not carried over;
-- secret_versions goes with them by cascade.
DELETE FROM secrets;

-- environment_id is where a secret lives until folders arrive and replace it
-- with folder_id. Purging a project is the one operation that destroys
-- ciphertext, and it does so through these cascades.
ALTER TABLE secrets ADD COLUMN environment_id uuid NOT NULL REFERENCES environments (id) ON DELETE CASCADE;

DROP INDEX secrets_key_live_idx;
CREATE UNIQUE INDEX secrets_env_key_live_idx ON secrets (environment_id, key) WHERE deleted_at IS NULL;
-- The partial index above covers live rows; the cascade has to find deleted ones too.
CREATE INDEX secrets_environment_id_idx ON secrets (environment_id);

-- +goose Down
-- The previous schema has one flat namespace and nowhere to put a secret's
-- environment, and two environments may hold the same key, so the rows go.
-- A Down restores the schema; it restores no data.
DELETE FROM secrets;

DROP INDEX secrets_environment_id_idx;
DROP INDEX secrets_env_key_live_idx;
ALTER TABLE secrets DROP COLUMN environment_id;
CREATE UNIQUE INDEX secrets_key_live_idx ON secrets (key) WHERE deleted_at IS NULL;

DROP TABLE environments;
DROP TABLE projects;

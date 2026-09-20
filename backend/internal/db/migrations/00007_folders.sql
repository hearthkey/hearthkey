-- +goose Up
-- Folders: milestone 1's "/" convention promoted to rows. A secret now lives
-- in a folder and its key is the last segment only, so a key may no longer
-- contain "/" and the same name may exist in two folders. The absolute path
-- is materialised on every row: recursive listings and the access predicates
-- are then a LIKE on one indexed column of a small table, and a rename or a
-- move (TB-03) rewrites a subtree with one UPDATE over folders alone.
--
-- Paths are collated "C" for the same reason keys are: byte order is what the
-- prefix predicates and the listings want whatever the characters.

CREATE TABLE folders (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id uuid        NOT NULL REFERENCES environments (id) ON DELETE CASCADE,
    -- NULL only for the root; folders_root_idx allows one root per environment.
    parent_id      uuid        REFERENCES folders (id) ON DELETE CASCADE,
    name           text        COLLATE "C" NOT NULL,
    path           text        COLLATE "C" NOT NULL,
    description    text        NOT NULL DEFAULT '',
    -- Soft delete, so a deleted secret keeps a readable location in its history.
    deleted_at     timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    -- One segment: what a key may hold, minus "/" and "*". Everything else
    -- about the shape is operator policy (model.KeyPolicy), as for keys.
    CONSTRAINT folders_name_format CHECK (
        CASE WHEN parent_id IS NULL THEN name = ''
             ELSE length(name) BETWEEN 1 AND 256
                  AND position('*' IN name) = 0
                  AND position('/' IN name) = 0
        END
    ),
    -- An absolute path: "/" for the root, "/jellyfin/db" below it. At most
    -- 1,024 characters and 32 levels, counted as the "/" in the path (the
    -- root's one leading slash is level zero). model.NormalizePath is the
    -- same rule in Go and the two must stay in step.
    CONSTRAINT folders_path_format CHECK (
        length(path) BETWEEN 1 AND 1024
        AND left(path, 1) = '/'
        AND (path = '/') = (parent_id IS NULL)
        AND (path = '/' OR right(path, 1) <> '/')
        AND position('//' IN path) = 0
        AND length(path) - length(replace(path, '/', '')) <= 32
    ),
    CONSTRAINT folders_description_length CHECK (char_length(description) <= 256)
);

-- One root per environment, for the lifetime of the environment: the root is
-- never deleted, so this is not restricted to live rows.
CREATE UNIQUE INDEX folders_root_idx ON folders (environment_id) WHERE parent_id IS NULL;

-- Unique per environment among live rows, so deleting a folder frees its path.
CREATE UNIQUE INDEX folders_path_live_idx ON folders (environment_id, path) WHERE deleted_at IS NULL;

-- Children are read by parent, and the cascade has to find deleted rows too.
CREATE INDEX folders_parent_idx ON folders (parent_id);

CREATE TRIGGER folders_set_updated_at BEFORE UPDATE ON folders
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Every environment gets its root folder, including deleted ones, so that a
-- secret can never be written into an environment that has nowhere to put it.
INSERT INTO folders (environment_id, parent_id, name, path)
    SELECT id, NULL, '', '/' FROM environments;

-- Nothing is carried over (section 12): a development database may hold rows
-- written since 00006, and they are sealed under associated data that names a
-- flat key. There is nothing to split, so there is no legacy_key.
DELETE FROM secrets;

ALTER TABLE secrets ADD COLUMN folder_id uuid NOT NULL REFERENCES folders (id) ON DELETE CASCADE;

DROP INDEX secrets_env_key_live_idx;
DROP INDEX secrets_environment_id_idx;
ALTER TABLE secrets DROP COLUMN environment_id;

CREATE UNIQUE INDEX secrets_folder_key_live_idx ON secrets (folder_id, key) WHERE deleted_at IS NULL;
-- The partial index above covers live rows; the cascade has to find deleted ones too.
CREATE INDEX secrets_folder_id_idx ON secrets (folder_id);

-- The key is the last segment now, so "/" joins it to its folder and cannot be
-- part of it. model.CheckKey holds the same rule and the two must stay in step.
ALTER TABLE secrets DROP CONSTRAINT secrets_key_format;
ALTER TABLE secrets ADD CONSTRAINT secrets_key_format CHECK (
    length(key) BETWEEN 1 AND 256
    AND position('*' IN key) = 0
    AND position('/' IN key) = 0
);

-- +goose Down
-- The previous schema has no folder to hang a secret on and its keys carry
-- their path, so the rows go. A Down restores the schema; it restores no data.
DELETE FROM secrets;

DROP INDEX secrets_folder_key_live_idx;
DROP INDEX secrets_folder_id_idx;
ALTER TABLE secrets DROP COLUMN folder_id;

ALTER TABLE secrets ADD COLUMN environment_id uuid NOT NULL REFERENCES environments (id) ON DELETE CASCADE;
CREATE UNIQUE INDEX secrets_env_key_live_idx ON secrets (environment_id, key) WHERE deleted_at IS NULL;
CREATE INDEX secrets_environment_id_idx ON secrets (environment_id);

ALTER TABLE secrets DROP CONSTRAINT secrets_key_format;
ALTER TABLE secrets ADD CONSTRAINT secrets_key_format CHECK (
    length(key) BETWEEN 1 AND 256
    AND position('*' IN key) = 0
);

DROP TABLE folders;

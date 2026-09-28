-- +goose Up
-- Folders belong to the project rather than to one environment: a project has
-- one folder tree, and every environment keeps its own secrets in it. The
-- environment moves back onto the secret row, which is the one thing that now
-- differs between two environments' copies of a key.
--
-- Nothing is lost. Live folders of one project that share a path become one
-- folder: the copy in the first environment (live before deleted, then by
-- position) is kept, it takes the first non-empty description in that same
-- order, and every secret and child folder of the others moves onto it. A
-- sealed value is bound to its secret's id and version, never to its folder,
-- so no ciphertext is touched. Deleted folders keep the path they were deleted
-- at and only move to the project.

ALTER TABLE secrets ADD COLUMN environment_id uuid REFERENCES environments (id) ON DELETE CASCADE;
UPDATE secrets s SET environment_id = f.environment_id FROM folders f WHERE f.id = s.folder_id;
ALTER TABLE secrets ALTER COLUMN environment_id SET NOT NULL;

ALTER TABLE folders ADD COLUMN project_id uuid REFERENCES projects (id) ON DELETE CASCADE;
UPDATE folders f SET project_id = e.project_id FROM environments e WHERE e.id = f.environment_id;
ALTER TABLE folders ALTER COLUMN project_id SET NOT NULL;

-- Two environments' copies of a key land in the same folder below, so the old
-- per-folder uniqueness has to go first.
DROP INDEX secrets_folder_key_live_idx;

CREATE TEMPORARY TABLE folder_merge ON COMMIT DROP AS
    SELECT f.id,
           first_value(f.id) OVER same_path AS keeper,
           row_number() OVER same_path AS rank,
           f.description
    FROM folders f JOIN environments e ON e.id = f.environment_id
    WHERE f.deleted_at IS NULL
    WINDOW same_path AS (PARTITION BY f.project_id, f.path
                         ORDER BY e.deleted_at IS NOT NULL, e.position, f.created_at, f.id);

UPDATE folders k SET description = d.description
    FROM (SELECT DISTINCT ON (keeper) keeper, description FROM folder_merge
          WHERE description <> '' ORDER BY keeper, rank) d
    WHERE k.id = d.keeper AND k.description = '';

UPDATE secrets s SET folder_id = m.keeper FROM folder_merge m WHERE s.folder_id = m.id AND m.id <> m.keeper;
UPDATE folders f SET parent_id = m.keeper FROM folder_merge m WHERE f.parent_id = m.id AND m.id <> m.keeper;
DELETE FROM folders f USING folder_merge m WHERE f.id = m.id AND m.id <> m.keeper;

DROP INDEX folders_root_idx;
DROP INDEX folders_path_live_idx;
ALTER TABLE folders DROP COLUMN environment_id;

-- One root per project, for the lifetime of the project: the root is never
-- deleted, so this is not restricted to live rows.
CREATE UNIQUE INDEX folders_root_idx ON folders (project_id) WHERE parent_id IS NULL;
-- Unique per project among live rows, so deleting a folder frees its path.
CREATE UNIQUE INDEX folders_path_live_idx ON folders (project_id, path) WHERE deleted_at IS NULL;
-- The partial indexes above cover live rows and roots; the cascade from a
-- purged project has to find deleted ones too.
CREATE INDEX folders_project_id_idx ON folders (project_id);

-- A project that never had an environment had no folder at all.
INSERT INTO folders (project_id, parent_id, name, path)
    SELECT p.id, NULL, '', '/' FROM projects p
    WHERE NOT EXISTS (SELECT 1 FROM folders f WHERE f.project_id = p.id AND f.parent_id IS NULL);

CREATE UNIQUE INDEX secrets_env_folder_key_live_idx ON secrets (environment_id, folder_id, key) WHERE deleted_at IS NULL;
-- The partial index above covers live rows; the cascade from a purged
-- environment has to find deleted ones too.
CREATE INDEX secrets_environment_id_idx ON secrets (environment_id);

-- secret-folders no longer takes an environment condition, so a stored rule
-- that has one would no longer parse. The rewrite never widens what a rule
-- allows: an allow narrowed to some environments is dropped rather than
-- stretched to all of them, and a forbid loses the condition, which makes it
-- forbid in every environment instead of some.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.folder_rules(doc jsonb) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $$
    SELECT coalesce(jsonb_agg(
        CASE WHEN r->>'subject' <> 'secret-folders' OR jsonb_typeof(r->'conditions') <> 'object'
                  OR NOT (r->'conditions' ? 'environment') THEN r
             WHEN (r->'conditions') - 'environment' = '{}'::jsonb THEN r - 'conditions'
             ELSE jsonb_set(r, '{conditions}', (r->'conditions') - 'environment')
        END ORDER BY ord), '[]'::jsonb)
    FROM jsonb_array_elements(doc) WITH ORDINALITY AS t(r, ord)
    WHERE NOT (r->>'subject' = 'secret-folders'
               AND jsonb_typeof(r->'conditions') = 'object'
               AND r->'conditions' ? 'environment'
               AND coalesce((r->>'inverted')::boolean, false) = false)
$$;
-- +goose StatementEnd

UPDATE project_roles SET permissions = pg_temp.folder_rules(permissions)
    WHERE jsonb_path_exists(permissions, '$[*] ? (@.subject == "secret-folders" && exists(@.conditions.environment))');
UPDATE additional_privileges SET permissions = pg_temp.folder_rules(permissions)
    WHERE jsonb_path_exists(permissions, '$[*] ? (@.subject == "secret-folders" && exists(@.conditions.environment))');

-- +goose Down
-- The previous schema has one tree per environment and no way to say which
-- environment a shared folder would go back to, so the rows go, as 00007's
-- Down does. A Down restores the schema; it restores no data, and the rules
-- rewritten above stay as they are.
DELETE FROM secrets;
DELETE FROM folders;

DROP INDEX secrets_env_folder_key_live_idx;
DROP INDEX secrets_environment_id_idx;
ALTER TABLE secrets DROP COLUMN environment_id;
CREATE UNIQUE INDEX secrets_folder_key_live_idx ON secrets (folder_id, key) WHERE deleted_at IS NULL;

DROP INDEX folders_root_idx;
DROP INDEX folders_path_live_idx;
DROP INDEX folders_project_id_idx;
ALTER TABLE folders DROP COLUMN project_id;
ALTER TABLE folders ADD COLUMN environment_id uuid NOT NULL REFERENCES environments (id) ON DELETE CASCADE;
CREATE UNIQUE INDEX folders_root_idx ON folders (environment_id) WHERE parent_id IS NULL;
CREATE UNIQUE INDEX folders_path_live_idx ON folders (environment_id, path) WHERE deleted_at IS NULL;

INSERT INTO folders (environment_id, parent_id, name, path)
    SELECT id, NULL, '', '/' FROM environments;

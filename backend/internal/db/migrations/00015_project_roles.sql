-- +goose Up
-- A project may define its own roles beside the four built-in ones. A custom
-- role is a row here; a built-in role is a Go value and never has one, so
-- nothing in this table is ever seeded. A membership names a custom role the
-- way Infisical does: role = 'custom' with the id beside it.

CREATE TABLE project_roles (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- The project it belongs to. Deleting the project takes its roles with it,
    -- as it takes its environments; the memberships go in the same cascade, so
    -- the RESTRICT below cannot stand in the way of a purge.
    project_id  uuid        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name        text        NOT NULL,
    -- How a route addresses it and how a rule names it. The grammar is
    -- model.ValidateSlug's, as a project's, an environment's and a privilege's
    -- is; unique per project among all of them, because a role is never
    -- soft-deleted.
    slug        text        COLLATE "C" NOT NULL,
    description text        NOT NULL DEFAULT '',
    -- The rule list, the same document a built-in role carries and an
    -- additional privilege holds. It is read and written whole and nothing
    -- queries inside it, bar the one-off scan an environment rename does.
    permissions jsonb       NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT project_roles_name_length CHECK (char_length(name) BETWEEN 1 AND 64),
    CONSTRAINT project_roles_description_length CHECK (char_length(description) <= 256),
    CONSTRAINT project_roles_project_slug_unique UNIQUE (project_id, slug),
    CONSTRAINT project_roles_slug_format CHECK (
        slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND char_length(slug) <= 64
        AND slug !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND slug !~ '^[0-9a-f]{32}$'
    )
);

CREATE TRIGGER project_roles_set_updated_at BEFORE UPDATE ON project_roles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Which custom role an assignment names, null for a built-in one. RESTRICT
-- rather than CASCADE: a role that is assigned somewhere cannot be deleted
-- (role_in_use names the count), because deleting it would silently take
-- somebody's access away.
ALTER TABLE membership_roles ADD COLUMN custom_role_id uuid REFERENCES project_roles (id) ON DELETE RESTRICT;

-- 'custom' is the marker, not a role: it is meaningless without the id, and an
-- id is meaningless without it. The slug is reserved in Go for the same reason.
ALTER TABLE membership_roles ADD CONSTRAINT membership_roles_custom_role CHECK (
    (role = 'custom') = (custom_role_id IS NOT NULL)
);

-- One assignment per membership and role, widened to the custom role it names
-- so that a membership can carry two custom roles without their shared 'custom'
-- marker colliding. NULLS NOT DISTINCT keeps the built-in half of the key as
-- strict as it was: two rows for 'member' still collide. The name is the one
-- the table constraint had, so what a violation reports does not change.
ALTER TABLE membership_roles DROP CONSTRAINT membership_roles_membership_role_unique;
CREATE UNIQUE INDEX membership_roles_membership_role_unique
    ON membership_roles (membership_id, role, custom_role_id) NULLS NOT DISTINCT;

-- Which built-in roles this project hides from its pickers. Hiding removes a
-- choice and never access: no resolution query reads this column, and an
-- assignment somebody already holds keeps working. The instance's own list is
-- a key in instance_settings, and is a ceiling over this one.
ALTER TABLE projects ADD COLUMN hidden_roles text[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE projects DROP COLUMN hidden_roles;
DROP INDEX membership_roles_membership_role_unique;
ALTER TABLE membership_roles DROP CONSTRAINT membership_roles_custom_role;
ALTER TABLE membership_roles DROP COLUMN custom_role_id;
ALTER TABLE membership_roles ADD CONSTRAINT membership_roles_membership_role_unique UNIQUE (membership_id, role);
DROP TABLE project_roles;

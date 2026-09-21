-- +goose Up
-- A group is a named set of principals that joins a project as one, so that
-- access follows team membership: add somebody to platform and they have what
-- the platform team has in every project, with one audit event each way rather
-- than one per project. Groups hold machine identities as well as people,
-- because membership resolution already handles both.

CREATE TABLE groups (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text        NOT NULL,
    slug        text        COLLATE "C" NOT NULL,
    description text        NOT NULL DEFAULT '',
    -- source is 'local' for a group made here. The three directory sources are
    -- reserved so that a synced group can be recognised and refused every write
    -- (group_read_only) when SSO arrives; external_id is the directory's own
    -- identifier for it. Nothing writes anything but 'local' yet.
    source      text        NOT NULL DEFAULT 'local',
    external_id text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT groups_name_length CHECK (char_length(name) BETWEEN 1 AND 64),
    CONSTRAINT groups_description_length CHECK (char_length(description) <= 256),
    -- The slug grammar projects and environments use, and model.ValidateSlug in
    -- Go; the two must stay in step. A group is never deleted softly, so the
    -- slug is unique outright rather than among live rows.
    CONSTRAINT groups_slug_format CHECK (
        slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND char_length(slug) <= 64
        AND slug !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND slug !~ '^[0-9a-f]{32}$'
    ),
    CONSTRAINT groups_slug_unique UNIQUE (slug),
    CONSTRAINT groups_source CHECK (source IN ('local', 'oidc', 'scim', 'ldap'))
);

CREATE TRIGGER groups_set_updated_at BEFORE UPDATE ON groups
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Who is in a group: exactly one of a user and an identity, as a membership
-- names exactly one principal. There is no column for a group, which is how the
-- schema itself says that groups do not nest: nesting would make "why does this
-- person have access" a graph search, and directory sync flattens it anyway.
CREATE TABLE group_members (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id    uuid        NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    user_id     uuid        REFERENCES users (id) ON DELETE CASCADE,
    identity_id uuid        REFERENCES identities (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT group_members_one_principal CHECK (
        (user_id IS NOT NULL)::int + (identity_id IS NOT NULL)::int = 1
    ),
    CONSTRAINT group_members_group_user_unique UNIQUE (group_id, user_id),
    CONSTRAINT group_members_group_identity_unique UNIQUE (group_id, identity_id)
);

-- Resolving a request asks "which groups is this principal in", so the
-- principal leads an index of its own; the unique constraints above lead with
-- the group, which is what a group's member list reads.
CREATE INDEX group_members_user_idx ON group_members (user_id);
CREATE INDEX group_members_identity_idx ON group_members (identity_id);

-- A group joins a project exactly as a user does: the third principal column of
-- memberships, with the exactly-one CHECK widened to cover it. Deleting a group
-- removes its memberships by cascade, as deleting a user or an identity does.
ALTER TABLE memberships ADD COLUMN group_id uuid REFERENCES groups (id) ON DELETE CASCADE;
ALTER TABLE memberships DROP CONSTRAINT memberships_one_principal;
ALTER TABLE memberships ADD CONSTRAINT memberships_one_principal CHECK (
    (user_id IS NOT NULL)::int + (identity_id IS NOT NULL)::int + (group_id IS NOT NULL)::int = 1
);

-- Unique per scope and principal, as the other two are. NULLS NOT DISTINCT
-- makes the instance scope (project_id NULL) collide with itself, so a group
-- holds at most one instance role, and the partial WHERE keeps the three
-- indexes off each other's NULL principal column.
CREATE UNIQUE INDEX memberships_group_scope_idx ON memberships (project_id, group_id)
    NULLS NOT DISTINCT WHERE group_id IS NOT NULL;

-- +goose Down
DROP INDEX memberships_group_scope_idx;
ALTER TABLE memberships DROP CONSTRAINT memberships_one_principal;
ALTER TABLE memberships DROP COLUMN group_id;
ALTER TABLE memberships ADD CONSTRAINT memberships_one_principal CHECK (
    (user_id IS NOT NULL)::int + (identity_id IS NOT NULL)::int = 1
);
DROP TABLE group_members;
DROP TABLE groups;

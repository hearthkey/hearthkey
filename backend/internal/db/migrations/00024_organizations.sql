-- +goose Up
-- An organization is a delegated instance inside the instance: it owns
-- projects, has its own administrators, and has a policy that binds everyone
-- acting inside it. The schema is part of the open code; what runs on it is
-- licensed.
--
-- The policy lives on the row because it belongs to the organization rather
-- than to a role, so nobody routes around it by holding a different one. The
-- three durations may only shorten what the instance allows (12 hours idle, 30
-- days at most, one-hour machine tokens) and are never shorter than five
-- minutes; NULL means the instance's own value.
CREATE TABLE organizations (
    id                     uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name                   text        NOT NULL,
    slug                   text        COLLATE "C" NOT NULL,
    description            text        NOT NULL DEFAULT '',
    require_mfa            text        NOT NULL DEFAULT 'off',
    session_idle_timeout   interval,
    session_max_lifetime   interval,
    identity_token_ttl     interval,
    allow_external_members boolean     NOT NULL DEFAULT true,
    hidden_roles           text[]      NOT NULL DEFAULT '{}',
    created_by             uuid        REFERENCES users (id) ON DELETE SET NULL,
    deleted_at             timestamptz,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT organizations_name_length CHECK (char_length(name) BETWEEN 1 AND 64),
    CONSTRAINT organizations_description_length CHECK (char_length(description) <= 256),
    -- The slug grammar projects use, and model.ValidateSlug in Go; the two
    -- must stay in step.
    CONSTRAINT organizations_slug_format CHECK (
        slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND char_length(slug) <= 64
        AND slug !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND slug !~ '^[0-9a-f]{32}$'
    ),
    CONSTRAINT organizations_require_mfa CHECK (require_mfa IN ('off', 'admins', 'everyone')),
    CONSTRAINT organizations_session_idle_timeout_range CHECK (
        session_idle_timeout IS NULL OR session_idle_timeout BETWEEN interval '5 minutes' AND interval '12 hours'
    ),
    CONSTRAINT organizations_session_max_lifetime_range CHECK (
        session_max_lifetime IS NULL OR session_max_lifetime BETWEEN interval '5 minutes' AND interval '30 days'
    ),
    CONSTRAINT organizations_identity_token_ttl_range CHECK (
        identity_token_ttl IS NULL OR identity_token_ttl BETWEEN interval '5 minutes' AND interval '1 hour'
    ),
    -- The built-in project roles other than admin, which nothing may hide.
    CONSTRAINT organizations_hidden_roles CHECK (hidden_roles <@ ARRAY['member', 'viewer', 'no-access']::text[])
);

-- The slug is unique among live rows only, so deleting an organization frees
-- it, as deleting a project does.
CREATE UNIQUE INDEX organizations_slug_live_idx ON organizations (slug) WHERE deleted_at IS NULL;

CREATE TRIGGER organizations_set_updated_at BEFORE UPDATE ON organizations
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- A project is instance-level (NULL) or owned by one organization. An
-- organization that owns a project cannot be removed from under it; it is
-- emptied first.
ALTER TABLE projects ADD COLUMN organization_id uuid REFERENCES organizations (id) ON DELETE RESTRICT;
CREATE INDEX projects_organization_idx ON projects (organization_id);

-- A single project no longer requires a second step: the requirement moved to
-- the instance and to organizations, each governing its own.
ALTER TABLE projects DROP COLUMN enforce_mfa;

-- A membership attaches a principal to the instance (both scopes NULL), to a
-- project, or to an organization, never to two of them. Purging an
-- organization takes its memberships with it.
ALTER TABLE memberships ADD COLUMN organization_id uuid REFERENCES organizations (id) ON DELETE CASCADE;
ALTER TABLE memberships ADD CONSTRAINT memberships_one_scope CHECK (project_id IS NULL OR organization_id IS NULL);
CREATE INDEX memberships_organization_idx ON memberships (organization_id);

-- Unique per scope and principal, the scope now being the pair. NULLS NOT
-- DISTINCT still makes the instance scope (both NULL) collide with itself.
DROP INDEX memberships_user_scope_idx;
DROP INDEX memberships_identity_scope_idx;
DROP INDEX memberships_group_scope_idx;
CREATE UNIQUE INDEX memberships_user_scope_idx ON memberships (project_id, organization_id, user_id)
    NULLS NOT DISTINCT WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX memberships_identity_scope_idx ON memberships (project_id, organization_id, identity_id)
    NULLS NOT DISTINCT WHERE identity_id IS NOT NULL;
CREATE UNIQUE INDEX memberships_group_scope_idx ON memberships (project_id, organization_id, group_id)
    NULLS NOT DISTINCT WHERE group_id IS NOT NULL;

-- +goose Down
-- Going down forgets every organization membership and every project's owner.
DELETE FROM memberships WHERE organization_id IS NOT NULL;
DROP INDEX memberships_user_scope_idx;
DROP INDEX memberships_identity_scope_idx;
DROP INDEX memberships_group_scope_idx;
CREATE UNIQUE INDEX memberships_user_scope_idx ON memberships (project_id, user_id)
    NULLS NOT DISTINCT WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX memberships_identity_scope_idx ON memberships (project_id, identity_id)
    NULLS NOT DISTINCT WHERE identity_id IS NOT NULL;
CREATE UNIQUE INDEX memberships_group_scope_idx ON memberships (project_id, group_id)
    NULLS NOT DISTINCT WHERE group_id IS NOT NULL;
DROP INDEX memberships_organization_idx;
ALTER TABLE memberships DROP CONSTRAINT memberships_one_scope;
ALTER TABLE memberships DROP COLUMN organization_id;
ALTER TABLE projects ADD COLUMN enforce_mfa boolean NOT NULL DEFAULT false;
DROP INDEX projects_organization_idx;
ALTER TABLE projects DROP COLUMN organization_id;
DROP TABLE organizations;

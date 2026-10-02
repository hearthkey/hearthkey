-- +goose Up
-- An additional privilege is a rule list attached to one membership rather
-- than to a role: "this identity may also read /shared/TZ". It exists so that
-- a one-off grant does not need a one-off role, and it is resolved beside the
-- membership's role assignments, in the same query.

CREATE TABLE additional_privileges (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- The membership it belongs to. Taking the membership away takes the
    -- privilege with it, which is what makes removing somebody one delete.
    -- Only a project membership is ever given one; an instance membership has
    -- no project for a rule to be about, and a row on one would be read by
    -- nothing, because resolution asks for the memberships of one project.
    membership_id uuid        NOT NULL REFERENCES memberships (id) ON DELETE CASCADE,
    -- What it is called on the membership, and how a route addresses it. The
    -- grammar is model.ValidateSlug's, as a project's and an environment's is.
    slug          text        NOT NULL,
    -- The rule list, in the format a role's permissions have.
    permissions   jsonb       NOT NULL,
    -- The five temporary fields, exactly as membership_roles has them: a flag,
    -- the mode, the range the mode was written as, and the window the server
    -- derived from it. Expiry is a filter in the query that reads the row,
    -- never a job.
    is_temporary                boolean     NOT NULL DEFAULT false,
    temporary_mode              text,
    temporary_range             text,
    temporary_access_start_time timestamptz,
    temporary_access_end_time   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT additional_privileges_membership_slug_unique UNIQUE (membership_id, slug),
    CONSTRAINT additional_privileges_slug_format CHECK (
        slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND char_length(slug) <= 64
        AND slug !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND slug !~ '^[0-9a-f]{32}$'
    ),
    CONSTRAINT additional_privileges_temporary_window CHECK (
        NOT is_temporary OR (
            temporary_mode IS NOT NULL AND temporary_range IS NOT NULL
            AND temporary_access_start_time IS NOT NULL AND temporary_access_end_time IS NOT NULL
        )
    )
);

-- Every read is "what does this membership carry", so the membership leads.
CREATE INDEX additional_privileges_membership_idx ON additional_privileges (membership_id);

CREATE TRIGGER additional_privileges_set_updated_at BEFORE UPDATE ON additional_privileges
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The identities' old allow patterns go with the column that held them. Nothing is
-- translated: an identity is made a member of a project and given roles or
-- privileges, and the permission check alone decides whether it may write.
ALTER TABLE identities DROP COLUMN allow_patterns;

-- +goose Down
ALTER TABLE identities ADD COLUMN allow_patterns text[] NOT NULL DEFAULT '{}';
DROP TABLE additional_privileges;

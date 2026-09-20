-- +goose Up
-- An instance stops being one person. Users gain a lifecycle (invited, active,
-- disabled), the single-use links that move them through it get a table of
-- their own, and memberships arrive: one row per attachment of a principal to
-- a scope, used here only for the instance role.

-- status is 'invited' until the person accepts, 'active' once they have a
-- password, 'disabled' when an administrator turns the account off or deletes
-- (anonymises) it. An invited or anonymised row has no password_hash, which is
-- why the column becomes nullable; nothing can log in without one. Existing
-- rows are the people who already signed in, so they are active.
ALTER TABLE users
    ADD COLUMN status        text NOT NULL DEFAULT 'active',
    ADD COLUMN last_login_at timestamptz,
    ADD COLUMN invited_by    uuid REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN disabled_at   timestamptz;
ALTER TABLE users ALTER COLUMN password_hash DROP NOT NULL;
ALTER TABLE users ADD CONSTRAINT users_status CHECK (status IN ('invited', 'active', 'disabled'));

-- The single-use links: invitations, password resets and (from the account
-- work) email changes. Deliberately not access_tokens: that table is what the
-- bearer middleware resolves, and a link sent by email must never be able to
-- pass as a session however that middleware is later written. 32 random bytes
-- behind a purpose prefix, of which only the SHA-256 is stored, used once.
-- At most one row per user and purpose: issuing a new token deletes the one it
-- replaces, which is what voids the earlier link.
CREATE TABLE user_action_tokens (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    text        NOT NULL,
    token_hash bytea       NOT NULL,
    -- new_email is set only on an email change, where it is the address being
    -- confirmed; the users row keeps the old one until the link is followed.
    new_email  text,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_by uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT user_action_tokens_purpose CHECK (purpose IN ('invite', 'password_reset', 'email_change')),
    CONSTRAINT user_action_tokens_token_hash_unique UNIQUE (token_hash),
    CONSTRAINT user_action_tokens_token_hash_sha256 CHECK (octet_length(token_hash) = 32),
    CONSTRAINT user_action_tokens_new_email_lowercase CHECK (new_email IS NULL OR new_email = lower(new_email)),
    CONSTRAINT user_action_tokens_user_purpose_unique UNIQUE (user_id, purpose)
);

-- One row per attachment of a principal to a scope. project_id NULL means the
-- instance itself. Three nullable foreign keys rather than a type and an
-- untyped id, so deleting a user or an identity removes its memberships by
-- cascade; group_id arrives with groups.
CREATE TABLE memberships (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  uuid        REFERENCES projects (id) ON DELETE CASCADE,
    user_id     uuid        REFERENCES users (id) ON DELETE CASCADE,
    identity_id uuid        REFERENCES identities (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT memberships_one_principal CHECK (
        (user_id IS NOT NULL)::int + (identity_id IS NOT NULL)::int = 1
    )
);

-- Unique per scope and principal. NULLS NOT DISTINCT makes the instance scope
-- (project_id NULL) collide with itself, which is what makes a second instance
-- membership for one user impossible; the partial WHERE keeps the two indexes
-- from colliding on each other's NULL principal column.
CREATE UNIQUE INDEX memberships_user_scope_idx ON memberships (project_id, user_id)
    NULLS NOT DISTINCT WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX memberships_identity_scope_idx ON memberships (project_id, identity_id)
    NULLS NOT DISTINCT WHERE identity_id IS NOT NULL;

CREATE TRIGGER memberships_set_updated_at BEFORE UPDATE ON memberships
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The roles a membership carries, each optionally temporary. The five
-- temporary fields are the design's: a flag, the mode, the range the mode was
-- written as, and the window the server derived from it. Expiry is a filter in
-- the query that reads the row, never a job. custom_role_id arrives with
-- custom roles.
CREATE TABLE membership_roles (
    id                          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    membership_id               uuid        NOT NULL REFERENCES memberships (id) ON DELETE CASCADE,
    role                        text        NOT NULL,
    is_temporary                boolean     NOT NULL DEFAULT false,
    temporary_mode              text,
    temporary_range             text,
    temporary_access_start_time timestamptz,
    temporary_access_end_time   timestamptz,
    created_at                  timestamptz NOT NULL DEFAULT now(),
    updated_at                  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT membership_roles_membership_role_unique UNIQUE (membership_id, role),
    CONSTRAINT membership_roles_temporary_window CHECK (
        NOT is_temporary OR (
            temporary_mode IS NOT NULL AND temporary_range IS NOT NULL
            AND temporary_access_start_time IS NOT NULL AND temporary_access_end_time IS NOT NULL
        )
    )
);

CREATE INDEX membership_roles_membership_idx ON membership_roles (membership_id);

CREATE TRIGGER membership_roles_set_updated_at BEFORE UPDATE ON membership_roles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The people who already exist are the ones who ran setup, and setup creates
-- an instance administrator. A fresh database has no users here and gets its
-- membership from the setup transaction instead.
INSERT INTO memberships (project_id, user_id) SELECT NULL, id FROM users;
INSERT INTO membership_roles (membership_id, role)
    SELECT m.id, 'admin' FROM memberships m WHERE m.project_id IS NULL;

-- +goose Down
-- Restoring NOT NULL on password_hash fails while an invited or anonymised
-- user is on file, because there is no password to put there; disable or
-- delete those rows first.
DROP TABLE membership_roles;
DROP TABLE memberships;
DROP TABLE user_action_tokens;
ALTER TABLE users DROP CONSTRAINT users_status;
ALTER TABLE users ALTER COLUMN password_hash SET NOT NULL;
ALTER TABLE users
    DROP COLUMN status,
    DROP COLUMN last_login_at,
    DROP COLUMN invited_by,
    DROP COLUMN disabled_at;

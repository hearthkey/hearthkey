-- +goose Up
-- The whole schema.
--
-- Every identifier is a UUID. Every table has created_at; mutable tables have
-- updated_at maintained by the set_updated_at trigger. Timestamps are
-- timestamptz. Slugs (projects, environments, organizations, groups, roles,
-- privileges, guardrails) share one grammar: lowercase letters, digits and
-- hyphens, never parseable as a UUID, so a path segment is unambiguously one or
-- the other; model.ValidateSlug is the same rule in Go and the two must stay in
-- step. Keys, paths and slugs are collated "C": byte order is what the prefix
-- predicates and the listings want whatever the characters.
--
-- The five temporary fields that membership_roles, additional_privileges and
-- instance_privileges share are a flag, the mode, the range the mode was
-- written as, and the window the server derived from it. Expiry is a filter in
-- the query that reads the row, never a job.

-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- Instance-wide settings that are not configuration: the instance id, the
-- instance's policy (two-step requirement, hidden roles), and later runtime
-- switches such as the Infisical compatibility listener.
CREATE TABLE instance_settings (
    key        text        PRIMARY KEY,
    value      jsonb       NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO instance_settings (key, value) VALUES ('instance_id', to_jsonb(gen_random_uuid()::text));

-- ---------------------------------------------------------------------------
-- Principals
-- ---------------------------------------------------------------------------

-- People. password_hash is an Argon2id encoded string with its parameters
-- inline; an invited or anonymised row has none, and nothing can log in
-- without one. status is 'invited' until the person accepts, 'active' once
-- they have a password, 'disabled' when an administrator turns the account off
-- or deletes (anonymises) it. First and last name are what a directory (OIDC,
-- SCIM) supplies; display_name is derived from them at creation and a
-- directory may set it on its own.
--
-- locale is the language the web UI shows this person, applied at login on any
-- browser; NULL means the browser decides. The grammar is a permissive BCP 47
-- subset and must stay in step with model.NormalizeLocale.
-- password_changed_at is shown on the account page and read by nothing else.
--
-- organization_id is NULL for an instance-level person or names the
-- organization that owns them (see organizations). Its foreign key is added
-- below, once organizations exists.
CREATE TABLE users (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email               text        NOT NULL,
    password_hash       text,
    first_name          text        NOT NULL,
    last_name           text        NOT NULL,
    display_name        text        NOT NULL DEFAULT '',
    status              text        NOT NULL DEFAULT 'active',
    locale              text,
    organization_id     uuid,
    invited_by          uuid        REFERENCES users (id) ON DELETE SET NULL,
    last_login_at       timestamptz,
    password_changed_at timestamptz,
    disabled_at         timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_lowercase CHECK (email = lower(email)),
    CONSTRAINT users_email_unique UNIQUE (email),
    CONSTRAINT users_status CHECK (status IN ('invited', 'active', 'disabled')),
    CONSTRAINT users_locale_format CHECK (
        locale IS NULL OR (length(locale) <= 35 AND locale ~ '^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$')
    )
);

CREATE INDEX users_organization_idx ON users (organization_id);

CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- An organization is a delegated instance inside the instance: it owns
-- projects, users, machine identities and groups, has its own administrators,
-- and has a policy that binds everyone acting inside it.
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

-- A user, a machine identity or a group is instance-level (NULL) or owned by
-- one organization. Ownership is set when the row is made and changed only by
-- a transfer. An owned principal is confined to its organization: it holds
-- memberships only there and on the projects it owns, and sits only in its
-- groups. The store checks that on every write that would break it, in the
-- write's own transaction; the column is what it reads.
--
-- An organization that owns somebody cannot be removed from under them: it is
-- emptied first, by transfer or deletion. Deleting a person anonymises the row
-- and lets go of the organization there, so the tombstone holds nothing back.
ALTER TABLE users ADD CONSTRAINT users_organization_id_fkey
    FOREIGN KEY (organization_id) REFERENCES organizations (id) ON DELETE RESTRICT;

-- A group is a named set of principals that joins a project as one, so that
-- access follows team membership. Groups hold machine identities as well as
-- people.
CREATE TABLE groups (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name            text        NOT NULL,
    slug            text        COLLATE "C" NOT NULL,
    description     text        NOT NULL DEFAULT '',
    -- source is 'local' for a group made here. The three directory sources are
    -- reserved so that a synced group can be recognised and refused every write
    -- (group_read_only) when SSO arrives; external_id is the directory's own
    -- identifier for it. Nothing writes anything but 'local' yet.
    source          text        NOT NULL DEFAULT 'local',
    external_id     text,
    organization_id uuid        REFERENCES organizations (id) ON DELETE RESTRICT,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT groups_name_length CHECK (char_length(name) BETWEEN 1 AND 64),
    CONSTRAINT groups_description_length CHECK (char_length(description) <= 256),
    CONSTRAINT groups_slug_format CHECK (
        slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND char_length(slug) <= 64
        AND slug !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND slug !~ '^[0-9a-f]{32}$'
    ),
    -- A group is never deleted softly, so the slug is unique outright.
    CONSTRAINT groups_slug_unique UNIQUE (slug),
    CONSTRAINT groups_source CHECK (source IN ('local', 'oidc', 'scim', 'ldap'))
);

CREATE INDEX groups_organization_idx ON groups (organization_id);

CREATE TRIGGER groups_set_updated_at BEFORE UPDATE ON groups
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Machine identities (Infisical vocabulary: machine identity with universal
-- auth). client_id is a UUID because Infisical validates it as one when it
-- configures a connection. The client secret is shown once; only its Argon2id
-- hash is stored. created_by is the person who made it, who manages it beside
-- the administrators; NULL once their row is removed, and the administrators
-- alone manage it then.
CREATE TABLE identities (
    id                 uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name               text        NOT NULL,
    client_id          uuid        NOT NULL DEFAULT gen_random_uuid(),
    client_secret_hash text        NOT NULL,
    organization_id    uuid        REFERENCES organizations (id) ON DELETE RESTRICT,
    created_by         uuid        REFERENCES users (id) ON DELETE SET NULL,
    last_login_at      timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT identities_name_unique UNIQUE (name),
    CONSTRAINT identities_client_id_unique UNIQUE (client_id)
);

CREATE INDEX identities_created_by_idx ON identities (created_by);
CREATE INDEX identities_organization_idx ON identities (organization_id);

CREATE TRIGGER identities_set_updated_at BEFORE UPDATE ON identities
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Who is in a group: exactly one of a user and an identity. There is no column
-- for a group, which is how the schema says that groups do not nest: nesting
-- would make "why does this person have access" a graph search, and directory
-- sync flattens it anyway.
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

-- ---------------------------------------------------------------------------
-- Sessions, sign-in and account
-- ---------------------------------------------------------------------------

-- Sessions and machine tokens in one table. The bearer token is 32 random
-- bytes; only its SHA-256 is stored. principal_id points at users or
-- identities depending on principal_type, so there is no foreign key; deleting
-- a principal revokes its tokens in application code.
--
-- kind is 'browser' for a web session, 'cli' for one a browser approved for
-- the CLI, 'identity' for a machine token. label describes a CLI session,
-- user_agent and created_from are what the server saw at the login that issued
-- it, so the account page can describe a session without the token leaving
-- the database. auth_methods says how the session was made: 'pwd', 'otp' (an
-- authenticator code), 'passkey', 'recovery' (a recovery code). mfa_at is when
-- the second step happened; stepped_up_at is when the session last re-proved
-- itself, which the sensitive account routes require to be recent.
CREATE TABLE access_tokens (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash     bytea       NOT NULL,
    principal_type text        NOT NULL,
    principal_id   uuid        NOT NULL,
    kind           text        NOT NULL,
    label          text        NOT NULL DEFAULT '',
    user_agent     text        NOT NULL DEFAULT '',
    created_from   text        NOT NULL DEFAULT '',
    auth_methods   text[]      NOT NULL DEFAULT '{}',
    mfa_at         timestamptz,
    stepped_up_at  timestamptz,
    expires_at     timestamptz NOT NULL,
    last_used_at   timestamptz,
    revoked_at     timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT access_tokens_token_hash_unique UNIQUE (token_hash),
    CONSTRAINT access_tokens_token_hash_sha256 CHECK (octet_length(token_hash) = 32),
    CONSTRAINT access_tokens_principal_type CHECK (principal_type IN ('user', 'identity')),
    CONSTRAINT access_tokens_kind CHECK (kind IN ('browser', 'cli', 'identity')),
    CONSTRAINT access_tokens_user_agent_length CHECK (length(user_agent) <= 256),
    CONSTRAINT access_tokens_auth_methods CHECK (
        auth_methods <@ ARRAY['pwd', 'otp', 'passkey', 'recovery']::text[]
    )
);

CREATE INDEX access_tokens_principal_idx ON access_tokens (principal_type, principal_id);

-- Data keys, wrapped under the root key with the envelope in internal/crypto.
-- Exactly one row is active; older rows stay so secrets sealed under them
-- remain readable while a rotation re-encrypts.
CREATE TABLE kms_keys (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    version     integer     NOT NULL,
    wrapped_key bytea       NOT NULL,
    active      boolean     NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT kms_keys_version_unique UNIQUE (version),
    CONSTRAINT kms_keys_version_positive CHECK (version >= 1)
);

CREATE UNIQUE INDEX kms_keys_one_active_idx ON kms_keys ((true)) WHERE active;

-- Pending browser logins started by the CLI. The CLI creates a row and holds
-- the secret, and prints a user code the approver must type, so a link alone
-- cannot be approved by someone who did not run the command; started_from is
-- the address the request came from, for the approval page to show. The user
-- approves it in the web UI, which issues a session for the CLI. The session
-- token is handed to the CLI directly from the browser when it can reach the
-- CLI's local port, and otherwise stored here sealed under the data key until
-- the CLI polls for it. Rows are short-lived and deleted when claimed, denied
-- or expired; an expired approved row has its access token revoked.
CREATE TABLE cli_logins (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    secret_hash     bytea       NOT NULL,
    user_code       text        NOT NULL,
    label           text        NOT NULL DEFAULT '',
    started_from    text        NOT NULL DEFAULT '',
    status          text        NOT NULL DEFAULT 'pending',
    sealed_token    bytea,
    kms_key_version integer     REFERENCES kms_keys (version),
    access_token_id uuid,
    approved_by     uuid,
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    CONSTRAINT cli_logins_secret_hash_sha256 CHECK (octet_length(secret_hash) = 32),
    CONSTRAINT cli_logins_status CHECK (status IN ('pending', 'approved', 'denied')),
    CONSTRAINT cli_logins_approved_has_token CHECK (
        status <> 'approved' OR (sealed_token IS NOT NULL AND kms_key_version IS NOT NULL AND access_token_id IS NOT NULL)
    )
);

CREATE INDEX cli_logins_expires_at_idx ON cli_logins (expires_at);

-- The single-use links: invitations, password resets and email changes.
-- Deliberately not access_tokens: that table is what the bearer middleware
-- resolves, and a link sent by email must never be able to pass as a session
-- however that middleware is later written. 32 random bytes behind a purpose
-- prefix, of which only the SHA-256 is stored, used once. At most one row per
-- user and purpose: issuing a new token deletes the one it replaces, which is
-- what voids the earlier link.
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

-- The state between the first and second step of a sign-in. Deliberately its
-- own table for the reason user_action_tokens is one: a half-finished login
-- must never be resolvable as a session, however the bearer middleware is
-- later written. user_id is NULL for a passkey-first sign-in, where the
-- credential names the user and the challenge does not. Five minutes, five
-- attempts, single use: attempts and used_at are filters in the query that
-- reads the row, not a job.
CREATE TABLE auth_challenges (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          uuid        REFERENCES users (id) ON DELETE CASCADE,
    purpose          text        NOT NULL,
    secret_hash      bytea       NOT NULL,
    -- webauthn_session holds the library's in-flight state for a passkey
    -- challenge; NULL for the password-and-code purposes.
    webauthn_session jsonb,
    attempts         integer     NOT NULL DEFAULT 0,
    expires_at       timestamptz NOT NULL,
    used_at          timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT auth_challenges_purpose CHECK (
        purpose IN ('mfa_login', 'mfa_enroll', 'passkey_login', 'passkey_register', 'step_up')
    ),
    CONSTRAINT auth_challenges_secret_hash_unique UNIQUE (secret_hash),
    CONSTRAINT auth_challenges_secret_hash_sha256 CHECK (octet_length(secret_hash) = 32),
    CONSTRAINT auth_challenges_attempts CHECK (attempts >= 0)
);

CREATE INDEX auth_challenges_user_idx ON auth_challenges (user_id);
CREATE INDEX auth_challenges_expires_idx ON auth_challenges (expires_at);

-- One authenticator per user. The shared secret is sealed under the data key
-- with the user's id as associated data, so a database dump alone yields no
-- working secret and a row cannot be transplanted to another account.
-- confirmed_at is NULL until the first correct code, and an unconfirmed row is
-- ignored at login. last_used_step is the RFC 6238 time step the last accepted
-- code belonged to, which is what stops a code being replayed inside its
-- window; last_used_at is the same moment as the account page shows it.
CREATE TABLE user_totp (
    user_id         uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    sealed_secret   bytea       NOT NULL,
    kms_key_version integer     NOT NULL,
    confirmed_at    timestamptz,
    last_used_step  bigint,
    last_used_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT user_totp_last_used_step CHECK (last_used_step IS NULL OR last_used_step > 0)
);

-- Ten single-use codes per user, replaced together. Only the SHA-256 is
-- stored: 80 bits of entropy each makes a slow hash unnecessary.
CREATE TABLE user_recovery_codes (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash  bytea       NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT user_recovery_codes_code_hash_sha256 CHECK (octet_length(code_hash) = 32),
    CONSTRAINT user_recovery_codes_user_code_unique UNIQUE (user_id, code_hash)
);

CREATE INDEX user_recovery_codes_user_idx ON user_recovery_codes (user_id);

-- Passkeys: WebAuthn credentials, any number per person, each named. They are
-- the phishing-resistant second factor and, with user verification, a complete
-- sign-in on their own. Nothing here is secret: a public key, the identifiers
-- the authenticator reports about itself, and the counters the specification
-- asks a relying party to keep. There is therefore nothing to seal, and a
-- database dump reveals no credential anybody could use.
--
-- The user handle given to authenticators is the user's id bytes, which is
-- opaque and carries nothing personal, so no column holds one: a discoverable
-- sign-in reads the handle back and it is already the key of users.
CREATE TABLE user_passkeys (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    credential_id   bytea       NOT NULL,
    public_key      bytea       NOT NULL,
    -- sign_count is the authenticator's own counter. It only ever moves
    -- forward: a value that does not is the signal that a credential may have
    -- been cloned, and the assertion carrying it is refused.
    sign_count      bigint      NOT NULL DEFAULT 0,
    aaguid          bytea,
    transports      text[]      NOT NULL DEFAULT '{}',
    backup_eligible boolean     NOT NULL DEFAULT false,
    -- backup_state is what lets the UI say "synced" against "this device
    -- only". It travels with the credential, so it is written again at every
    -- assertion rather than only at registration.
    backup_state    boolean     NOT NULL DEFAULT false,
    name            text        NOT NULL,
    last_used_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    -- Unique across the instance rather than per person: a passkey-first
    -- sign-in finds the person from the credential id, so one id may never
    -- name two of them.
    CONSTRAINT user_passkeys_credential_id_unique UNIQUE (credential_id),
    CONSTRAINT user_passkeys_credential_id_length CHECK (octet_length(credential_id) BETWEEN 1 AND 1023),
    CONSTRAINT user_passkeys_public_key_present CHECK (octet_length(public_key) > 0),
    CONSTRAINT user_passkeys_aaguid_length CHECK (aaguid IS NULL OR octet_length(aaguid) = 16),
    CONSTRAINT user_passkeys_sign_count CHECK (sign_count >= 0),
    CONSTRAINT user_passkeys_name_present CHECK (name <> '')
);

CREATE INDEX user_passkeys_user_idx ON user_passkeys (user_id);

-- One profile photo per person, in Postgres: a few tens of kilobytes each,
-- inside the one backup that already matters, with no second service to run
-- and no volume to mount.
--
-- Only the server's own re-encoding is ever stored: the upload is decoded,
-- cropped square from the centre, scaled to 256 by 256, flattened onto white
-- and written back out as JPEG, so what is served is bytes this server
-- produced rather than bytes an uploader chose, with no EXIF (the GPS
-- position phones embed included) and a bounded size.
--
-- The cascade catches a row that is really deleted; deleting a person
-- anonymises their row in place instead, so store.AnonymiseUser removes the
-- photo in the same transaction.
CREATE TABLE user_photos (
    user_id      uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    -- What is in bytes. Always image/jpeg today; the column names the format
    -- so that a second one needs a migration rather than a guess on read.
    content_type text        NOT NULL,
    bytes        bytea       NOT NULL,
    -- The SHA-256 of bytes. Its first four bytes are the version in photoUrl,
    -- so a changed photo is a changed URL and the response can be cached for
    -- a year.
    sha256       bytea       NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT user_photos_content_type CHECK (content_type = 'image/jpeg'),
    CONSTRAINT user_photos_sha256 CHECK (octet_length(sha256) = 32),
    CONSTRAINT user_photos_bytes_present CHECK (octet_length(bytes) > 0)
);

CREATE TRIGGER user_photos_set_updated_at BEFORE UPDATE ON user_photos
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- Projects, environments, folders and secrets
-- ---------------------------------------------------------------------------

-- A project is the unit of sharing. It is instance-level (organization_id
-- NULL) or owned by one organization; an organization that owns a project
-- cannot be removed from under it, it is emptied first.
--
-- hidden_roles are the built-in roles this project hides from its pickers.
-- Hiding removes a choice and never access: no resolution query reads the
-- column, and an assignment somebody already holds keeps working. The
-- instance's own list is a key in instance_settings, and is a ceiling over
-- this one.
--
-- secret_overwrite is what a write that means to add a key does when the key
-- is already there: refuse it, refuse it until it is repeated acknowledging
-- that, or write a new version as any other write would. A write that does not
-- say it is an add is an upsert whatever this says.
--
-- color is the colour the project is shown in, stored so that every client
-- agrees on it; the service picks one for a new project, so it has no default.
CREATE TABLE projects (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name             text        NOT NULL,
    slug             text        COLLATE "C" NOT NULL,
    description      text        NOT NULL DEFAULT '',
    color            text        NOT NULL,
    organization_id  uuid        REFERENCES organizations (id) ON DELETE RESTRICT,
    hidden_roles     text[]      NOT NULL DEFAULT '{}',
    secret_overwrite text        NOT NULL DEFAULT 'warn',
    created_by       uuid        NOT NULL REFERENCES users (id),
    deleted_at       timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT projects_name_length CHECK (char_length(name) BETWEEN 1 AND 64),
    CONSTRAINT projects_description_length CHECK (char_length(description) <= 256),
    CONSTRAINT projects_slug_format CHECK (
        slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND char_length(slug) <= 64
        AND slug !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND slug !~ '^[0-9a-f]{32}$'
    ),
    CONSTRAINT projects_color_value
        CHECK (color IN ('red', 'orange', 'amber', 'lime', 'green', 'teal', 'sky', 'blue', 'violet', 'pink')),
    CONSTRAINT projects_secret_overwrite_value CHECK (secret_overwrite IN ('error', 'warn', 'overwrite'))
);

-- The slug is unique among live rows only, so deleting a project frees it.
CREATE UNIQUE INDEX projects_slug_live_idx ON projects (slug) WHERE deleted_at IS NULL;
CREATE INDEX projects_organization_idx ON projects (organization_id);

CREATE TRIGGER projects_set_updated_at BEFORE UPDATE ON projects
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- An environment is a named partition of a project's secrets.
--
-- position is 1-based and unique per project among live rows. The constraint
-- has to be deferrable, so that a reorder is one transaction rather than a
-- shuffle through spare numbers, and a deferrable constraint cannot be a
-- partial index. deleted_key stands in for the WHERE clause: it is NULL while
-- the row is live and the row's own id once it is deleted, so with NULLS NOT
-- DISTINCT two live rows collide on a position and a deleted row collides
-- with nothing, which is what frees its position the moment it is deleted.
--
-- secret_default flags the environments a new secret is offered in, a flag on
-- each environment rather than a list on the project, so a renamed environment
-- keeps it and a deleted one takes it along. None flagged means the client
-- chooses.
CREATE TABLE environments (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id     uuid        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name           text        NOT NULL,
    slug           text        COLLATE "C" NOT NULL,
    position       integer     NOT NULL,
    secret_default boolean     NOT NULL DEFAULT false,
    deleted_at     timestamptz,
    deleted_key    uuid        GENERATED ALWAYS AS (CASE WHEN deleted_at IS NULL THEN NULL::uuid ELSE id END) STORED,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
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

-- A project has one folder tree, and every environment keeps its own secrets
-- in it. A secret's key is the last segment only, so the same name may exist
-- in two folders. The absolute path is materialised on every row: recursive
-- listings and the access predicates are then a LIKE on one indexed column of
-- a small table, and a rename or a move rewrites a subtree with one UPDATE
-- over folders alone, touching no ciphertext.
CREATE TABLE folders (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id  uuid        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    -- NULL only for the root; folders_root_idx allows one root per project.
    parent_id   uuid        REFERENCES folders (id) ON DELETE CASCADE,
    name        text        COLLATE "C" NOT NULL,
    path        text        COLLATE "C" NOT NULL,
    description text        NOT NULL DEFAULT '',
    -- Soft delete, so a deleted secret keeps a readable location in its history.
    deleted_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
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

-- One root per project, for the lifetime of the project: the root is never
-- deleted, so this is not restricted to live rows.
CREATE UNIQUE INDEX folders_root_idx ON folders (project_id) WHERE parent_id IS NULL;
-- Unique per project among live rows, so deleting a folder frees its path.
CREATE UNIQUE INDEX folders_path_live_idx ON folders (project_id, path) WHERE deleted_at IS NULL;
-- The partial indexes above cover live rows and roots; the cascade from a
-- purged project has to find deleted ones too.
CREATE INDEX folders_project_id_idx ON folders (project_id);
-- Children are read by parent, and the cascade has to find deleted rows too.
CREATE INDEX folders_parent_idx ON folders (parent_id);

CREATE TRIGGER folders_set_updated_at BEFORE UPDATE ON folders
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- A secret is one key in one folder of one environment. Values live in
-- secret_versions. Soft delete keeps history readable; the unique index covers
-- live rows only so a deleted key can be created again. Purging a project or
-- an environment is the one operation that destroys ciphertext, and it does so
-- through these cascades.
--
-- The key grammar is operator policy (HEARTHKEY_KEY_CHECK_*), checked in
-- model.KeyPolicy before a write. The constraint keeps only the rules no
-- policy can turn off: non-empty, at most 256 characters, no "*" (the pattern
-- wildcard) and no "/" (which joins a key to its folder). model.CheckKey holds
-- the same rule and the two must stay in step.
CREATE TABLE secrets (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id  uuid        NOT NULL REFERENCES environments (id) ON DELETE CASCADE,
    folder_id       uuid        NOT NULL REFERENCES folders (id) ON DELETE CASCADE,
    key             text        COLLATE "C" NOT NULL,
    comment         text        NOT NULL DEFAULT '',
    current_version integer     NOT NULL DEFAULT 0,
    deleted_at      timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT secrets_key_format CHECK (
        length(key) BETWEEN 1 AND 256
        AND position('*' IN key) = 0
        AND position('/' IN key) = 0
    ),
    CONSTRAINT secrets_current_version_nonnegative CHECK (current_version >= 0)
);

CREATE UNIQUE INDEX secrets_env_folder_key_live_idx ON secrets (environment_id, folder_id, key) WHERE deleted_at IS NULL;
-- The partial index above covers live rows; the cascades from a purged
-- environment or folder have to find deleted ones too.
CREATE INDEX secrets_environment_id_idx ON secrets (environment_id);
CREATE INDEX secrets_folder_id_idx ON secrets (folder_id);

CREATE TRIGGER secrets_set_updated_at BEFORE UPDATE ON secrets
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Append-only value history. ciphertext is nonce ‖ ciphertext ‖ tag sealed
-- under the data key named by kms_key_version, with the secret's id and the
-- version bound in as associated data, so a blob cannot be moved between
-- secrets or versions; it is not bound to the folder, so moving a secret
-- touches no ciphertext.
CREATE TABLE secret_versions (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    secret_id       uuid        NOT NULL REFERENCES secrets (id) ON DELETE CASCADE,
    version         integer     NOT NULL,
    ciphertext      bytea       NOT NULL,
    kms_key_version integer     NOT NULL REFERENCES kms_keys (version),
    created_by_type text        NOT NULL,
    created_by_id   uuid        NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT secret_versions_secret_version_unique UNIQUE (secret_id, version),
    CONSTRAINT secret_versions_version_positive CHECK (version >= 1),
    CONSTRAINT secret_versions_created_by_type CHECK (created_by_type IN ('user', 'identity'))
);

-- ---------------------------------------------------------------------------
-- Access
-- ---------------------------------------------------------------------------

-- One row per attachment of a principal to a scope: the instance (both scope
-- columns NULL), a project, or an organization, never two of them. Three
-- nullable principal columns rather than a type and an untyped id, so deleting
-- a user, an identity or a group removes its memberships by cascade, as
-- purging a project or an organization does.
CREATE TABLE memberships (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id      uuid        REFERENCES projects (id) ON DELETE CASCADE,
    organization_id uuid        REFERENCES organizations (id) ON DELETE CASCADE,
    user_id         uuid        REFERENCES users (id) ON DELETE CASCADE,
    identity_id     uuid        REFERENCES identities (id) ON DELETE CASCADE,
    group_id        uuid        REFERENCES groups (id) ON DELETE CASCADE,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT memberships_one_principal CHECK (
        (user_id IS NOT NULL)::int + (identity_id IS NOT NULL)::int + (group_id IS NOT NULL)::int = 1
    ),
    CONSTRAINT memberships_one_scope CHECK (project_id IS NULL OR organization_id IS NULL)
);

-- Unique per scope and principal. NULLS NOT DISTINCT makes the instance scope
-- (both NULL) collide with itself, which is what makes a second instance
-- membership for one principal impossible; the partial WHERE keeps the three
-- indexes off each other's NULL principal column.
CREATE UNIQUE INDEX memberships_user_scope_idx ON memberships (project_id, organization_id, user_id)
    NULLS NOT DISTINCT WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX memberships_identity_scope_idx ON memberships (project_id, organization_id, identity_id)
    NULLS NOT DISTINCT WHERE identity_id IS NOT NULL;
CREATE UNIQUE INDEX memberships_group_scope_idx ON memberships (project_id, organization_id, group_id)
    NULLS NOT DISTINCT WHERE group_id IS NOT NULL;
CREATE INDEX memberships_organization_idx ON memberships (organization_id);

CREATE TRIGGER memberships_set_updated_at BEFORE UPDATE ON memberships
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- memberships comes before project_roles on purpose. Deleting a project or an
-- organization cascades to both, and Postgres fires those cascades in the
-- order their foreign keys were created (each key's internal trigger is named
-- after its object id, and triggers fire in name order). The RESTRICT on
-- membership_roles.custom_role_id is checked at once, so the memberships, and
-- their membership_roles with them, must be gone before the roles they name.

-- Custom roles, beside the four built-in ones. A built-in role is a Go value
-- and never has a row, so nothing in this table is seeded. A role belongs to
-- one project or to one organization, never both. An organization's roles use
-- the project grammar and are assignable in its memberships' project roles and
-- on direct memberships of any of its projects; a project's own stay usable
-- only there. Purging the owner takes its roles with it; the memberships go in
-- the same cascade, so the RESTRICT on membership_roles cannot stand in the
-- way of a purge. A role is never soft-deleted, so the slug is unique per
-- owner outright.
--
-- permissions is the rule list, the same document a built-in role carries and
-- an additional privilege holds. It is read and written whole and nothing
-- queries inside it, bar the one-off scan an environment rename does.
CREATE TABLE project_roles (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id      uuid        REFERENCES projects (id) ON DELETE CASCADE,
    organization_id uuid        REFERENCES organizations (id) ON DELETE CASCADE,
    name            text        NOT NULL,
    slug            text        COLLATE "C" NOT NULL,
    description     text        NOT NULL DEFAULT '',
    permissions     jsonb       NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT project_roles_name_length CHECK (char_length(name) BETWEEN 1 AND 64),
    CONSTRAINT project_roles_description_length CHECK (char_length(description) <= 256),
    CONSTRAINT project_roles_one_owner CHECK (num_nonnulls(project_id, organization_id) = 1),
    CONSTRAINT project_roles_project_slug_unique UNIQUE (project_id, slug),
    CONSTRAINT project_roles_organization_slug_unique UNIQUE (organization_id, slug),
    CONSTRAINT project_roles_slug_format CHECK (
        slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND char_length(slug) <= 64
        AND slug !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND slug !~ '^[0-9a-f]{32}$'
    )
);

CREATE INDEX project_roles_organization_idx ON project_roles (organization_id);

CREATE TRIGGER project_roles_set_updated_at BEFORE UPDATE ON project_roles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The roles a membership carries, each optionally temporary.
--
-- A custom role is named the way Infisical does: role = 'custom' with the id
-- beside it. 'custom' is the marker, not a role: it is meaningless without
-- the id, and an id is meaningless without it; the slug is reserved in Go for
-- the same reason. RESTRICT rather than CASCADE: a role that is assigned
-- somewhere cannot be deleted (role_in_use names the count), because deleting
-- it would silently take somebody's access away.
--
-- target is 'scope' for a role that governs the membership's own scope. An
-- organization membership may also carry project roles that apply in every
-- live project the organization owns, as if held there directly (target
-- 'projects'); a project or instance membership only ever carries 'scope'.
-- Which target a row may have, and which slugs each target takes, is checked
-- by the store in the write's own transaction: the membership's scope is in
-- another table.
CREATE TABLE membership_roles (
    id                          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    membership_id               uuid        NOT NULL REFERENCES memberships (id) ON DELETE CASCADE,
    target                      text        NOT NULL DEFAULT 'scope',
    role                        text        NOT NULL,
    custom_role_id              uuid        REFERENCES project_roles (id) ON DELETE RESTRICT,
    is_temporary                boolean     NOT NULL DEFAULT false,
    temporary_mode              text,
    temporary_range             text,
    temporary_access_start_time timestamptz,
    temporary_access_end_time   timestamptz,
    created_at                  timestamptz NOT NULL DEFAULT now(),
    updated_at                  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT membership_roles_target CHECK (target IN ('scope', 'projects')),
    CONSTRAINT membership_roles_custom_role CHECK ((role = 'custom') = (custom_role_id IS NOT NULL)),
    CONSTRAINT membership_roles_temporary_window CHECK (
        NOT is_temporary OR (
            temporary_mode IS NOT NULL AND temporary_range IS NOT NULL
            AND temporary_access_start_time IS NOT NULL AND temporary_access_end_time IS NOT NULL
        )
    )
);

-- One assignment per membership, target and role, widened to the custom role
-- it names so that a membership can carry two custom roles without their
-- shared 'custom' marker colliding. NULLS NOT DISTINCT keeps the built-in half
-- of the key strict: two rows for 'member' collide.
CREATE UNIQUE INDEX membership_roles_membership_role_unique
    ON membership_roles (membership_id, target, role, custom_role_id) NULLS NOT DISTINCT;
CREATE INDEX membership_roles_membership_idx ON membership_roles (membership_id);

CREATE TRIGGER membership_roles_set_updated_at BEFORE UPDATE ON membership_roles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- An additional privilege is a rule list attached to one membership rather
-- than to a role: "this identity may also read /shared/TZ". It exists so that
-- a one-off grant does not need a one-off role, and it is resolved beside the
-- membership's role assignments, in the same query. Taking the membership away
-- takes the privilege with it, which is what makes removing somebody one
-- delete. An instance membership is never given one: it has no project for a
-- rule to be about. target is as on membership_roles; the slug stays unique on
-- its membership whatever its target, because a route addresses it by that
-- slug alone.
CREATE TABLE additional_privileges (
    id                          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    membership_id               uuid        NOT NULL REFERENCES memberships (id) ON DELETE CASCADE,
    target                      text        NOT NULL DEFAULT 'scope',
    slug                        text        NOT NULL,
    -- The rule list, in the format a role's permissions have.
    permissions                 jsonb       NOT NULL,
    is_temporary                boolean     NOT NULL DEFAULT false,
    temporary_mode              text,
    temporary_range             text,
    temporary_access_start_time timestamptz,
    temporary_access_end_time   timestamptz,
    created_at                  timestamptz NOT NULL DEFAULT now(),
    updated_at                  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT additional_privileges_membership_slug_unique UNIQUE (membership_id, slug),
    CONSTRAINT additional_privileges_target CHECK (target IN ('scope', 'projects')),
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

-- An instance privilege gives one user or group an instance permission without
-- making them an administrator, the same idea as a project's additional
-- privileges one level up. Deleting the holder takes the grant with it; the
-- anonymising delete keeps the user row, so it removes the grants itself.
-- created_by is the administrator who granted it: the grant outlives them, so
-- their row going takes the attribution and not the access.
CREATE TABLE instance_privileges (
    id                          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                     uuid        REFERENCES users (id) ON DELETE CASCADE,
    group_id                    uuid        REFERENCES groups (id) ON DELETE CASCADE,
    -- The rule list, in the format a role's permissions have; validation
    -- accepts only the grantable instance permissions.
    permissions                 jsonb       NOT NULL,
    is_temporary                boolean     NOT NULL DEFAULT false,
    temporary_mode              text,
    temporary_range             text,
    temporary_access_start_time timestamptz,
    temporary_access_end_time   timestamptz,
    created_by                  uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at                  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT instance_privileges_one_holder CHECK (
        (user_id IS NOT NULL)::int + (group_id IS NOT NULL)::int = 1
    ),
    CONSTRAINT instance_privileges_temporary_window CHECK (
        NOT is_temporary OR (
            temporary_mode IS NOT NULL AND temporary_range IS NOT NULL
            AND temporary_access_start_time IS NOT NULL AND temporary_access_end_time IS NOT NULL
        )
    )
);

-- Every read is "what does this holder hold", so the holder leads the index.
CREATE INDEX instance_privileges_user_idx ON instance_privileges (user_id);
CREATE INDEX instance_privileges_group_idx ON instance_privileges (group_id);

-- A guardrail is a named, forbid-only rule list an organization binds every
-- principal of one type with, in every project it owns: people, machine
-- identities, or both. It is appended to whatever their roles and privileges
-- grant, and because a forbid always wins, nobody routes around it by holding
-- a different role. It never applies to administering the organization
-- itself, so an organization cannot lock its own administrators out of
-- undoing one. The rules are the project grammar; that every one of them
-- forbids is checked where the document is parsed, as every document's
-- grammar is. Purging the organization takes its guardrails with it.
CREATE TABLE organization_guardrails (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid        NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    slug            text        COLLATE "C" NOT NULL,
    name            text        NOT NULL,
    description     text        NOT NULL DEFAULT '',
    applies_to      text        NOT NULL,
    permissions     jsonb       NOT NULL,
    created_by      uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT organization_guardrails_slug_unique UNIQUE (organization_id, slug),
    CONSTRAINT organization_guardrails_name_length CHECK (char_length(name) BETWEEN 1 AND 64),
    CONSTRAINT organization_guardrails_description_length CHECK (char_length(description) <= 256),
    CONSTRAINT organization_guardrails_applies_to CHECK (applies_to IN ('users', 'identities', 'all')),
    CONSTRAINT organization_guardrails_slug_format CHECK (
        slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND char_length(slug) <= 64
        AND slug !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND slug !~ '^[0-9a-f]{32}$'
    )
);

CREATE INDEX organization_guardrails_organization_idx ON organization_guardrails (organization_id);

CREATE TRIGGER organization_guardrails_set_updated_at BEFORE UPDATE ON organization_guardrails
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE
    organization_guardrails, instance_privileges, additional_privileges, membership_roles,
    memberships, project_roles, secret_versions, secrets, folders, environments, projects,
    user_photos, user_passkeys, user_recovery_codes, user_totp, auth_challenges,
    user_action_tokens, cli_logins, kms_keys, access_tokens, group_members, identities,
    groups, organizations, users, instance_settings;
DROP FUNCTION set_updated_at();

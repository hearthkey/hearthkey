-- +goose Up
-- Milestone 1 baseline: a flat, versioned secret store with one admin user and
-- machine identities. See design/milestone-1-homelab-mvp, section 04.
--
-- Every identifier is a UUID. Every table has created_at; mutable tables have
-- updated_at maintained by the set_updated_at trigger. Timestamps are timestamptz.

-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- Instance-wide settings that are not configuration: the instance id, and later
-- runtime switches such as the Infisical compatibility listener.
CREATE TABLE instance_settings (
    key        text        PRIMARY KEY,
    value      jsonb       NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO instance_settings (key, value) VALUES ('instance_id', to_jsonb(gen_random_uuid()::text));

-- Human accounts. One row in milestone 1, but the table is the real one.
-- password_hash is an Argon2id encoded string with its parameters inline.
CREATE TABLE users (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text        NOT NULL,
    password_hash text        NOT NULL,
    display_name  text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_lowercase CHECK (email = lower(email)),
    CONSTRAINT users_email_unique UNIQUE (email)
);

CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Machine identities (Infisical vocabulary: machine identity with universal auth).
-- client_id is a UUID because Infisical validates it as one when it configures a
-- connection. The client secret is shown once; only its Argon2id hash is stored.
-- allow_patterns are read-only key globs, validated by the server before write.
CREATE TABLE identities (
    id                 uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name               text        NOT NULL,
    client_id          uuid        NOT NULL DEFAULT gen_random_uuid(),
    client_secret_hash text        NOT NULL,
    allow_patterns     text[]      NOT NULL DEFAULT '{}',
    last_login_at      timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT identities_name_unique UNIQUE (name),
    CONSTRAINT identities_client_id_unique UNIQUE (client_id)
);

CREATE TRIGGER identities_set_updated_at BEFORE UPDATE ON identities
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Sessions and machine tokens in one table. The bearer token is 32 random bytes;
-- only its SHA-256 is stored. principal_id points at users or identities depending
-- on principal_type, so there is no foreign key; deleting a principal revokes its
-- tokens in application code.
CREATE TABLE access_tokens (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash     bytea       NOT NULL,
    principal_type text        NOT NULL,
    principal_id   uuid        NOT NULL,
    expires_at     timestamptz NOT NULL,
    last_used_at   timestamptz,
    revoked_at     timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT access_tokens_token_hash_unique UNIQUE (token_hash),
    CONSTRAINT access_tokens_token_hash_sha256 CHECK (octet_length(token_hash) = 32),
    CONSTRAINT access_tokens_principal_type CHECK (principal_type IN ('user', 'identity'))
);

CREATE INDEX access_tokens_principal_idx ON access_tokens (principal_type, principal_id);

-- Data keys, wrapped under the root key with the envelope in internal/crypto.
-- Exactly one row is active; older rows stay so secrets sealed under them remain
-- readable while a rotation re-encrypts.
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

-- Secrets are a flat namespace; "/" is a separator by convention only. Values live
-- in secret_versions. Soft delete keeps history readable; the unique index covers
-- live rows only so a deleted key can be created again. key is collated "C"
-- (safe: keys are ASCII by constraint) so that access checks written as
-- LIKE 'prefix%' can use the unique index and listings sort in byte order.
CREATE TABLE secrets (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    key             text        COLLATE "C" NOT NULL,
    comment         text        NOT NULL DEFAULT '',
    current_version integer     NOT NULL DEFAULT 0,
    deleted_at      timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT secrets_key_format CHECK (
        length(key) <= 256
        AND key ~ '^[A-Za-z0-9_][A-Za-z0-9_.-]*(/[A-Za-z0-9_][A-Za-z0-9_.-]*)*$'
    ),
    CONSTRAINT secrets_current_version_nonnegative CHECK (current_version >= 0)
);

CREATE UNIQUE INDEX secrets_key_live_idx ON secrets (key) WHERE deleted_at IS NULL;

CREATE TRIGGER secrets_set_updated_at BEFORE UPDATE ON secrets
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Append-only value history. ciphertext is nonce ‖ ciphertext ‖ tag sealed under
-- the data key named by kms_key_version, with the secret key bound in as
-- associated data so a blob cannot be moved between keys.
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

-- +goose Down
DROP TABLE secret_versions;
DROP TABLE secrets;
DROP TABLE kms_keys;
DROP TABLE access_tokens;
DROP TABLE identities;
DROP TABLE users;
DROP TABLE instance_settings;
DROP FUNCTION set_updated_at();

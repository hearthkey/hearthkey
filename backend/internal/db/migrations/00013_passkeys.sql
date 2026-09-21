-- +goose Up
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

-- +goose Down
DROP TABLE user_passkeys;

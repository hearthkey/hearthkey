-- +goose Up
-- A second factor. Signing in becomes two steps for anyone who has one: the
-- password step leaves a challenge behind instead of a session, and the second
-- step is what mints one. Sessions record how they were made, so a project can
-- later ask whether the person in front of it proved more than a password.

-- The state between the first and second step. Deliberately its own table for
-- the reason user_action_tokens is one: a half-finished login must never be
-- resolvable as a session, however the bearer middleware is later written.
-- user_id is NULL for a passkey-first sign-in, where the credential names the
-- user and the challenge does not. Five minutes, five attempts, single use:
-- attempts and used_at are filters in the query that reads the row, not a job.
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

-- A session now says how it was made: 'pwd' for a password, 'otp' for an
-- authenticator code, 'passkey', 'recovery' for a recovery code. mfa_at is
-- when the second step happened, which is what a project that requires two
-- steps asks about; stepped_up_at is when the session last re-proved itself,
-- which the sensitive account routes require to be recent.
ALTER TABLE access_tokens
    ADD COLUMN auth_methods  text[]      NOT NULL DEFAULT '{}',
    ADD COLUMN mfa_at        timestamptz,
    ADD COLUMN stepped_up_at timestamptz;

-- Every session on file was made with a password and nothing else.
UPDATE access_tokens SET auth_methods = ARRAY['pwd'];

ALTER TABLE access_tokens
    ADD CONSTRAINT access_tokens_auth_methods CHECK (
        auth_methods <@ ARRAY['pwd', 'otp', 'passkey', 'recovery']::text[]
    );

-- +goose Down
ALTER TABLE access_tokens DROP CONSTRAINT access_tokens_auth_methods;
ALTER TABLE access_tokens
    DROP COLUMN auth_methods,
    DROP COLUMN mfa_at,
    DROP COLUMN stepped_up_at;
DROP TABLE user_recovery_codes;
DROP TABLE user_totp;
DROP TABLE auth_challenges;

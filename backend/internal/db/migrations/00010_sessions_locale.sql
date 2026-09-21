-- +goose Up
-- Sessions become something a person can look at and revoke, and the language
-- someone picked follows them to any browser they sign in on.

-- A token row now says how it came about: 'browser' for a web session, 'cli'
-- for one a browser approved for the CLI, 'identity' for a machine token.
-- label describes a CLI session (the label cli_logins already collects),
-- user_agent and created_from are what the server saw at the login that issued
-- it, so the account page can describe a session without the token ever
-- leaving the database (only its SHA-256 is there in the first place).
ALTER TABLE access_tokens
    ADD COLUMN kind         text NOT NULL DEFAULT 'browser',
    ADD COLUMN label        text NOT NULL DEFAULT '',
    ADD COLUMN user_agent   text NOT NULL DEFAULT '',
    ADD COLUMN created_from text NOT NULL DEFAULT '';

-- Existing rows: a machine token is an identity's, and a session that a
-- cli_logins row points at was approved for the CLI and takes that row's
-- label and the address the CLI started from.
UPDATE access_tokens SET kind = 'identity' WHERE principal_type = 'identity';
UPDATE access_tokens t SET kind = 'cli', label = c.label, created_from = c.started_from
    FROM cli_logins c WHERE c.access_token_id = t.id;

-- Every login path names the kind from now on, so the backfill default goes.
ALTER TABLE access_tokens ALTER COLUMN kind DROP DEFAULT;
ALTER TABLE access_tokens
    ADD CONSTRAINT access_tokens_kind CHECK (kind IN ('browser', 'cli', 'identity')),
    ADD CONSTRAINT access_tokens_user_agent_length CHECK (length(user_agent) <= 256);

-- locale is the language the web UI shows this person, applied at login on any
-- browser; NULL means they have chosen none and the browser decides. The
-- grammar is a permissive BCP 47 subset and must stay in step with
-- model.ValidateLocale. password_changed_at is when the password was last set,
-- which the account page shows and nothing else reads; it is NULL for a row
-- with no password (invited, or anonymised by a delete).
ALTER TABLE users
    ADD COLUMN locale              text,
    ADD COLUMN password_changed_at timestamptz,
    ADD CONSTRAINT users_locale_format CHECK (
        locale IS NULL OR (length(locale) <= 35 AND locale ~ '^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$')
    );

-- Everyone who can sign in set a password at some point; when the row was
-- created is the closest thing on file, and it is only ever shown as "last
-- changed".
UPDATE users SET password_changed_at = created_at WHERE password_hash IS NOT NULL;

-- +goose Down
ALTER TABLE users
    DROP COLUMN locale,
    DROP COLUMN password_changed_at;
ALTER TABLE access_tokens
    DROP COLUMN kind,
    DROP COLUMN label,
    DROP COLUMN user_agent,
    DROP COLUMN created_from;

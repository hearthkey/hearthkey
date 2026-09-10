-- +goose Up
-- Pending browser logins started by the CLI. The CLI creates a row and holds
-- the secret; the user approves it in the web UI, which issues a session for
-- the CLI. The session token is handed to the CLI directly from the browser
-- when it can reach the CLI's local port, and otherwise stored here sealed
-- under the data key until the CLI polls for it. Rows are short-lived and
-- deleted when claimed, denied or expired; an expired approved row has its
-- access token revoked.
CREATE TABLE cli_logins (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    secret_hash     bytea       NOT NULL,
    label           text        NOT NULL DEFAULT '',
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

-- +goose Down
DROP TABLE cli_logins;

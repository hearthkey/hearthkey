-- +goose Up
-- A browser login started by the CLI now carries a user code the CLI prints
-- and the approver must type, so a link alone cannot be approved by someone
-- who did not run the command, plus the address the request came from for
-- the approval page to show. Pending rows live ten minutes at most; clearing
-- them lets the new columns be NOT NULL without a default.
DELETE FROM cli_logins;
ALTER TABLE cli_logins
    ADD COLUMN user_code    text NOT NULL,
    ADD COLUMN started_from text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE cli_logins
    DROP COLUMN user_code,
    DROP COLUMN started_from;

-- +goose Up
-- A project may require that the people who open it signed in with a second
-- step. It is one column on the project, read with the row itself, because it
-- is compared against the session's mfa_at once the caller's membership has
-- been settled: a stranger is still told there is no such project, and a
-- member who has only shown a password is told why they may not come in.
--
-- Machine identities are untouched by it (design section 06): their credential
-- is already a generated secret exchanged for a short-lived token, so there is
-- no second step one could take, and nothing here is per-principal.
ALTER TABLE projects ADD COLUMN enforce_mfa boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE projects DROP COLUMN enforce_mfa;

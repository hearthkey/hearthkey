-- +goose Up
-- People have a first and a last name, both required, which is what a
-- directory (OIDC, SCIM) will supply later. display_name stays: it is derived
-- from the two at creation and a directory may set it on its own. Existing
-- rows are backfilled from display_name, first word and remainder, so a
-- single-word or blank display name leaves a name to fill in.
ALTER TABLE users
    ADD COLUMN first_name text NOT NULL DEFAULT '',
    ADD COLUMN last_name  text NOT NULL DEFAULT '';
UPDATE users SET
    first_name = split_part(btrim(display_name), ' ', 1),
    last_name  = btrim(substr(btrim(display_name), length(split_part(btrim(display_name), ' ', 1)) + 1));
UPDATE users SET display_name = btrim(first_name || ' ' || last_name) WHERE display_name = '';
ALTER TABLE users
    ALTER COLUMN first_name DROP DEFAULT,
    ALTER COLUMN last_name DROP DEFAULT;

-- +goose Down
ALTER TABLE users
    DROP COLUMN first_name,
    DROP COLUMN last_name;

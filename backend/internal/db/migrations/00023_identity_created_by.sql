-- +goose Up
-- Who made each machine identity. Creating one is a permission now, held by
-- instance administrators and grantable, and an identity is managed by the
-- person who made it as well as by the administrators. The identities already
-- there were made when anybody could make one and nobody recorded who did, so
-- they keep a null creator and are managed by the administrators alone, as is
-- one whose creator's row is ever removed.
ALTER TABLE identities ADD COLUMN created_by uuid REFERENCES users (id) ON DELETE SET NULL;

CREATE INDEX identities_created_by_idx ON identities (created_by);

-- +goose Down
ALTER TABLE identities DROP COLUMN created_by;

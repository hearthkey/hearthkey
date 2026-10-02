-- +goose Up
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
ALTER TABLE users ADD COLUMN organization_id uuid REFERENCES organizations (id) ON DELETE RESTRICT;
CREATE INDEX users_organization_idx ON users (organization_id);

ALTER TABLE identities ADD COLUMN organization_id uuid REFERENCES organizations (id) ON DELETE RESTRICT;
CREATE INDEX identities_organization_idx ON identities (organization_id);

ALTER TABLE groups ADD COLUMN organization_id uuid REFERENCES organizations (id) ON DELETE RESTRICT;
CREATE INDEX groups_organization_idx ON groups (organization_id);

-- +goose Down
DROP INDEX groups_organization_idx;
ALTER TABLE groups DROP COLUMN organization_id;
DROP INDEX identities_organization_idx;
ALTER TABLE identities DROP COLUMN organization_id;
DROP INDEX users_organization_idx;
ALTER TABLE users DROP COLUMN organization_id;

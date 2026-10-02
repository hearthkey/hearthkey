-- +goose Up
-- An organization membership carries two kinds of grant. Its organization
-- roles and privileges govern the organization itself (target 'scope'); its
-- project roles and project privileges apply in every live project the
-- organization owns, as if held there directly (target 'projects'). A project
-- or instance membership only ever carries 'scope'. Which target a row may
-- have, and which slugs each target takes, is checked by the store in the
-- write's own transaction: the membership's scope is in another table.
ALTER TABLE membership_roles ADD COLUMN target text NOT NULL DEFAULT 'scope';
ALTER TABLE membership_roles ADD CONSTRAINT membership_roles_target CHECK (target IN ('scope', 'projects'));

-- One assignment per membership, target and role: an organization membership
-- may hold admin of the organization and admin of its projects side by side.
DROP INDEX membership_roles_membership_role_unique;
CREATE UNIQUE INDEX membership_roles_membership_role_unique
    ON membership_roles (membership_id, target, role, custom_role_id) NULLS NOT DISTINCT;

-- A privilege's slug stays unique on its membership whatever its target,
-- because a route addresses it by that slug alone.
ALTER TABLE additional_privileges ADD COLUMN target text NOT NULL DEFAULT 'scope';
ALTER TABLE additional_privileges ADD CONSTRAINT additional_privileges_target CHECK (target IN ('scope', 'projects'));

-- A custom role belongs to one project or to one organization, never both.
-- An organization's roles use the project grammar and are assignable in its
-- memberships' project roles and on direct memberships of any of its projects;
-- a project's own stay usable only there. Purging the organization takes its
-- roles with it, as purging a project does. The slug is unique per owner: the
-- existing constraint already ignores rows with no project.
ALTER TABLE project_roles ALTER COLUMN project_id DROP NOT NULL;
ALTER TABLE project_roles ADD COLUMN organization_id uuid REFERENCES organizations (id) ON DELETE CASCADE;
ALTER TABLE project_roles ADD CONSTRAINT project_roles_one_owner CHECK (num_nonnulls(project_id, organization_id) = 1);
ALTER TABLE project_roles ADD CONSTRAINT project_roles_organization_slug_unique UNIQUE (organization_id, slug);
CREATE INDEX project_roles_organization_idx ON project_roles (organization_id);

-- +goose Down
-- Going down forgets every organization role, and every assignment and
-- privilege an organization membership held for its projects.
DELETE FROM membership_roles WHERE custom_role_id IN (SELECT id FROM project_roles WHERE organization_id IS NOT NULL);
DELETE FROM project_roles WHERE organization_id IS NOT NULL;
DROP INDEX project_roles_organization_idx;
ALTER TABLE project_roles DROP CONSTRAINT project_roles_organization_slug_unique;
ALTER TABLE project_roles DROP CONSTRAINT project_roles_one_owner;
ALTER TABLE project_roles DROP COLUMN organization_id;
ALTER TABLE project_roles ALTER COLUMN project_id SET NOT NULL;
DELETE FROM additional_privileges WHERE target = 'projects';
ALTER TABLE additional_privileges DROP CONSTRAINT additional_privileges_target;
ALTER TABLE additional_privileges DROP COLUMN target;
DELETE FROM membership_roles WHERE target = 'projects';
DROP INDEX membership_roles_membership_role_unique;
CREATE UNIQUE INDEX membership_roles_membership_role_unique
    ON membership_roles (membership_id, role, custom_role_id) NULLS NOT DISTINCT;
ALTER TABLE membership_roles DROP CONSTRAINT membership_roles_target;
ALTER TABLE membership_roles DROP COLUMN target;

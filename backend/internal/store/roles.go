package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// A custom role is a row: a name, a slug unique where it belongs and one
// permission document. It belongs to one project, or to one organization,
// whose roles are usable in its memberships' project roles and on direct
// memberships of any project it owns; a project's own stay usable only there.
// The built-in roles are Go values and have no rows here, which is why nothing
// in this file seeds any. No permission vocabulary lives here either — the
// document is jsonb on the way in and bytes on the way out, and internal/authz
// is what reads it.

const projectRoleColumns = "r.id, r.project_id, r.organization_id, r.name, r.slug, r.description, r.permissions, r.created_at, r.updated_at"

// RoleOwner is where a custom role belongs: a project or an organization,
// exactly one of them.
type RoleOwner struct {
	Project      *uuid.UUID
	Organization *uuid.UUID
}

// ProjectRoles is the owner of a project's own roles.
func ProjectRoles(id uuid.UUID) RoleOwner { return RoleOwner{Project: &id} }

// OrganizationRoles is the owner of an organization's roles.
func OrganizationRoles(id uuid.UUID) RoleOwner { return RoleOwner{Organization: &id} }

// predicate is "role r belongs to this owner", binding the owner into args.
func (o RoleOwner) predicate(args *[]any) string {
	if o.Organization != nil {
		*args = append(*args, *o.Organization)
		return fmt.Sprintf("r.organization_id = $%d", len(*args))
	}
	var project uuid.UUID
	if o.Project != nil {
		project = *o.Project
	}
	*args = append(*args, project)
	return fmt.Sprintf("r.project_id = $%d", len(*args))
}

// NewProjectRole is a role to write. Exactly one of ProjectID and
// OrganizationID is set.
type NewProjectRole struct {
	ProjectID      uuid.UUID
	OrganizationID *uuid.UUID
	Name           string
	Slug           string
	Description    string
	Permissions    []byte
}

// RolePatch changes a custom role; a nil field is left alone.
type RolePatch struct {
	Name        *string
	Slug        *string
	Description *string
	Permissions []byte
}

// ProjectRoleCursorKey is the sort key a role listing pages on: whether the
// role is an organization's, which a project's listing shows after its own,
// and its slug, which is unique within each of the two.
func ProjectRoleCursorKey(r model.ProjectRole) string {
	part := "0"
	if r.OrganizationID != nil {
		part = "1"
	}
	return part + "\x1f" + r.Slug
}

// splitRoleCursor reads a key made by ProjectRoleCursorKey. Anything else
// resumes somewhere in the listing, as every made-up cursor does.
func splitRoleCursor(after string) (bool, string) {
	part, slug, _ := strings.Cut(after, "\x1f")
	return part == "1", slug
}

// ListProjectRoles returns the custom roles a project may use whose name or
// slug contains search (every one when it is empty): its own in slug order,
// then those of the organization that owns it, in slug order, one page, and
// how many that is across every page.
func (s *Store) ListProjectRoles(ctx context.Context, projectID uuid.UUID, search string, page PageQuery) (Paged[model.ProjectRole], error) {
	l := newListing("project_roles r", projectID)
	l.where("(r.project_id = $1 OR r.organization_id = "+projectOrganization("$1")+")", searchAny(search, &l.args, "r.name", "r.slug"))
	org, slug := splitRoleCursor(page.After)
	return listPage(ctx, s, l, columns(projectRoleColumns), "r.organization_id IS NOT NULL, r.slug",
		afterTuple([]string{"r.organization_id IS NOT NULL", "r.slug"}, []any{org, slug}), page,
		scanProjectRole)
}

// ListOrganizationRoles returns an organization's custom roles in slug order
// whose name or slug contains search, one page, and how many that is.
func (s *Store) ListOrganizationRoles(ctx context.Context, orgID uuid.UUID, search string, page PageQuery) (Paged[model.ProjectRole], error) {
	l := newListing("project_roles r", orgID)
	l.where("r.organization_id = $1", searchAny(search, &l.args, "r.name", "r.slug"))
	org, slug := splitRoleCursor(page.After)
	return listPage(ctx, s, l, columns(projectRoleColumns), "r.organization_id IS NOT NULL, r.slug",
		afterTuple([]string{"r.organization_id IS NOT NULL", "r.slug"}, []any{org, slug}), page,
		scanProjectRole)
}

var scanProjectRole = pgx.RowToStructByName[model.ProjectRole]

// GetRole reads one custom role of an owner by slug. A slug of anywhere else
// is ErrNotFound, as an unknown one is.
func (s *Store) GetRole(ctx context.Context, owner RoleOwner, slug string) (model.ProjectRole, error) {
	args := []any{slug}
	rows, err := s.pool.Query(ctx,
		"SELECT "+projectRoleColumns+" FROM project_roles r WHERE r.slug = $1 AND "+owner.predicate(&args), args...)
	if err != nil {
		return model.ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, scanProjectRole)
	return r, wrapErr(err)
}

// GetProjectRole reads one of a project's own custom roles by slug.
func (s *Store) GetProjectRole(ctx context.Context, projectID uuid.UUID, slug string) (model.ProjectRole, error) {
	return s.GetRole(ctx, ProjectRoles(projectID), slug)
}

// GetUsableRole reads a custom role a project's membership may name by its
// slug: the project's own, or failing that its organization's. ErrNotFound
// when neither has it.
func (s *Store) GetUsableRole(ctx context.Context, projectID uuid.UUID, slug string) (model.ProjectRole, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+projectRoleColumns+" FROM project_roles r WHERE r.slug = $2 AND "+
			"(r.project_id = $1 OR r.organization_id = "+projectOrganization("$1")+") ORDER BY r.organization_id NULLS FIRST LIMIT 1",
		projectID, slug)
	if err != nil {
		return model.ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, scanProjectRole)
	return r, wrapErr(err)
}

// GetUsableRoleByID reads a custom role a project's membership may name, by
// id: the project's own or its organization's. Anything else is ErrNotFound,
// so a membership cannot be pointed at a role that belongs somewhere else.
func (s *Store) GetUsableRoleByID(ctx context.Context, projectID, id uuid.UUID) (model.ProjectRole, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+projectRoleColumns+" FROM project_roles r WHERE r.id = $2 AND "+
			"(r.project_id = $1 OR r.organization_id = "+projectOrganization("$1")+")", projectID, id)
	if err != nil {
		return model.ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, scanProjectRole)
	return r, wrapErr(err)
}

// GetRoleByID reads one custom role of an owner by id. Anything else is
// ErrNotFound.
func (s *Store) GetRoleByID(ctx context.Context, owner RoleOwner, id uuid.UUID) (model.ProjectRole, error) {
	args := []any{id}
	rows, err := s.pool.Query(ctx,
		"SELECT "+projectRoleColumns+" FROM project_roles r WHERE r.id = $1 AND "+owner.predicate(&args), args...)
	if err != nil {
		return model.ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, scanProjectRole)
	return r, wrapErr(err)
}

// CreateProjectRole writes one, for a project or, with OrganizationID, for an
// organization. ErrConflict when its owner already has that slug.
func (s *Store) CreateProjectRole(ctx context.Context, in NewProjectRole) (model.ProjectRole, error) {
	var project *uuid.UUID
	if in.OrganizationID == nil {
		project = &in.ProjectID
	}
	rows, err := s.pool.Query(ctx,
		"INSERT INTO project_roles AS r (project_id, organization_id, name, slug, description, permissions) "+
			"VALUES ($1, $2, $3, $4, $5, $6) RETURNING "+projectRoleColumns,
		project, in.OrganizationID, in.Name, in.Slug, in.Description, in.Permissions)
	if err != nil {
		return model.ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, scanProjectRole)
	return r, wrapErr(err)
}

// UpdateProjectRole changes one of a project's own roles.
func (s *Store) UpdateProjectRole(ctx context.Context, projectID uuid.UUID, slug string, in RolePatch) (model.ProjectRole, error) {
	return s.UpdateRole(ctx, ProjectRoles(projectID), slug, in)
}

// UpdateRole changes one; a nil field is left alone. ErrNotFound when the role
// is gone, ErrConflict when the new slug is taken where it belongs.
func (s *Store) UpdateRole(ctx context.Context, owner RoleOwner, slug string, in RolePatch) (model.ProjectRole, error) {
	args := []any{slug, in.Name, in.Slug, in.Description, in.Permissions}
	rows, err := s.pool.Query(ctx,
		"UPDATE project_roles AS r SET name = COALESCE($2, r.name), slug = COALESCE($3, r.slug), "+
			"description = COALESCE($4, r.description), permissions = COALESCE($5, r.permissions) "+
			"WHERE r.slug = $1 AND "+owner.predicate(&args)+" RETURNING "+projectRoleColumns, args...)
	if err != nil {
		return model.ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, scanProjectRole)
	return r, wrapErr(err)
}

// DeleteProjectRole removes one of a project's own roles.
func (s *Store) DeleteProjectRole(ctx context.Context, projectID uuid.UUID, slug string) (model.ProjectRole, error) {
	return s.DeleteRole(ctx, ProjectRoles(projectID), slug)
}

// DeleteRole removes one and returns what it removed. ErrConflict when a
// membership still names it: the foreign key is ON DELETE RESTRICT, because
// deleting a role that is assigned would take somebody's access away quietly.
func (s *Store) DeleteRole(ctx context.Context, owner RoleOwner, slug string) (model.ProjectRole, error) {
	args := []any{slug}
	rows, err := s.pool.Query(ctx,
		"DELETE FROM project_roles AS r WHERE r.slug = $1 AND "+owner.predicate(&args)+" RETURNING "+projectRoleColumns, args...)
	if err != nil {
		return model.ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, scanProjectRole)
	return r, wrapErr(err)
}

// CountCustomRoleAssignments counts the assignments naming each of these custom
// roles by id, expired ones included: an expired assignment is still a row
// pointing at the role, so the count is what a delete has to answer with. The
// built-in counterpart is CountBuiltInRoleAssignments, which counts live
// assignments of built-in slugs instead.
func (s *Store) CountCustomRoleAssignments(ctx context.Context, roleIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	if len(roleIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT mr.custom_role_id AS role_id, count(*) AS n FROM membership_roles mr "+
			"WHERE mr.custom_role_id = ANY($1) GROUP BY mr.custom_role_id", roleIDs)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		RoleID uuid.UUID
		N      int
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, r := range list {
		out[r.RoleID] = r.N
	}
	return out, nil
}

// CountCustomRoles returns how many custom roles live projects and live
// organizations hold, for the
// metrics gauge. It is a total: no label names a project.
func (s *Store) CountCustomRoles(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM project_roles r LEFT JOIN projects p ON p.id = r.project_id LEFT JOIN organizations o ON o.id = r.organization_id "+
			"WHERE p.deleted_at IS NULL AND o.deleted_at IS NULL AND (p.id IS NOT NULL OR o.id IS NOT NULL)").Scan(&n)
	return n, wrapErr(err)
}

// ProjectHiddenRoles returns the built-in role slugs this project hides from
// its pickers, and those the live organization that owns it hides from every
// project it owns (none for an instance-level project). Hiding is a choice
// removed, never access: no resolution query reads either column.
func (s *Store) ProjectHiddenRoles(ctx context.Context, projectID uuid.UUID) (project, organization []string, err error) {
	err = s.pool.QueryRow(ctx,
		"SELECT p.hidden_roles, COALESCE(o.hidden_roles, '{}') FROM projects p "+
			"LEFT JOIN organizations o ON o.id = p.organization_id AND o.deleted_at IS NULL WHERE p.id = $1",
		projectID).Scan(&project, &organization)
	if err != nil {
		return nil, nil, wrapErr(err)
	}
	return project, organization, nil
}

// OrganizationHiddenRoles returns the built-in role slugs an organization hides
// from every project it owns and from its memberships' project roles.
func (s *Store) OrganizationHiddenRoles(ctx context.Context, orgID uuid.UUID) ([]string, error) {
	var hidden []string
	if err := s.pool.QueryRow(ctx, "SELECT o.hidden_roles FROM organizations o WHERE o.id = $1", orgID).Scan(&hidden); err != nil {
		return nil, wrapErr(err)
	}
	return hidden, nil
}

// SetProjectHiddenRoles replaces the list whole, which is what a hide and a
// show both are.
func (s *Store) SetProjectHiddenRoles(ctx context.Context, projectID uuid.UUID, hidden []string) error {
	tag, err := s.pool.Exec(ctx, "UPDATE projects SET hidden_roles = $2 WHERE id = $1", projectID, hidden)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// HiddenBuiltInRolesSetting is the instance_settings key holding the built-in
// roles hidden for every project. It is the one name for that key: the
// instance settings route writes it through SetInstanceSetting and this reads
// it through GetInstanceSetting, and an absent key means none are hidden.
const HiddenBuiltInRolesSetting = "hiddenBuiltInRoles"

// InstanceHiddenRoles returns the built-in role slugs hidden for every project.
// A missing key, a null and anything that is not a list of strings are all
// "none hidden": the ceiling is a convenience, and a setting that cannot be
// read must not take a role away from every project.
//
// It reads through GetInstanceSetting (instance.go), which is the one place
// instance_settings is selected from.
func (s *Store) InstanceHiddenRoles(ctx context.Context) ([]string, error) {
	raw, err := s.GetInstanceSetting(ctx, HiddenBuiltInRolesSetting)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, wrapErr(err)
	}
	var hidden []string
	if err := json.Unmarshal(raw, &hidden); err != nil {
		return nil, nil
	}
	return hidden, nil
}

// RuleDocument is one stored permission document with the row it belongs to,
// for the one-off scan an environment rename runs over a project's rules.
type RuleDocument struct {
	// Kind is RuleDocumentRole or RuleDocumentPrivilege for the project's own,
	// and one of the RuleDocumentOrganization kinds for a document of the
	// organization that owns it, which applies in the project too.
	Kind string
	ID   uuid.UUID
	// Permissions is the document as it is stored.
	Permissions []byte
}

// What a RuleDocument belongs to.
const (
	RuleDocumentRole      = "role"
	RuleDocumentPrivilege = "privilege"
	// The organization's custom roles, the project privileges its
	// memberships apply in every project it owns, and its guardrails. They
	// name an environment by slug in every project the organization owns, so
	// one project's rename is never a reason to rewrite them.
	RuleDocumentOrganizationRole      = "organizationRole"
	RuleDocumentOrganizationPrivilege = "organizationPrivilege"
	RuleDocumentGuardrail             = "guardrail"
)

// RewriteFunc is handed every permission document of the project, inside the
// transaction that is renaming an environment, and returns the ones to write
// back. Returning an error aborts the rename, which is how the refusal that
// names the counts is raised: the scan, the decision and the rewrite are one
// transaction, so nothing can be edited out from under it.
type RewriteFunc func(docs []RuleDocument) ([]RuleDocument, error)

// projectRuleDocuments reads every permission document of one project: its
// custom roles and the additional privileges on its memberships, and then the
// documents its organization applies in it: the organization's custom roles,
// its memberships' project privileges and its guardrails. It is the
// only read that goes anywhere near the inside of a document, and it does not
// go inside: the rename check reads them in Go, where the rule format lives.
// The rows are locked, because the caller is about to rewrite them.
func projectRuleDocuments(ctx context.Context, q querier, projectID uuid.UUID) ([]RuleDocument, error) {
	roles, err := q.Query(ctx,
		"SELECT '"+RuleDocumentRole+"'::text AS kind, r.id AS id, r.permissions AS permissions "+
			"FROM project_roles r WHERE r.project_id = $1 FOR UPDATE", projectID)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(roles, pgx.RowToStructByName[RuleDocument])
	if err != nil {
		return nil, wrapErr(err)
	}
	privileges, err := q.Query(ctx,
		"SELECT '"+RuleDocumentPrivilege+"'::text AS kind, ap.id AS id, ap.permissions AS permissions "+
			"FROM additional_privileges ap JOIN memberships m ON m.id = ap.membership_id "+
			"WHERE m.project_id = $1 FOR UPDATE OF ap", projectID)
	if err != nil {
		return nil, wrapErr(err)
	}
	rest, err := pgx.CollectRows(privileges, pgx.RowToStructByName[RuleDocument])
	if err != nil {
		return nil, wrapErr(err)
	}
	list = append(list, rest...)
	// What the live organization that owns the project applies in it: read,
	// never written here, and held still while the rename decides.
	inherited, err := q.Query(ctx,
		"SELECT '"+RuleDocumentOrganizationRole+"'::text AS kind, r.id AS id, r.permissions AS permissions "+
			"FROM project_roles r WHERE r.organization_id = "+projectOrganization("$1")+" "+
			"UNION ALL SELECT '"+RuleDocumentOrganizationPrivilege+"'::text, ap.id, ap.permissions "+
			"FROM additional_privileges ap JOIN memberships m ON m.id = ap.membership_id "+
			"WHERE m.organization_id = "+projectOrganization("$1")+" AND ap.target = '"+model.TargetProjects+"' "+
			"UNION ALL SELECT '"+RuleDocumentGuardrail+"'::text, gr.id, gr.permissions "+
			"FROM organization_guardrails gr WHERE gr.organization_id = "+projectOrganization("$1"), projectID)
	if err != nil {
		return nil, wrapErr(err)
	}
	more, err := pgx.CollectRows(inherited, pgx.RowToStructByName[RuleDocument])
	if err != nil {
		return nil, wrapErr(err)
	}
	return append(list, more...), nil
}

// ProjectRuleDocuments is the same read outside a transaction, for a caller
// that only wants to look.
func (s *Store) ProjectRuleDocuments(ctx context.Context, projectID uuid.UUID) ([]RuleDocument, error) {
	return projectRuleDocuments(ctx, s.pool, projectID)
}

// rewriteRuleDocuments writes rewritten documents back inside a transaction,
// which is how an environment rename and the rules that name it change
// together or not at all.
func rewriteRuleDocuments(ctx context.Context, tx pgx.Tx, docs []RuleDocument) error {
	for _, d := range docs {
		var err error
		switch d.Kind {
		case RuleDocumentRole:
			_, err = tx.Exec(ctx, "UPDATE project_roles SET permissions = $2 WHERE id = $1", d.ID, d.Permissions)
		case RuleDocumentPrivilege:
			_, err = tx.Exec(ctx, "UPDATE additional_privileges SET permissions = $2 WHERE id = $1", d.ID, d.Permissions)
		}
		if err != nil {
			return wrapErr(err)
		}
	}
	return nil
}

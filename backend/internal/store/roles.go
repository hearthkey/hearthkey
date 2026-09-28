package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// A custom role is a row: a name, a slug unique in its project and one
// permission document. The built-in roles are Go values and have no rows here,
// which is why nothing in this file seeds any. No permission vocabulary lives
// here either — the document is jsonb on the way in and bytes on the way out,
// and internal/authz is what reads it.

const projectRoleColumns = "r.id, r.project_id, r.name, r.slug, r.description, r.permissions, r.created_at, r.updated_at"

// ProjectRole is one custom role as it is stored.
type ProjectRole struct {
	ID          uuid.UUID
	ProjectID   uuid.UUID
	Name        string
	Slug        string
	Description string
	// Permissions is the raw document, exactly as it was written.
	Permissions []byte
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NewProjectRole is a role to write.
type NewProjectRole struct {
	ProjectID   uuid.UUID
	Name        string
	Slug        string
	Description string
	Permissions []byte
}

// RolePatch changes a custom role; a nil field is left alone.
type RolePatch struct {
	Name        *string
	Slug        *string
	Description *string
	Permissions []byte
}

// ProjectRoleCursorKey is the sort key a role listing pages on. Roles are
// listed by slug, which is unique in the project, so nothing settles a tie.
func ProjectRoleCursorKey(r ProjectRole) string { return r.Slug }

// ListProjectRoles returns a project's custom roles in slug order whose name
// or slug contains search (every one when it is empty), at most limit rows,
// resuming after the cursor key, and how many that is across every page.
func (s *Store) ListProjectRoles(ctx context.Context, projectID uuid.UUID, search, after string, limit int) ([]ProjectRole, int, error) {
	l := newListing("project_roles r", projectID)
	l.where("r.project_id = $1", searchAny(search, &l.args, "r.name", "r.slug"))
	return listPage(ctx, s, l, columns(projectRoleColumns), "r.slug", afterOne("r.slug", after), limit,
		pgx.RowToStructByName[ProjectRole])
}

// GetProjectRole reads one custom role by slug. A slug of another project is
// ErrNotFound, as an unknown one is.
func (s *Store) GetProjectRole(ctx context.Context, projectID uuid.UUID, slug string) (ProjectRole, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+projectRoleColumns+" FROM project_roles r WHERE r.project_id = $1 AND r.slug = $2", projectID, slug)
	if err != nil {
		return ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[ProjectRole])
	return r, wrapErr(err)
}

// GetProjectRoleByID reads one custom role by id, inside one project: an id
// from another project is ErrNotFound, so a membership cannot be pointed at a
// role that belongs somewhere else.
func (s *Store) GetProjectRoleByID(ctx context.Context, projectID, id uuid.UUID) (ProjectRole, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+projectRoleColumns+" FROM project_roles r WHERE r.project_id = $1 AND r.id = $2", projectID, id)
	if err != nil {
		return ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[ProjectRole])
	return r, wrapErr(err)
}

// CreateProjectRole writes one. ErrConflict when the project already has that
// slug.
func (s *Store) CreateProjectRole(ctx context.Context, in NewProjectRole) (ProjectRole, error) {
	rows, err := s.pool.Query(ctx,
		"INSERT INTO project_roles AS r (project_id, name, slug, description, permissions) "+
			"VALUES ($1, $2, $3, $4, $5) RETURNING "+projectRoleColumns,
		in.ProjectID, in.Name, in.Slug, in.Description, in.Permissions)
	if err != nil {
		return ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[ProjectRole])
	return r, wrapErr(err)
}

// UpdateProjectRole changes one; a nil field is left alone. ErrNotFound when
// the role is gone, ErrConflict when the new slug is taken in that project.
func (s *Store) UpdateProjectRole(ctx context.Context, projectID uuid.UUID, slug string, in RolePatch) (ProjectRole, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE project_roles AS r SET name = COALESCE($3, r.name), slug = COALESCE($4, r.slug), "+
			"description = COALESCE($5, r.description), permissions = COALESCE($6, r.permissions) "+
			"WHERE r.project_id = $1 AND r.slug = $2 RETURNING "+projectRoleColumns,
		projectID, slug, in.Name, in.Slug, in.Description, in.Permissions)
	if err != nil {
		return ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[ProjectRole])
	return r, wrapErr(err)
}

// DeleteProjectRole removes one and returns what it removed. ErrConflict when
// a membership still names it: the foreign key is ON DELETE RESTRICT, because
// deleting a role that is assigned would take somebody's access away quietly.
func (s *Store) DeleteProjectRole(ctx context.Context, projectID uuid.UUID, slug string) (ProjectRole, error) {
	rows, err := s.pool.Query(ctx,
		"DELETE FROM project_roles AS r WHERE r.project_id = $1 AND r.slug = $2 RETURNING "+projectRoleColumns,
		projectID, slug)
	if err != nil {
		return ProjectRole{}, wrapErr(err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[ProjectRole])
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

// CountCustomRoles returns how many custom roles live projects hold, for the
// metrics gauge. It is a total: no label names a project.
func (s *Store) CountCustomRoles(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM project_roles r JOIN projects p ON p.id = r.project_id WHERE p.deleted_at IS NULL").Scan(&n)
	return n, wrapErr(err)
}

// ProjectHiddenRoles returns the built-in role slugs this project hides from
// its pickers. Hiding is a choice removed, never access: no resolution query
// reads this column.
func (s *Store) ProjectHiddenRoles(ctx context.Context, projectID uuid.UUID) ([]string, error) {
	var hidden []string
	err := s.pool.QueryRow(ctx, "SELECT p.hidden_roles FROM projects p WHERE p.id = $1", projectID).Scan(&hidden)
	if err != nil {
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
	// Kind is RuleDocumentRole or RuleDocumentPrivilege.
	Kind string
	ID   uuid.UUID
	// Permissions is the document as it is stored.
	Permissions []byte
}

// What a RuleDocument belongs to.
const (
	RuleDocumentRole      = "role"
	RuleDocumentPrivilege = "privilege"
)

// RewriteFunc is handed every permission document of the project, inside the
// transaction that is renaming an environment, and returns the ones to write
// back. Returning an error aborts the rename, which is how the refusal that
// names the counts is raised: the scan, the decision and the rewrite are one
// transaction, so nothing can be edited out from under it.
type RewriteFunc func(docs []RuleDocument) ([]RuleDocument, error)

// projectRuleDocuments reads every permission document of one project: its
// custom roles, and the additional privileges on its memberships. It is the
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
	return append(list, rest...), nil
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

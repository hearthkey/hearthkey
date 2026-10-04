package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

const projectColumns = "p.id, p.name, p.slug, p.description, p.created_by, p.organization_id, p.secret_overwrite, p.color, p.deleted_at, p.created_at, p.updated_at"

// NewProject is what CreateProject inserts: the project and the environments
// it starts with, in the order given.
type NewProject struct {
	Name        string
	Slug        string
	Description string
	CreatedBy   uuid.UUID
	// Color is required: the column has no default, so the caller chooses.
	Color model.ProjectColor
	// OrganizationID is the organization the project is created in, nil for
	// an instance-level one. The caller has checked it may be placed there.
	OrganizationID *uuid.UUID
	// Environments must have distinct slugs; the caller has validated both
	// the slugs and the names.
	Environments []NewEnvironment
	// CreatorRole is the role the creator's membership carries, written in the
	// same transaction so that no project exists without an administrator. It
	// is a slug the caller chose in internal/authz; an empty one makes no
	// membership at all, which only a fixture wants.
	CreatorRole string
}

// ProjectFilter narrows a project listing.
type ProjectFilter struct {
	// IncludeDeleted keeps the soft-deleted projects, which only an instance
	// administrator asks for: they are what a restore or a purge names.
	IncludeDeleted bool
	// MemberOf, when set, keeps only the projects this principal holds a
	// membership of, their own or one through a group they are in, or reaches
	// through a membership of the organization that owns it carrying a live
	// project role or project privilege at At. It is a predicate in the query
	// rather than a pass over its rows, so a page is a page of what the caller
	// can see.
	MemberOf *model.Principal
	// At is the moment a temporary project role of an organization's
	// membership is judged at.
	At time.Time
	// Search keeps the projects whose name or slug contains it, matched
	// case-insensitively; empty keeps every one.
	Search string
	// Organization, when set, keeps only the projects that organization owns.
	Organization *uuid.UUID
}

// NewEnvironment is one environment of a new project.
type NewEnvironment struct {
	Name string
	Slug string
}

// ProjectCursorKey is the sort key a project listing pages on. A listing that
// includes deleted projects can see the same slug twice, so the id settles
// the tie and the listing always advances.
func ProjectCursorKey(p model.Project) string { return p.Slug + "\x1f" + p.ID.String() }

// splitCursor reads a key made by ProjectCursorKey or IdentityCursorKey, a
// name and an id. Anything else is read as a name with the nil id, so a
// cursor a client made up resumes somewhere in the listing rather than
// failing: a cursor grants no access of its own.
func splitCursor(after string) (string, uuid.UUID) {
	slug, rest, _ := strings.Cut(after, "\x1f")
	id, err := uuid.Parse(rest)
	if err != nil {
		return slug, uuid.Nil
	}
	return slug, id
}

// CreateProject inserts a project and its environments in one transaction,
// numbering the environments from 1 in the order given. A taken slug is
// ErrConflict.
func (s *Store) CreateProject(ctx context.Context, in NewProject) (model.Project, []model.Environment, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Project{}, nil, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		"INSERT INTO projects AS p (name, slug, description, created_by, color, organization_id) VALUES ($1, $2, $3, $4, $5, $6) RETURNING "+projectColumns,
		in.Name, in.Slug, in.Description, in.CreatedBy, in.Color, in.OrganizationID)
	if err != nil {
		return model.Project{}, nil, wrapErr(err)
	}
	project, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Project])
	if err != nil {
		return model.Project{}, nil, wrapErr(err)
	}
	// The root folder every environment of the project shares: a secret
	// always has a folder to live in, even before the tree has anything else.
	if err := insertRootFolder(ctx, tx, project.ID); err != nil {
		return model.Project{}, nil, err
	}

	envs := make([]model.Environment, 0, len(in.Environments))
	for i, e := range in.Environments {
		env, err := insertEnvironment(ctx, tx, project.ID, e.Name, e.Slug, i+1)
		if err != nil {
			return model.Project{}, nil, err
		}
		envs = append(envs, env)
	}
	if in.CreatorRole != "" {
		creator := model.PrincipalSubject(model.Principal{Type: model.PrincipalUser, ID: in.CreatedBy})
		if _, err := insertProjectMembership(ctx, tx, project.ID, creator, []NewRole{{Role: in.CreatorRole}}); err != nil {
			return model.Project{}, nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Project{}, nil, wrapErr(err)
	}
	return project, envs, nil
}

// GetProject looks a project up by id or slug. A slug can never be a UUID, so
// the two never collide. Deleted projects are invisible unless asked for:
// every route answers project_not_found the moment one is deleted.
func (s *Store) GetProject(ctx context.Context, ref string, includeDeleted bool) (model.Project, error) {
	where := "p.slug = $1"
	var arg any = ref
	if id, err := uuid.Parse(ref); err == nil {
		where, arg = "p.id = $1", id
	}
	if !includeDeleted {
		where += " AND p.deleted_at IS NULL"
	}
	rows, err := s.pool.Query(ctx, "SELECT "+projectColumns+" FROM projects p WHERE "+where, arg)
	if err != nil {
		return model.Project{}, wrapErr(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Project])
	return p, wrapErr(err)
}

// ListProjects returns one page of projects in slug order, narrowed by the filter, and how many projects the
// filter selects across every page. Deleted projects are left out unless
// asked for.
func (s *Store) ListProjects(ctx context.Context, f ProjectFilter, page PageQuery) (Paged[model.Project], error) {
	l := newListing("projects p")
	if !f.IncludeDeleted {
		l.where("p.deleted_at IS NULL")
	}
	if f.MemberOf != nil {
		// A membership they hold themselves or one held by a group they are
		// in: the same predicate resolving a request uses, so a listing shows
		// exactly the projects their next request would be let into.
		held, ok := heldBy(*f.MemberOf, l.bind(f.MemberOf.ID))
		if !ok {
			return Paged[model.Project]{Rows: []model.Project{}}, nil
		}
		at := l.bind(f.At)
		l.where("EXISTS (SELECT 1 FROM memberships m WHERE " + reachesProject("p.id") + " AND " + held + " AND " + carriesIntoProjects(at) + ")")
	}
	if f.Organization != nil {
		l.where("p.organization_id = " + l.bind(*f.Organization))
	}
	l.where(searchAny(f.Search, &l.args, "p.name", "p.slug"))
	slug, id := splitCursor(page.After)
	return listPage(ctx, s, l, columns(projectColumns), "p.slug, p.id", afterPair("p.slug", "p.id", slug, id), page,
		pgx.RowToStructByName[model.Project])
}

// ProjectUpdate is what UpdateProject changes; a nil field is left alone.
type ProjectUpdate struct {
	Name            *string
	Slug            *string
	Description     *string
	SecretOverwrite *model.SecretOverwrite
	Color           *model.ProjectColor
	// SecretDefaults, when set, is the whole set of environment slugs a new
	// secret is offered in: every live environment of the project is marked
	// or unmarked by it. A slug the project lacks marks nothing, so the
	// caller checks them first.
	SecretDefaults *[]string
}

// UpdateProject changes a live project and, with SecretDefaults, which of its
// environments a new secret is offered in, in one transaction. ErrNotFound
// when it is gone or deleted, ErrConflict when the new slug is taken.
func (s *Store) UpdateProject(ctx context.Context, id uuid.UUID, in ProjectUpdate) (model.Project, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Project{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx,
		"UPDATE projects AS p SET name = COALESCE($2, p.name), slug = COALESCE($3, p.slug), description = COALESCE($4, p.description), "+
			"secret_overwrite = COALESCE($5, p.secret_overwrite), color = COALESCE($6, p.color) "+
			"WHERE p.id = $1 AND p.deleted_at IS NULL RETURNING "+projectColumns,
		id, in.Name, in.Slug, in.Description, in.SecretOverwrite, in.Color)
	if err != nil {
		return model.Project{}, wrapErr(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Project])
	if err != nil {
		return model.Project{}, wrapErr(err)
	}
	if in.SecretDefaults != nil {
		if _, err := tx.Exec(ctx,
			"UPDATE environments SET secret_default = (slug = ANY($2)) WHERE project_id = $1 AND deleted_at IS NULL",
			id, *in.SecretDefaults); err != nil {
			return model.Project{}, wrapErr(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Project{}, wrapErr(err)
	}
	return p, nil
}

// SoftDeleteProject marks a live project deleted, which frees its slug at
// once. Its environments, secrets and history stay until a purge.
func (s *Store) SoftDeleteProject(ctx context.Context, id uuid.UUID, at time.Time) error {
	tag, err := s.pool.Exec(ctx, "UPDATE projects SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL", id, at)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RestoreProject brings a deleted project back, under a new slug when one is
// given. ErrNotFound if it is not deleted, ErrConflict if the slug is taken.
func (s *Store) RestoreProject(ctx context.Context, id uuid.UUID, slug *string) (model.Project, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE projects AS p SET deleted_at = NULL, slug = COALESCE($2, p.slug) WHERE p.id = $1 AND p.deleted_at IS NOT NULL RETURNING "+projectColumns,
		id, slug)
	if err != nil {
		return model.Project{}, wrapErr(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Project])
	return p, wrapErr(err)
}

// PurgeProject deletes a project that is already soft-deleted, and with it,
// by cascade, its environments, their secrets and every version. It is the
// one operation that destroys ciphertext.
func (s *Store) PurgeProject(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, "DELETE FROM projects WHERE id = $1 AND deleted_at IS NOT NULL", id)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CountProjects returns how many live projects exist, for the metrics gauge.
func (s *Store) CountProjects(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM projects WHERE deleted_at IS NULL").Scan(&n)
	return n, wrapErr(err)
}

// SetProjectOrganization moves a live project into an organization, or out of
// one with a nil organization, and answers with the row as it now stands.
// ErrNotFound when the project is gone or deleted. Whether the caller may move
// it is settled before the call; whether its members may come along is
// confinement's, asked again here with the project locked, so a membership
// written beside the move cannot slip through: out is refused with
// principal_out_of_scope (counted by kind) while principals an organization
// owns are direct members, and in is refused while a member is owned by
// another organization, or is instance-level and the organization keeps
// external members out.
func (s *Store) SetProjectOrganization(ctx context.Context, id uuid.UUID, organization *uuid.UUID) (model.Project, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Project{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var found uuid.UUID
	if err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id = $1 AND deleted_at IS NULL FOR UPDATE", id).Scan(&found); err != nil {
		return model.Project{}, wrapErr(err)
	}
	if organization == nil {
		owned, err := countOwnedMembers(ctx, tx, id)
		if err != nil {
			return model.Project{}, err
		}
		if !owned.None() {
			return model.Project{}, model.ErrPrincipalOutOfScope.With(owned.Params())
		}
		held, err := countOrganizationRoleAssignments(ctx, tx, id)
		if err != nil {
			return model.Project{}, err
		}
		if held > 0 {
			return model.Project{}, OrganizationRolesHeld{Count: held}
		}
	} else if err := admitMembers(ctx, tx, id, *organization); err != nil {
		return model.Project{}, err
	}
	rows, err := tx.Query(ctx,
		"UPDATE projects AS p SET organization_id = $2 WHERE p.id = $1 RETURNING "+projectColumns,
		id, organization)
	if err != nil {
		return model.Project{}, wrapErr(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Project])
	if err != nil {
		return model.Project{}, wrapErr(err)
	}
	return p, wrapErr(tx.Commit(ctx))
}

// OrganizationRolesHeld refuses moving a project out of its organization while
// its own memberships still hold that organization's custom roles: outside
// the organization they would grant nothing yet stay listed, and moving the
// project back would quietly revive them. Count is how many assignments name
// one, expired ones included, as a role's delete counts them.
type OrganizationRolesHeld struct{ Count int }

func (e OrganizationRolesHeld) Error() string {
	return fmt.Sprintf("%d assignments of the organization's roles", e.Count)
}

// CountOrganizationRoleAssignments counts the assignments on a project's own
// memberships that name a custom role of an organization, which only the
// project's organization's can be.
func (s *Store) CountOrganizationRoleAssignments(ctx context.Context, project uuid.UUID) (int, error) {
	return countOrganizationRoleAssignments(ctx, s.pool, project)
}

func countOrganizationRoleAssignments(ctx context.Context, q rowQuerier, project uuid.UUID) (int, error) {
	var n int
	err := q.QueryRow(ctx,
		"SELECT count(*) FROM memberships m JOIN membership_roles mr ON mr.membership_id = m.id "+
			"JOIN project_roles cr ON cr.id = mr.custom_role_id AND cr.organization_id IS NOT NULL WHERE m.project_id = $1",
		project).Scan(&n)
	return n, wrapErr(err)
}

// admitMembers is confinement for a project moving into an organization: each
// direct member must be the organization's own, or instance-level while it
// takes external members.
func admitMembers(ctx context.Context, tx pgx.Tx, project, org uuid.UUID) error {
	var elsewhere, external int
	if err := tx.QueryRow(ctx,
		"SELECT count(*) FILTER (WHERE owner IS NOT NULL AND owner <> $2), count(*) FILTER (WHERE owner IS NULL) FROM ("+
			"SELECT COALESCE(u.organization_id, i.organization_id, g.organization_id) AS owner FROM memberships m "+
			"LEFT JOIN users u ON u.id = m.user_id LEFT JOIN identities i ON i.id = m.identity_id "+
			"LEFT JOIN groups g ON g.id = m.group_id WHERE m.project_id = $1) members", project, org).Scan(&elsewhere, &external); err != nil {
		return wrapErr(err)
	}
	if elsewhere > 0 {
		return model.ErrPrincipalOutOfScope
	}
	if external == 0 {
		return nil
	}
	_, err := judge(ctx, tx, nil, &org, false)
	return err
}

// ProjectOrganization returns the organization that owns a project, deleted
// or not, or nil when it is instance-level or unknown. It is what an audit
// event about something inside the project is tagged with.
func (s *Store) ProjectOrganization(ctx context.Context, projectID uuid.UUID) (*uuid.UUID, error) {
	var org *uuid.UUID
	switch err := s.pool.QueryRow(ctx, "SELECT organization_id FROM projects WHERE id = $1", projectID).Scan(&org); {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, wrapErr(err)
	}
	return org, nil
}

package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// Organizations own projects and carry a policy that binds everyone acting
// inside them. The rows and the organization memberships are read and written
// here, in the open code, whatever runs on top of them: no role vocabulary
// lives in this package, and every role is a slug the caller chose in
// internal/authz.
//
// The three policy durations are intervals in the schema and whole seconds
// everywhere else, so they are read through EXTRACT and written through
// make_interval, and a NULL stays a NULL both ways.

const organizationColumns = "o.id, o.name, o.slug, o.description, o.require_mfa, " +
	"EXTRACT(EPOCH FROM o.session_idle_timeout)::bigint AS session_idle_timeout, " +
	"EXTRACT(EPOCH FROM o.session_max_lifetime)::bigint AS session_max_lifetime, " +
	"EXTRACT(EPOCH FROM o.identity_token_ttl)::bigint AS identity_token_ttl, " +
	"o.allow_external_members, o.hidden_roles, o.created_by, o.deleted_at, o.created_at, o.updated_at"

// organizationRow is the flat shape pgx scans an organization into, the
// durations as the seconds the select list makes of them.
type organizationRow struct {
	ID                   uuid.UUID
	Name                 string
	Slug                 string
	Description          string
	RequireMfa           string
	SessionIdleTimeout   *int64
	SessionMaxLifetime   *int64
	IdentityTokenTtl     *int64 //nolint:revive // the column is identity_token_ttl
	AllowExternalMembers bool
	HiddenRoles          []string
	CreatedBy            *uuid.UUID
	DeletedAt            *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

func (r organizationRow) organization() model.Organization {
	hidden := r.HiddenRoles
	if hidden == nil {
		hidden = []string{}
	}
	return model.Organization{
		ID: r.ID, Name: r.Name, Slug: r.Slug, Description: r.Description,
		RequireMFA:         model.RequireMFA(r.RequireMfa),
		SessionIdleTimeout: seconds(r.SessionIdleTimeout), SessionMaxLifetime: seconds(r.SessionMaxLifetime),
		IdentityTokenTTL:     seconds(r.IdentityTokenTtl),
		AllowExternalMembers: r.AllowExternalMembers, HiddenRoles: hidden,
		CreatedBy: r.CreatedBy, DeletedAt: r.DeletedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// seconds turns a column read as whole seconds back into a duration.
func seconds(n *int64) *time.Duration {
	if n == nil {
		return nil
	}
	d := time.Duration(*n) * time.Second
	return &d
}

// secondsOf is the other direction, for a bind parameter make_interval reads.
func secondsOf(d *time.Duration) *int64 {
	if d == nil {
		return nil
	}
	n := int64(*d / time.Second)
	return &n
}

var scanOrganization = scanAs(organizationRow.organization)

// NewOrganization is what CreateOrganization inserts: the organization and the
// membership of its first administrator, in one transaction, so no
// organization exists that nobody administers.
type NewOrganization struct {
	Name        string
	Slug        string
	Description string
	CreatedBy   *uuid.UUID
	// FirstAdmin is who administers it from the start, and AdminRole the
	// organization role slug they hold, chosen in internal/authz.
	FirstAdmin model.Subject
	AdminRole  string
}

// OrganizationFilter narrows an organization listing.
type OrganizationFilter struct {
	// IncludeDeleted keeps the soft-deleted ones, which only an instance
	// administrator asks for.
	IncludeDeleted bool
	// MemberOf, when set, keeps only the organizations this principal holds a
	// membership of, their own or one through a group they are in. It is a
	// predicate in the query, so a page is a page of what the caller can see.
	MemberOf *model.Principal
	// Search keeps the organizations whose name or slug contains it, matched
	// case-insensitively; empty keeps every one.
	Search string
}

// OrganizationCursorKey is the sort key an organization listing pages on: the
// slug, with the id settling the tie between a live and a deleted one.
func OrganizationCursorKey(o model.Organization) string { return o.Slug + "\x1f" + o.ID.String() }

// CreateOrganization inserts an organization and its first administrator's
// membership in one transaction. A taken slug is ErrConflict.
func (s *Store) CreateOrganization(ctx context.Context, in NewOrganization) (model.Organization, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Organization{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx,
		"INSERT INTO organizations AS o (name, slug, description, created_by) VALUES ($1, $2, $3, $4) RETURNING "+organizationColumns,
		in.Name, in.Slug, in.Description, in.CreatedBy)
	if err != nil {
		return model.Organization{}, wrapErr(err)
	}
	org, err := pgx.CollectExactlyOneRow(rows, scanOrganization)
	if err != nil {
		return model.Organization{}, wrapErr(err)
	}
	if _, err := insertOrganizationMembership(ctx, tx, org.ID, in.FirstAdmin, []NewRole{{Role: in.AdminRole}}); err != nil {
		return model.Organization{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Organization{}, wrapErr(err)
	}
	return org, nil
}

// ErrEmailConflict is returned by CreateOrganizationInviting when the address
// of the administrator it invites already has an account, which a slug
// conflict on the same call must not be mistaken for.
var ErrEmailConflict = errors.New("store: email conflict")

// CreateOrganizationInviting is CreateOrganization whose first administrator
// is a person invited by address: the organization, the invited account it
// owns and its admin membership are one transaction, so neither exists
// without the other. A taken slug is ErrConflict and a taken address
// ErrEmailConflict.
func (s *Store) CreateOrganizationInviting(ctx context.Context, in NewOrganization, email string, invitedBy uuid.UUID) (model.Organization, model.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Organization{}, model.User{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx,
		"INSERT INTO organizations AS o (name, slug, description, created_by) VALUES ($1, $2, $3, $4) RETURNING "+organizationColumns,
		in.Name, in.Slug, in.Description, in.CreatedBy)
	if err != nil {
		return model.Organization{}, model.User{}, wrapErr(err)
	}
	org, err := pgx.CollectExactlyOneRow(rows, scanOrganization)
	if err != nil {
		return model.Organization{}, model.User{}, wrapErr(err)
	}
	u, err := insertOwnedUser(ctx, tx, email, org.ID, in.AdminRole, invitedBy)
	switch {
	case errors.Is(err, ErrConflict):
		return model.Organization{}, model.User{}, ErrEmailConflict
	case err != nil:
		return model.Organization{}, model.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Organization{}, model.User{}, wrapErr(err)
	}
	return org, u, nil
}

// GetOrganization looks an organization up by id or slug. A slug can never be
// a UUID, so the two never collide. A deleted one is invisible unless asked
// for; asked for by slug, a live one wins over a deleted one that had it.
func (s *Store) GetOrganization(ctx context.Context, ref string, includeDeleted bool) (model.Organization, error) {
	where := "o.slug = $1"
	var arg any = ref
	if id, err := uuid.Parse(ref); err == nil {
		where, arg = "o.id = $1", id
	}
	if !includeDeleted {
		where += " AND o.deleted_at IS NULL"
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+organizationColumns+" FROM organizations o WHERE "+where+" ORDER BY o.deleted_at DESC NULLS FIRST, o.id LIMIT 1", arg)
	if err != nil {
		return model.Organization{}, wrapErr(err)
	}
	o, err := pgx.CollectExactlyOneRow(rows, scanOrganization)
	return o, wrapErr(err)
}

// GetDeletedOrganization looks a soft-deleted organization up by id or slug,
// for restore and purge. A slug can have been held by several in turn, so it
// names the one deleted last. A live one is ErrNotFound.
func (s *Store) GetDeletedOrganization(ctx context.Context, ref string) (model.Organization, error) {
	where := "o.slug = $1"
	var arg any = ref
	if id, err := uuid.Parse(ref); err == nil {
		where, arg = "o.id = $1", id
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+organizationColumns+" FROM organizations o WHERE "+where+" AND o.deleted_at IS NOT NULL ORDER BY o.deleted_at DESC, o.id LIMIT 1", arg)
	if err != nil {
		return model.Organization{}, wrapErr(err)
	}
	o, err := pgx.CollectExactlyOneRow(rows, scanOrganization)
	return o, wrapErr(err)
}

// OrganizationRefs returns the id, slug and name of each organization named,
// deleted or not, for the responses of what they own. An unknown id is left
// out of the map.
func (s *Store) OrganizationRefs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]model.OrganizationRef, error) {
	out := map[uuid.UUID]model.OrganizationRef{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, "SELECT o.id, o.slug, o.name FROM organizations o WHERE o.id = ANY($1)", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.OrganizationRef])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, r := range list {
		out[r.ID] = r
	}
	return out, nil
}

// ListOrganizations returns one page of organizations in slug order, narrowed
// by the filter, and how many the filter selects across every page.
func (s *Store) ListOrganizations(ctx context.Context, f OrganizationFilter, page PageQuery) (Paged[model.Organization], error) {
	l := newListing("organizations o")
	if !f.IncludeDeleted {
		l.where("o.deleted_at IS NULL")
	}
	if f.MemberOf != nil {
		held, ok := heldBy(*f.MemberOf, l.bind(f.MemberOf.ID))
		if !ok {
			return Paged[model.Organization]{Rows: []model.Organization{}}, nil
		}
		l.where("EXISTS (SELECT 1 FROM memberships m WHERE m.organization_id = o.id AND " + held + ")")
	}
	l.where(searchAny(f.Search, &l.args, "o.name", "o.slug"))
	slug, id := splitCursor(page.After)
	return listPage(ctx, s, l, columns(organizationColumns), "o.slug, o.id", afterPair("o.slug", "o.id", slug, id), page, scanOrganization)
}

// OrganizationUpdate is what UpdateOrganization changes; a nil field is left
// alone.
type OrganizationUpdate struct {
	Name        *string
	Slug        *string
	Description *string
}

// UpdateOrganization changes a live organization. ErrNotFound when it is gone
// or deleted, ErrConflict when the new slug is taken.
func (s *Store) UpdateOrganization(ctx context.Context, id uuid.UUID, in OrganizationUpdate) (model.Organization, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE organizations AS o SET name = COALESCE($2, o.name), slug = COALESCE($3, o.slug), "+
			"description = COALESCE($4, o.description) WHERE o.id = $1 AND o.deleted_at IS NULL RETURNING "+organizationColumns,
		id, in.Name, in.Slug, in.Description)
	if err != nil {
		return model.Organization{}, wrapErr(err)
	}
	o, err := pgx.CollectExactlyOneRow(rows, scanOrganization)
	return o, wrapErr(err)
}

// DurationSetting is one nullable policy duration in an update: Set says the
// request named it, and a nil Value then puts back the instance's own.
type DurationSetting struct {
	Set   bool
	Value *time.Duration
}

// PolicyUpdate is what UpdateOrganizationPolicy changes; a nil pointer and an
// unset DurationSetting are left alone. The caller has validated every value
// against the ceilings; the constraints are the backstop.
type PolicyUpdate struct {
	RequireMFA           *model.RequireMFA
	SessionIdleTimeout   DurationSetting
	SessionMaxLifetime   DurationSetting
	IdentityTokenTTL     DurationSetting
	AllowExternalMembers *bool
	HiddenRoles          *[]string
}

// UpdateOrganizationPolicy changes a live organization's policy. ErrNotFound
// when it is gone or deleted.
func (s *Store) UpdateOrganizationPolicy(ctx context.Context, id uuid.UUID, in PolicyUpdate) (model.Organization, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE organizations AS o SET require_mfa = COALESCE($2, o.require_mfa), "+
			"session_idle_timeout = CASE WHEN $3 THEN make_interval(secs => $4::bigint) ELSE o.session_idle_timeout END, "+
			"session_max_lifetime = CASE WHEN $5 THEN make_interval(secs => $6::bigint) ELSE o.session_max_lifetime END, "+
			"identity_token_ttl = CASE WHEN $7 THEN make_interval(secs => $8::bigint) ELSE o.identity_token_ttl END, "+
			"allow_external_members = COALESCE($9, o.allow_external_members), "+
			"hidden_roles = COALESCE($10, o.hidden_roles) "+
			"WHERE o.id = $1 AND o.deleted_at IS NULL RETURNING "+organizationColumns,
		id, in.RequireMFA,
		in.SessionIdleTimeout.Set, secondsOf(in.SessionIdleTimeout.Value),
		in.SessionMaxLifetime.Set, secondsOf(in.SessionMaxLifetime.Value),
		in.IdentityTokenTTL.Set, secondsOf(in.IdentityTokenTTL.Value),
		in.AllowExternalMembers, in.HiddenRoles)
	if err != nil {
		return model.Organization{}, wrapErr(err)
	}
	o, err := pgx.CollectExactlyOneRow(rows, scanOrganization)
	return o, wrapErr(err)
}

// SoftDeleteOrganization marks a live organization deleted, which frees its
// slug at once. Its memberships stay until a purge, so a restore brings it
// back as it was.
func (s *Store) SoftDeleteOrganization(ctx context.Context, id uuid.UUID, at time.Time) error {
	tag, err := s.pool.Exec(ctx, "UPDATE organizations SET deleted_at = $2 WHERE id = $1 AND deleted_at IS NULL", id, at)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RestoreOrganization brings a deleted organization back, under a new slug
// when one is given. ErrNotFound if it is not deleted, ErrConflict if the slug
// is taken.
func (s *Store) RestoreOrganization(ctx context.Context, id uuid.UUID, slug *string) (model.Organization, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE organizations AS o SET deleted_at = NULL, slug = COALESCE($2, o.slug) "+
			"WHERE o.id = $1 AND o.deleted_at IS NOT NULL RETURNING "+organizationColumns, id, slug)
	if err != nil {
		return model.Organization{}, wrapErr(err)
	}
	o, err := pgx.CollectExactlyOneRow(rows, scanOrganization)
	return o, wrapErr(err)
}

// PurgeOrganization deletes an organization that is already soft-deleted, and
// with it, by cascade, its memberships. A deleted organization owns no live
// project, but it can still own deleted ones, which are kept for their own
// restore or purge: they become instance-level here, in the same transaction,
// so the restricting key never stops the purge and nothing else is lost. It
// returns how many such projects were let go.
func (s *Store) PurgeOrganization(ctx context.Context, id uuid.UUID) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var found uuid.UUID
	if err := tx.QueryRow(ctx, "SELECT id FROM organizations WHERE id = $1 AND deleted_at IS NOT NULL FOR UPDATE", id).Scan(&found); err != nil {
		return 0, wrapErr(err)
	}
	tag, err := tx.Exec(ctx, "UPDATE projects SET organization_id = NULL WHERE organization_id = $1 AND deleted_at IS NOT NULL", id)
	if err != nil {
		return 0, wrapErr(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM organizations WHERE id = $1", id); err != nil {
		return 0, wrapErr(err)
	}
	return int(tag.RowsAffected()), wrapErr(tx.Commit(ctx))
}

// CountOrganizations returns how many live organizations exist, for the
// licence check-in and the metrics gauge.
func (s *Store) CountOrganizations(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM organizations WHERE deleted_at IS NULL").Scan(&n)
	return n, wrapErr(err)
}

// CountOrganizationProjects returns how many live projects each organization
// named owns. One with none is left out of the map.
func (s *Store) CountOrganizationProjects(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT organization_id, count(*) FROM projects WHERE organization_id = ANY($1) AND deleted_at IS NULL GROUP BY organization_id", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, wrapErr(err)
		}
		out[id] = n
	}
	return out, wrapErr(rows.Err())
}

// An organization membership is the same memberships row with the
// organization in place of a project: one principal attached to one
// organization, carrying organization roles. It never reaches into a project
// by itself.

// insertOrganizationMembership writes one organization membership and its
// roles inside the caller's transaction.
func insertOrganizationMembership(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, subject model.Subject, roles []NewRole) (uuid.UUID, error) {
	user, identity, group, ok := subjectColumns(subject)
	if !ok {
		return uuid.Nil, ErrNotFound
	}
	if err := confine(ctx, tx, OrganizationPlace(orgID), subject); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx,
		"INSERT INTO memberships (organization_id, user_id, identity_id, group_id) VALUES ($1, $2, $3, $4) RETURNING id",
		orgID, user, identity, group).Scan(&id); err != nil {
		return uuid.Nil, wrapErr(err)
	}
	if err := insertMembershipRoles(ctx, tx, id, roles); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// subjectColumns spreads a membership subject over the three principal
// columns, exactly one of them set.
func subjectColumns(subject model.Subject) (user, identity, group *uuid.UUID, ok bool) {
	id := subject.ID
	switch subject.Kind {
	case string(model.PrincipalUser):
		return &id, nil, nil, true
	case string(model.PrincipalIdentity):
		return nil, &id, nil, true
	case model.SubjectGroup:
		return nil, nil, &id, true
	}
	return nil, nil, nil, false
}

// GrantOrganizationRole gives a subject this organization role as its one
// permanent role there, creating the membership when it has none: what an
// instance administrator joining an organization does. Temporary assignments
// already on the membership stay.
func (s *Store) GrantOrganizationRole(ctx context.Context, orgID uuid.UUID, subject model.Subject, role string) (model.Membership, error) {
	user, identity, group, ok := subjectColumns(subject)
	if !ok {
		return model.Membership{}, ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Membership{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id uuid.UUID
	err = tx.QueryRow(ctx,
		"SELECT m.id FROM memberships m WHERE m.organization_id = $1 AND "+
			"m.user_id IS NOT DISTINCT FROM $2 AND m.identity_id IS NOT DISTINCT FROM $3 AND m.group_id IS NOT DISTINCT FROM $4 FOR UPDATE",
		orgID, user, identity, group).Scan(&id)
	switch {
	case isNoRows(err):
		if id, err = insertOrganizationMembership(ctx, tx, orgID, subject, nil); err != nil {
			return model.Membership{}, err
		}
	case err != nil:
		return model.Membership{}, wrapErr(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM membership_roles WHERE membership_id = $1 AND NOT is_temporary", id); err != nil {
		return model.Membership{}, wrapErr(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM membership_roles WHERE membership_id = $1 AND role = $2", id, role); err != nil {
		return model.Membership{}, wrapErr(err)
	}
	if err := insertMembershipRoles(ctx, tx, id, []NewRole{{Role: role}}); err != nil {
		return model.Membership{}, err
	}
	if _, err := tx.Exec(ctx, "UPDATE memberships SET updated_at = now() WHERE id = $1", id); err != nil {
		return model.Membership{}, wrapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Membership{}, wrapErr(err)
	}
	return s.GetOrganizationMembership(ctx, orgID, id)
}

// GetOrganizationMembership reads one membership of an organization by id,
// with its roles. An id from anywhere else is ErrNotFound.
func (s *Store) GetOrganizationMembership(ctx context.Context, orgID, id uuid.UUID) (model.Membership, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+membershipColumns+" FROM memberships m WHERE m.id = $1 AND m.organization_id = $2", id, orgID)
	if err != nil {
		return model.Membership{}, wrapErr(err)
	}
	raw, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[membershipRow])
	if err != nil {
		return model.Membership{}, wrapErr(err)
	}
	list, err := s.withRoles(ctx, []model.Membership{raw.membership()})
	if err != nil {
		return model.Membership{}, err
	}
	return list[0], nil
}

// FindOrganizationMembership reads the membership a principal holds of an
// organization themselves, not through a group: what leaving one needs.
func (s *Store) FindOrganizationMembership(ctx context.Context, orgID uuid.UUID, p model.Principal) (model.Membership, error) {
	column, ok := principalColumn(p)
	if !ok {
		return model.Membership{}, ErrNotFound
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+membershipColumns+" FROM memberships m WHERE m.organization_id = $1 AND "+column+" = $2", orgID, p.ID)
	if err != nil {
		return model.Membership{}, wrapErr(err)
	}
	raw, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[membershipRow])
	if err != nil {
		return model.Membership{}, wrapErr(err)
	}
	list, err := s.withRoles(ctx, []model.Membership{raw.membership()})
	if err != nil {
		return model.Membership{}, err
	}
	return list[0], nil
}

// DeleteOrganizationMembership removes one membership of an organization; its
// roles go with it by cascade.
func (s *Store) DeleteOrganizationMembership(ctx context.Context, orgID, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, "DELETE FROM memberships WHERE id = $1 AND organization_id = $2", id, orgID)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CountOrganizationRoleHolders counts the memberships of an organization that
// carry role permanently and reach an active person, leaving out the one named
// by excluding: the guard that keeps an organization administered. It is the
// project guard's rule one level up — a temporary grant, an identity, an
// account that cannot sign in and a group with nobody active in it are all
// nobody to leave the organization to.
func (s *Store) CountOrganizationRoleHolders(ctx context.Context, orgID uuid.UUID, role string, excluding uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM memberships m "+
			"JOIN membership_roles mr ON mr.membership_id = m.id "+
			"WHERE m.organization_id = $1 AND mr.role = $2 AND NOT mr.is_temporary AND m.id <> $3 AND ("+
			"EXISTS (SELECT 1 FROM users u WHERE u.id = m.user_id AND u.status = $4) OR "+
			"EXISTS (SELECT 1 FROM group_members gm JOIN users u ON u.id = gm.user_id "+
			"WHERE gm.group_id = m.group_id AND u.status = $4))",
		orgID, role, excluding, model.UserActive).Scan(&n)
	return n, wrapErr(err)
}

// OrganizationRoleHoldersOf returns, for each organization named, the active
// users holding role there through a live, non-temporary assignment, their own
// or one a group of theirs carries: who administers it, on an instance
// administrator's listing. An organization with nobody is left out.
func (s *Store) OrganizationRoleHoldersOf(ctx context.Context, orgIDs []uuid.UUID, role string) (map[uuid.UUID][]uuid.UUID, error) {
	out := map[uuid.UUID][]uuid.UUID{}
	if len(orgIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT m.organization_id, COALESCE(m.user_id, gm.user_id) AS user_id FROM memberships m "+
			"JOIN membership_roles mr ON mr.membership_id = m.id "+
			"LEFT JOIN group_members gm ON gm.group_id = m.group_id AND gm.user_id IS NOT NULL "+
			"JOIN users u ON u.id = COALESCE(m.user_id, gm.user_id) AND u.status = $3 "+
			"WHERE m.organization_id = ANY($1) AND mr.role = $2 AND NOT mr.is_temporary "+
			"ORDER BY m.organization_id, m.created_at",
		orgIDs, role, model.UserActive)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		OrganizationID uuid.UUID
		UserID         uuid.UUID
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	seen := map[uuid.UUID]map[uuid.UUID]bool{}
	for _, r := range list {
		if seen[r.OrganizationID] == nil {
			seen[r.OrganizationID] = map[uuid.UUID]bool{}
		}
		if seen[r.OrganizationID][r.UserID] {
			continue
		}
		seen[r.OrganizationID][r.UserID] = true
		out[r.OrganizationID] = append(out[r.OrganizationID], r.UserID)
	}
	return out, nil
}

// OrganizationStanding reports whether a principal holds a membership of one
// organization, their own or one held by a group they are in, and which
// organization roles its assignments carry at at — what internal/authz turns
// into the rules an organization route is decided by. A temporary assignment
// is filtered by its window here, never by a job: the planned cleanup is
// housekeeping for long-expired rows and this filter stays as the enforcement.
func (s *Store) OrganizationStanding(ctx context.Context, orgID uuid.UUID, p model.Principal, at time.Time) (authz.Standing, error) {
	all, err := s.OrganizationStandings(ctx, p, []uuid.UUID{orgID}, at)
	if err != nil {
		return authz.Standing{}, err
	}
	return all[orgID], nil
}

// OrganizationStandings is OrganizationStanding for every organization named,
// in one query: what a listing fills each row's roles from. An organization the
// principal holds no membership of is left out of the map, so its keys are
// exactly the ones they belong to.
func (s *Store) OrganizationStandings(ctx context.Context, p model.Principal, orgIDs []uuid.UUID, at time.Time) (map[uuid.UUID]authz.Standing, error) {
	out := map[uuid.UUID]authz.Standing{}
	held, ok := heldBy(p, "$2")
	if !ok || len(orgIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT m.organization_id AS organization_id, g.slug AS group_slug, mr.role AS role, NULL::jsonb AS permissions, "+
			"mr.temporary_access_end_time AS ends_at FROM memberships m "+
			"LEFT JOIN groups g ON g.id = m.group_id "+
			"LEFT JOIN membership_roles mr ON mr.membership_id = m.id AND "+liveRole("$3")+" "+
			"WHERE m.organization_id = ANY($1) AND "+held,
		orgIDs, p.ID, at)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		OrganizationID uuid.UUID
		standingRow
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	byOrg := map[uuid.UUID][]standingRow{}
	for _, r := range list {
		byOrg[r.OrganizationID] = append(byOrg[r.OrganizationID], r.standingRow)
	}
	for id, rows := range byOrg {
		if out[id], err = standing(rows); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// OrganizationPolicyStanding is one organization's two-step requirement beside
// the organization roles one principal holds there, which is everything
// internal/authz needs to say whether that requirement applies to them.
type OrganizationPolicyStanding struct {
	Organization model.OrganizationRef
	RequireMFA   model.RequireMFA
	// Roles are the organization role slugs the principal holds at at, their
	// own and through their groups; empty for somebody who reaches the
	// organization's projects without an organization membership.
	Roles []authz.RoleSlug
}

// OrganizationPolicies reads the requirement of each organization named, deleted
// or not, and the roles the principal holds in it. Policy binds everyone acting
// inside an organization however they arrived, so an organization they hold no
// membership of is still answered, with no roles.
func (s *Store) OrganizationPolicies(ctx context.Context, p model.Principal, orgIDs []uuid.UUID, at time.Time) ([]OrganizationPolicyStanding, error) {
	if len(orgIDs) == 0 {
		return nil, nil
	}
	return s.organizationPolicies(ctx, p, "o.id = ANY($1)", orgIDs, at)
}

// MemberOrganizationPolicies is the same answer for every live organization the
// user holds a membership of, their own or through a group: what is asked at
// sign-in, where any of them requiring a second step of the person is enough.
func (s *Store) MemberOrganizationPolicies(ctx context.Context, userID uuid.UUID, at time.Time) ([]OrganizationPolicyStanding, error) {
	p := model.Principal{Type: model.PrincipalUser, ID: userID}
	held, _ := heldBy(p, "$1")
	return s.organizationPolicies(ctx, p,
		"o.deleted_at IS NULL AND EXISTS (SELECT 1 FROM memberships m WHERE m.organization_id = o.id AND "+held+")", userID, at)
}

// organizationPolicies is the query both of the above run: the organizations
// the where clause selects (its one parameter is $1), and beside each the live
// roles the principal ($2) holds there, directly or through a group ($3 is the
// moment). The window is filtered here, never by a job.
func (s *Store) organizationPolicies(ctx context.Context, p model.Principal, where string, arg any, at time.Time) ([]OrganizationPolicyStanding, error) {
	held, ok := heldBy(p, "$2")
	if !ok {
		return nil, nil
	}
	roles := "ARRAY(SELECT DISTINCT mr.role FROM memberships m JOIN membership_roles mr ON mr.membership_id = m.id AND " +
		liveRole("$3") + " WHERE m.organization_id = o.id AND " + held + " ORDER BY mr.role)"
	rows, err := s.pool.Query(ctx,
		"SELECT o.id, o.slug, o.name, o.require_mfa, "+roles+" AS roles FROM organizations o WHERE "+where+" ORDER BY o.slug, o.id",
		arg, p.ID, at)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var out []OrganizationPolicyStanding
	for rows.Next() {
		var (
			ps    OrganizationPolicyStanding
			level string
			slugs []string
		)
		if err := rows.Scan(&ps.Organization.ID, &ps.Organization.Slug, &ps.Organization.Name, &level, &slugs); err != nil {
			return nil, wrapErr(err)
		}
		ps.RequireMFA = model.RequireMFA(level)
		ps.Roles = make([]authz.RoleSlug, 0, len(slugs))
		for _, r := range slugs {
			ps.Roles = append(ps.Roles, authz.RoleSlug(r))
		}
		out = append(out, ps)
	}
	return out, wrapErr(rows.Err())
}

// instanceLevelPrincipal is the predicate "the principal of membership m is
// instance-level": owned by no organization. It is named once here so that
// the two counts below narrow together.
const instanceLevelPrincipal = "COALESCE((SELECT ou.organization_id FROM users ou WHERE ou.id = m.user_id), " +
	"(SELECT oi.organization_id FROM identities oi WHERE oi.id = m.identity_id), " +
	"(SELECT og.organization_id FROM groups og WHERE og.id = m.group_id)) IS NULL"

// CountExternalMemberships counts the memberships instance-level principals
// hold in an organization or in one of its live projects: its external
// members, which its policy page shows beside allowExternalMembers.
func (s *Store) CountExternalMemberships(ctx context.Context, orgID uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM memberships m WHERE ("+
			"m.organization_id = $1 OR m.project_id IN (SELECT p.id FROM projects p WHERE p.organization_id = $1 AND p.deleted_at IS NULL)"+
			") AND "+instanceLevelPrincipal, orgID).Scan(&n)
	return n, wrapErr(err)
}

// CountInstanceLevelMembers counts a project's own memberships held by
// instance-level principals: who would become an external member of an
// organization the project moved into.
func (s *Store) CountInstanceLevelMembers(ctx context.Context, projectID uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM memberships m WHERE m.project_id = $1 AND "+instanceLevelPrincipal, projectID).Scan(&n)
	return n, wrapErr(err)
}

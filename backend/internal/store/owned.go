package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// A user, an identity or a group is instance-level or owned by one
// organization (organization_id), set when the row is made and changed only by
// a transfer. What follows is everything that reads or changes ownership:
// the filters a listing narrows by owner, an organization's people with its
// external members beside them, what an organization owns, who would be
// stranded by a project moving out, and the transfers themselves. The rule an
// owned principal is held to is confinement.go's.

// ErrUnchanged is returned by a transfer to the scope the principal is
// already in.
var ErrUnchanged = errors.New("store: unchanged")

// OwnerFilter narrows a listing to principals with one owner. The zero value
// does not narrow; Set with a nil ID keeps the instance-level ones.
type OwnerFilter struct {
	Set bool
	ID  *uuid.UUID
}

// OwnedBy keeps the principals one organization owns.
func OwnedBy(id uuid.UUID) OwnerFilter { return OwnerFilter{Set: true, ID: &id} }

// InstanceLevel keeps the principals no organization owns.
func InstanceLevel() OwnerFilter { return OwnerFilter{Set: true} }

// predicate is the filter over column, binding its value into args.
func (f OwnerFilter) predicate(column string, args *[]any) string {
	switch {
	case !f.Set:
		return "TRUE"
	case f.ID == nil:
		return column + " IS NULL"
	}
	*args = append(*args, *f.ID)
	return fmt.Sprintf("%s = $%d", column, len(*args))
}

// externalMemberOf is the predicate "user u is an external member of the
// organization bound at org": instance-level, and holding a membership of it
// or of one of its live projects, their own or through a group they are in,
// or sitting in one of its groups.
func externalMemberOf(org string) string {
	return "(u.organization_id IS NULL AND (" +
		"EXISTS (SELECT 1 FROM memberships xm WHERE (xm.organization_id = " + org +
		" OR xm.project_id IN (SELECT xp.id FROM projects xp WHERE xp.organization_id = " + org + " AND xp.deleted_at IS NULL))" +
		" AND (xm.user_id = u.id OR xm.group_id IN (SELECT xgm.group_id FROM group_members xgm WHERE xgm.user_id = u.id)))" +
		" OR EXISTS (SELECT 1 FROM group_members xgm JOIN groups xg ON xg.id = xgm.group_id" +
		" WHERE xgm.user_id = u.id AND xg.organization_id = " + org + ")))"
}

// OrganizationUserFilter narrows an organization's people. Empty fields do
// not filter.
type OrganizationUserFilter struct {
	Status model.UserStatus
	Search string
	// External keeps only the external members (true) or only the
	// organization's own people (false); nil keeps both.
	External *bool
}

// OrganizationUser is one of an organization's people: a person it owns, or
// an external member.
type OrganizationUser struct {
	model.UserWithRole
	External bool
	// SortName is the name the listing orders by, the one model.User.Name
	// gives or the address when there is none, spelled in SQL so a cursor
	// can carry it.
	SortName string
}

// OrganizationUserCursorKey is the sort key an organization's people page on:
// the organization's own first, then the external members, each by name, the
// address settling a tie.
func OrganizationUserCursorKey(u OrganizationUser) string {
	ext := "0"
	if u.External {
		ext = "1"
	}
	return ext + "\x1f" + u.SortName + "\x1f" + u.Email
}

// organizationPeople is the FROM of an organization's people: the users with
// the two sort keys computed beside them, so the listing can order and page
// on plain columns. The name is the one model.User.Name gives, or the address
// for somebody invited who has none yet, which is how they are shown.
const organizationPeople = "(SELECT uu.*, (uu.organization_id IS NULL) AS external, " +
	"COALESCE(NULLIF(COALESCE(NULLIF(uu.display_name, ''), btrim(uu.first_name || ' ' || uu.last_name)), ''), uu.email) AS sort_name " +
	"FROM users uu) u"

// ListOrganizationUsers returns one page of an organization's people — those
// it owns, then its external members, each by name — narrowed by the filter,
// and how many the filter selects.
func (s *Store) ListOrganizationUsers(ctx context.Context, org uuid.UUID, f OrganizationUserFilter, page PageQuery, at time.Time) (Paged[OrganizationUser], error) {
	l := newListing(organizationPeople, org)
	l.where("(u.organization_id = $1 OR " + externalMemberOf("$1") + ")")
	if f.Status != "" {
		l.where("u.status = " + l.bind(f.Status))
	}
	if f.External != nil {
		l.where("u.external = " + l.bind(*f.External))
	}
	l.where(searchAny(f.Search, &l.args, "u.email", "u.first_name", "u.last_name", "u.display_name"))
	sel := func(args *[]any) string {
		*args = append(*args, at)
		return userWithRoleColumns(fmt.Sprintf("$%d", len(*args))) + ", u.external, u.sort_name"
	}
	ext, name, email := splitPeopleCursor(page.After)
	after := afterTuple([]string{"u.external", "u.sort_name", "u.email"}, []any{ext, name, email})
	return listPage(ctx, s, l, sel, "u.external, u.sort_name, u.email", after, page, pgx.RowToStructByName[OrganizationUser])
}

// splitPeopleCursor reads a key made by OrganizationUserCursorKey. Anything
// else resumes at the start, as every made-up cursor does.
func splitPeopleCursor(after string) (bool, string, string) {
	if after == "" {
		return false, "", ""
	}
	ext, rest, _ := strings.Cut(after, "\x1f")
	name, email, _ := strings.Cut(rest, "\x1f")
	return ext == "1", name, email
}

// afterTuple is the cursor condition of a listing ordered by several columns.
func afterTuple(cols []string, vals []any) cursorCond {
	return func(args *[]any) string {
		marks := make([]string, 0, len(vals))
		for _, v := range vals {
			*args = append(*args, v)
			marks = append(marks, fmt.Sprintf("$%d", len(*args)))
		}
		return "(" + join(cols, ", ") + ") > (" + join(marks, ", ") + ")"
	}
}

// GetOrganizationUser reads one of an organization's people: a person it
// owns, or one of its external members. Anybody else is ErrNotFound.
func (s *Store) GetOrganizationUser(ctx context.Context, org, id uuid.UUID, at time.Time) (OrganizationUser, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+userWithRoleColumns("$3")+", u.external, u.sort_name FROM "+organizationPeople+
			" WHERE u.id = $2 AND (u.organization_id = $1 OR "+externalMemberOf("$1")+")", org, id, at)
	if err != nil {
		return OrganizationUser{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[OrganizationUser])
	return u, wrapErr(err)
}

// DirectoryScope is who a directory lookup may find. An instance
// administrator finds everybody; a person an organization owns finds its
// people and its external members; anybody else finds the instance-level
// people and the people of every organization they hold a membership of,
// their own or through a group.
type DirectoryScope struct {
	Everyone bool
	// Organization is the organization that owns the caller, when one does.
	Organization *uuid.UUID
	// Viewer is the caller, asked about only when neither of the above says.
	Viewer model.Principal
}

// predicate is the scope over user u, binding what it needs into args.
func (d DirectoryScope) predicate(args *[]any) string {
	switch {
	case d.Everyone:
		return "TRUE"
	case d.Organization != nil:
		*args = append(*args, *d.Organization)
		org := fmt.Sprintf("$%d", len(*args))
		return "(u.organization_id = " + org + " OR " + externalMemberOf(org) + ")"
	}
	*args = append(*args, d.Viewer.ID)
	held, ok := heldBy(d.Viewer, fmt.Sprintf("$%d", len(*args)))
	if !ok {
		return "u.organization_id IS NULL"
	}
	return "(u.organization_id IS NULL OR u.organization_id IN (SELECT m.organization_id FROM memberships m " +
		"WHERE m.organization_id IS NOT NULL AND " + held + "))"
}

// GroupFilter narrows a group listing.
type GroupFilter struct {
	// Search keeps the groups whose name or slug contains it.
	Search string
	Owner  OwnerFilter
}

// MemberOrganizations returns the live organizations a principal holds a
// membership of, their own or through a group they are in, in slug order.
func (s *Store) MemberOrganizations(ctx context.Context, p model.Principal) ([]model.OrganizationRef, error) {
	held, ok := heldBy(p, "$1")
	if !ok {
		return []model.OrganizationRef{}, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT o.id, o.slug, o.name FROM organizations o WHERE o.deleted_at IS NULL AND EXISTS "+
			"(SELECT 1 FROM memberships m WHERE m.organization_id = o.id AND "+held+") ORDER BY o.slug, o.id", p.ID)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.OrganizationRef])
	return list, wrapErr(err)
}

// OrganizationStandingsOfUsers returns where each user named stands in one
// organization at at — their own membership's roles and their groups' — or,
// with a nil org, in the organization that owns each of them. A user with no
// membership there is left out of the map. It is what a page of people
// resolves canCreateProjects and canCreateIdentities from in one query. A
// temporary assignment is filtered by its window here, never by a job: the
// planned cleanup is housekeeping and this filter stays as the enforcement.
func (s *Store) OrganizationStandingsOfUsers(ctx context.Context, ids []uuid.UUID, org *uuid.UUID, at time.Time) (map[uuid.UUID]authz.Standing, error) {
	out := map[uuid.UUID]authz.Standing{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT u.id AS user_id, g.slug AS group_slug, mr.role AS role, NULL::jsonb AS permissions, "+
			"mr.temporary_access_end_time AS ends_at FROM users u "+
			"JOIN memberships m ON m.organization_id = COALESCE($2::uuid, u.organization_id) AND "+
			"(m.user_id = u.id OR m.group_id IN (SELECT gm.group_id FROM group_members gm WHERE gm.user_id = u.id)) "+
			"LEFT JOIN groups g ON g.id = m.group_id "+
			"LEFT JOIN membership_roles mr ON mr.membership_id = m.id AND "+liveRole("$3")+" "+
			"WHERE u.id = ANY($1)",
		ids, org, at)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		UserID uuid.UUID
		standingRow
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	byUser := map[uuid.UUID][]standingRow{}
	for _, r := range list {
		byUser[r.UserID] = append(byUser[r.UserID], r.standingRow)
	}
	for id, rows := range byUser {
		if out[id], err = standing(rows); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// CountOwned returns what each organization named owns that is live: its
// live projects, and the people, identities and groups it owns. One that owns
// nothing is in the map with zeroes.
func (s *Store) CountOwned(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]model.OrganizationCounts, error) {
	out := map[uuid.UUID]model.OrganizationCounts{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT o.id, "+
			"(SELECT count(*) FROM projects p WHERE p.organization_id = o.id AND p.deleted_at IS NULL), "+
			"(SELECT count(*) FROM users u WHERE u.organization_id = o.id), "+
			"(SELECT count(*) FROM identities i WHERE i.organization_id = o.id), "+
			"(SELECT count(*) FROM groups g WHERE g.organization_id = o.id) "+
			"FROM unnest($1::uuid[]) AS o(id)", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id uuid.UUID
			c  model.OrganizationCounts
		)
		if err := rows.Scan(&id, &c.Projects, &c.Users, &c.Identities, &c.Groups); err != nil {
			return nil, wrapErr(err)
		}
		out[id] = c
	}
	return out, wrapErr(rows.Err())
}

// OwnedMembers counts a project's direct members an organization owns, by
// kind: who a move out of the organization would strand outside it.
type OwnedMembers struct{ Users, Identities, Groups int }

// None reports whether there are none.
func (o OwnedMembers) None() bool { return o.Users == 0 && o.Identities == 0 && o.Groups == 0 }

// Params is the refusal's params.
func (o OwnedMembers) Params() map[string]any {
	return map[string]any{"users": o.Users, "identities": o.Identities, "groups": o.Groups}
}

// countOwnedMembers counts a project's direct members owned by any
// organization, by kind, on q.
func countOwnedMembers(ctx context.Context, q rowQuerier, project uuid.UUID) (OwnedMembers, error) {
	var o OwnedMembers
	err := q.QueryRow(ctx,
		"SELECT count(*) FILTER (WHERE u.organization_id IS NOT NULL), count(*) FILTER (WHERE i.organization_id IS NOT NULL), "+
			"count(*) FILTER (WHERE g.organization_id IS NOT NULL) FROM memberships m "+
			"LEFT JOIN users u ON u.id = m.user_id LEFT JOIN identities i ON i.id = m.identity_id "+
			"LEFT JOIN groups g ON g.id = m.group_id WHERE m.project_id = $1", project).
		Scan(&o.Users, &o.Identities, &o.Groups)
	return o, wrapErr(err)
}

// CountOwnedMembers counts a project's direct members an organization owns,
// by kind.
func (s *Store) CountOwnedMembers(ctx context.Context, project uuid.UUID) (OwnedMembers, error) {
	return countOwnedMembers(ctx, s.pool, project)
}

// OrganizationsLastAdminOf returns the live organizations that would be left
// with no permanent administrator who is an active person if this user lost
// theirs: the ones where their own membership carries role permanently and no
// other membership's does for anybody else active, directly or through a
// group. It is the organization half of last_admin, asked before a person is
// disabled or deleted.
func (s *Store) OrganizationsLastAdminOf(ctx context.Context, userID uuid.UUID, role string) ([]model.OrganizationRef, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT o.id, o.slug, o.name FROM organizations o WHERE o.deleted_at IS NULL "+
			"AND EXISTS (SELECT 1 FROM memberships m JOIN membership_roles mr ON mr.membership_id = m.id "+
			"WHERE m.organization_id = o.id AND m.user_id = $1 AND mr.role = $2 AND NOT mr.is_temporary) "+
			"AND NOT EXISTS (SELECT 1 FROM memberships m JOIN membership_roles mr ON mr.membership_id = m.id "+
			"WHERE m.organization_id = o.id AND mr.role = $2 AND NOT mr.is_temporary AND EXISTS ("+
			"SELECT 1 FROM users u WHERE u.status = $3 AND u.id <> $1 AND "+
			"(u.id = m.user_id OR u.id IN (SELECT gm.user_id FROM group_members gm WHERE gm.group_id = m.group_id)))) "+
			"ORDER BY o.slug", userID, role, model.UserActive)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.OrganizationRef])
	return list, wrapErr(err)
}

// OutsideAccess is what keeps a principal from being transferred into an
// organization: memberships outside it, instance privileges, seats in groups
// outside it, holding the instance's admin role, and, for a group, members the
// organization would not take.
type OutsideAccess struct {
	Memberships   int
	Privileges    int
	Groups        int
	Members       int
	InstanceAdmin bool
}

// None reports whether nothing is in the way.
func (o OutsideAccess) None() bool {
	return o.Memberships == 0 && o.Privileges == 0 && o.Groups == 0 && o.Members == 0 && !o.InstanceAdmin
}

// Transfer is a principal changing owner. Its roles are slugs the caller
// chose in internal/authz.
type Transfer struct {
	Subject model.Subject
	// To is the organization it moves into, nil for out to the instance.
	To *uuid.UUID
	// MemberRole is the organization role a person moving in is given when
	// they hold no membership there yet; InstanceRole the instance role a
	// person moving out is given; AdminRole the instance role that keeps
	// somebody instance-level.
	MemberRole   string
	InstanceRole string
	AdminRole    string
}

// TransferPrincipal moves a user, an identity or a group into an
// organization or out of one to the instance, in one transaction with the
// principal's row locked, so no write that attaches it can interleave.
//
// Into an organization it is refused with principal_has_outside_access while
// the principal reaches anything outside it; a person's instance membership
// is replaced by a membership of the organization. Out to the instance its
// memberships there stay, as an external member's, which the organization's
// policy may refuse (external_members_not_allowed); a group holding the
// organization's own principals cannot leave it (principal_out_of_scope);
// a person is given the instance role. Straight from one organization to
// another is principal_out_of_scope, and to where it already is ErrUnchanged.
func (s *Store) TransferPrincipal(ctx context.Context, in Transfer) error {
	table, ok := principalTable(in.Subject)
	if !ok {
		return ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var from *uuid.UUID
	if err := tx.QueryRow(ctx, "SELECT organization_id FROM "+table+" WHERE id = $1 FOR UPDATE", in.Subject.ID).Scan(&from); err != nil { //nolint:gosec // table is one of three literals
		return wrapErr(err)
	}
	switch {
	case from == nil && in.To == nil, from != nil && in.To != nil && *from == *in.To:
		return ErrUnchanged
	case from != nil && in.To != nil:
		return model.ErrPrincipalOutOfScope
	case in.To != nil:
		err = transferIn(ctx, tx, table, in)
	default:
		err = transferOut(ctx, tx, table, in, *from)
	}
	if err != nil {
		return err
	}
	return wrapErr(tx.Commit(ctx))
}

// subjectColumn is the column of memberships, group_members and
// instance_privileges that holds this kind of subject.
func subjectColumn(subject model.Subject) string {
	switch subject.Kind {
	case string(model.PrincipalIdentity):
		return "identity_id"
	case model.SubjectGroup:
		return "group_id"
	}
	return "user_id"
}

// insideOrganization is the predicate "membership m is in the organization
// bound at org or on one of its projects", deleted ones included: a deleted
// project is still the organization's until it is purged. It is NULL rather
// than false for a membership of an instance-level project, so its negation is
// written IS NOT TRUE.
func insideOrganization(org string) string {
	return "(m.organization_id = " + org + " OR m.project_id IN (SELECT p.id FROM projects p WHERE p.organization_id = " + org + "))"
}

func transferIn(ctx context.Context, tx pgx.Tx, table string, in Transfer) error {
	to := *in.To
	var (
		ref   model.OrganizationRef
		allow bool
	)
	if err := tx.QueryRow(ctx, "SELECT id, slug, name, allow_external_members FROM organizations WHERE id = $1 AND deleted_at IS NULL FOR SHARE", to).
		Scan(&ref.ID, &ref.Slug, &ref.Name, &allow); err != nil {
		return wrapErr(err)
	}
	col := subjectColumn(in.Subject)
	var out OutsideAccess
	// Memberships outside the organization. A person's own instance membership
	// is the one exception: it is replaced, unless it makes them an
	// administrator of the instance, who stays instance-level.
	outside := "SELECT count(*) FROM memberships m WHERE m." + col + " = $1 AND " + insideOrganization("$2") + " IS NOT TRUE"
	if in.Subject.Kind == string(model.PrincipalUser) {
		outside += " AND NOT (" + instanceScope + ")"
	}
	if err := tx.QueryRow(ctx, outside, in.Subject.ID, to).Scan(&out.Memberships); err != nil { //nolint:gosec // col is chosen from the kind
		return wrapErr(err)
	}
	if in.Subject.Kind != string(model.PrincipalIdentity) {
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM instance_privileges WHERE "+col+" = $1", in.Subject.ID).Scan(&out.Privileges); err != nil { //nolint:gosec // col is chosen from the kind
			return wrapErr(err)
		}
	}
	if in.Subject.Kind == model.SubjectGroup {
		// Every member of an instance-level group is instance-level, so each
		// would be an external member of the organization's group.
		if !allow {
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM group_members WHERE group_id = $1", in.Subject.ID).Scan(&out.Members); err != nil {
				return wrapErr(err)
			}
		}
	} else if err := tx.QueryRow(ctx,
		"SELECT count(*) FROM group_members gm JOIN groups g ON g.id = gm.group_id "+
			"WHERE gm."+col+" = $1 AND g.organization_id IS DISTINCT FROM $2", in.Subject.ID, to).Scan(&out.Groups); err != nil { //nolint:gosec // col is chosen from the kind
		return wrapErr(err)
	}
	if in.Subject.Kind == string(model.PrincipalUser) {
		if err := tx.QueryRow(ctx,
			"SELECT EXISTS (SELECT 1 FROM memberships m JOIN membership_roles mr ON mr.membership_id = m.id "+
				"WHERE m.user_id = $1 AND "+instanceScope+" AND mr.role = $2)", in.Subject.ID, in.AdminRole).Scan(&out.InstanceAdmin); err != nil {
			return wrapErr(err)
		}
	}
	if !out.None() {
		params := map[string]any{
			"memberships": out.Memberships, "privileges": out.Privileges, "groups": out.Groups, "instanceAdmin": out.InstanceAdmin,
		}
		if in.Subject.Kind == model.SubjectGroup {
			params["members"] = out.Members
		}
		return model.ErrPrincipalHasOutsideAccess.With(params)
	}
	if in.Subject.Kind == string(model.PrincipalUser) {
		if _, err := tx.Exec(ctx, "DELETE FROM memberships m WHERE m.user_id = $1 AND "+instanceScope, in.Subject.ID); err != nil {
			return wrapErr(err)
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE "+table+" SET organization_id = $2 WHERE id = $1", in.Subject.ID, to); err != nil { //nolint:gosec // table is one of three literals
		return wrapErr(err)
	}
	if in.Subject.Kind == string(model.PrincipalUser) {
		var held bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM memberships WHERE organization_id = $1 AND user_id = $2)", to, in.Subject.ID).Scan(&held); err != nil {
			return wrapErr(err)
		}
		if !held {
			if _, err := insertOrganizationMembership(ctx, tx, to, in.Subject, []NewRole{{Role: in.MemberRole}}); err != nil {
				return err
			}
		}
	}
	return nil
}

func transferOut(ctx context.Context, tx pgx.Tx, table string, in Transfer, from uuid.UUID) error {
	var (
		ref   model.OrganizationRef
		allow bool
	)
	if err := tx.QueryRow(ctx, "SELECT id, slug, name, allow_external_members FROM organizations WHERE id = $1 FOR SHARE", from).
		Scan(&ref.ID, &ref.Slug, &ref.Name, &allow); err != nil {
		return wrapErr(err)
	}
	col := subjectColumn(in.Subject)
	if in.Subject.Kind == model.SubjectGroup {
		// An instance-level group holds only instance-level principals, so the
		// organization's own have to leave it first.
		var owned int
		if err := tx.QueryRow(ctx,
			"SELECT count(*) FROM group_members gm LEFT JOIN users u ON u.id = gm.user_id LEFT JOIN identities i ON i.id = gm.identity_id "+
				"WHERE gm.group_id = $1 AND COALESCE(u.organization_id, i.organization_id) IS NOT NULL", in.Subject.ID).Scan(&owned); err != nil {
			return wrapErr(err)
		}
		if owned > 0 {
			return model.ErrPrincipalOutOfScope.With(map[string]any{"members": owned})
		}
	}
	if !allow {
		// What it keeps in the organization it keeps as an external member.
		var kept int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM memberships m WHERE m."+col+" = $1 AND "+insideOrganization("$2"), in.Subject.ID, from).Scan(&kept); err != nil { //nolint:gosec // col is chosen from the kind
			return wrapErr(err)
		}
		if in.Subject.Kind != model.SubjectGroup {
			var seats int
			if err := tx.QueryRow(ctx,
				"SELECT count(*) FROM group_members gm JOIN groups g ON g.id = gm.group_id WHERE gm."+col+" = $1 AND g.organization_id = $2",
				in.Subject.ID, from).Scan(&seats); err != nil { //nolint:gosec // col is chosen from the kind
				return wrapErr(err)
			}
			kept += seats
		}
		if kept > 0 {
			return model.ErrExternalMembersNotAllowed.With(ref.Params())
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE "+table+" SET organization_id = NULL WHERE id = $1", in.Subject.ID); err != nil { //nolint:gosec // table is one of three literals
		return wrapErr(err)
	}
	if in.Subject.Kind == string(model.PrincipalUser) {
		if err := insertInstanceMembership(ctx, tx, in.Subject.ID, in.InstanceRole); err != nil {
			return err
		}
	}
	return nil
}

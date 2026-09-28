package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// Memberships attach a principal to a scope: a project, or, with a NULL
// project, the instance itself. Only the instance scope is written here; the
// project scope arrives with project memberships. No role vocabulary lives in
// this package: every role is a string the caller (internal/authz, through
// the service) chose.
//
// A temporary assignment is filtered by its window in every query that reads
// one, never by a job. The cleanup job the design plans is housekeeping for
// long-expired rows; these filters stay as the enforcement, so access never
// depends on it having run.
//
// liveRole is that filter, comparing against the moment bound to at (a
// placeholder such as "$2") rather than the database's own clock, so that one
// request sees one moment wherever it asks.
func liveRole(at string) string {
	return "(NOT mr.is_temporary OR (mr.temporary_access_start_time <= " + at +
		" AND mr.temporary_access_end_time > " + at + "))"
}

// InstanceRole returns the instance role in force for a user at at, or the
// empty string when they hold none. A role a group of theirs carries applies
// to them, so this is their own membership's or that group's, whichever sorts
// first: 'admin' before 'member', so the wider of the two wins.
func (s *Store) InstanceRole(ctx context.Context, userID uuid.UUID, at time.Time) (string, error) {
	var role string
	err := s.pool.QueryRow(ctx,
		"SELECT COALESCE(("+
			"SELECT mr.role FROM memberships m JOIN membership_roles mr ON mr.membership_id = m.id "+
			"WHERE (m.user_id = $1 OR m.group_id IN (SELECT gm.group_id FROM group_members gm WHERE gm.user_id = $1)) "+
			"AND m.project_id IS NULL AND "+liveRole("$2")+" ORDER BY mr.role LIMIT 1), '')",
		userID, at).Scan(&role)
	return role, wrapErr(err)
}

// OwnInstanceRole is the role a user's own instance membership carries, which
// is what an administrator sets and takes away. The last-administrator guard
// asks this rather than InstanceRole: a role handed out by a group can be
// taken away by changing the group, so the administrator the instance is kept
// by has to be somebody who holds it themselves.
func (s *Store) OwnInstanceRole(ctx context.Context, userID uuid.UUID, at time.Time) (string, error) {
	var role string
	err := s.pool.QueryRow(ctx,
		"SELECT COALESCE(("+
			"SELECT mr.role FROM memberships m JOIN membership_roles mr ON mr.membership_id = m.id "+
			"WHERE m.user_id = $1 AND m.project_id IS NULL AND "+liveRole("$2")+" ORDER BY mr.role LIMIT 1), '')",
		userID, at).Scan(&role)
	return role, wrapErr(err)
}

// SetInstanceRole gives a user exactly this instance role, creating the
// membership if they had none and replacing whatever it carried.
func (s *Store) SetInstanceRole(ctx context.Context, userID uuid.UUID, role string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var membershipID uuid.UUID
	err = tx.QueryRow(ctx,
		"INSERT INTO memberships (project_id, user_id) VALUES (NULL, $1) "+
			"ON CONFLICT (project_id, user_id) WHERE user_id IS NOT NULL "+
			"DO UPDATE SET user_id = EXCLUDED.user_id RETURNING id",
		userID).Scan(&membershipID)
	if err != nil {
		return wrapErr(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM membership_roles WHERE membership_id = $1 AND role <> $2", membershipID, role); err != nil {
		return wrapErr(err)
	}
	if _, err := tx.Exec(ctx,
		"INSERT INTO membership_roles (membership_id, role) VALUES ($1, $2) ON CONFLICT (membership_id, role, custom_role_id) DO NOTHING",
		membershipID, role); err != nil {
		return wrapErr(err)
	}
	return wrapErr(tx.Commit(ctx))
}

// SetGroupInstanceRole gives a group exactly this instance role, creating the
// membership if it had none and replacing whatever it carried. An instance
// role on a group applies to the people in it.
func (s *Store) SetGroupInstanceRole(ctx context.Context, groupID uuid.UUID, role string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var membershipID uuid.UUID
	err = tx.QueryRow(ctx,
		"INSERT INTO memberships (project_id, group_id) VALUES (NULL, $1) "+
			"ON CONFLICT (project_id, group_id) WHERE group_id IS NOT NULL "+
			"DO UPDATE SET group_id = EXCLUDED.group_id RETURNING id",
		groupID).Scan(&membershipID)
	if err != nil {
		return wrapErr(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM membership_roles WHERE membership_id = $1 AND role <> $2", membershipID, role); err != nil {
		return wrapErr(err)
	}
	if _, err := tx.Exec(ctx,
		"INSERT INTO membership_roles (membership_id, role) VALUES ($1, $2) ON CONFLICT (membership_id, role, custom_role_id) DO NOTHING",
		membershipID, role); err != nil {
		return wrapErr(err)
	}
	return wrapErr(tx.Commit(ctx))
}

// ClearGroupInstanceRole takes a group's instance role away, membership row
// and all, which is what setting it to none means.
func (s *Store) ClearGroupInstanceRole(ctx context.Context, groupID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM memberships WHERE project_id IS NULL AND group_id = $1", groupID)
	return wrapErr(err)
}

// CountActiveUsersWithInstanceRole counts the active users whose own instance
// membership carries role at at, leaving out the one named by excluding (pass
// uuid.Nil to count them all). It is what the last-administrator guard asks
// before a change that would take a role away.
//
// A role a group hands out is deliberately not counted: it can be taken away
// by changing the group, so the administrator the instance is kept by has to
// be somebody who holds the role themselves.
func (s *Store) CountActiveUsersWithInstanceRole(ctx context.Context, role string, excluding uuid.UUID, at time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM memberships m "+
			"JOIN membership_roles mr ON mr.membership_id = m.id "+
			"JOIN users u ON u.id = m.user_id "+
			"WHERE m.project_id IS NULL AND mr.role = $1 AND u.status = 'active' AND u.id <> $2 AND "+liveRole("$3"),
		role, excluding, at).Scan(&n)
	return n, wrapErr(err)
}

// insertInstanceMembership creates a user's instance membership with one
// role, inside the caller's transaction.
func insertInstanceMembership(ctx context.Context, tx pgx.Tx, userID uuid.UUID, role string) error {
	var membershipID uuid.UUID
	if err := tx.QueryRow(ctx,
		"INSERT INTO memberships (project_id, user_id) VALUES (NULL, $1) RETURNING id", userID).Scan(&membershipID); err != nil {
		return wrapErr(err)
	}
	_, err := tx.Exec(ctx, "INSERT INTO membership_roles (membership_id, role) VALUES ($1, $2)", membershipID, role)
	return wrapErr(err)
}

// A project membership is the same row with a project on it: one principal
// attached to one project, carrying one or more roles. Nothing here knows what
// a role means — the slug is a string chosen by internal/authz through the
// service — and nothing here decides who may write one; that is settled before
// the call.

const membershipColumns = "m.id, m.project_id, m.user_id, m.identity_id, m.group_id, m.created_at"

const membershipRoleColumns = "mr.id, mr.membership_id, mr.role, mr.custom_role_id, cr.slug AS custom_role_slug, " +
	"mr.is_temporary, mr.temporary_mode, " +
	"mr.temporary_range, mr.temporary_access_start_time, mr.temporary_access_end_time, mr.created_at"

// Membership is one attachment of a principal to a project, with the roles it
// carries. Roles holds every assignment on the row, expired ones included: a
// listing shows an expired grant, marked, until somebody removes it, while the
// queries that decide access filter by the window in SQL.
type Membership struct {
	ID uuid.UUID
	// ProjectID is nil for the instance membership, which carries the
	// instance role rather than a project one.
	ProjectID  *uuid.UUID
	UserID     *uuid.UUID
	IdentityID *uuid.UUID
	// GroupID is set when the membership attaches a group rather than one
	// principal; everybody in it holds what the row carries.
	GroupID   *uuid.UUID
	CreatedAt time.Time
	Roles     []MembershipRole
}

// membershipRow is the flat shape pgx scans a membership into; the roles are
// read for the whole page in a second query and filled in afterwards.
type membershipRow struct {
	ID         uuid.UUID
	ProjectID  *uuid.UUID
	UserID     *uuid.UUID
	IdentityID *uuid.UUID
	GroupID    *uuid.UUID
	CreatedAt  time.Time
}

func (r membershipRow) membership() Membership {
	return Membership{
		ID: r.ID, ProjectID: r.ProjectID, UserID: r.UserID, IdentityID: r.IdentityID,
		GroupID: r.GroupID, CreatedAt: r.CreatedAt,
	}
}

// memberships turns a page of scanned rows into memberships.
func memberships(rows []membershipRow) []Membership {
	list := make([]Membership, 0, len(rows))
	for _, r := range rows {
		list = append(list, r.membership())
	}
	return list
}

// Principal is who the membership is for, or the zero principal when it
// attaches a group, which is a set of principals rather than one.
func (m Membership) Principal() model.Principal {
	switch {
	case m.UserID != nil:
		return model.Principal{Type: model.PrincipalUser, ID: *m.UserID}
	case m.IdentityID != nil:
		return model.Principal{Type: model.PrincipalIdentity, ID: *m.IdentityID}
	}
	return model.Principal{}
}

// SubjectGroup is the kind of a membership subject that is a group. A group is
// not a principal — it is a set of them — so it is not a model.PrincipalType.
const SubjectGroup = "group"

// Subject is who a membership is for: one of the three principal columns. It
// is not a model.Principal, because a group can be one.
type Subject struct {
	// Kind is "user", "identity" or SubjectGroup.
	Kind string
	ID   uuid.UUID
}

// PrincipalSubject is a principal as a membership subject.
func PrincipalSubject(p model.Principal) Subject { return Subject{Kind: string(p.Type), ID: p.ID} }

// GroupSubject is a group as a membership subject.
func GroupSubject(id uuid.UUID) Subject { return Subject{Kind: SubjectGroup, ID: id} }

// Subject is who this membership attaches.
func (m Membership) Subject() Subject {
	if m.GroupID != nil {
		return GroupSubject(*m.GroupID)
	}
	return PrincipalSubject(m.Principal())
}

// MembershipRole is one role assignment, with the five temporary fields the
// design names. They are empty on an assignment that does not expire.
type MembershipRole struct {
	ID           uuid.UUID
	MembershipID uuid.UUID
	Role         string
	// CustomRoleID and CustomRoleSlug are the custom role the assignment names,
	// both nil when Role is a built-in slug. The slug is read back beside the
	// id because that is what a client shows and what a rule would name.
	CustomRoleID             *uuid.UUID
	CustomRoleSlug           *string
	IsTemporary              bool
	TemporaryMode            *string
	TemporaryRange           *string
	TemporaryAccessStartTime *time.Time
	TemporaryAccessEndTime   *time.Time
	CreatedAt                time.Time
}

// NewRole is one role assignment to write. Temporary is nil for one that does
// not expire; the window is derived by the service from the range the request
// named, never sent by a client.
type NewRole struct {
	Role string
	// CustomRoleID is the role row this assignment names, set only when Role
	// is the custom marker. The schema keeps the two in step.
	CustomRoleID *uuid.UUID
	Temporary    *TemporaryWindow
}

// MembershipFilter narrows a listing to the kinds of subject asked for. No
// kind at all lists nothing.
type MembershipFilter struct {
	Users      bool
	Identities bool
	Groups     bool
	// Search keeps the memberships whose principal's name contains it,
	// case-insensitively: a person's display, first or last name or email, an
	// identity's name, a group's name or slug. Empty keeps every one.
	Search string
	// Role keeps the memberships that hold this role slug, built-in or
	// custom: on the row itself, expired assignments included as the listing
	// shows them, or, for a person or an identity, through a group of theirs
	// that is a member of the project, live assignments only as viaGroups
	// reports them. A slug nobody holds keeps none. Empty keeps every one.
	Role string
	// At is the moment a group's temporary assignment is judged at.
	At time.Time
}

// principalColumn is the membership column that holds this kind of principal.
// It is chosen from the type here rather than built from anything a request
// carried, so no caller can name a column.
func principalColumn(p model.Principal) (string, bool) {
	switch p.Type {
	case model.PrincipalUser:
		return "m.user_id", true
	case model.PrincipalIdentity:
		return "m.identity_id", true
	}
	return "", false
}

// heldBy is the predicate "this membership is one the principal holds": their
// own, or one held by a group they are in. It is the group_members join that
// makes a caller's rules the union of the two, written as a subquery so that
// resolving where they stand stays one query.
func heldBy(p model.Principal, param string) (string, bool) {
	column, ok := principalColumn(p)
	if !ok {
		return "", false
	}
	member, _ := groupMemberColumn(p)
	return "(" + column + " = " + param +
		" OR m.group_id IN (SELECT gm.group_id FROM group_members gm WHERE " + member + " = " + param + "))", true
}

// Standing is where one principal stands in one project: whether they hold a
// membership at all — their own or through a group — the role slugs in force,
// what each group brings, which is what viaGroups reports, and the grants
// behind them.
type Standing struct {
	// Member is true when there is a membership at all, whatever it carries.
	Member bool
	// Roles are the slugs in force, the union of the direct membership's and
	// every group's, each named once. A custom role is named by its own slug
	// rather than by the marker the assignment stores.
	Roles []string
	// Groups are the groups the access also comes through, in slug order.
	Groups []GroupRoles
	// RoleGrants is one entry per assignment in force, which is where a slug
	// came from and, for a custom role, the document it stands for. The same
	// slug appears twice when it is held both directly and through a group.
	RoleGrants []Grant
	// Privileges are the additional privileges in force on those memberships,
	// the caller's own and their groups' alike, with their documents as the
	// bytes they were stored as. An expired one is not here, because the query
	// that read it filtered by its window.
	Privileges []Grant
}

// Grant is one thing a membership carries in force: a role assignment or an
// additional privilege. No permission vocabulary lives here — a slug is a
// string and a document is bytes.
type Grant struct {
	// Slug is the role's slug, built-in or custom, or the privilege's.
	Slug string
	// GroupSlug is the group whose membership carries it, empty when the
	// principal's own does.
	GroupSlug string
	// Permissions is a custom role's or a privilege's document; nil for a
	// built-in role, which has no row.
	Permissions []byte
	// EndsAt is when a temporary grant runs out, nil when it does not expire.
	EndsAt *time.Time
}

// GroupRoles is one group a principal's access comes through and the roles
// that group's membership carries.
type GroupRoles struct {
	Slug  string
	Roles []string
}

// standingRow is one row of the resolution query: a role of a membership the
// caller holds, the group it came through when it was not their own, the
// document when the role is a custom one, and when the assignment runs out.
type standingRow struct {
	GroupSlug   *string
	Role        *string
	Permissions []byte
	EndsAt      *time.Time
}

// standing folds the rows of one project into a Standing.
func standing(rows []standingRow) Standing {
	out := Standing{Member: len(rows) > 0, Roles: []string{}}
	seen := map[string]bool{}
	byGroup := map[string][]string{}
	for _, r := range rows {
		if r.GroupSlug != nil {
			if _, ok := byGroup[*r.GroupSlug]; !ok {
				byGroup[*r.GroupSlug] = []string{}
			}
		}
		if r.Role == nil {
			continue
		}
		if !seen[*r.Role] {
			seen[*r.Role] = true
			out.Roles = append(out.Roles, *r.Role)
		}
		out.RoleGrants = append(out.RoleGrants, Grant{
			Slug: *r.Role, GroupSlug: deref(r.GroupSlug), Permissions: r.Permissions, EndsAt: r.EndsAt,
		})
		if r.GroupSlug != nil {
			byGroup[*r.GroupSlug] = append(byGroup[*r.GroupSlug], *r.Role)
		}
	}
	for _, slug := range sortedKeys(byGroup) {
		out.Groups = append(out.Groups, GroupRoles{Slug: slug, Roles: byGroup[slug]})
	}
	return out
}

// liveRoleColumns is what every query that reads the roles in force selects:
// the slug a client sees, which is the custom role's own where the assignment
// names one, that role's document, and when the grant runs out. A custom role
// whose row has gone (which ON DELETE RESTRICT prevents) reads as the bare
// marker and grants nothing, rather than as the role it used to be.
const liveRoleColumns = "COALESCE(cr.slug, mr.role) AS role, cr.permissions AS permissions, " +
	"mr.temporary_access_end_time AS ends_at"

// liveRoleSlugColumns is liveRoleColumns for a listing that shows what
// somebody holds and never evaluates it, so the documents are not fetched.
const liveRoleSlugColumns = "COALESCE(cr.slug, mr.role) AS role, NULL::jsonb AS permissions, " +
	"mr.temporary_access_end_time AS ends_at"

// joinCustomRole attaches the custom role an assignment names, if it names one,
// pinned to the project that assignment is in: project is the expression that
// names it, a bound parameter or a column. A role of another project would be a
// row the write path cannot produce, and if one ever existed it would resolve
// to the bare marker, which grants nothing, rather than to that project's rules.
func joinCustomRole(project string) string {
	return " LEFT JOIN project_roles cr ON cr.id = mr.custom_role_id AND cr.project_id = " + project
}

// MembershipCursorKey is the sort key a membership listing pages on. Two
// memberships made in the same instant are ordinary — one request attaches a
// person to several projects — so the id settles the tie.
func MembershipCursorKey(m Membership) string { return timeCursorKey(m.CreatedAt, m.ID) }

// projectStandingRow is one thing a membership the caller holds carries: a
// role assignment, or one additional privilege, or neither for a membership
// whose grants have all expired, with the slug of the group it came through
// when it was not the caller's own. The two halves are one query with one
// shape rather than a join of both tables, which would multiply the roles by
// the privileges; Privilege is what tells them apart.
type projectStandingRow struct {
	standingRow
	Privilege *string
}

// projectStanding folds the rows of the resolution query into a Standing. The
// privileges are taken aside and the rest is the same fold a listing uses: the
// first half of the union emits a row for every membership the caller holds,
// so membership and the groups it came through are answered there, and a
// privilege row only ever adds a grant.
func projectStanding(rows []projectStandingRow) Standing {
	roles := make([]standingRow, 0, len(rows))
	privileges := make([]Grant, 0, len(rows))
	for _, r := range rows {
		if r.Privilege != nil {
			privileges = append(privileges, Grant{
				Slug: *r.Privilege, GroupSlug: deref(r.GroupSlug),
				Permissions: r.Permissions, EndsAt: r.EndsAt,
			})
			continue
		}
		roles = append(roles, r.standingRow)
	}
	out := standing(roles)
	out.Privileges = privileges
	return out
}

// ProjectStanding reports whether a principal holds a membership of one
// project, which roles its assignments carry at at, and the documents of the
// additional privileges on it — everything the permission engine needs to
// resolve them into rules. Holding a membership with no live grant is a member
// who may do nothing, not a stranger: the two answers are different, because a
// stranger is told the project does not exist. The documents come back as the
// bytes they were stored as; what a rule means is internal/authz's.
//
// It is one query over the memberships the caller holds directly and the ones
// held by the groups they are in, so their rules are the union of the two and
// a group that is joined or left takes effect on the next call.
//
// A temporary assignment and a temporary privilege are filtered by their
// windows here, never by a job: the planned cleanup is housekeeping for
// long-expired rows and these filters stay as the enforcement.
func (s *Store) ProjectStanding(ctx context.Context, projectID uuid.UUID, p model.Principal, at time.Time) (Standing, error) {
	held, ok := heldBy(p, "$2")
	if !ok {
		return Standing{}, nil
	}
	// held is the memberships of this project the principal holds: their own
	// and the ones held by the groups they are in, which is the only part of
	// this query a group changes. Both halves below read from it rather than
	// repeating the lookup, and each row carries the slug of the group it
	// came through, or NULL when the membership is the caller's own.
	rows, err := s.pool.Query(ctx,
		"WITH held AS (SELECT m.id AS id, g.slug AS group_slug FROM memberships m "+
			"LEFT JOIN groups g ON g.id = m.group_id "+
			"WHERE m.project_id = $1 AND "+held+") "+
			"SELECT held.group_slug AS group_slug, "+liveRoleColumns+", NULL::text AS privilege FROM held "+
			"LEFT JOIN membership_roles mr ON mr.membership_id = held.id AND "+liveRole("$3")+joinCustomRole("$1")+" "+
			"UNION ALL "+
			"SELECT held.group_slug AS group_slug, NULL::text AS role, ap.permissions AS permissions, "+
			"ap.temporary_access_end_time AS ends_at, ap.slug AS privilege FROM held "+
			"JOIN additional_privileges ap ON ap.membership_id = held.id AND "+livePrivilege("$3"),
		projectID, p.ID, at)
	if err != nil {
		return Standing{}, wrapErr(err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[projectStandingRow])
	if err != nil {
		return Standing{}, wrapErr(err)
	}
	return projectStanding(found), nil
}

// ProjectRolesOf returns where a principal stands at at in each of the
// projects named, for filling a listing in one query rather than one per row.
// A project they are a member of with no live role is in the map with no
// roles, so the map's keys are exactly the projects they belong to, through a
// group or directly.
func (s *Store) ProjectRolesOf(ctx context.Context, p model.Principal, projectIDs []uuid.UUID, at time.Time) (map[uuid.UUID]Standing, error) {
	out := map[uuid.UUID]Standing{}
	held, ok := heldBy(p, "$2")
	if !ok || len(projectIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT m.project_id AS project_id, g.slug AS group_slug, "+liveRoleSlugColumns+" FROM memberships m "+
			"LEFT JOIN groups g ON g.id = m.group_id "+
			"LEFT JOIN membership_roles mr ON mr.membership_id = m.id AND "+liveRole("$3")+joinCustomRole("m.project_id")+" "+
			"WHERE m.project_id = ANY($1) AND "+held,
		projectIDs, p.ID, at)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		ProjectID uuid.UUID
		standingRow
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	byProject := map[uuid.UUID][]standingRow{}
	for _, r := range list {
		byProject[r.ProjectID] = append(byProject[r.ProjectID], r.standingRow)
	}
	for id, rows := range byProject {
		out[id] = standing(rows)
	}
	return out, nil
}

// ProjectGrantsOfPrincipal returns what a principal holds at at across every
// live project, through a group or directly: the roles in force, each named
// once with the document of a custom one, and the additional privileges in
// force, each with its own document. It answers the questions that are about
// a caller rather than about one project, such as whether they may look
// someone up in the directory, and it is one query.
//
// The two are returned apart for the reason authz.Resolution keeps them apart:
// a role slug is looked up among the built-in roles and a privilege's slug is
// not a role slug at all, so a privilege called "admin" must never be read as
// the admin role.
//
// A temporary assignment and a temporary privilege are filtered by their
// windows here, never by a job: the planned cleanup is housekeeping for
// long-expired rows and these filters stay as the enforcement.
func (s *Store) ProjectGrantsOfPrincipal(ctx context.Context, p model.Principal, at time.Time) (roles, privileges []Grant, err error) {
	held, ok := heldBy(p, "$1")
	if !ok {
		return nil, nil, nil
	}
	rows, err := s.pool.Query(ctx,
		"WITH held AS (SELECT m.id AS id, m.project_id AS project_id FROM memberships m "+
			"JOIN projects pr ON pr.id = m.project_id AND pr.deleted_at IS NULL WHERE "+held+") "+
			"SELECT DISTINCT COALESCE(cr.slug, mr.role) AS slug, cr.permissions AS permissions, false AS privilege "+
			"FROM held JOIN membership_roles mr ON mr.membership_id = held.id"+joinCustomRole("held.project_id")+" "+
			"WHERE "+liveRole("$2")+" "+
			"UNION ALL "+
			"SELECT DISTINCT ap.slug AS slug, ap.permissions AS permissions, true AS privilege "+
			"FROM held JOIN additional_privileges ap ON ap.membership_id = held.id "+
			"WHERE "+livePrivilege("$2")+" "+
			"ORDER BY privilege, slug",
		p.ID, at)
	if err != nil {
		return nil, nil, wrapErr(err)
	}
	type row struct {
		Slug        string
		Permissions []byte
		Privilege   bool
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, nil, wrapErr(err)
	}
	roles, privileges = make([]Grant, 0, len(list)), make([]Grant, 0, len(list))
	for _, r := range list {
		g := Grant{Slug: r.Slug, Permissions: r.Permissions}
		if r.Privilege {
			privileges = append(privileges, g)
			continue
		}
		roles = append(roles, g)
	}
	return roles, privileges, nil
}

// ListProjectMemberships returns the memberships of one project, oldest first,
// at most limit rows, resuming after the cursor key and narrowed by the
// filter, and how many memberships the filter selects across every page. The
// roles of the page are read in a second query rather than one per row.
func (s *Store) ListProjectMemberships(ctx context.Context, projectID uuid.UUID, f MembershipFilter, after string, limit int) ([]Membership, int, error) {
	if !f.Users && !f.Identities && !f.Groups {
		return []Membership{}, 0, nil
	}
	kinds := make([]string, 0, 3)
	if f.Users {
		kinds = append(kinds, "m.user_id IS NOT NULL")
	}
	if f.Identities {
		kinds = append(kinds, "m.identity_id IS NOT NULL")
	}
	if f.Groups {
		kinds = append(kinds, "m.group_id IS NOT NULL")
	}
	l := newListing("memberships m LEFT JOIN users u ON u.id = m.user_id LEFT JOIN identities i ON i.id = m.identity_id "+
		"LEFT JOIN groups g ON g.id = m.group_id", projectID)
	l.where("m.project_id = $1", "("+join(kinds, " OR ")+")",
		searchAny(f.Search, &l.args, "u.display_name", "u.first_name", "u.last_name", "u.email", "i.name", "g.name", "g.slug"))
	if f.Role != "" {
		role := l.bind(f.Role)
		// Its own assignments, as the row lists them, and the live ones of
		// every group of the project the principal is in, as viaGroups does.
		l.where("(EXISTS (SELECT 1 FROM membership_roles mr" + joinCustomRole("m.project_id") +
			" WHERE mr.membership_id = m.id AND COALESCE(cr.slug, mr.role) = " + role + ")" +
			" OR EXISTS (SELECT 1 FROM group_members gm JOIN memberships gms ON gms.group_id = gm.group_id AND gms.project_id = m.project_id" +
			" JOIN membership_roles mr ON mr.membership_id = gms.id" + joinCustomRole("gms.project_id") +
			" WHERE (gm.user_id = m.user_id OR gm.identity_id = m.identity_id) AND " + liveRole(l.bind(f.At)) +
			" AND COALESCE(cr.slug, mr.role) = " + role + "))")
	}
	at, id := splitTimeCursor(after)
	raw, total, err := listPage(ctx, s, l, columns(membershipColumns), "m.created_at, m.id",
		afterPair("m.created_at", "m.id", at, id), limit, pgx.RowToStructByName[membershipRow])
	if err != nil {
		return nil, 0, err
	}
	list, err := s.withRoles(ctx, memberships(raw))
	return list, total, err
}

// withRoles fills in the role assignments of a page of memberships.
func (s *Store) withRoles(ctx context.Context, list []Membership) ([]Membership, error) {
	if len(list) == 0 {
		return list, nil
	}
	ids := make([]uuid.UUID, 0, len(list))
	for _, m := range list {
		ids = append(ids, m.ID)
	}
	byMembership, err := s.membershipRoles(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Roles = byMembership[list[i].ID]
	}
	return list, nil
}

// membershipRoles reads the assignments of a page of memberships in one query
// rather than one per row, expired ones included: a listing shows a grant that
// has run out, marked, until somebody removes it.
func (s *Store) membershipRoles(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]MembershipRole, error) {
	byMembership := make(map[uuid.UUID][]MembershipRole, len(ids))
	if len(ids) == 0 {
		return byMembership, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+membershipRoleColumns+" FROM membership_roles mr "+
			"JOIN memberships m ON m.id = mr.membership_id"+joinCustomRole("m.project_id")+
			" WHERE mr.membership_id = ANY($1) ORDER BY mr.role, cr.slug", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	roles, err := pgx.CollectRows(rows, pgx.RowToStructByName[MembershipRole])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, r := range roles {
		byMembership[r.MembershipID] = append(byMembership[r.MembershipID], r)
	}
	return byMembership, nil
}

// ViaGroups returns, for each principal named, the groups they are in that
// hold a membership of this project and the roles those memberships carry at
// at. It is what a membership listing shows beside a person's own roles, in
// one query for the page.
//
// A temporary assignment is filtered by its window here, never by a job: the
// planned cleanup is housekeeping for long-expired rows and this filter stays
// as the enforcement.
func (s *Store) ViaGroups(ctx context.Context, projectID uuid.UUID, users, identities []uuid.UUID, at time.Time) (map[uuid.UUID][]GroupRoles, error) {
	out := map[uuid.UUID][]GroupRoles{}
	if len(users) == 0 && len(identities) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT COALESCE(gm.user_id, gm.identity_id) AS principal_id, g.slug AS group_slug, "+liveRoleSlugColumns+" "+
			"FROM group_members gm "+
			"JOIN groups g ON g.id = gm.group_id "+
			"JOIN memberships m ON m.group_id = gm.group_id AND m.project_id = $1 "+
			"LEFT JOIN membership_roles mr ON mr.membership_id = m.id AND "+liveRole("$4")+joinCustomRole("m.project_id")+" "+
			"WHERE gm.user_id = ANY($2) OR gm.identity_id = ANY($3) "+
			"ORDER BY g.slug, mr.role",
		projectID, users, identities, at)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		PrincipalID uuid.UUID
		standingRow
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	byPrincipal := map[uuid.UUID][]standingRow{}
	for _, r := range list {
		byPrincipal[r.PrincipalID] = append(byPrincipal[r.PrincipalID], r.standingRow)
	}
	for id, rows := range byPrincipal {
		out[id] = standing(rows).Groups
	}
	return out, nil
}

// GetProjectMembership reads one membership of a project by id, with its
// roles. An id from another project is ErrNotFound, as an unknown one is.
func (s *Store) GetProjectMembership(ctx context.Context, projectID, id uuid.UUID) (Membership, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+membershipColumns+" FROM memberships m WHERE m.id = $1 AND m.project_id = $2", id, projectID)
	if err != nil {
		return Membership{}, wrapErr(err)
	}
	raw, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[membershipRow])
	if err != nil {
		return Membership{}, wrapErr(err)
	}
	list, err := s.withRoles(ctx, []Membership{raw.membership()})
	if err != nil {
		return Membership{}, err
	}
	return list[0], nil
}

// CreateProjectMembership attaches a principal to a project with the roles
// given, in one transaction. ErrConflict when they already hold one, which is
// what the unique index per scope and principal settles.
func (s *Store) CreateProjectMembership(ctx context.Context, projectID uuid.UUID, subject Subject, roles []NewRole) (Membership, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Membership{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	id, err := insertProjectMembership(ctx, tx, projectID, subject, roles)
	if err != nil {
		return Membership{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Membership{}, wrapErr(err)
	}
	return s.GetProjectMembership(ctx, projectID, id)
}

// insertProjectMembership writes one membership and its roles inside the
// caller's transaction, so that a project and its first administrator are one
// write.
func insertProjectMembership(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, subject Subject, roles []NewRole) (uuid.UUID, error) {
	var (
		user, identity, group *uuid.UUID
		id                    uuid.UUID
	)
	switch subject.Kind {
	case string(model.PrincipalUser):
		user = &subject.ID
	case string(model.PrincipalIdentity):
		identity = &subject.ID
	case SubjectGroup:
		group = &subject.ID
	default:
		return uuid.Nil, ErrNotFound
	}
	if err := tx.QueryRow(ctx,
		"INSERT INTO memberships (project_id, user_id, identity_id, group_id) VALUES ($1, $2, $3, $4) RETURNING id",
		projectID, user, identity, group).Scan(&id); err != nil {
		return uuid.Nil, wrapErr(err)
	}
	if err := insertMembershipRoles(ctx, tx, id, roles); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// insertMembershipRoles writes the assignments of one membership.
func insertMembershipRoles(ctx context.Context, tx pgx.Tx, membershipID uuid.UUID, roles []NewRole) error {
	for _, r := range roles {
		var (
			mode, rng  *string
			start, end *time.Time
		)
		if r.Temporary != nil {
			mode, rng = &r.Temporary.Mode, &r.Temporary.Range
			start, end = &r.Temporary.Start, &r.Temporary.End
		}
		if _, err := tx.Exec(ctx,
			"INSERT INTO membership_roles (membership_id, role, custom_role_id, is_temporary, temporary_mode, temporary_range, "+
				"temporary_access_start_time, temporary_access_end_time) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)",
			membershipID, r.Role, r.CustomRoleID, r.Temporary != nil, mode, rng, start, end); err != nil {
			return wrapErr(err)
		}
	}
	return nil
}

// ReplaceMembershipRoles makes the membership carry exactly these roles, in
// one transaction: what a PATCH means, since the request sends the set rather
// than a change to it.
func (s *Store) ReplaceMembershipRoles(ctx context.Context, projectID, id uuid.UUID, roles []NewRole) (Membership, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Membership{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var found uuid.UUID
	err = tx.QueryRow(ctx, "SELECT m.id FROM memberships m WHERE m.id = $1 AND m.project_id = $2 FOR UPDATE", id, projectID).Scan(&found)
	if err != nil {
		return Membership{}, wrapErr(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM membership_roles WHERE membership_id = $1", id); err != nil {
		return Membership{}, wrapErr(err)
	}
	if err := insertMembershipRoles(ctx, tx, id, roles); err != nil {
		return Membership{}, err
	}
	// The membership itself is touched so that its updated_at moves with the
	// access it carries, which is what a cache key would key on one day.
	if _, err := tx.Exec(ctx, "UPDATE memberships SET updated_at = now() WHERE id = $1", id); err != nil {
		return Membership{}, wrapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Membership{}, wrapErr(err)
	}
	return s.GetProjectMembership(ctx, projectID, id)
}

// DeleteProjectMembership removes one membership of a project and returns what
// it removed, so the caller can record whose access ended. The roles go with it
// by cascade.
func (s *Store) DeleteProjectMembership(ctx context.Context, projectID, id uuid.UUID) (Membership, error) {
	before, err := s.GetProjectMembership(ctx, projectID, id)
	if err != nil {
		return Membership{}, err
	}
	tag, err := s.pool.Exec(ctx, "DELETE FROM memberships WHERE id = $1 AND project_id = $2", id, projectID)
	if err != nil {
		return Membership{}, wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return Membership{}, ErrNotFound
	}
	return before, nil
}

// FindProjectMembership reads the membership a principal holds of a project,
// which is what leaving and joining need: the id is not in the request.
func (s *Store) FindProjectMembership(ctx context.Context, projectID uuid.UUID, p model.Principal) (Membership, error) {
	column, ok := principalColumn(p)
	if !ok {
		return Membership{}, ErrNotFound
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+membershipColumns+" FROM memberships m WHERE m.project_id = $1 AND "+column+" = $2", projectID, p.ID)
	if err != nil {
		return Membership{}, wrapErr(err)
	}
	raw, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[membershipRow])
	if err != nil {
		return Membership{}, wrapErr(err)
	}
	list, err := s.withRoles(ctx, []Membership{raw.membership()})
	if err != nil {
		return Membership{}, err
	}
	return list[0], nil
}

// ProjectRoleHoldersOf returns, for each of the projects named, the active
// users holding role there through a live, non-temporary assignment, their own
// or one their group carries, for GET /projects?all=true's "admins". A project
// with no such holder is left out of the map rather than mapped to an empty
// list. The group is the one clause this query gains over the direct answer:
// a join on group_members beside m.user_id, which is why the holder is read
// through COALESCE rather than from one column.
//
// Somebody who holds the role both ways is one person, so a repeat is dropped
// as the rows are folded; an identity is not a person to leave a project to
// and never appears, which is what selecting a user column both ways says.
func (s *Store) ProjectRoleHoldersOf(ctx context.Context, projectIDs []uuid.UUID, role string) (map[uuid.UUID][]uuid.UUID, error) {
	out := map[uuid.UUID][]uuid.UUID{}
	if len(projectIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT m.project_id, COALESCE(m.user_id, gm.user_id) AS user_id FROM memberships m "+
			"JOIN membership_roles mr ON mr.membership_id = m.id "+
			"LEFT JOIN group_members gm ON gm.group_id = m.group_id AND gm.user_id IS NOT NULL "+
			"JOIN users u ON u.id = COALESCE(m.user_id, gm.user_id) AND u.status = $3 "+
			"WHERE m.project_id = ANY($1) AND mr.role = $2 AND NOT mr.is_temporary "+
			"ORDER BY m.project_id, m.created_at",
		projectIDs, role, model.UserActive)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		ProjectID uuid.UUID
		UserID    uuid.UUID
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	seen := map[uuid.UUID]map[uuid.UUID]bool{}
	for _, r := range list {
		if seen[r.ProjectID] == nil {
			seen[r.ProjectID] = map[uuid.UUID]bool{}
		}
		if seen[r.ProjectID][r.UserID] {
			continue
		}
		seen[r.ProjectID][r.UserID] = true
		out[r.ProjectID] = append(out[r.ProjectID], r.UserID)
	}
	return out, nil
}

// CountProjectRoleHolders counts the memberships of a project that carry role
// permanently and reach an active person, leaving out the one named by
// excluding. It is the guard that keeps a project administered: a temporary
// grant, an identity and an account that cannot sign in are all people the
// project cannot be left in the hands of.
//
// A group's membership counts only while somebody who can sign in is in it,
// for the same reason: an empty group, or one of machine identities, is nobody
// to leave the project to.
func (s *Store) CountProjectRoleHolders(ctx context.Context, projectID uuid.UUID, role string, excluding uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM memberships m "+
			"JOIN membership_roles mr ON mr.membership_id = m.id "+
			"WHERE m.project_id = $1 AND mr.role = $2 AND NOT mr.is_temporary AND m.id <> $3 AND ("+
			"EXISTS (SELECT 1 FROM users u WHERE u.id = m.user_id AND u.status = $4) OR "+
			"EXISTS (SELECT 1 FROM group_members gm JOIN users u ON u.id = gm.user_id "+
			"WHERE gm.group_id = m.group_id AND u.status = $4))",
		projectID, role, excluding, model.UserActive).Scan(&n)
	return n, wrapErr(err)
}

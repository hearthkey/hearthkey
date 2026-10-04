package store

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// Memberships attach a principal to a scope: a project, an organization, or,
// with neither, the instance itself. Only the instance scope is written here; the
// project scope arrives with project memberships. No role vocabulary lives in
// this package: every role is a string the caller (internal/authz, through
// the service) chose.
//
// A temporary assignment is filtered by its window in every query that reads
// one, never by a job. The planned cleanup job is housekeeping for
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

// instanceScope is the predicate "this membership m is on the instance
// itself": neither a project's nor an organization's. Both scope columns are
// NULL there, and an organization membership has a NULL project too, so asking
// about the project column alone would read an organization role as an
// instance one.
const instanceScope = "m.project_id IS NULL AND m.organization_id IS NULL"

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
			"AND "+instanceScope+" AND "+liveRole("$2")+" ORDER BY mr.role LIMIT 1), '')",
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
			"WHERE m.user_id = $1 AND "+instanceScope+" AND "+liveRole("$2")+" ORDER BY mr.role LIMIT 1), '')",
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

	if err := confine(ctx, tx, InstancePlace(), personSubject(userID)); err != nil {
		return err
	}
	var membershipID uuid.UUID
	err = tx.QueryRow(ctx,
		"INSERT INTO memberships (project_id, user_id) VALUES (NULL, $1) "+
			"ON CONFLICT (project_id, organization_id, user_id) WHERE user_id IS NOT NULL "+
			"DO UPDATE SET user_id = EXCLUDED.user_id RETURNING id",
		userID).Scan(&membershipID)
	if err != nil {
		return wrapErr(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM membership_roles WHERE membership_id = $1 AND role <> $2", membershipID, role); err != nil {
		return wrapErr(err)
	}
	if _, err := tx.Exec(ctx,
		"INSERT INTO membership_roles (membership_id, role) VALUES ($1, $2) ON CONFLICT (membership_id, target, role, custom_role_id) DO NOTHING",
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

	if err := confine(ctx, tx, InstancePlace(), model.GroupSubject(groupID)); err != nil {
		return err
	}
	var membershipID uuid.UUID
	err = tx.QueryRow(ctx,
		"INSERT INTO memberships (project_id, group_id) VALUES (NULL, $1) "+
			"ON CONFLICT (project_id, organization_id, group_id) WHERE group_id IS NOT NULL "+
			"DO UPDATE SET group_id = EXCLUDED.group_id RETURNING id",
		groupID).Scan(&membershipID)
	if err != nil {
		return wrapErr(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM membership_roles WHERE membership_id = $1 AND role <> $2", membershipID, role); err != nil {
		return wrapErr(err)
	}
	if _, err := tx.Exec(ctx,
		"INSERT INTO membership_roles (membership_id, role) VALUES ($1, $2) ON CONFLICT (membership_id, target, role, custom_role_id) DO NOTHING",
		membershipID, role); err != nil {
		return wrapErr(err)
	}
	return wrapErr(tx.Commit(ctx))
}

// ClearGroupInstanceRole takes a group's instance role away, membership row
// and all, which is what setting it to none means.
func (s *Store) ClearGroupInstanceRole(ctx context.Context, groupID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM memberships WHERE project_id IS NULL AND organization_id IS NULL AND group_id = $1", groupID)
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
			"WHERE "+instanceScope+" AND mr.role = $1 AND u.status = 'active' AND u.id <> $2 AND "+liveRole("$3"),
		role, excluding, at).Scan(&n)
	return n, wrapErr(err)
}

// personSubject names a user as the subject of a write.
func personSubject(id uuid.UUID) model.Subject {
	return model.PrincipalSubject(model.Principal{Type: model.PrincipalUser, ID: id})
}

// insertInstanceMembership creates a user's instance membership with one
// role, inside the caller's transaction.
func insertInstanceMembership(ctx context.Context, tx pgx.Tx, userID uuid.UUID, role string) error {
	if err := confine(ctx, tx, InstancePlace(), personSubject(userID)); err != nil {
		return err
	}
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

const membershipColumns = "m.id, m.project_id, m.organization_id, m.user_id, m.identity_id, m.group_id, m.created_at"

const membershipRoleColumns = "mr.id, mr.membership_id, mr.target, mr.role, mr.custom_role_id, cr.slug AS custom_role_slug, " +
	"mr.is_temporary, mr.temporary_mode, " +
	"mr.temporary_range, mr.temporary_access_start_time, mr.temporary_access_end_time, mr.created_at"

// membershipRoleRow is the flat shape pgx scans a role assignment into: the
// five temporary columns as they are stored, which assignment folds into one
// window.
type membershipRoleRow struct {
	ID                       uuid.UUID
	MembershipID             uuid.UUID
	Target                   string
	Role                     string
	CustomRoleID             *uuid.UUID
	CustomRoleSlug           *string
	IsTemporary              bool
	TemporaryMode            *string
	TemporaryRange           *string
	TemporaryAccessStartTime *time.Time
	TemporaryAccessEndTime   *time.Time
	CreatedAt                time.Time
}

func (r membershipRoleRow) assignment() model.RoleAssignment {
	return model.RoleAssignment{
		ID: r.ID, MembershipID: r.MembershipID, Target: r.Target, Role: r.Role,
		CustomRoleID: r.CustomRoleID, CustomRoleSlug: r.CustomRoleSlug,
		Temporary: temporaryWindow(r.IsTemporary, r.TemporaryMode, r.TemporaryRange,
			r.TemporaryAccessStartTime, r.TemporaryAccessEndTime),
		CreatedAt: r.CreatedAt,
	}
}

// membershipRow is the flat shape pgx scans a membership into; the roles are
// read for the whole page in a second query and filled in afterwards.
type membershipRow struct {
	ID             uuid.UUID
	ProjectID      *uuid.UUID
	OrganizationID *uuid.UUID
	UserID         *uuid.UUID
	IdentityID     *uuid.UUID
	GroupID        *uuid.UUID
	CreatedAt      time.Time
}

func (r membershipRow) membership() model.Membership {
	return model.Membership{
		ID: r.ID, ProjectID: r.ProjectID, OrganizationID: r.OrganizationID, UserID: r.UserID, IdentityID: r.IdentityID,
		GroupID: r.GroupID, CreatedAt: r.CreatedAt,
	}
}

// NewRole is one role assignment to write. Temporary is nil for one that does
// not expire; the window is derived by the service from the range the request
// named, never sent by a client.
type NewRole struct {
	// Target is model.TargetScope, which the empty string also means, or
	// model.TargetProjects for a project role an organization membership
	// applies in every project the organization owns.
	Target string
	Role   string
	// CustomRoleID is the role row this assignment names, set only when Role
	// is the custom marker. The schema keeps the two in step, and the store
	// checks that the row belongs where the membership can use it.
	CustomRoleID *uuid.UUID
	Temporary    *model.TemporaryWindow
}

// target is the assignment's target, the empty string read as the scope.
func (r NewRole) target() string {
	if r.Target == "" {
		return model.TargetScope
	}
	return r.Target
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
	// External, on an organization's listing, keeps the memberships held by
	// an instance-level principal (true) or by the organization's own
	// (false); nil keeps both.
	External *bool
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

// Where one principal stands in one project is answered in the permission
// engine's own shape, authz.Standing: this package reads the rows and folds
// them into it once, so no second copy of the shape lives here or in the
// service between. The engine imports none of this, so the dependency runs
// one way. What a rule means stays internal/authz's; the fold only decodes
// each document it hands over, which is the one thing a stored grant is.

// standingRow is one row of the resolution query: a role of a membership the
// caller holds, the group it came through when it was not their own, the
// document when the role is a custom one, and when the assignment runs out.
type standingRow struct {
	GroupSlug *string
	// OrganizationSlug is the organization whose membership carried the
	// grant into a project, NULL when the project's own membership did.
	OrganizationSlug *string
	// CustomRoleID is the custom role's row, NULL for a built-in role and for
	// a custom role that does not belong where it is held, which then grants
	// nothing.
	CustomRoleID *uuid.UUID
	Role         *string
	Permissions  []byte
	EndsAt       *time.Time
}

// standing folds the rows of one project into an authz.Standing. A document
// is stored whole and read whole; it was validated on the way in, so one that
// will not decode is a broken row rather than a refusal to report to the
// caller.
func standing(rows []standingRow) (authz.Standing, error) {
	out := authz.Standing{Member: len(rows) > 0, Roles: []authz.RoleSlug{}}
	seen := map[string]bool{}
	type via struct{ group, organization string }
	byGroup := map[via][]authz.RoleSlug{}
	for _, r := range rows {
		key := via{deref(r.GroupSlug), deref(r.OrganizationSlug)}
		if r.GroupSlug != nil {
			if _, ok := byGroup[key]; !ok {
				byGroup[key] = []authz.RoleSlug{}
			}
		}
		if r.Role == nil {
			continue
		}
		if !seen[*r.Role] {
			seen[*r.Role] = true
			out.Roles = append(out.Roles, authz.RoleSlug(*r.Role))
		}
		g, err := grant(*r.Role, key.group, r.Permissions, r.EndsAt)
		if err != nil {
			return authz.Standing{}, err
		}
		g.Organization, g.CustomRoleID = key.organization, r.CustomRoleID
		out.RoleGrants = append(out.RoleGrants, g)
		if r.GroupSlug != nil {
			byGroup[key] = append(byGroup[key], authz.RoleSlug(*r.Role))
		}
	}
	keys := make([]via, 0, len(byGroup))
	for k := range byGroup {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b via) int {
		if c := strings.Compare(a.group, b.group); c != 0 {
			return c
		}
		return strings.Compare(a.organization, b.organization)
	})
	for _, k := range keys {
		out.Groups = append(out.Groups, authz.GroupRoles{Slug: k.group, Organization: k.organization, Roles: byGroup[k]})
	}
	return out, nil
}

// grant is one stored role assignment or privilege as the permission engine
// reads it, its document decoded. A built-in role has no document.
func grant(slug, group string, permissions []byte, endsAt *time.Time) (authz.Grant, error) {
	out := authz.Grant{Slug: authz.RoleSlug(slug), Group: group, EndsAt: endsAt}
	if permissions == nil {
		return out, nil
	}
	if err := json.Unmarshal(permissions, &out.Permissions); err != nil {
		return authz.Grant{}, fmt.Errorf("read permissions: %w", err)
	}
	return out, nil
}

// liveRoleColumns is what every query that reads the roles in force selects:
// the slug a client sees, which is the custom role's own where the assignment
// names one, that role's row and document, and when the grant runs out. A
// custom role whose row does not join — gone, which ON DELETE RESTRICT
// prevents, or no longer belonging where the assignment is held — reads as
// the bare marker and grants nothing, rather than as the role it used to be.
const liveRoleColumns = "cr.id AS custom_role_id, COALESCE(cr.slug, mr.role) AS role, cr.permissions AS permissions, " +
	"mr.temporary_access_end_time AS ends_at"

// liveRoleSlugColumns is liveRoleColumns for a listing that shows what
// somebody holds and never evaluates it, so the documents are not fetched.
const liveRoleSlugColumns = "cr.id AS custom_role_id, COALESCE(cr.slug, mr.role) AS role, NULL::jsonb AS permissions, " +
	"mr.temporary_access_end_time AS ends_at"

// projectOrganization is the organization that owns the project named by the
// expression project, NULL for an instance-level one and while that
// organization is deleted: what a project inherits from.
func projectOrganization(project string) string {
	return "(SELECT rp.organization_id FROM projects rp JOIN organizations ro ON ro.id = rp.organization_id " +
		"AND ro.deleted_at IS NULL WHERE rp.id = " + project + ")"
}

// joinCustomRole attaches the custom role an assignment names, if it names one,
// pinned to where an assignment in the project named by project (a bound
// parameter or a column) may use one: that project's own roles and its
// organization's. A role from anywhere else would be a row the write path
// refuses to produce, and if one ever existed — a project that has since left
// its organization — it resolves to the bare marker, which grants nothing,
// rather than to rules that no longer belong there.
func joinCustomRole(project string) string {
	return " LEFT JOIN project_roles cr ON cr.id = mr.custom_role_id AND (cr.project_id = " + project +
		" OR cr.organization_id = " + projectOrganization(project) + ")"
}

// joinMembershipCustomRole is joinCustomRole for a membership m of any scope:
// a project membership may use its project's roles and its organization's,
// and an organization membership the organization's own.
const joinMembershipCustomRole = " LEFT JOIN project_roles cr ON cr.id = mr.custom_role_id AND (cr.project_id = m.project_id" +
	" OR cr.organization_id = COALESCE(m.organization_id, (SELECT cp.organization_id FROM projects cp WHERE cp.id = m.project_id)))"

// reachesProject is the predicate "membership m reaches the project named by
// project": the project's own membership, or a membership of the live
// organization that owns it. Of the second kind only the project roles and
// project privileges count, which is what heldTarget selects; whether one
// carries any is reachesWith's.
func reachesProject(project string) string {
	return "(m.project_id = " + project + " OR m.organization_id = " + projectOrganization(project) + ")"
}

// heldTarget is the target of the grants on membership m that apply in a
// project it reaches: everything on the project's own membership, and the
// project roles and privileges of an organization's.
const heldTarget = "(CASE WHEN m.project_id IS NULL THEN '" + model.TargetProjects + "' ELSE '" + model.TargetScope + "' END)"

// carriesIntoProjects is the predicate "membership m, which reaches a project,
// makes its holder a member there at at": a project's own membership always
// does, whatever it carries; an organization's only while it carries a live
// project role or project privilege, because an organization role alone makes
// nobody a member of a project.
func carriesIntoProjects(at string) string {
	return "(m.project_id IS NOT NULL" +
		" OR EXISTS (SELECT 1 FROM membership_roles mr WHERE mr.membership_id = m.id AND mr.target = '" + model.TargetProjects +
		"' AND " + liveRole(at) + ")" +
		" OR EXISTS (SELECT 1 FROM additional_privileges ap WHERE ap.membership_id = m.id AND ap.target = '" + model.TargetProjects +
		"' AND " + livePrivilege(at) + "))"
}

// MembershipCursorKey is the sort key a membership listing pages on. Two
// memberships made in the same instant are ordinary — one request attaches a
// person to several projects — so the id settles the tie.
//
// A project's listing holds its own memberships first and then the ones its
// organization's memberships reach it with, so the key leads with which of the
// two the row is.
func MembershipCursorKey(m model.Membership) string {
	part := "0"
	if m.ProjectID == nil {
		part = "1"
	}
	return part + "\x1f" + timeCursorKey(m.CreatedAt, m.ID)
}

// splitMembershipCursor reads a key made by MembershipCursorKey. Anything else
// resumes at the start, as every made-up cursor does.
func splitMembershipCursor(after string) (bool, time.Time, uuid.UUID) {
	part, rest, _ := strings.Cut(after, "\x1f")
	at, id := splitTimeCursor(rest)
	return part == "1", at, id
}

// membershipOrder is the order a membership listing pages in: a project's own
// first, then what reaches it through its organization, each oldest first.
const membershipOrder = "m.project_id IS NULL, m.created_at, m.id"

// projectStandingRow is one thing a membership the caller holds carries: a
// role assignment, or one additional privilege, or neither for a membership
// whose grants have all expired, with the slug of the group it came through
// when it was not the caller's own. The two halves are one query with one
// shape rather than a join of both tables, which would multiply the roles by
// the privileges; Privilege is what tells them apart.
type projectStandingRow struct {
	standingRow
	Privilege *string
	// Guardrail is the slug of a guardrail the project's organization binds
	// the principal with, NULL on every other row. A guardrail row is not a
	// membership, so it never makes anybody a member.
	Guardrail *string
}

// projectStanding folds the rows of the resolution query into an
// authz.Standing. The privileges are taken aside and the rest is the same fold
// a listing uses: the first half of the union emits a row for every membership
// the caller holds, so membership and the groups it came through are answered
// there, and a privilege row only ever adds a grant.
func projectStanding(rows []projectStandingRow) (authz.Standing, error) {
	roles := make([]standingRow, 0, len(rows))
	var privileges, guardrails []authz.Grant
	held := 0
	for _, r := range rows {
		if r.Guardrail != nil {
			g, err := grant(*r.Guardrail, "", r.Permissions, nil)
			if err != nil {
				return authz.Standing{}, err
			}
			g.Organization = deref(r.OrganizationSlug)
			guardrails = append(guardrails, g)
			continue
		}
		held++
		if r.Privilege != nil {
			g, err := grant(*r.Privilege, deref(r.GroupSlug), r.Permissions, r.EndsAt)
			if err != nil {
				return authz.Standing{}, err
			}
			g.Organization = deref(r.OrganizationSlug)
			privileges = append(privileges, g)
			continue
		}
		roles = append(roles, r.standingRow)
	}
	out, err := standing(roles)
	if err != nil {
		return authz.Standing{}, err
	}
	// An organization membership that reaches the project with privileges
	// alone emits no role row, and is a member all the same.
	out.Member = held > 0
	out.Privileges = privileges
	// A guardrail binds whoever acts in the project; somebody who is not a
	// member there is told nothing about it, and gets nothing from it.
	if out.Member {
		slices.SortFunc(guardrails, func(a, b authz.Grant) int { return strings.Compare(string(a.Slug), string(b.Slug)) })
		out.Guardrails = guardrails
	}
	return out, nil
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
// a group that is joined or left takes effect on the next call. The same query
// reads the guardrails the project's organization binds this principal's kind
// with, so a guardrail written or removed also lands on the next call.
//
// A temporary assignment and a temporary privilege are filtered by their
// windows here, never by a job: the planned cleanup is housekeeping for
// long-expired rows and these filters stay as the enforcement.
func (s *Store) ProjectStanding(ctx context.Context, projectID uuid.UUID, p model.Principal, at time.Time) (authz.Standing, error) {
	held, ok := heldBy(p, "$2")
	if !ok {
		return authz.Standing{}, nil
	}
	// held is the memberships that reach this project and that the principal
	// holds: the project's own and its organization's, their own and the ones
	// held by the groups they are in, which is the only part of this query a
	// group or an organization changes. Both halves below read from it rather
	// than repeating the lookup; each row carries the slug of the group it came
	// through and of the organization whose membership it is, NULL for the
	// caller's own and for the project's own, and the target whose grants
	// apply here. An organization's membership with no live project grant
	// emits nothing, which is what keeps an organization role alone from
	// making anybody a member.
	rows, err := s.pool.Query(ctx,
		"WITH held AS (SELECT m.id AS id, g.slug AS group_slug, o.slug AS organization_slug, "+heldTarget+" AS target "+
			"FROM memberships m LEFT JOIN groups g ON g.id = m.group_id LEFT JOIN organizations o ON o.id = m.organization_id "+
			"WHERE "+reachesProject("$1")+" AND "+held+") "+
			"SELECT held.group_slug AS group_slug, held.organization_slug AS organization_slug, "+liveRoleColumns+
			", NULL::text AS privilege, NULL::text AS guardrail FROM held "+
			"LEFT JOIN membership_roles mr ON mr.membership_id = held.id AND mr.target = held.target AND "+liveRole("$3")+joinCustomRole("$1")+" "+
			"WHERE held.organization_slug IS NULL OR mr.id IS NOT NULL "+
			"UNION ALL "+
			"SELECT held.group_slug AS group_slug, held.organization_slug AS organization_slug, NULL::uuid AS custom_role_id, "+
			"NULL::text AS role, ap.permissions AS permissions, ap.temporary_access_end_time AS ends_at, ap.slug AS privilege, "+
			"NULL::text AS guardrail FROM held "+
			"JOIN additional_privileges ap ON ap.membership_id = held.id AND ap.target = held.target AND "+livePrivilege("$3")+" "+
			"UNION ALL "+
			"SELECT NULL::text AS group_slug, gro.slug AS organization_slug, NULL::uuid AS custom_role_id, NULL::text AS role, "+
			"gr.permissions AS permissions, NULL::timestamptz AS ends_at, NULL::text AS privilege, gr.slug AS guardrail "+
			"FROM organization_guardrails gr JOIN organizations gro ON gro.id = gr.organization_id "+
			"WHERE "+guardrailsBinding("$1", "$4")+" AND EXISTS (SELECT 1 FROM held)",
		projectID, p.ID, at, string(model.GuardrailAppliesToPrincipal(p.Type)))
	if err != nil {
		return authz.Standing{}, wrapErr(err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[projectStandingRow])
	if err != nil {
		return authz.Standing{}, wrapErr(err)
	}
	return projectStanding(found)
}

// ProjectRolesOf returns where a principal stands at at in each of the
// projects named, for filling a listing in one query rather than one per row.
// A project they are a member of with no live role is in the map with no
// roles, so the map's keys are exactly the projects they belong to, through a
// group or directly.
func (s *Store) ProjectRolesOf(ctx context.Context, p model.Principal, projectIDs []uuid.UUID, at time.Time) (map[uuid.UUID]authz.Standing, error) {
	out := map[uuid.UUID]authz.Standing{}
	held, ok := heldBy(p, "$2")
	if !ok || len(projectIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT pp.id AS project_id, g.slug AS group_slug, o.slug AS organization_slug, "+liveRoleSlugColumns+" "+
			"FROM unnest($1::uuid[]) AS pp(id) "+
			"JOIN memberships m ON "+reachesProject("pp.id")+" AND "+held+" AND "+carriesIntoProjects("$3")+" "+
			"LEFT JOIN groups g ON g.id = m.group_id LEFT JOIN organizations o ON o.id = m.organization_id "+
			"LEFT JOIN membership_roles mr ON mr.membership_id = m.id AND mr.target = "+heldTarget+" AND "+liveRole("$3")+joinCustomRole("pp.id"),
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
		if out[id], err = standing(rows); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// HoldsInSomeProject reports whether there is at least one live project where
// a principal's whole rule list at at — every role and additional privilege
// they hold there, directly, through a group or through the project's
// organization, and that organization's guardrails for their kind — allows
// action on subject with no resource named. It answers the questions that are
// about a caller rather than about one project, such as whether they may look
// someone up in the directory, and it is one query: the verdict is a predicate
// here, per project, never a fold in Go across projects, so a forbid in one
// project (a guardrail above all) closes that project and nothing else, and an
// allow in one project is never cancelled by a forbid somewhere else.
//
// builtIn is the built-in project roles' documents by slug, which the caller
// takes from internal/authz: this package spells no role, and a role
// assignment naming none of them and no custom role that belongs where it is
// held grants nothing, as in authz.Resolve. The rule test is the evaluator's
// for a question with no resource (authz.Allowed with a nil resource): the
// subject is equal, the action is the one string or among the list, and the
// rule carries no condition, because a condition never holds for a resource
// that names nothing; then at least one allow and no forbid. The Go/SQL
// agreement test in this package runs a table of documents through both.
//
// A temporary assignment and a temporary privilege are filtered by their
// windows here, never by a job: the planned cleanup is housekeeping for
// long-expired rows and these filters stay as the enforcement.
func (s *Store) HoldsInSomeProject(ctx context.Context, p model.Principal, builtIn map[authz.RoleSlug]authz.Document, subject authz.Subject, action authz.Action, at time.Time) (bool, error) {
	held, ok := heldBy(p, "$1")
	if !ok {
		return false, nil
	}
	documents, err := json.Marshal(builtIn)
	if err != nil {
		return false, fmt.Errorf("built-in roles: %w", err)
	}
	// reached is the live projects the principal is a member of, as
	// ProjectStanding answers Member: a project's own membership, or an
	// organization's that carries a live project grant there. documents is
	// every document in force in each, guardrails included, and verdicts the
	// rules among them that speak to the question. The project is hp, never
	// rp, which is projectOrganization's own alias.
	var allowed bool
	err = s.pool.QueryRow(ctx,
		"WITH reached AS (SELECT p.id FROM projects p WHERE p.deleted_at IS NULL "+
			"AND (p.id IN (SELECT m.project_id FROM memberships m WHERE "+held+") "+
			"OR p.organization_id IN (SELECT m.organization_id FROM memberships m WHERE m.project_id IS NULL AND "+held+")) "+
			"AND EXISTS (SELECT 1 FROM memberships m WHERE "+reachesProject("p.id")+" AND "+held+" AND "+carriesIntoProjects("$2")+")), "+
			"documents AS ("+
			"SELECT hp.id AS project_id, CASE WHEN mr.custom_role_id IS NULL THEN $3::jsonb -> mr.role ELSE cr.permissions END AS doc "+
			"FROM reached hp JOIN memberships m ON "+reachesProject("hp.id")+" AND "+held+" "+
			"JOIN membership_roles mr ON mr.membership_id = m.id AND mr.target = "+heldTarget+" AND "+liveRole("$2")+joinCustomRole("hp.id")+" "+
			"UNION ALL "+
			"SELECT hp.id AS project_id, ap.permissions AS doc "+
			"FROM reached hp JOIN memberships m ON "+reachesProject("hp.id")+" AND "+held+" "+
			"JOIN additional_privileges ap ON ap.membership_id = m.id AND ap.target = "+heldTarget+" AND "+livePrivilege("$2")+" "+
			"UNION ALL "+
			"SELECT hp.id AS project_id, gr.permissions AS doc FROM reached hp "+
			"JOIN organization_guardrails gr ON "+guardrailsBinding("hp.id", "$6")+"), "+
			"verdicts AS (SELECT d.project_id, COALESCE((r.rule->>'inverted')::boolean, false) AS forbids FROM documents d "+
			"CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(d.doc) = 'array' THEN d.doc ELSE '[]'::jsonb END) AS r(rule) "+
			"WHERE "+ruleSpeaksTo("r.rule", "$4", "$5")+") "+
			"SELECT EXISTS (SELECT 1 FROM verdicts GROUP BY project_id HAVING bool_or(NOT forbids) AND NOT bool_or(forbids))",
		p.ID, at, documents, string(subject), string(action), string(model.GuardrailAppliesToPrincipal(p.Type))).Scan(&allowed)
	if err != nil {
		return false, wrapErr(err)
	}
	return allowed, nil
}

// ruleSpeaksTo is the predicate "the stored rule (a jsonb object) applies to
// action on subject for a question that names no resource": the evaluator's
// applies with a nil resource. The action is one string or a list of them,
// as CASL allows both; conditions absent, null or empty hold for every
// resource, and any condition at all holds for none when nothing is named.
func ruleSpeaksTo(rule, subject, action string) string {
	return "(jsonb_typeof(" + rule + ") = 'object' AND " + rule + "->>'subject' = " + subject +
		" AND (CASE jsonb_typeof(" + rule + "->'action') WHEN 'string' THEN " + rule + "->>'action' = " + action +
		" WHEN 'array' THEN " + rule + "->'action' @> jsonb_build_array(" + action + "::text) ELSE false END)" +
		" AND (" + rule + "->'conditions' IS NULL OR " + rule + "->'conditions' IN ('null'::jsonb, '{}'::jsonb)))"
}

// ListProjectMemberships returns the memberships of one project, one page of
// them narrowed by the filter, and how many memberships the filter selects
// across every page: the project's own first, oldest first, then the
// memberships of its organization that reach it — the ones carrying a project
// role or a project privilege, expired ones included as a listing shows them —
// oldest first. The second kind are the organization's rows, OrganizationID set
// and ProjectID nil. The roles of the page are read in a second query rather
// than one per row.
func (s *Store) ListProjectMemberships(ctx context.Context, projectID uuid.UUID, f MembershipFilter, page PageQuery) (Paged[model.Membership], error) {
	if !f.Users && !f.Identities && !f.Groups {
		return Paged[model.Membership]{Rows: []model.Membership{}}, nil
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
	l.where(reachesProject("$1"), "(m.project_id IS NOT NULL OR "+carriesAnyIntoProjects+")", "("+join(kinds, " OR ")+")",
		searchAny(f.Search, &l.args, "u.display_name", "u.first_name", "u.last_name", "u.email", "i.name", "g.name", "g.slug"))
	if f.Role != "" {
		role := l.bind(f.Role)
		// Its own assignments that apply here, as the row lists them, and the
		// live ones of every group the principal is in that reaches the
		// project, as viaGroups does.
		l.where("(EXISTS (SELECT 1 FROM membership_roles mr" + joinMembershipCustomRole +
			" WHERE mr.membership_id = m.id AND mr.target = " + heldTarget + " AND COALESCE(cr.slug, mr.role) = " + role + ")" +
			" OR EXISTS (SELECT 1 FROM group_members gm JOIN memberships gms ON gms.group_id = gm.group_id" +
			" AND (gms.project_id = $1 OR gms.organization_id = " + projectOrganization("$1") + ")" +
			" JOIN membership_roles mr ON mr.membership_id = gms.id AND mr.target = (CASE WHEN gms.project_id IS NULL THEN '" +
			model.TargetProjects + "' ELSE '" + model.TargetScope + "' END)" + joinCustomRole("$1") +
			" WHERE (gm.user_id = m.user_id OR gm.identity_id = m.identity_id) AND " + liveRole(l.bind(f.At)) +
			" AND COALESCE(cr.slug, mr.role) = " + role + "))")
	}
	inherited, at, id := splitMembershipCursor(page.After)
	raw, err := listPage(ctx, s, l, columns(membershipColumns), membershipOrder,
		afterTuple([]string{"m.project_id IS NULL", "m.created_at", "m.id"}, []any{inherited, at, id}), page,
		pgx.RowToStructByName[membershipRow])
	if err != nil {
		return Paged[model.Membership]{}, err
	}
	// Before is only ever a sort key, so it goes without its roles.
	list := mapPaged(raw, membershipRow.membership)
	list.Rows, err = s.withRoles(ctx, list.Rows)
	return list, err
}

// carriesAnyIntoProjects is the predicate "organization membership m carries a
// project role or a project privilege", expired ones included: which of an
// organization's memberships a project's listing shows, marked, as it shows an
// expired assignment until somebody removes it.
const carriesAnyIntoProjects = "(EXISTS (SELECT 1 FROM membership_roles xr WHERE xr.membership_id = m.id AND xr.target = '" +
	model.TargetProjects + "') OR EXISTS (SELECT 1 FROM additional_privileges xp WHERE xp.membership_id = m.id AND xp.target = '" +
	model.TargetProjects + "'))"

// GetInheritedMembership reads one membership of the organization that owns a
// project, by id, when it reaches that project — it carries a project role or a
// project privilege — with its roles: the row a project's listing shows as
// inherited. Anything else is ErrNotFound.
func (s *Store) GetInheritedMembership(ctx context.Context, projectID, id uuid.UUID) (model.Membership, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+membershipColumns+" FROM memberships m WHERE m.id = $1 AND m.organization_id = "+projectOrganization("$2")+
			" AND "+carriesAnyIntoProjects, id, projectID)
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

// withRoles fills in the role assignments of a page of memberships.
func (s *Store) withRoles(ctx context.Context, list []model.Membership) ([]model.Membership, error) {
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
func (s *Store) membershipRoles(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]model.RoleAssignment, error) {
	byMembership := make(map[uuid.UUID][]model.RoleAssignment, len(ids))
	if len(ids) == 0 {
		return byMembership, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+membershipRoleColumns+" FROM membership_roles mr "+
			"JOIN memberships m ON m.id = mr.membership_id"+joinMembershipCustomRole+
			" WHERE mr.membership_id = ANY($1) ORDER BY mr.target DESC, mr.role, cr.slug", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	roles, err := pgx.CollectRows(rows, pgx.RowToStructByName[membershipRoleRow])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, r := range roles {
		byMembership[r.MembershipID] = append(byMembership[r.MembershipID], r.assignment())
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
func (s *Store) ViaGroups(ctx context.Context, projectID uuid.UUID, users, identities []uuid.UUID, at time.Time) (map[uuid.UUID][]authz.GroupRoles, error) {
	out := map[uuid.UUID][]authz.GroupRoles{}
	if len(users) == 0 && len(identities) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT COALESCE(gm.user_id, gm.identity_id) AS principal_id, g.slug AS group_slug, o.slug AS organization_slug, "+
			liveRoleSlugColumns+" "+
			"FROM group_members gm "+
			"JOIN groups g ON g.id = gm.group_id "+
			"JOIN memberships m ON m.group_id = gm.group_id AND "+reachesProject("$1")+" AND "+carriesIntoProjects("$4")+" "+
			"LEFT JOIN organizations o ON o.id = m.organization_id "+
			"LEFT JOIN membership_roles mr ON mr.membership_id = m.id AND mr.target = "+heldTarget+" AND "+liveRole("$4")+joinCustomRole("$1")+" "+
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
		folded, err := standing(rows)
		if err != nil {
			return nil, err
		}
		out[id] = folded.Groups
	}
	return out, nil
}

// GetProjectMembership reads one membership of a project by id, with its
// roles. An id from another project is ErrNotFound, as an unknown one is.
func (s *Store) GetProjectMembership(ctx context.Context, projectID, id uuid.UUID) (model.Membership, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+membershipColumns+" FROM memberships m WHERE m.id = $1 AND m.project_id = $2", id, projectID)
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

// CreateProjectMembership attaches a principal to a project with the roles
// given, in one transaction. ErrConflict when they already hold one, which is
// what the unique index per scope and principal settles.
func (s *Store) CreateProjectMembership(ctx context.Context, projectID uuid.UUID, subject model.Subject, roles []NewRole) (model.Membership, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Membership{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	id, err := insertProjectMembership(ctx, tx, projectID, subject, roles)
	if err != nil {
		return model.Membership{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Membership{}, wrapErr(err)
	}
	return s.GetProjectMembership(ctx, projectID, id)
}

// insertProjectMembership writes one membership and its roles inside the
// caller's transaction, so that a project and its first administrator are one
// write.
func insertProjectMembership(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, subject model.Subject, roles []NewRole) (uuid.UUID, error) {
	var (
		user, identity, group *uuid.UUID
		id                    uuid.UUID
	)
	switch subject.Kind {
	case string(model.PrincipalUser):
		user = &subject.ID
	case string(model.PrincipalIdentity):
		identity = &subject.ID
	case model.SubjectGroup:
		group = &subject.ID
	default:
		return uuid.Nil, ErrNotFound
	}
	if err := confine(ctx, tx, ProjectPlace(projectID), subject); err != nil {
		return uuid.Nil, err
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

// insertMembershipRoles writes the assignments of one membership, after
// checking that each belongs on it.
func insertMembershipRoles(ctx context.Context, tx pgx.Tx, membershipID uuid.UUID, roles []NewRole) error {
	if err := checkRoles(ctx, tx, membershipID, roles); err != nil {
		return err
	}
	for _, r := range roles {
		mode, rng, start, end := windowColumns(r.Temporary)
		if _, err := tx.Exec(ctx,
			"INSERT INTO membership_roles (membership_id, target, role, custom_role_id, is_temporary, temporary_mode, temporary_range, "+
				"temporary_access_start_time, temporary_access_end_time) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)",
			membershipID, r.target(), r.Role, r.CustomRoleID, r.Temporary != nil, mode, rng, start, end); err != nil {
			return wrapErr(err)
		}
	}
	return nil
}

// membershipScope reads where a membership attaches, inside the caller's
// transaction: its project, its organization, or neither for the instance.
func membershipScope(ctx context.Context, q rowQuerier, membershipID uuid.UUID) (project, organization *uuid.UUID, err error) {
	err = q.QueryRow(ctx, "SELECT project_id, organization_id FROM memberships WHERE id = $1", membershipID).Scan(&project, &organization)
	return project, organization, wrapErr(err)
}

// checkTarget refuses a grant for the projects of an organization on anything
// but an organization's membership, which is the only kind that has projects
// to apply it in.
func checkTarget(target string, organization *uuid.UUID) error {
	switch {
	case target == model.TargetScope:
		return nil
	case target == model.TargetProjects && organization != nil:
		return nil
	}
	return ErrTargetInvalid
}

// checkRoles is what the store holds every assignment to, whatever the service
// above decided: a project role for the projects of an organization only on an
// organization's membership, and a custom role only where it may be used — a
// project's own roles and its organization's on a project's membership, and
// the organization's own as one of its memberships' project roles. Anything
// else is ErrRoleOutOfScope, which the service answers as role_not_found.
func checkRoles(ctx context.Context, tx pgx.Tx, membershipID uuid.UUID, roles []NewRole) error {
	if len(roles) == 0 {
		return nil
	}
	project, organization, err := membershipScope(ctx, tx, membershipID)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if err := checkTarget(r.target(), organization); err != nil {
			return err
		}
		if r.CustomRoleID == nil {
			continue
		}
		var usable bool
		switch {
		case organization != nil && r.target() == model.TargetProjects:
			err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM project_roles WHERE id = $1 AND organization_id = $2)",
				*r.CustomRoleID, *organization).Scan(&usable)
		case project != nil:
			err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM project_roles cr WHERE cr.id = $1 AND (cr.project_id = $2 "+
				"OR cr.organization_id = (SELECT p.organization_id FROM projects p WHERE p.id = $2)))",
				*r.CustomRoleID, *project).Scan(&usable)
		}
		if err != nil {
			return wrapErr(err)
		}
		if !usable {
			return ErrRoleOutOfScope
		}
	}
	return nil
}

// ReplaceMembershipRoles makes a project's membership carry exactly these
// roles, in one transaction: what a PATCH means, since the request sends the
// set rather than a change to it.
func (s *Store) ReplaceMembershipRoles(ctx context.Context, projectID, id uuid.UUID, roles []NewRole) (model.Membership, error) {
	if err := s.replaceRoles(ctx, "project_id", projectID, id, map[string][]NewRole{model.TargetScope: roles}); err != nil {
		return model.Membership{}, err
	}
	return s.GetProjectMembership(ctx, projectID, id)
}

// replaceRoles replaces, for each target named, the assignments of that target
// on one membership of the scope column names (a literal, never a request's),
// in one transaction, leaving the other target alone.
func (s *Store) replaceRoles(ctx context.Context, column string, scope, id uuid.UUID, sets map[string][]NewRole) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var found uuid.UUID
	err = tx.QueryRow(ctx, "SELECT m.id FROM memberships m WHERE m.id = $1 AND m."+column+" = $2 FOR UPDATE", id, scope).Scan(&found) //nolint:gosec // column is a literal
	if err != nil {
		return wrapErr(err)
	}
	for _, target := range []string{model.TargetScope, model.TargetProjects} {
		roles, ok := sets[target]
		if !ok {
			continue
		}
		for i := range roles {
			roles[i].Target = target
		}
		if _, err := tx.Exec(ctx, "DELETE FROM membership_roles WHERE membership_id = $1 AND target = $2", id, target); err != nil {
			return wrapErr(err)
		}
		if err := insertMembershipRoles(ctx, tx, id, roles); err != nil {
			return err
		}
	}
	// The membership itself is touched so that its updated_at moves with the
	// access it carries, which is what a cache key would key on one day.
	if _, err := tx.Exec(ctx, "UPDATE memberships SET updated_at = now() WHERE id = $1", id); err != nil {
		return wrapErr(err)
	}
	return wrapErr(tx.Commit(ctx))
}

// DeleteProjectMembership removes one membership of a project and returns what
// it removed, so the caller can record whose access ended. The roles go with it
// by cascade.
func (s *Store) DeleteProjectMembership(ctx context.Context, projectID, id uuid.UUID) (model.Membership, error) {
	before, err := s.GetProjectMembership(ctx, projectID, id)
	if err != nil {
		return model.Membership{}, err
	}
	tag, err := s.pool.Exec(ctx, "DELETE FROM memberships WHERE id = $1 AND project_id = $2", id, projectID)
	if err != nil {
		return model.Membership{}, wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return model.Membership{}, ErrNotFound
	}
	return before, nil
}

// FindProjectMembership reads the membership a principal holds of a project,
// which is what leaving and joining need: the id is not in the request.
func (s *Store) FindProjectMembership(ctx context.Context, projectID uuid.UUID, p model.Principal) (model.Membership, error) {
	column, ok := principalColumn(p)
	if !ok {
		return model.Membership{}, ErrNotFound
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+membershipColumns+" FROM memberships m WHERE m.project_id = $1 AND "+column+" = $2", projectID, p.ID)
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

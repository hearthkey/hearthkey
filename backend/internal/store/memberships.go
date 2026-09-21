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

// InstanceRole returns the role a user's instance membership carries at at, or
// the empty string when they hold none.
func (s *Store) InstanceRole(ctx context.Context, userID uuid.UUID, at time.Time) (string, error) {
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
		"INSERT INTO membership_roles (membership_id, role) VALUES ($1, $2) ON CONFLICT (membership_id, role) DO NOTHING",
		membershipID, role); err != nil {
		return wrapErr(err)
	}
	return wrapErr(tx.Commit(ctx))
}

// CountActiveUsersWithInstanceRole counts the active users holding role at at,
// leaving out the one named by excluding (pass uuid.Nil to count them all).
// It is what the last-administrator guard asks before a change that would
// take a role away.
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

const membershipColumns = "m.id, m.project_id, m.user_id, m.identity_id, m.created_at"

const membershipRoleColumns = "mr.id, mr.membership_id, mr.role, mr.is_temporary, mr.temporary_mode, " +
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
	CreatedAt  time.Time
	Roles      []MembershipRole
}

// membershipRow is the flat shape pgx scans a membership into; the roles are
// read for the whole page in a second query and filled in afterwards.
type membershipRow struct {
	ID         uuid.UUID
	ProjectID  *uuid.UUID
	UserID     *uuid.UUID
	IdentityID *uuid.UUID
	CreatedAt  time.Time
}

func (r membershipRow) membership() Membership {
	return Membership{ID: r.ID, ProjectID: r.ProjectID, UserID: r.UserID, IdentityID: r.IdentityID, CreatedAt: r.CreatedAt}
}

// memberships turns a page of scanned rows into memberships.
func memberships(rows []membershipRow) []Membership {
	list := make([]Membership, 0, len(rows))
	for _, r := range rows {
		list = append(list, r.membership())
	}
	return list
}

// Principal is who the membership is for.
func (m Membership) Principal() model.Principal {
	switch {
	case m.UserID != nil:
		return model.Principal{Type: model.PrincipalUser, ID: *m.UserID}
	case m.IdentityID != nil:
		return model.Principal{Type: model.PrincipalIdentity, ID: *m.IdentityID}
	}
	return model.Principal{}
}

// MembershipRole is one role assignment, with the five temporary fields the
// design names. They are empty on an assignment that does not expire.
type MembershipRole struct {
	ID                       uuid.UUID
	MembershipID             uuid.UUID
	Role                     string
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
	Role      string
	Temporary *TemporaryWindow
}

// MembershipFilter narrows a listing to the kinds of principal asked for.
// Neither kind lists nothing, which is what a filter naming something this
// server cannot hold yet answers.
type MembershipFilter struct {
	Users      bool
	Identities bool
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

// MembershipCursorKey is the sort key a membership listing pages on. Two
// memberships made in the same instant are ordinary — one request attaches a
// person to several projects — so the id settles the tie.
func MembershipCursorKey(m Membership) string { return timeCursorKey(m.CreatedAt, m.ID) }

// projectStandingRow is one thing a membership carries: a role slug, or the
// document of one additional privilege, or neither for a membership whose
// grants have all expired. The two halves are one query with one shape rather
// than a join of both tables, which would multiply the roles by the
// privileges.
type projectStandingRow struct {
	Role        *string
	Permissions []byte
}

// ProjectStanding reports whether a principal holds a membership of one
// project, which roles its assignments carry at at, and the documents of the
// additional privileges on it — everything the permission engine needs to
// resolve them into rules. Holding a membership with no live grant is a member
// who may do nothing, not a stranger: the two answers are different, because a
// stranger is told the project does not exist. The documents come back as the
// bytes they were stored as; what a rule means is internal/authz's.
//
// A temporary assignment and a temporary privilege are filtered by their
// windows here, never by a job: the planned cleanup is housekeeping for
// long-expired rows and these filters stay as the enforcement.
func (s *Store) ProjectStanding(ctx context.Context, projectID uuid.UUID, p model.Principal, at time.Time) (bool, []string, [][]byte, error) {
	column, ok := principalColumn(p)
	if !ok {
		return false, nil, nil, nil
	}
	// held is the memberships of this project the principal holds. It is the
	// only part of this query that groups change — TB-13 joins group_members
	// into it — which is why both halves below read from it rather than
	// repeating the lookup.
	rows, err := s.pool.Query(ctx,
		"WITH held AS (SELECT m.id FROM memberships m WHERE m.project_id = $1 AND "+column+" = $2) "+
			"SELECT mr.role AS role, NULL::jsonb AS permissions FROM held "+
			"LEFT JOIN membership_roles mr ON mr.membership_id = held.id AND "+liveRole("$3")+" "+
			"UNION ALL "+
			"SELECT NULL::text AS role, ap.permissions AS permissions FROM held "+
			"JOIN additional_privileges ap ON ap.membership_id = held.id AND "+livePrivilege("$3"),
		projectID, p.ID, at)
	if err != nil {
		return false, nil, nil, wrapErr(err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[projectStandingRow])
	if err != nil {
		return false, nil, nil, wrapErr(err)
	}
	roles := make([]string, 0, len(found))
	docs := make([][]byte, 0, len(found))
	for _, r := range found {
		switch {
		case r.Role != nil:
			roles = append(roles, *r.Role)
		case r.Permissions != nil:
			docs = append(docs, r.Permissions)
		}
	}
	// The first half of the union answers for the membership itself, so it
	// emits a row for one that carries nothing at all; a privilege row implies
	// a membership either way.
	return len(found) > 0, roles, docs, nil
}

// ProjectRolesOf returns the roles a principal holds at at in each of the
// projects named, for filling a listing in one query rather than one per row.
// A project they are a member of with no live role maps to an empty list, so
// the map's keys are exactly the projects they belong to.
func (s *Store) ProjectRolesOf(ctx context.Context, p model.Principal, projectIDs []uuid.UUID, at time.Time) (map[uuid.UUID][]string, error) {
	out := map[uuid.UUID][]string{}
	column, ok := principalColumn(p)
	if !ok || len(projectIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT m.project_id, mr.role FROM memberships m "+
			"LEFT JOIN membership_roles mr ON mr.membership_id = m.id AND "+liveRole("$3")+" "+
			"WHERE m.project_id = ANY($1) AND "+column+" = $2",
		projectIDs, p.ID, at)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		ProjectID uuid.UUID
		Role      *string
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, r := range list {
		if _, ok := out[r.ProjectID]; !ok {
			out[r.ProjectID] = []string{}
		}
		if r.Role != nil {
			out[r.ProjectID] = append(out[r.ProjectID], *r.Role)
		}
	}
	return out, nil
}

// ProjectRolesOfPrincipal returns the distinct roles a principal holds at at
// in any live project. It answers the questions that are about a caller rather
// than about one project, such as whether they may look someone up in the
// directory.
func (s *Store) ProjectRolesOfPrincipal(ctx context.Context, p model.Principal, at time.Time) ([]string, error) {
	column, ok := principalColumn(p)
	if !ok {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT DISTINCT mr.role FROM memberships m "+
			"JOIN membership_roles mr ON mr.membership_id = m.id "+
			"JOIN projects pr ON pr.id = m.project_id AND pr.deleted_at IS NULL "+
			"WHERE "+column+" = $1 AND "+liveRole("$2")+" ORDER BY mr.role",
		p.ID, at)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return list, wrapErr(err)
}

// ListProjectMemberships returns the memberships of one project, oldest first,
// at most limit rows, resuming after the cursor key. The roles of the page are
// read in a second query rather than one per row.
func (s *Store) ListProjectMemberships(ctx context.Context, projectID uuid.UUID, f MembershipFilter, after string, limit int) ([]Membership, error) {
	if !f.Users && !f.Identities {
		return []Membership{}, nil
	}
	at, id := splitTimeCursor(after)
	kinds := make([]string, 0, 2)
	if f.Users {
		kinds = append(kinds, "m.user_id IS NOT NULL")
	}
	if f.Identities {
		kinds = append(kinds, "m.identity_id IS NOT NULL")
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+membershipColumns+" FROM memberships m "+
			"WHERE m.project_id = $1 AND (m.created_at, m.id) > ($2, $3) AND ("+join(kinds, " OR ")+") "+
			"ORDER BY m.created_at, m.id LIMIT $4",
		projectID, at, id, limit)
	if err != nil {
		return nil, wrapErr(err)
	}
	raw, err := pgx.CollectRows(rows, pgx.RowToStructByName[membershipRow])
	if err != nil {
		return nil, wrapErr(err)
	}
	return s.withRoles(ctx, memberships(raw))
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
	rows, err := s.pool.Query(ctx,
		"SELECT "+membershipRoleColumns+" FROM membership_roles mr WHERE mr.membership_id = ANY($1) ORDER BY mr.role", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	roles, err := pgx.CollectRows(rows, pgx.RowToStructByName[MembershipRole])
	if err != nil {
		return nil, wrapErr(err)
	}
	byMembership := make(map[uuid.UUID][]MembershipRole, len(list))
	for _, r := range roles {
		byMembership[r.MembershipID] = append(byMembership[r.MembershipID], r)
	}
	for i := range list {
		list[i].Roles = byMembership[list[i].ID]
	}
	return list, nil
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
func (s *Store) CreateProjectMembership(ctx context.Context, projectID uuid.UUID, p model.Principal, roles []NewRole) (Membership, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Membership{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	id, err := insertProjectMembership(ctx, tx, projectID, p, roles)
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
func insertProjectMembership(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, p model.Principal, roles []NewRole) (uuid.UUID, error) {
	var (
		user, identity *uuid.UUID
		id             uuid.UUID
	)
	switch p.Type {
	case model.PrincipalUser:
		user = &p.ID
	case model.PrincipalIdentity:
		identity = &p.ID
	default:
		return uuid.Nil, ErrNotFound
	}
	if err := tx.QueryRow(ctx,
		"INSERT INTO memberships (project_id, user_id, identity_id) VALUES ($1, $2, $3) RETURNING id",
		projectID, user, identity).Scan(&id); err != nil {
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
			"INSERT INTO membership_roles (membership_id, role, is_temporary, temporary_mode, temporary_range, "+
				"temporary_access_start_time, temporary_access_end_time) VALUES ($1, $2, $3, $4, $5, $6, $7)",
			membershipID, r.Role, r.Temporary != nil, mode, rng, start, end); err != nil {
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

// ProjectRoleHoldersOf returns, for each of the projects named, the users
// holding role there directly through a live, non-temporary assignment, for
// GET /projects?all=true's "admins". A project with no such holder is left
// out of the map rather than mapped to an empty list. Until TB-13 a group
// cannot hold a role directly, so joining group_members in beside m.user_id
// is the one clause this query gains.
func (s *Store) ProjectRoleHoldersOf(ctx context.Context, projectIDs []uuid.UUID, role string) (map[uuid.UUID][]uuid.UUID, error) {
	out := map[uuid.UUID][]uuid.UUID{}
	if len(projectIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT m.project_id, m.user_id FROM memberships m "+
			"JOIN membership_roles mr ON mr.membership_id = m.id "+
			"WHERE m.project_id = ANY($1) AND m.user_id IS NOT NULL AND mr.role = $2 AND NOT mr.is_temporary "+
			"ORDER BY m.project_id, m.created_at",
		projectIDs, role)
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
	for _, r := range list {
		out[r.ProjectID] = append(out[r.ProjectID], r.UserID)
	}
	return out, nil
}

// CountProjectRoleHolders counts the memberships of a project that carry role
// permanently and belong to an active person, leaving out the one named by
// excluding. It is the guard that keeps a project administered: a temporary
// grant, an identity and an account that cannot sign in are all people the
// project cannot be left in the hands of.
func (s *Store) CountProjectRoleHolders(ctx context.Context, projectID uuid.UUID, role string, excluding uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM memberships m "+
			"JOIN membership_roles mr ON mr.membership_id = m.id "+
			"JOIN users u ON u.id = m.user_id "+
			"WHERE m.project_id = $1 AND mr.role = $2 AND NOT mr.is_temporary AND u.status = 'active' AND m.id <> $3",
		projectID, role, excluding).Scan(&n)
	return n, wrapErr(err)
}

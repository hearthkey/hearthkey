package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// An instance privilege gives one holder an instance permission without making
// them an administrator. No permission vocabulary lives here: the document is
// jsonb on the way in and bytes on the way out, and internal/authz is what
// reads it.
//
// A temporary grant is filtered by its window in every query that decides
// whether it is in force, and the moment it is compared against is passed in
// rather than taken from the database, so that one request sees one clock. The
// cleanup job the design plans removes long-expired rows as housekeeping; these
// predicates stay as the enforcement, so access never depends on it having run.
// A listing is the exception: it shows expired grants, marked, until someone
// removes them.

const instancePrivilegeColumns = "ip.id, ip.user_id, ip.group_id, ip.permissions, ip.is_temporary, ip.temporary_mode, " +
	"ip.temporary_range, ip.temporary_access_start_time, ip.temporary_access_end_time, ip.created_by, ip.created_at"

// liveInstancePrivilege is the window predicate, comparing against the moment
// bound to at (a placeholder such as "$2"). A grant that is not temporary is
// always in force.
func liveInstancePrivilege(at string) string {
	return "(NOT ip.is_temporary OR (ip.temporary_access_start_time <= " + at +
		" AND ip.temporary_access_end_time > " + at + "))"
}

// InstancePrivilege is one grant as it is stored. Permissions is the raw
// document; exactly one of UserID and GroupID is the holder.
type InstancePrivilege struct {
	ID                       uuid.UUID
	UserID                   *uuid.UUID
	GroupID                  *uuid.UUID
	Permissions              []byte
	IsTemporary              bool
	TemporaryMode            *string
	TemporaryRange           *string
	TemporaryAccessStartTime *time.Time
	TemporaryAccessEndTime   *time.Time
	CreatedBy                *uuid.UUID
	CreatedAt                time.Time
}

// TemporaryWindow is what a temporary grant carries beside the flag: the mode,
// the range it was written as, and the window derived from it.
type TemporaryWindow struct {
	Mode  string
	Range string
	Start time.Time
	End   time.Time
}

// NewInstancePrivilege is a grant to write. Holder is the user or the group it
// is for; Temporary is nil for one that does not expire.
type NewInstancePrivilege struct {
	Holder      Subject
	Permissions []byte
	Temporary   *TemporaryWindow
	CreatedBy   uuid.UUID
}

// InstancePrivilegeFilter narrows a listing. Expired grants are never filtered
// out here: the listing is where they stay visible.
type InstancePrivilegeFilter struct {
	// HolderID narrows to the grants one holder has; uuid.Nil does not filter.
	HolderID uuid.UUID
	// UsersOnly and GroupsOnly narrow to one kind of holder; neither set is
	// every grant.
	UsersOnly  bool
	GroupsOnly bool
}

// InstancePrivilegeCursorKey is the sort key a privilege listing pages on.
// Grants made in the same instant are common enough — a script hands out
// several — that the id settles the tie and the listing always advances.
func InstancePrivilegeCursorKey(p InstancePrivilege) string { return timeCursorKey(p.CreatedAt, p.ID) }

// CreateInstancePrivilege writes one grant.
func (s *Store) CreateInstancePrivilege(ctx context.Context, in NewInstancePrivilege) (InstancePrivilege, error) {
	var (
		mode, rng   *string
		start, end  *time.Time
		user, group *uuid.UUID
	)
	if in.Temporary != nil {
		mode, rng = &in.Temporary.Mode, &in.Temporary.Range
		start, end = &in.Temporary.Start, &in.Temporary.End
	}
	switch in.Holder.Kind {
	case SubjectGroup:
		group = &in.Holder.ID
	default:
		user = &in.Holder.ID
	}
	rows, err := s.pool.Query(ctx,
		"INSERT INTO instance_privileges AS ip (user_id, group_id, permissions, is_temporary, temporary_mode, temporary_range, "+
			"temporary_access_start_time, temporary_access_end_time, created_by) "+
			"VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING "+instancePrivilegeColumns,
		user, group, in.Permissions, in.Temporary != nil, mode, rng, start, end, in.CreatedBy)
	if err != nil {
		return InstancePrivilege{}, wrapErr(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[InstancePrivilege])
	return p, wrapErr(err)
}

// DeleteInstancePrivilege removes one grant and returns what it removed, so
// the caller can record whose it was. ErrNotFound when there is no such row.
func (s *Store) DeleteInstancePrivilege(ctx context.Context, id uuid.UUID) (InstancePrivilege, error) {
	rows, err := s.pool.Query(ctx,
		"DELETE FROM instance_privileges AS ip WHERE ip.id = $1 RETURNING "+instancePrivilegeColumns, id)
	if err != nil {
		return InstancePrivilege{}, wrapErr(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[InstancePrivilege])
	return p, wrapErr(err)
}

// ListInstancePrivileges returns grants oldest first, at most limit rows,
// resuming after the cursor key. Expired grants are included: they are what
// answers "who had this last Tuesday" until someone removes them.
func (s *Store) ListInstancePrivileges(ctx context.Context, f InstancePrivilegeFilter, after string, limit int) ([]InstancePrivilege, error) {
	at, id := splitTimeCursor(after)
	args := []any{at, id, limit}
	q := "SELECT " + instancePrivilegeColumns + " FROM instance_privileges ip WHERE (ip.created_at, ip.id) > ($1, $2)"
	if f.UsersOnly {
		q += " AND ip.user_id IS NOT NULL"
	}
	if f.GroupsOnly {
		q += " AND ip.group_id IS NOT NULL"
	}
	if f.HolderID != uuid.Nil {
		args = append(args, f.HolderID)
		q += " AND (ip.user_id = $" + itoa(len(args)) + " OR ip.group_id = $" + itoa(len(args)) + ")"
	}
	q += " ORDER BY ip.created_at, ip.id LIMIT $3"
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[InstancePrivilege])
	return list, wrapErr(err)
}

// instanceStandingRow is the instance role a user holds beside one of their
// live grants, or no grant at all.
type instanceStandingRow struct {
	Role        string
	Permissions []byte
}

// InstanceStanding returns where a user stands on the instance itself: the
// role in force at at ("" for none) and the document of every grant they hold
// then. Both come through a group they are in as well as from their own row —
// an instance role on a group applies to its people, and so does a grant the
// group holds. It is one query, because it answers one question, and it is
// asked on every request that turns on it: nothing caches the answer, so a
// grant, a revocation and joining or leaving a group all take effect at once.
func (s *Store) InstanceStanding(ctx context.Context, userID uuid.UUID, at time.Time) (string, [][]byte, error) {
	const inGroups = "(SELECT gm.group_id FROM group_members gm WHERE gm.user_id = holder.id)"
	rows, err := s.pool.Query(ctx,
		"SELECT COALESCE(("+
			"SELECT mr.role FROM memberships m JOIN membership_roles mr ON mr.membership_id = m.id "+
			"WHERE (m.user_id = holder.id OR m.group_id IN "+inGroups+") "+
			"AND m.project_id IS NULL AND "+liveRole("$2")+" ORDER BY mr.role LIMIT 1), '') AS role, "+
			"ip.permissions AS permissions "+
			"FROM (SELECT $1::uuid AS id) holder "+
			"LEFT JOIN instance_privileges ip ON (ip.user_id = holder.id OR ip.group_id IN "+inGroups+") "+
			"AND "+liveInstancePrivilege("$2")+" "+
			"ORDER BY ip.created_at",
		userID, at)
	if err != nil {
		return "", nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[instanceStandingRow])
	if err != nil {
		return "", nil, wrapErr(err)
	}
	var role string
	docs := make([][]byte, 0, len(list))
	for _, r := range list {
		role = r.Role
		if r.Permissions != nil {
			docs = append(docs, r.Permissions)
		}
	}
	return role, docs, nil
}

// liveInstancePermissionRow is one live grant with its holder, for the bulk
// lookup a listing of people does.
type liveInstancePermissionRow struct {
	UserID      uuid.UUID
	Permissions []byte
}

// LiveInstancePermissions returns the documents of the grants in force at at
// for each of these people, their own and the ones held by the groups they are
// in. It is one query for the page rather than one per person, which is what
// keeps a user listing from growing a query per row.
func (s *Store) LiveInstancePermissions(ctx context.Context, userIDs []uuid.UUID, at time.Time) (map[uuid.UUID][][]byte, error) {
	out := map[uuid.UUID][][]byte{}
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT holder.id AS user_id, ip.permissions AS permissions "+
			"FROM unnest($1::uuid[]) AS holder(id) "+
			"JOIN instance_privileges ip ON (ip.user_id = holder.id OR ip.group_id IN "+
			"(SELECT gm.group_id FROM group_members gm WHERE gm.user_id = holder.id)) "+
			"AND "+liveInstancePrivilege("$2")+" ORDER BY ip.created_at",
		userIDs, at)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[liveInstancePermissionRow])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, r := range list {
		out[r.UserID] = append(out[r.UserID], r.Permissions)
	}
	return out, nil
}

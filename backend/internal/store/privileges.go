package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// An additional privilege is a rule list on one membership rather than on a
// role. No permission vocabulary lives here: the document is jsonb on the way
// in and bytes on the way out, and internal/authz is what reads it.
//
// A temporary privilege is filtered by its window in the query that resolves
// it (memberships.go), against a moment passed in rather than the database's
// own clock, so that one request sees one moment. The planned cleanup job
// removes long-expired rows as housekeeping; that predicate stays as the
// enforcement, so access never depends on it having run. A listing is the
// exception: it shows expired rows, marked, until someone removes them.

const additionalPrivilegeColumns = "ap.id, ap.membership_id, ap.target, ap.slug, ap.permissions, ap.is_temporary, ap.temporary_mode, " +
	"ap.temporary_range, ap.temporary_access_start_time, ap.temporary_access_end_time, ap.created_at, ap.updated_at"

// livePrivilege is liveRole for an additional privilege: the same window,
// compared against the same moment bound to at, on the table that carries a
// rule list rather than a role slug. The planned cleanup job removes
// long-expired rows as housekeeping; this filter stays as the enforcement, so
// access never depends on it having run.
func livePrivilege(at string) string {
	return "(NOT ap.is_temporary OR (ap.temporary_access_start_time <= " + at +
		" AND ap.temporary_access_end_time > " + at + "))"
}

// additionalPrivilegeRow is the flat shape pgx scans a privilege into.
type additionalPrivilegeRow struct {
	ID                       uuid.UUID
	MembershipID             uuid.UUID
	Target                   string
	Slug                     string
	Permissions              []byte
	IsTemporary              bool
	TemporaryMode            *string
	TemporaryRange           *string
	TemporaryAccessStartTime *time.Time
	TemporaryAccessEndTime   *time.Time
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

func (r additionalPrivilegeRow) privilege() model.AdditionalPrivilege {
	return model.AdditionalPrivilege{
		ID: r.ID, MembershipID: r.MembershipID, Target: r.Target, Slug: r.Slug, Permissions: r.Permissions,
		Temporary: temporaryWindow(r.IsTemporary, r.TemporaryMode, r.TemporaryRange,
			r.TemporaryAccessStartTime, r.TemporaryAccessEndTime),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// NewAdditionalPrivilege is a privilege to write. Temporary is nil for one
// that does not expire; the window is derived by the service from the range
// the request named, never sent by a client.
type NewAdditionalPrivilege struct {
	MembershipID uuid.UUID
	// Target is model.TargetScope, which the empty string also means, or
	// model.TargetProjects for a privilege an organization membership applies
	// in every project the organization owns, which only an organization's
	// membership may carry.
	Target      string
	Slug        string
	Permissions []byte
	Temporary   *model.TemporaryWindow
}

// CreateAdditionalPrivilege writes one privilege. ErrConflict when the
// membership already carries that slug, which is what the unique index
// settles; ErrNotFound when the membership is gone; ErrTargetInvalid for a
// privilege for an organization's projects on any other membership.
func (s *Store) CreateAdditionalPrivilege(ctx context.Context, in NewAdditionalPrivilege) (model.AdditionalPrivilege, error) {
	target := in.Target
	if target == "" {
		target = model.TargetScope
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.AdditionalPrivilege{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, organization, err := membershipScope(ctx, tx, in.MembershipID)
	if err != nil {
		return model.AdditionalPrivilege{}, err
	}
	if err := checkTarget(target, organization); err != nil {
		return model.AdditionalPrivilege{}, err
	}
	mode, rng, start, end := windowColumns(in.Temporary)
	rows, err := tx.Query(ctx,
		"INSERT INTO additional_privileges AS ap (membership_id, target, slug, permissions, is_temporary, temporary_mode, "+
			"temporary_range, temporary_access_start_time, temporary_access_end_time) "+
			"VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING "+additionalPrivilegeColumns,
		in.MembershipID, target, in.Slug, in.Permissions, in.Temporary != nil, mode, rng, start, end)
	if err != nil {
		return model.AdditionalPrivilege{}, wrapErr(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, scanAs(additionalPrivilegeRow.privilege))
	if err != nil {
		return model.AdditionalPrivilege{}, wrapErr(err)
	}
	return p, wrapErr(tx.Commit(ctx))
}

// AdditionalPrivilegeCursorKey is the sort key a privilege listing pages on:
// the moment it was granted and the id, because a script hands out several in
// one instant and the id is what makes the listing advance past them.
func AdditionalPrivilegeCursorKey(p model.AdditionalPrivilege) string {
	return timeCursorKey(p.CreatedAt, p.ID)
}

// ListAdditionalPrivileges returns the privileges one membership carries,
// one page oldest first, and how many it carries. Expired ones are included: they are what answers "who could
// do this last Tuesday" until somebody removes them.
//
// target narrows them to one target, or keeps both when it is empty: an
// organization's membership read from one of its projects shows only what it
// applies there.
func (s *Store) ListAdditionalPrivileges(ctx context.Context, membershipID uuid.UUID, target string, page PageQuery) (Paged[model.AdditionalPrivilege], error) {
	l := newListing("additional_privileges ap", membershipID).where("ap.membership_id = $1")
	if target != "" {
		l.where("ap.target = " + l.bind(target))
	}
	at, id := splitTimeCursor(page.After)
	return listPage(ctx, s, l, columns(additionalPrivilegeColumns), "ap.created_at, ap.id", afterPair("ap.created_at", "ap.id", at, id), page,
		scanAs(additionalPrivilegeRow.privilege))
}

// GetAdditionalPrivilege reads one privilege of one membership by slug.
// ErrNotFound when that membership carries no such slug.
func (s *Store) GetAdditionalPrivilege(ctx context.Context, membershipID uuid.UUID, slug string) (model.AdditionalPrivilege, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+additionalPrivilegeColumns+" FROM additional_privileges ap "+
			"WHERE ap.membership_id = $1 AND ap.slug = $2", membershipID, slug)
	if err != nil {
		return model.AdditionalPrivilege{}, wrapErr(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, scanAs(additionalPrivilegeRow.privilege))
	return p, wrapErr(err)
}

// PrivilegePatch changes a privilege; a nil field is left alone. Window says
// what to do with the temporary fields, because clearing them and leaving them
// alone are different requests.
type PrivilegePatch struct {
	Slug        *string
	Permissions []byte
	// Window replaces the five temporary fields when set; ClearWindow empties
	// them, which is what asking for no temporary range means.
	Window      *model.TemporaryWindow
	ClearWindow bool
}

// UpdateAdditionalPrivilege changes one privilege of one membership.
// ErrNotFound when there is no such slug, ErrConflict when the new slug is one
// the membership already carries.
func (s *Store) UpdateAdditionalPrivilege(ctx context.Context, membershipID uuid.UUID, slug string, in PrivilegePatch) (model.AdditionalPrivilege, error) {
	mode, rng, start, end := windowColumns(in.Window)
	// A window that is not being touched leaves all five fields where they are;
	// one that is arrives whole or empty, which is what the CHECK constraint
	// requires of the row either way.
	window := in.Window != nil || in.ClearWindow
	rows, err := s.pool.Query(ctx,
		"UPDATE additional_privileges AS ap SET slug = COALESCE($3, ap.slug), "+
			"permissions = COALESCE($4, ap.permissions), "+
			"is_temporary = CASE WHEN $5 THEN $6 ELSE ap.is_temporary END, "+
			"temporary_mode = CASE WHEN $5 THEN $7 ELSE ap.temporary_mode END, "+
			"temporary_range = CASE WHEN $5 THEN $8 ELSE ap.temporary_range END, "+
			"temporary_access_start_time = CASE WHEN $5 THEN $9 ELSE ap.temporary_access_start_time END, "+
			"temporary_access_end_time = CASE WHEN $5 THEN $10 ELSE ap.temporary_access_end_time END "+
			"WHERE ap.membership_id = $1 AND ap.slug = $2 RETURNING "+additionalPrivilegeColumns,
		membershipID, slug, in.Slug, in.Permissions, window, in.Window != nil, mode, rng, start, end)
	if err != nil {
		return model.AdditionalPrivilege{}, wrapErr(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, scanAs(additionalPrivilegeRow.privilege))
	return p, wrapErr(err)
}

// DeleteAdditionalPrivilege removes one and returns what it removed, so the
// caller can record whose access ended. ErrNotFound when there is no such slug.
func (s *Store) DeleteAdditionalPrivilege(ctx context.Context, membershipID uuid.UUID, slug string) (model.AdditionalPrivilege, error) {
	rows, err := s.pool.Query(ctx,
		"DELETE FROM additional_privileges AS ap WHERE ap.membership_id = $1 AND ap.slug = $2 "+
			"RETURNING "+additionalPrivilegeColumns, membershipID, slug)
	if err != nil {
		return model.AdditionalPrivilege{}, wrapErr(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, scanAs(additionalPrivilegeRow.privilege))
	return p, wrapErr(err)
}

// CountAdditionalPrivileges counts the privileges each of these memberships
// carries, expired ones included, for the privilegeCount a membership listing
// shows: of one target, or of both when target is empty. A membership with
// none is left out of the map.
func (s *Store) CountAdditionalPrivileges(ctx context.Context, membershipIDs []uuid.UUID, target string) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	if len(membershipIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT ap.membership_id AS membership_id, count(*) AS n FROM additional_privileges ap "+
			"WHERE ap.membership_id = ANY($1) AND ($2 = '' OR ap.target = $2) GROUP BY ap.membership_id", membershipIDs, target)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		MembershipID uuid.UUID
		N            int
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, r := range list {
		out[r.MembershipID] = r.N
	}
	return out, nil
}

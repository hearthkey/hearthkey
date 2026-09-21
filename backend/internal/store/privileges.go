package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// An additional privilege is a rule list on one membership rather than on a
// role. No permission vocabulary lives here: the document is jsonb on the way
// in and bytes on the way out, and internal/authz is what reads it.
//
// A temporary privilege is filtered by its window in the query that resolves
// it (memberships.go), against a moment passed in rather than the database's
// own clock, so that one request sees one moment. The cleanup job the design
// plans removes long-expired rows as housekeeping; that predicate stays as the
// enforcement, so access never depends on it having run. A listing is the
// exception: it shows expired rows, marked, until someone removes them.

const additionalPrivilegeColumns = "ap.id, ap.membership_id, ap.slug, ap.permissions, ap.is_temporary, ap.temporary_mode, " +
	"ap.temporary_range, ap.temporary_access_start_time, ap.temporary_access_end_time, ap.created_at, ap.updated_at"

// livePrivilege is liveRole for an additional privilege: the same window,
// compared against the same moment bound to at, on the table that carries a
// rule list rather than a role slug. The cleanup job the design plans removes
// long-expired rows as housekeeping; this filter stays as the enforcement, so
// access never depends on it having run.
func livePrivilege(at string) string {
	return "(NOT ap.is_temporary OR (ap.temporary_access_start_time <= " + at +
		" AND ap.temporary_access_end_time > " + at + "))"
}

// AdditionalPrivilege is one privilege as it is stored.
type AdditionalPrivilege struct {
	ID           uuid.UUID
	MembershipID uuid.UUID
	Slug         string
	// Permissions is the raw document, exactly as it was written.
	Permissions              []byte
	IsTemporary              bool
	TemporaryMode            *string
	TemporaryRange           *string
	TemporaryAccessStartTime *time.Time
	TemporaryAccessEndTime   *time.Time
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

// NewAdditionalPrivilege is a privilege to write. Temporary is nil for one
// that does not expire; the window is derived by the service from the range
// the request named, never sent by a client.
type NewAdditionalPrivilege struct {
	MembershipID uuid.UUID
	Slug         string
	Permissions  []byte
	Temporary    *TemporaryWindow
}

// CreateAdditionalPrivilege writes one privilege. ErrConflict when the
// membership already carries that slug, which is what the unique index
// settles; ErrNotFound when the membership is gone.
func (s *Store) CreateAdditionalPrivilege(ctx context.Context, in NewAdditionalPrivilege) (AdditionalPrivilege, error) {
	var (
		mode, rng  *string
		start, end *time.Time
	)
	if in.Temporary != nil {
		mode, rng = &in.Temporary.Mode, &in.Temporary.Range
		start, end = &in.Temporary.Start, &in.Temporary.End
	}
	rows, err := s.pool.Query(ctx,
		"INSERT INTO additional_privileges AS ap (membership_id, slug, permissions, is_temporary, temporary_mode, "+
			"temporary_range, temporary_access_start_time, temporary_access_end_time) "+
			"VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING "+additionalPrivilegeColumns,
		in.MembershipID, in.Slug, in.Permissions, in.Temporary != nil, mode, rng, start, end)
	if err != nil {
		return AdditionalPrivilege{}, wrapErr(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[AdditionalPrivilege])
	return p, wrapErr(err)
}

// ListAdditionalPrivileges returns the privileges one membership carries,
// oldest first. Expired ones are included: they are what answers "who could do
// this last Tuesday" until somebody removes them.
func (s *Store) ListAdditionalPrivileges(ctx context.Context, membershipID uuid.UUID) ([]AdditionalPrivilege, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+additionalPrivilegeColumns+" FROM additional_privileges ap "+
			"WHERE ap.membership_id = $1 ORDER BY ap.created_at, ap.id", membershipID)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[AdditionalPrivilege])
	return list, wrapErr(err)
}

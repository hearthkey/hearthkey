package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

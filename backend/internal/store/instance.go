package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// instance_settings is what somebody decided about the instance itself, one
// row per setting with the value as JSON: the id the first migration wrote,
// and the switches an administrator turns. No vocabulary lives here — the key
// and the shape of the value are the caller's, as a role slug is.

// SettingInstanceID is the key the instance's own id lives under. The first
// migration writes it once and nothing ever changes it.
const SettingInstanceID = "instance_id"

// The licence's three rows. The key is sealed under the data key by whoever
// writes it, and what each value holds is that writer's business: this
// package only names the keys so that nothing else spells them.
const (
	LicenseKeySetting         = "licenseKey"
	LicenseLeaseSetting       = "licenseLease"
	LicenseLastCheckInSetting = "licenseLastCheckIn"
)

// InstanceID returns the instance's own id, which is stable for the life of
// the database.
func (s *Store) InstanceID(ctx context.Context) (uuid.UUID, error) {
	var raw string
	if err := s.pool.QueryRow(ctx,
		"SELECT value #>> '{}' FROM instance_settings WHERE key = $1", SettingInstanceID).Scan(&raw); err != nil {
		return uuid.Nil, wrapErr(err)
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("instance id %q: %w", raw, err)
	}
	return id, nil
}

// GetInstanceSetting returns one setting's stored JSON, or ErrNotFound when
// nothing was ever written under that key. A setting nobody has set is absent
// rather than empty, so the caller decides what its default means.
func (s *Store) GetInstanceSetting(ctx context.Context, key string) ([]byte, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, "SELECT value FROM instance_settings WHERE key = $1", key).Scan(&raw)
	return raw, wrapErr(err)
}

// SetInstanceSetting writes one setting, replacing whatever was there. The
// value is JSON the caller built; this package never reads inside it.
func (s *Store) SetInstanceSetting(ctx context.Context, key string, value []byte) error {
	_, err := s.pool.Exec(ctx,
		"INSERT INTO instance_settings (key, value) VALUES ($1, $2) "+
			"ON CONFLICT (key) DO UPDATE SET value = $2, updated_at = now()",
		key, value)
	return wrapErr(err)
}

// DeleteInstanceSettings removes these settings in one statement, so that a
// setting made of several rows goes all at once. A key that is not there is
// not an error.
func (s *Store) DeleteInstanceSettings(ctx context.Context, keys ...string) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM instance_settings WHERE key = ANY($1)", keys)
	return wrapErr(err)
}

// CountUsersWithoutMFA counts the active people who have no second factor at
// all: no confirmed authenticator and no registered passkey. An unconfirmed
// set-up is not a factor and is not counted as one. role narrows the count to
// the people that instance role is in force for, which is what a client asks
// before turning enforcement on for administrators; an empty role counts every
// active person.
//
// A temporary instance role is filtered by its window here, against the moment
// bound to at rather than the database's clock, never by a job: the planned
// cleanup job is housekeeping for long-expired rows and this filter stays.
func (s *Store) CountUsersWithoutMFA(ctx context.Context, role string, at time.Time) (int, error) {
	q := "SELECT count(*) FROM users u WHERE u.status = $1 " +
		"AND NOT EXISTS (SELECT 1 FROM user_totp t WHERE t.user_id = u.id AND t.confirmed_at IS NOT NULL) " +
		"AND NOT EXISTS (SELECT 1 FROM user_passkeys p WHERE p.user_id = u.id)"
	args := []any{model.UserActive}
	if role != "" {
		args = append(args, at, role)
		q += " AND " + instanceRoleExpr("$2") + " = $3"
	}
	var n int
	err := s.pool.QueryRow(ctx, q, args...).Scan(&n)
	return n, wrapErr(err)
}

// CountBuiltInRoleAssignments counts, in one query, how many project memberships
// hold each of these built-in role slugs now. A slug nobody holds is absent
// from the map rather than present with a zero, so the caller sees exactly what
// is assigned. It is what the confirmation before hiding a built-in role shows.
//
// A temporary assignment is filtered by its window here for the reason above.
//
// It is the built-in half of the question CountCustomRoleAssignments answers by
// id: a row naming a custom role carries the 'custom' marker in mr.role and the
// id beside it, so custom_role_id IS NULL is what keeps the two apart even if a
// caller were to pass that marker as a slug.
func (s *Store) CountBuiltInRoleAssignments(ctx context.Context, roles []string, at time.Time) (map[string]int, error) {
	out := map[string]int{}
	if len(roles) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT mr.role, count(*) FROM memberships m "+
			"JOIN membership_roles mr ON mr.membership_id = m.id "+
			"WHERE (m.project_id IS NOT NULL OR mr.target = '"+model.TargetProjects+"') AND mr.custom_role_id IS NULL "+
			"AND mr.role = ANY($1) AND "+liveRole("$2")+" "+
			"GROUP BY mr.role",
		roles, at)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var role string
		var n int
		if err := rows.Scan(&role, &n); err != nil {
			return nil, wrapErr(err)
		}
		out[role] = n
	}
	return out, wrapErr(rows.Err())
}

// ResetUserMFA takes every second factor away from a person and revokes what
// those factors were holding open: the sealed authenticator secret, every
// registered passkey, the recovery code hashes, every live session and every
// half-finished sign-in, all in one transaction. It is what an administrator
// does for somebody who has lost everything, and the person signs in with
// their password alone afterwards.
func (s *Store) ResetUserMFA(ctx context.Context, userID uuid.UUID, at time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, table := range []string{"user_totp", "user_passkeys", "user_recovery_codes"} {
		if _, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE user_id = $1", userID); err != nil { //nolint:gosec // table is one of the three literals above
			return wrapErr(err)
		}
	}
	if _, err := revokeUserSessions(ctx, tx, userID, at); err != nil {
		return err
	}
	return wrapErr(tx.Commit(ctx))
}

// RevokeUserSessions revokes every live token of one person and, in the same
// transaction, drops the CLI logins they approved and the half-finished
// sign-ins they left behind. It is what a password reset, a confirmed address
// change and an administrator's MFA reset all mean: nothing that was started
// before this still works, and a live challenge is something started before
// it. It returns how many tokens it revoked.
func (s *Store) RevokeUserSessions(ctx context.Context, userID uuid.UUID, at time.Time) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	revoked, err := revokeUserSessions(ctx, tx, userID, at)
	if err != nil {
		return 0, err
	}
	return revoked, wrapErr(tx.Commit(ctx))
}

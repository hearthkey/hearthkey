package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const actionTokenColumns = "id, user_id, purpose, token_hash, new_email, expires_at, used_at, created_by, created_at" //nolint:gosec // column list, not a credential

// NewActionToken is what IssueActionToken inserts.
type NewActionToken struct {
	UserID    uuid.UUID
	Purpose   model.UserActionPurpose
	TokenHash []byte
	// NewEmail is set on an email change only.
	NewEmail  *string
	ExpiresAt time.Time
	// CreatedBy is the administrator who issued it, or nil when the person
	// asked for it themselves.
	CreatedBy *uuid.UUID
}

// IssueActionToken stores a single-use link, replacing whatever token this
// user held for the same purpose: issuing a new one is what voids the old,
// and the table's unique constraint keeps that true.
func (s *Store) IssueActionToken(ctx context.Context, in NewActionToken) (model.UserActionToken, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.UserActionToken{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "DELETE FROM user_action_tokens WHERE user_id = $1 AND purpose = $2", in.UserID, in.Purpose); err != nil {
		return model.UserActionToken{}, wrapErr(err)
	}
	rows, err := tx.Query(ctx,
		"INSERT INTO user_action_tokens (user_id, purpose, token_hash, new_email, expires_at, created_by) "+
			"VALUES ($1, $2, $3, $4, $5, $6) RETURNING "+actionTokenColumns,
		in.UserID, in.Purpose, in.TokenHash, in.NewEmail, in.ExpiresAt, in.CreatedBy)
	if err != nil {
		return model.UserActionToken{}, wrapErr(err)
	}
	t, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.UserActionToken])
	if err != nil {
		return model.UserActionToken{}, wrapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.UserActionToken{}, wrapErr(err)
	}
	return t, nil
}

// GetLiveActionToken returns the unused, unexpired token with this hash and
// purpose, for a caller that only wants to describe it (the invitation page).
// ErrNotFound covers every reason a token will not resolve — unknown, used,
// superseded or expired — because no caller may learn which.
//
// Expiry is a filter here rather than a job: the cleanup job the design plans
// is housekeeping for long-dead rows, and this filter stays as the
// enforcement, so a link never works because a job has not run.
func (s *Store) GetLiveActionToken(ctx context.Context, tokenHash []byte, purpose model.UserActionPurpose, now time.Time) (model.UserActionToken, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+actionTokenColumns+" FROM user_action_tokens "+
			"WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $3",
		tokenHash, purpose, now)
	if err != nil {
		return model.UserActionToken{}, wrapErr(err)
	}
	t, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.UserActionToken])
	return t, wrapErr(err)
}

// GetLiveActionTokenForUser returns the unused, unexpired token a user holds
// for a purpose, for a caller describing what is outstanding on their own
// account (the pending address on the account page). ErrNotFound when there
// is none. Expiry is a filter here for the same reason as above.
func (s *Store) GetLiveActionTokenForUser(ctx context.Context, userID uuid.UUID, purpose model.UserActionPurpose, now time.Time) (model.UserActionToken, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+actionTokenColumns+" FROM user_action_tokens "+
			"WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $3",
		userID, purpose, now)
	if err != nil {
		return model.UserActionToken{}, wrapErr(err)
	}
	t, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.UserActionToken])
	return t, wrapErr(err)
}

// DeleteActionToken removes the token a user holds for a purpose, which is how
// they withdraw what it would have done. It reports whether there was one.
func (s *Store) DeleteActionToken(ctx context.Context, userID uuid.UUID, purpose model.UserActionPurpose) (bool, error) {
	tag, err := s.pool.Exec(ctx, "DELETE FROM user_action_tokens WHERE user_id = $1 AND purpose = $2", userID, purpose)
	if err != nil {
		return false, wrapErr(err)
	}
	return tag.RowsAffected() > 0, nil
}

// ConsumeActionToken marks the token used and returns it, in one statement,
// so that two requests presenting the same link cannot both proceed. It
// answers ErrNotFound for a token that is unknown, already used, superseded
// or expired alike.
func (s *Store) ConsumeActionToken(ctx context.Context, tokenHash []byte, purpose model.UserActionPurpose, now time.Time) (model.UserActionToken, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE user_action_tokens SET used_at = $3 "+
			"WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $3 RETURNING "+actionTokenColumns,
		tokenHash, purpose, now)
	if err != nil {
		return model.UserActionToken{}, wrapErr(err)
	}
	t, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.UserActionToken])
	return t, wrapErr(err)
}

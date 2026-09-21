package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const totpColumns = "user_id, sealed_secret, kms_key_version, confirmed_at, last_used_step, last_used_at, created_at" //nolint:gosec // column list, not a credential

const challengeColumns = "id, user_id, purpose, secret_hash, webauthn_session, attempts, expires_at, used_at, created_at" //nolint:gosec // column list, not a credential

// NewUserTOTP is the authenticator a set-up writes: the sealed secret and the
// data key version it was sealed under. It is unconfirmed until the first
// correct code, and an unconfirmed row is ignored at login.
type NewUserTOTP struct {
	UserID        uuid.UUID
	SealedSecret  []byte
	KMSKeyVersion int
}

// StartUserTOTP stores an unconfirmed authenticator, replacing an earlier
// unconfirmed one so that starting set-up twice leaves one secret. A row that
// is already confirmed is left alone and answers ErrConflict, so two
// authenticators can never exist for one person and a running one is never
// replaced without being removed first.
func (s *Store) StartUserTOTP(ctx context.Context, in NewUserTOTP) (model.UserTOTP, error) {
	rows, err := s.pool.Query(ctx,
		"INSERT INTO user_totp AS t (user_id, sealed_secret, kms_key_version) VALUES ($1, $2, $3) "+
			"ON CONFLICT (user_id) DO UPDATE SET sealed_secret = $2, kms_key_version = $3, "+
			"last_used_step = NULL, last_used_at = NULL, created_at = now() "+
			"WHERE t.confirmed_at IS NULL RETURNING "+totpColumns,
		in.UserID, in.SealedSecret, in.KMSKeyVersion)
	if err != nil {
		return model.UserTOTP{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.UserTOTP])
	switch err = wrapErr(err); {
	case errors.Is(err, ErrNotFound):
		// Nothing came back because the row that conflicted is confirmed.
		return model.UserTOTP{}, ErrConflict
	case err != nil:
		return model.UserTOTP{}, err
	}
	return row, nil
}

// GetUserTOTP returns a person's authenticator, confirmed or not.
func (s *Store) GetUserTOTP(ctx context.Context, userID uuid.UUID) (model.UserTOTP, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+totpColumns+" FROM user_totp WHERE user_id = $1", userID)
	if err != nil {
		return model.UserTOTP{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.UserTOTP])
	return row, wrapErr(err)
}

// ConfirmUserTOTP turns an authenticator on with the step the confirming code
// belonged to, so that code cannot be replayed either. ErrNotFound when there
// is nothing pending, which is what two confirmations of one set-up answer.
func (s *Store) ConfirmUserTOTP(ctx context.Context, userID uuid.UUID, step int64, at time.Time) error {
	tag, err := s.pool.Exec(ctx,
		"UPDATE user_totp SET confirmed_at = $3, last_used_step = $2, last_used_at = $3 "+
			"WHERE user_id = $1 AND confirmed_at IS NULL", userID, step, at)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UseTOTPStep spends one time step of a confirmed authenticator. It moves
// last_used_step forward in the same statement that checks it, so two requests
// presenting the same code cannot both win, and answers ErrNotFound when the
// step has already been used — which is what a replay inside the window is.
func (s *Store) UseTOTPStep(ctx context.Context, userID uuid.UUID, step int64, at time.Time) error {
	tag, err := s.pool.Exec(ctx,
		"UPDATE user_totp SET last_used_step = $2, last_used_at = $3 "+
			"WHERE user_id = $1 AND confirmed_at IS NOT NULL AND (last_used_step IS NULL OR last_used_step < $2)",
		userID, step, at)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteUserTOTP removes a person's authenticator and reports whether there
// was one.
func (s *Store) DeleteUserTOTP(ctx context.Context, userID uuid.UUID) (bool, error) {
	tag, err := s.pool.Exec(ctx, "DELETE FROM user_totp WHERE user_id = $1", userID)
	if err != nil {
		return false, wrapErr(err)
	}
	return tag.RowsAffected() > 0, nil
}

// ConfirmedTOTPFor answers, for a page of people at once, which of them have a
// confirmed authenticator. Ids with none are absent from the map.
func (s *Store) ConfirmedTOTPFor(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT user_id FROM user_totp WHERE user_id = ANY($1) AND confirmed_at IS NOT NULL", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, wrapErr(err)
		}
		out[id] = true
	}
	return out, wrapErr(rows.Err())
}

// ReplaceRecoveryCodes writes a fresh set of codes, dropping whatever the
// person held: regenerating replaces all ten, and the used ones go with them.
func (s *Store) ReplaceRecoveryCodes(ctx context.Context, userID uuid.UUID, hashes [][]byte) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "DELETE FROM user_recovery_codes WHERE user_id = $1", userID); err != nil {
		return wrapErr(err)
	}
	for _, hash := range hashes {
		if _, err := tx.Exec(ctx, "INSERT INTO user_recovery_codes (user_id, code_hash) VALUES ($1, $2)", userID, hash); err != nil {
			return wrapErr(err)
		}
	}
	return wrapErr(tx.Commit(ctx))
}

// CountRecoveryCodes returns how many of a person's codes are still unspent.
func (s *Store) CountRecoveryCodes(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM user_recovery_codes WHERE user_id = $1 AND used_at IS NULL", userID).Scan(&n)
	return n, wrapErr(err)
}

// UseRecoveryCode spends one code in a single statement, so two requests
// presenting the same one cannot both win. ErrNotFound covers a code that is
// unknown and one that is already spent alike.
func (s *Store) UseRecoveryCode(ctx context.Context, userID uuid.UUID, codeHash []byte, at time.Time) error {
	tag, err := s.pool.Exec(ctx,
		"UPDATE user_recovery_codes SET used_at = $3 WHERE user_id = $1 AND code_hash = $2 AND used_at IS NULL",
		userID, codeHash, at)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteRecoveryCodes removes every code a person holds, which is what losing
// the last factor does.
func (s *Store) DeleteRecoveryCodes(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM user_recovery_codes WHERE user_id = $1", userID)
	return wrapErr(err)
}

// NewAuthChallenge is the half-finished sign-in CreateAuthChallenge writes.
type NewAuthChallenge struct {
	// UserID is nil only for a passkey-first sign-in.
	UserID     *uuid.UUID
	Purpose    model.ChallengePurpose
	SecretHash []byte
	// WebauthnSession is the library's in-flight state, nil for the
	// password-and-code purposes.
	WebauthnSession []byte
	ExpiresAt       time.Time
}

// CreateAuthChallenge stores a challenge, voiding whatever one this person
// held for the same purpose: starting a sign-in again is what ends the one
// before it, as issuing a single-use link is.
func (s *Store) CreateAuthChallenge(ctx context.Context, in NewAuthChallenge) (model.AuthChallenge, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.AuthChallenge{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if in.UserID != nil {
		if _, err := tx.Exec(ctx, "DELETE FROM auth_challenges WHERE user_id = $1 AND purpose = $2", *in.UserID, in.Purpose); err != nil {
			return model.AuthChallenge{}, wrapErr(err)
		}
	}
	rows, err := tx.Query(ctx,
		"INSERT INTO auth_challenges (user_id, purpose, secret_hash, webauthn_session, expires_at) "+
			"VALUES ($1, $2, $3, $4, $5) RETURNING "+challengeColumns,
		in.UserID, in.Purpose, in.SecretHash, in.WebauthnSession, in.ExpiresAt)
	if err != nil {
		return model.AuthChallenge{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.AuthChallenge])
	if err != nil {
		return model.AuthChallenge{}, wrapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.AuthChallenge{}, wrapErr(err)
	}
	return row, nil
}

// GetLiveAuthChallenge resolves a presented challenge token without spending
// it. Every reason it will not resolve — unknown, spent, expired, or out of
// attempts — answers ErrNotFound, because no caller may learn which.
//
// Expiry and the attempt budget are filters here rather than a job: the
// cleanup job the design plans is housekeeping for long-dead rows, and these
// filters stay as the enforcement, so a burnt challenge never works again
// because a job has not run.
func (s *Store) GetLiveAuthChallenge(ctx context.Context, secretHash []byte, purpose model.ChallengePurpose, maxAttempts int, now time.Time) (model.AuthChallenge, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+challengeColumns+" FROM auth_challenges "+
			"WHERE secret_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $3 AND attempts < $4",
		secretHash, purpose, now, maxAttempts)
	if err != nil {
		return model.AuthChallenge{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.AuthChallenge])
	return row, wrapErr(err)
}

// GetLiveAuthChallengeByID resolves a challenge the client named by its id
// rather than by a token: a passkey-first sign-in has no person to key on and
// no secret of its own, because the WebAuthn challenge inside it is what the
// authenticator signs. The filters are GetLiveAuthChallenge's, and so is the
// reason every failure answers ErrNotFound.
//
// Expiry and the attempt budget are filters here rather than a job: the
// planned cleanup job is housekeeping for long-dead rows and these filters
// stay as the enforcement.
func (s *Store) GetLiveAuthChallengeByID(ctx context.Context, id uuid.UUID, purpose model.ChallengePurpose, maxAttempts int, now time.Time) (model.AuthChallenge, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+challengeColumns+" FROM auth_challenges "+
			"WHERE id = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $3 AND attempts < $4",
		id, purpose, now, maxAttempts)
	if err != nil {
		return model.AuthChallenge{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.AuthChallenge])
	return row, wrapErr(err)
}

// GetLiveAuthChallengeForUser resolves the challenge a person holds for one
// purpose. It is how the ceremonies a session owns — registering a passkey,
// stepping up with one — find the state they left behind, since the client
// carries no token for either: the session is who they are, and issuing a
// challenge for the same person and purpose voids the one before it, so there
// is at most one. The filters are GetLiveAuthChallenge's.
//
// Expiry and the attempt budget are filters here rather than a job: the
// planned cleanup job is housekeeping for long-dead rows and these filters
// stay as the enforcement.
func (s *Store) GetLiveAuthChallengeForUser(ctx context.Context, userID uuid.UUID, purpose model.ChallengePurpose, maxAttempts int, now time.Time) (model.AuthChallenge, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+challengeColumns+" FROM auth_challenges "+
			"WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $3 AND attempts < $4",
		userID, purpose, now, maxAttempts)
	if err != nil {
		return model.AuthChallenge{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.AuthChallenge])
	return row, wrapErr(err)
}

// SetAuthChallengeWebauthnSession attaches the library's in-flight state to a
// challenge that already exists, which is what asking for passkey options
// inside a sign-in that is already half done does. Starting the ceremony again
// replaces the state rather than adding a second challenge, so the attempt
// budget and the expiry of the sign-in are the ones the password step set.
func (s *Store) SetAuthChallengeWebauthnSession(ctx context.Context, id uuid.UUID, session []byte) error {
	tag, err := s.pool.Exec(ctx,
		"UPDATE auth_challenges SET webauthn_session = $2 WHERE id = $1 AND used_at IS NULL", id, session)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// FailAuthChallenge counts one wrong code against a challenge and returns how
// many attempts are left. The fifth failure leaves none, which burns it.
func (s *Store) FailAuthChallenge(ctx context.Context, id uuid.UUID, maxAttempts int) (int, error) {
	var attempts int
	err := s.pool.QueryRow(ctx,
		"UPDATE auth_challenges SET attempts = attempts + 1 WHERE id = $1 RETURNING attempts", id).Scan(&attempts)
	if err != nil {
		return 0, wrapErr(err)
	}
	if left := maxAttempts - attempts; left > 0 {
		return left, nil
	}
	return 0, nil
}

// ConsumeAuthChallenge spends a challenge in a single statement, so two
// requests presenting the same token cannot both finish the sign-in. The
// filters are GetLiveAuthChallenge's.
func (s *Store) ConsumeAuthChallenge(ctx context.Context, id uuid.UUID, now time.Time) error {
	tag, err := s.pool.Exec(ctx,
		"UPDATE auth_challenges SET used_at = $2 WHERE id = $1 AND used_at IS NULL AND expires_at > $2", id, now)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteUserAuthChallenges drops every challenge a person has outstanding,
// which is what removing their factors does.
func (s *Store) DeleteUserAuthChallenges(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM auth_challenges WHERE user_id = $1", userID)
	return wrapErr(err)
}

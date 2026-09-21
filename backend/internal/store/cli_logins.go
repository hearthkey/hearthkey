package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const cliLoginColumns = "id, secret_hash, user_code, label, started_from, status, sealed_token, kms_key_version, access_token_id, approved_by, created_at, expires_at" //nolint:gosec // column list, not a credential

// CreateCLILogin inserts a pending browser login.
func (s *Store) CreateCLILogin(ctx context.Context, secretHash []byte, userCode, label, startedFrom string, expiresAt time.Time) (model.CLILogin, error) {
	rows, err := s.pool.Query(ctx,
		"INSERT INTO cli_logins (secret_hash, user_code, label, started_from, expires_at) VALUES ($1, $2, $3, $4, $5) RETURNING "+cliLoginColumns,
		secretHash, userCode, label, startedFrom, expiresAt)
	if err != nil {
		return model.CLILogin{}, wrapErr(err)
	}
	l, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.CLILogin])
	return l, wrapErr(err)
}

// GetCLILogin returns a login by id, whatever its state.
func (s *Store) GetCLILogin(ctx context.Context, id uuid.UUID) (model.CLILogin, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+cliLoginColumns+" FROM cli_logins WHERE id = $1", id)
	if err != nil {
		return model.CLILogin{}, wrapErr(err)
	}
	l, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.CLILogin])
	return l, wrapErr(err)
}

// ListPendingCLILogins returns the browser logins still awaiting a decision,
// newest first, for the account page to show beside the live sessions. A
// pending login belongs to nobody yet: it is approved by whoever can read the
// user code the CLI printed, so the list is the instance's, not one person's.
//
// Expiry is a filter in the query, not a job: the sweep that deletes these
// rows is housekeeping, and this filter is the enforcement.
func (s *Store) ListPendingCLILogins(ctx context.Context, now time.Time) ([]model.CLILogin, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+cliLoginColumns+" FROM cli_logins WHERE status = 'pending' AND expires_at > $1 ORDER BY created_at DESC, id", now)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.CLILogin])
	return list, wrapErr(err)
}

// CountPendingCLILogins counts rows still awaiting a decision. Expiry is a
// filter here too, so a dead request is never counted as one somebody could
// still approve; the sweep that removes those rows is housekeeping, and this
// filter is the enforcement. It is the one expiry filter compared against the
// database's own clock rather than a moment passed in, because it answers no
// question about access: it only tells the sweep whether there is anything to
// do.
func (s *Store) CountPendingCLILogins(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM cli_logins WHERE status = 'pending' AND expires_at > now()").Scan(&n)
	return n, wrapErr(err)
}

// ApproveCLILogin moves a pending login to approved with the sealed session
// token the CLI will claim. It returns ErrConflict when the login is not
// pending, so two approvals cannot both succeed.
func (s *Store) ApproveCLILogin(ctx context.Context, id uuid.UUID, sealedToken []byte, kmsKeyVersion int, accessTokenID, approvedBy uuid.UUID) (model.CLILogin, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE cli_logins SET status = 'approved', sealed_token = $2, kms_key_version = $3, access_token_id = $4, approved_by = $5 "+
			"WHERE id = $1 AND status = 'pending' RETURNING "+cliLoginColumns,
		id, sealedToken, kmsKeyVersion, accessTokenID, approvedBy)
	if err != nil {
		return model.CLILogin{}, wrapErr(err)
	}
	l, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.CLILogin])
	if isNoRows(err) {
		return model.CLILogin{}, ErrConflict
	}
	return l, wrapErr(err)
}

// DenyCLILogin marks a pending login denied. ErrConflict when it is not pending.
func (s *Store) DenyCLILogin(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, "UPDATE cli_logins SET status = 'denied' WHERE id = $1 AND status = 'pending'", id)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

// DeleteCLILogin removes a login row. Deleting a missing row is not an error.
func (s *Store) DeleteCLILogin(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM cli_logins WHERE id = $1", id)
	return wrapErr(err)
}

// DeleteExpiredCLILogins removes every login past its expiry and returns the
// access token ids of approved ones that were never claimed, for revocation.
func (s *Store) DeleteExpiredCLILogins(ctx context.Context, now time.Time) ([]uuid.UUID, error) {
	rows, err := s.pool.Query(ctx, "DELETE FROM cli_logins WHERE expires_at <= $1 RETURNING access_token_id", now)
	if err != nil {
		return nil, wrapErr(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[*uuid.UUID])
	if err != nil {
		return nil, wrapErr(err)
	}
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id != nil {
			out = append(out, *id)
		}
	}
	return out, nil
}

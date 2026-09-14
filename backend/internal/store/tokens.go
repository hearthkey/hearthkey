package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const accessTokenColumns = "id, token_hash, principal_type, principal_id, expires_at, last_used_at, revoked_at, created_at" //nolint:gosec // column list, not a credential

// accessTokenRow is the flat shape pgx scans; the model nests the principal.
type accessTokenRow struct {
	ID            uuid.UUID
	TokenHash     []byte
	PrincipalType model.PrincipalType
	PrincipalID   uuid.UUID
	ExpiresAt     time.Time
	LastUsedAt    *time.Time
	RevokedAt     *time.Time
	CreatedAt     time.Time
}

func (r accessTokenRow) model() model.AccessToken {
	return model.AccessToken{
		ID:         r.ID,
		TokenHash:  r.TokenHash,
		Principal:  model.Principal{Type: r.PrincipalType, ID: r.PrincipalID},
		ExpiresAt:  r.ExpiresAt,
		LastUsedAt: r.LastUsedAt,
		RevokedAt:  r.RevokedAt,
		CreatedAt:  r.CreatedAt,
	}
}

// InsertAccessToken stores the hash of a freshly issued token. createdAt is
// when the token's absolute lifetime starts counting: now for a login, the
// approver's own login time for a session issued on their behalf.
func (s *Store) InsertAccessToken(ctx context.Context, tokenHash []byte, p model.Principal, createdAt, expiresAt time.Time) (model.AccessToken, error) {
	rows, err := s.pool.Query(ctx,
		"INSERT INTO access_tokens (token_hash, principal_type, principal_id, created_at, expires_at) VALUES ($1, $2, $3, $4, $5) RETURNING "+accessTokenColumns,
		tokenHash, p.Type, p.ID, createdAt, expiresAt)
	if err != nil {
		return model.AccessToken{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[accessTokenRow])
	return row.model(), wrapErr(err)
}

// GetAccessTokenByHash finds the row for a presented token, whatever its
// state; the caller decides whether it is still usable.
func (s *Store) GetAccessTokenByHash(ctx context.Context, tokenHash []byte) (model.AccessToken, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+accessTokenColumns+" FROM access_tokens WHERE token_hash = $1", tokenHash)
	if err != nil {
		return model.AccessToken{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[accessTokenRow])
	return row.model(), wrapErr(err)
}

// TouchAccessToken records a use and moves the expiry.
func (s *Store) TouchAccessToken(ctx context.Context, id uuid.UUID, usedAt, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, "UPDATE access_tokens SET last_used_at = $2, expires_at = $3 WHERE id = $1", id, usedAt, expiresAt)
	return wrapErr(err)
}

// RevokeAccessToken marks one token revoked. Revoking twice is not an error.
func (s *Store) RevokeAccessToken(ctx context.Context, id uuid.UUID, at time.Time) error {
	_, err := s.pool.Exec(ctx, "UPDATE access_tokens SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL", id, at)
	return wrapErr(err)
}

// RevokePrincipalTokens revokes every live token of a principal except the one
// named by keep (which may be uuid.Nil to revoke all). It returns how many it revoked.
func (s *Store) RevokePrincipalTokens(ctx context.Context, p model.Principal, keep uuid.UUID, at time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		"UPDATE access_tokens SET revoked_at = $4 WHERE principal_type = $1 AND principal_id = $2 AND id <> $3 AND revoked_at IS NULL",
		p.Type, p.ID, keep, at)
	if err != nil {
		return 0, wrapErr(err)
	}
	return tag.RowsAffected(), nil
}

// GetCaller resolves a presented token to the token row and the principal
// behind it in one call for the bearer middleware. It returns ErrNotFound
// when either the token or its principal is missing.
func (s *Store) GetCaller(ctx context.Context, tokenHash []byte) (model.AccessToken, *model.User, *model.Identity, error) {
	tok, err := s.GetAccessTokenByHash(ctx, tokenHash)
	if err != nil {
		return model.AccessToken{}, nil, nil, err
	}
	u, i, err := s.getPrincipal(ctx, tok.Principal)
	if err != nil {
		return model.AccessToken{}, nil, nil, err
	}
	return tok, u, i, nil
}

// CountLiveTokens returns, per principal type, how many tokens are neither
// revoked nor expired at now. Types with no live token are present with zero.
func (s *Store) CountLiveTokens(ctx context.Context, now time.Time) (map[model.PrincipalType]int, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT principal_type, count(*) FROM access_tokens WHERE revoked_at IS NULL AND expires_at > $1 GROUP BY principal_type", now)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	counts := map[model.PrincipalType]int{model.PrincipalUser: 0, model.PrincipalIdentity: 0}
	for rows.Next() {
		var t model.PrincipalType
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			return nil, wrapErr(err)
		}
		counts[t] = n
	}
	return counts, wrapErr(rows.Err())
}

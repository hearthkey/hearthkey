package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const accessTokenColumns = "id, token_hash, principal_type, principal_id, kind, label, user_agent, created_from, " + //nolint:gosec // column list, not a credential
	"auth_methods, mfa_at, stepped_up_at, expires_at, last_used_at, revoked_at, created_at"

// accessTokenRow is the flat shape pgx scans; the model nests the principal.
type accessTokenRow struct {
	ID            uuid.UUID
	TokenHash     []byte
	PrincipalType model.PrincipalType
	PrincipalID   uuid.UUID
	Kind          model.TokenKind
	Label         string
	UserAgent     string
	CreatedFrom   string
	AuthMethods   []string
	MFAAt         *time.Time
	SteppedUpAt   *time.Time
	ExpiresAt     time.Time
	LastUsedAt    *time.Time
	RevokedAt     *time.Time
	CreatedAt     time.Time
}

func (r accessTokenRow) model() model.AccessToken {
	methods := make(model.AuthMethods, 0, len(r.AuthMethods))
	for _, m := range r.AuthMethods {
		methods = append(methods, model.AuthMethod(m))
	}
	return model.AccessToken{
		ID:          r.ID,
		TokenHash:   r.TokenHash,
		Principal:   model.Principal{Type: r.PrincipalType, ID: r.PrincipalID},
		Kind:        r.Kind,
		Label:       r.Label,
		UserAgent:   r.UserAgent,
		CreatedFrom: r.CreatedFrom,
		AuthMethods: methods,
		MFAAt:       r.MFAAt,
		SteppedUpAt: r.SteppedUpAt,
		ExpiresAt:   r.ExpiresAt,
		LastUsedAt:  r.LastUsedAt,
		RevokedAt:   r.RevokedAt,
		CreatedAt:   r.CreatedAt,
	}
}

// NewAccessToken is what InsertAccessToken writes: the hash of a freshly
// issued token, who holds it, and what the login it came from looked like.
type NewAccessToken struct {
	TokenHash []byte
	Principal model.Principal
	Kind      model.TokenKind
	// Label describes a CLI session; empty for anything else.
	Label string
	// UserAgent and CreatedFrom are what the server saw at the login, already
	// truncated by the caller to what the columns hold.
	UserAgent   string
	CreatedFrom string
	// AuthMethods is what the login proved, and MFAAt when its second step
	// happened; both are the login path's to decide and neither is ever taken
	// from a request.
	AuthMethods model.AuthMethods
	MFAAt       *time.Time
	// CreatedAt is when the token's absolute lifetime starts counting: now for
	// a login, the approver's own login time for a session issued on their
	// behalf.
	CreatedAt time.Time
	ExpiresAt time.Time
}

// InsertAccessToken stores the hash of a freshly issued token.
func (s *Store) InsertAccessToken(ctx context.Context, in NewAccessToken) (model.AccessToken, error) {
	rows, err := s.pool.Query(ctx,
		"INSERT INTO access_tokens (token_hash, principal_type, principal_id, kind, label, user_agent, created_from, "+
			"auth_methods, mfa_at, created_at, expires_at) "+
			"VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING "+accessTokenColumns,
		in.TokenHash, in.Principal.Type, in.Principal.ID, in.Kind, in.Label, in.UserAgent, in.CreatedFrom,
		in.AuthMethods.Strings(), in.MFAAt, in.CreatedAt, in.ExpiresAt)
	if err != nil {
		return model.AccessToken{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[accessTokenRow])
	return row.model(), wrapErr(err)
}

// MarkAccessTokenSteppedUp records that this session has just re-proved
// itself, which is what the sensitive account routes require to be recent.
func (s *Store) MarkAccessTokenSteppedUp(ctx context.Context, id uuid.UUID, at time.Time) error {
	tag, err := s.pool.Exec(ctx, "UPDATE access_tokens SET stepped_up_at = $2 WHERE id = $1 AND revoked_at IS NULL", id, at)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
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
// named by keep, which must name a session that is staying. It returns how
// many it revoked. Revoking every one of them is RevokeAllPrincipalTokens,
// because a half-finished sign-in has to go with them.
func (s *Store) RevokePrincipalTokens(ctx context.Context, p model.Principal, keep uuid.UUID, at time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		"UPDATE access_tokens SET revoked_at = $4 WHERE principal_type = $1 AND principal_id = $2 AND id <> $3 AND revoked_at IS NULL",
		p.Type, p.ID, keep, at)
	if err != nil {
		return 0, wrapErr(err)
	}
	return tag.RowsAffected(), nil
}

// RevokeAllPrincipalTokens revokes every live token of a principal, keeping
// none, and for a person deletes the sign-ins they have half finished, in one
// transaction. Signing out everywhere is one of the places every session of a
// person goes, so a challenge started before it must not still be finishable
// into a session afterwards; an identity has none.
func (s *Store) RevokeAllPrincipalTokens(ctx context.Context, p model.Principal, at time.Time) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		"UPDATE access_tokens SET revoked_at = $3 WHERE principal_type = $1 AND principal_id = $2 AND revoked_at IS NULL",
		p.Type, p.ID, at)
	if err != nil {
		return 0, wrapErr(err)
	}
	if p.Type == model.PrincipalUser {
		if _, err := tx.Exec(ctx, "DELETE FROM auth_challenges WHERE user_id = $1", p.ID); err != nil {
			return 0, wrapErr(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, wrapErr(err)
	}
	return tag.RowsAffected(), nil
}

// ListUserSessions returns the live tokens of one user, newest first: what
// the account page lists. The token hash comes back with the row like any
// other column and the caller leaves it behind; nothing derived from a token
// is ever shown.
//
// Expiry is a filter here rather than a job: the cleanup job the design plans
// is housekeeping for long-dead rows, and this filter stays as the
// enforcement, so a session never appears because a job has not run.
func (s *Store) ListUserSessions(ctx context.Context, userID uuid.UUID, now time.Time) ([]model.AccessToken, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+accessTokenColumns+" FROM access_tokens "+
			"WHERE principal_type = $1 AND principal_id = $2 AND revoked_at IS NULL AND expires_at > $3 "+
			"ORDER BY created_at DESC, id",
		model.PrincipalUser, userID, now)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[accessTokenRow])
	if err != nil {
		return nil, wrapErr(err)
	}
	out := make([]model.AccessToken, 0, len(list))
	for _, row := range list {
		out = append(out, row.model())
	}
	return out, nil
}

// RevokeUserAccessToken revokes one live token of one user. It answers
// ErrNotFound when the token is unknown, someone else's, already revoked or
// expired alike, so nobody learns anything about another person's sessions.
// Expiry is a filter here for the reason above.
func (s *Store) RevokeUserAccessToken(ctx context.Context, userID, id uuid.UUID, at time.Time) error {
	tag, err := s.pool.Exec(ctx,
		"UPDATE access_tokens SET revoked_at = $4 WHERE id = $3 AND principal_type = $1 AND principal_id = $2 "+
			"AND revoked_at IS NULL AND expires_at > $4",
		model.PrincipalUser, userID, id, at)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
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
//
// Expiry is a filter here rather than a job, as it is everywhere a token is
// read: the cleanup job the design plans is housekeeping for long-dead rows,
// and this filter stays.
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

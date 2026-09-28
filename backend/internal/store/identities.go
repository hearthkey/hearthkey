package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const identityColumns = "id, name, client_id, client_secret_hash, last_login_at, created_at, updated_at" //nolint:gosec // column list, not a credential

// GetIdentity looks an identity up by id.
func (s *Store) GetIdentity(ctx context.Context, id uuid.UUID) (model.Identity, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+identityColumns+" FROM identities WHERE id = $1", id)
	if err != nil {
		return model.Identity{}, wrapErr(err)
	}
	i, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Identity])
	return i, wrapErr(err)
}

// GetIdentityByClientID looks an identity up by the client id it logs in with.
func (s *Store) GetIdentityByClientID(ctx context.Context, clientID uuid.UUID) (model.Identity, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+identityColumns+" FROM identities WHERE client_id = $1", clientID)
	if err != nil {
		return model.Identity{}, wrapErr(err)
	}
	i, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Identity])
	return i, wrapErr(err)
}

// IdentityCursorKey is the sort key an identity listing pages on: the name
// and the id, in that order.
func IdentityCursorKey(i model.Identity) string { return i.Name + "\x1f" + i.ID.String() }

// ListIdentities returns identities in name order whose name contains search
// (every one when it is empty), at most limit rows, resuming after the cursor
// key, and how many that is across every page.
func (s *Store) ListIdentities(ctx context.Context, search, after string, limit int) ([]model.Identity, int, error) {
	l := newListing("identities")
	l.where(searchAny(search, &l.args, "name"))
	name, id := splitCursor(after)
	return listPage(ctx, s, l, columns(identityColumns), "name, id", afterPair("name", "id", name, id), limit,
		pgx.RowToStructByName[model.Identity])
}

// GetIdentitiesByID returns the identities with these ids, in name order, for
// naming a page of memberships in one query rather than one per row. Ids that
// match nothing are simply absent.
func (s *Store) GetIdentitiesByID(ctx context.Context, ids []uuid.UUID) ([]model.Identity, error) {
	if len(ids) == 0 {
		return []model.Identity{}, nil
	}
	rows, err := s.pool.Query(ctx, "SELECT "+identityColumns+" FROM identities WHERE id = ANY($1) ORDER BY name", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.Identity])
	return list, wrapErr(err)
}

// CreateIdentity inserts an identity; the database assigns its client id.
// A taken name is ErrConflict.
func (s *Store) CreateIdentity(ctx context.Context, name, secretHash string) (model.Identity, error) {
	rows, err := s.pool.Query(ctx,
		"INSERT INTO identities (name, client_secret_hash) VALUES ($1, $2) RETURNING "+identityColumns,
		name, secretHash)
	if err != nil {
		return model.Identity{}, wrapErr(err)
	}
	i, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Identity])
	return i, wrapErr(err)
}

// UpdateIdentity renames an identity; a nil name leaves it alone. ErrNotFound
// if the identity is gone, ErrConflict if the new name is taken.
func (s *Store) UpdateIdentity(ctx context.Context, id uuid.UUID, name *string) (model.Identity, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE identities SET name = COALESCE($2, name) WHERE id = $1 RETURNING "+identityColumns,
		id, name)
	if err != nil {
		return model.Identity{}, wrapErr(err)
	}
	i, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Identity])
	return i, wrapErr(err)
}

// UpdateIdentitySecret replaces the client secret hash. ErrNotFound if the
// identity is gone.
func (s *Store) UpdateIdentitySecret(ctx context.Context, id uuid.UUID, secretHash string) (model.Identity, error) {
	rows, err := s.pool.Query(ctx, "UPDATE identities SET client_secret_hash = $2 WHERE id = $1 RETURNING "+identityColumns, id, secretHash)
	if err != nil {
		return model.Identity{}, wrapErr(err)
	}
	i, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Identity])
	return i, wrapErr(err)
}

// TouchIdentityLogin records a successful login.
func (s *Store) TouchIdentityLogin(ctx context.Context, id uuid.UUID, at time.Time) error {
	_, err := s.pool.Exec(ctx, "UPDATE identities SET last_login_at = $2 WHERE id = $1", id, at)
	return wrapErr(err)
}

// DeleteIdentity removes an identity and revokes its live tokens in one
// transaction, so no token outlives its principal. It returns how many
// tokens were revoked; ErrNotFound if the identity did not exist.
func (s *Store) DeleteIdentity(ctx context.Context, id uuid.UUID, at time.Time) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, "DELETE FROM identities WHERE id = $1", id)
	if err != nil {
		return 0, wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return 0, ErrNotFound
	}
	revoked, err := tx.Exec(ctx,
		"UPDATE access_tokens SET revoked_at = $3 WHERE principal_type = $1 AND principal_id = $2 AND revoked_at IS NULL",
		model.PrincipalIdentity, id, at)
	if err != nil {
		return 0, wrapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, wrapErr(err)
	}
	return revoked.RowsAffected(), nil
}

// CountIdentities returns how many identities exist, for the metrics gauge.
func (s *Store) CountIdentities(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM identities").Scan(&n)
	return n, wrapErr(err)
}

package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

const identityColumns = "id, name, client_id, client_secret_hash, last_login_at, created_by AS created_by_id, organization_id, created_at, updated_at" //nolint:gosec // column list, not a credential

// IdentityFilter narrows identities to the ones somebody manages. ManagedBy
// nil is every identity, which is what an instance administrator manages;
// otherwise it is the ones that person created and every one owned by an
// organization in Organizations, where they hold the identity permission the
// call needs. Owner then narrows to one owner. Who manages what is decided by
// the caller from internal/authz; this is only the predicate.
type IdentityFilter struct {
	ManagedBy     *uuid.UUID
	Organizations []uuid.UUID
	Owner         OwnerFilter
}

// managedBy is the predicate for an IdentityFilter, binding its values: every
// row when ManagedBy is nil, else the rows that person created and the rows
// owned by the organizations named. A row whose creator is unknown and that
// no organization owns matches only the first, so the administrators alone
// manage it.
func (f IdentityFilter) managedBy(args *[]any) string {
	*args = append(*args, f.ManagedBy)
	n := len(*args)
	orgs := f.Organizations
	if orgs == nil {
		orgs = []uuid.UUID{}
	}
	*args = append(*args, orgs)
	m := len(*args)
	return fmt.Sprintf("($%d::uuid IS NULL OR created_by = $%d OR organization_id = ANY($%d::uuid[])) AND %s",
		n, n, m, f.Owner.predicate("organization_id", args))
}

// GetIdentity looks an identity up by id.
func (s *Store) GetIdentity(ctx context.Context, id uuid.UUID) (model.Identity, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+identityColumns+" FROM identities WHERE id = $1", id)
	if err != nil {
		return model.Identity{}, wrapErr(err)
	}
	i, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Identity])
	return i, wrapErr(err)
}

// GetManagedIdentity looks an identity up by id among the ones f selects. One
// the filter leaves out is ErrNotFound, exactly like one that does not exist.
func (s *Store) GetManagedIdentity(ctx context.Context, id uuid.UUID, f IdentityFilter) (model.Identity, error) {
	args := []any{id}
	pred := f.managedBy(&args)
	rows, err := s.pool.Query(ctx, "SELECT "+identityColumns+" FROM identities WHERE id = $1 AND "+pred, args...)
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

// ListIdentities returns the identities f selects in name order whose name
// contains search (every one when it is empty), one page of them, and how
// many that is across every page.
func (s *Store) ListIdentities(ctx context.Context, f IdentityFilter, search string, page PageQuery) (Paged[model.Identity], error) {
	l := newListing("identities")
	l.where(f.managedBy(&l.args), searchAny(search, &l.args, "name"))
	name, id := splitCursor(page.After)
	return listPage(ctx, s, l, columns(identityColumns), "name, id", afterPair("name", "id", name, id), page,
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

// CreateIdentity inserts an identity made by createdBy (nil when nobody is
// recorded) and owned by owner (nil for an instance-level one); the database
// assigns its client id. A taken name is ErrConflict.
func (s *Store) CreateIdentity(ctx context.Context, name, secretHash string, createdBy, owner *uuid.UUID) (model.Identity, error) {
	rows, err := s.pool.Query(ctx,
		"INSERT INTO identities (name, client_secret_hash, created_by, organization_id) VALUES ($1, $2, $3, $4) RETURNING "+identityColumns,
		name, secretHash, createdBy, owner)
	if err != nil {
		return model.Identity{}, wrapErr(err)
	}
	i, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Identity])
	return i, wrapErr(err)
}

// UpdateIdentity renames an identity f selects; a nil name leaves it alone.
// ErrNotFound if the identity is gone or f leaves it out, ErrConflict if the
// new name is taken.
func (s *Store) UpdateIdentity(ctx context.Context, id uuid.UUID, f IdentityFilter, name *string) (model.Identity, error) {
	args := []any{id, name}
	pred := f.managedBy(&args)
	rows, err := s.pool.Query(ctx,
		"UPDATE identities SET name = COALESCE($2, name) WHERE id = $1 AND "+pred+" RETURNING "+identityColumns,
		args...)
	if err != nil {
		return model.Identity{}, wrapErr(err)
	}
	i, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Identity])
	return i, wrapErr(err)
}

// UpdateIdentitySecret replaces the client secret hash of an identity f
// selects. ErrNotFound if the identity is gone or f leaves it out.
func (s *Store) UpdateIdentitySecret(ctx context.Context, id uuid.UUID, f IdentityFilter, secretHash string) (model.Identity, error) {
	args := []any{id, secretHash}
	pred := f.managedBy(&args)
	rows, err := s.pool.Query(ctx,
		"UPDATE identities SET client_secret_hash = $2 WHERE id = $1 AND "+pred+" RETURNING "+identityColumns, args...)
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

// DeleteIdentity removes an identity f selects and revokes its live tokens in
// one transaction, so no token outlives its principal. It returns the row as
// it was and how many tokens were revoked; ErrNotFound if the identity did
// not exist or f leaves it out.
func (s *Store) DeleteIdentity(ctx context.Context, id uuid.UUID, f IdentityFilter, at time.Time) (model.Identity, int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Identity{}, 0, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	args := []any{id}
	pred := f.managedBy(&args)
	rows, err := tx.Query(ctx, "DELETE FROM identities WHERE id = $1 AND "+pred+" RETURNING "+identityColumns, args...)
	if err != nil {
		return model.Identity{}, 0, wrapErr(err)
	}
	gone, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Identity])
	if err != nil {
		return model.Identity{}, 0, wrapErr(err)
	}
	revoked, err := tx.Exec(ctx,
		"UPDATE access_tokens SET revoked_at = $3 WHERE principal_type = $1 AND principal_id = $2 AND revoked_at IS NULL",
		model.PrincipalIdentity, id, at)
	if err != nil {
		return model.Identity{}, 0, wrapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Identity{}, 0, wrapErr(err)
	}
	return gone, revoked.RowsAffected(), nil
}

// CountIdentities returns how many identities exist, for the metrics gauge.
func (s *Store) CountIdentities(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM identities").Scan(&n)
	return n, wrapErr(err)
}

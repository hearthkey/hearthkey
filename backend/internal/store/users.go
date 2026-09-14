package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const userColumns = "id, email, password_hash, first_name, last_name, display_name, created_at, updated_at"

// CountUsers returns how many user rows exist. Setup is allowed only at zero.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n)
	return n, wrapErr(err)
}

// CreateFirstUser inserts the admin user if and only if the table is empty.
// It returns ErrConflict when a user already exists. A transaction-scoped
// advisory lock serialises concurrent setup calls so exactly one wins.
func (s *Store) CreateFirstUser(ctx context.Context, email, passwordHash, firstName, lastName, displayName string) (model.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('users_setup'))"); err != nil {
		return model.User{}, wrapErr(err)
	}
	var n int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil {
		return model.User{}, wrapErr(err)
	}
	if n > 0 {
		return model.User{}, ErrConflict
	}
	rows, err := tx.Query(ctx,
		"INSERT INTO users (email, password_hash, first_name, last_name, display_name) VALUES ($1, $2, $3, $4, $5) RETURNING "+userColumns,
		email, passwordHash, firstName, lastName, displayName)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.User{}, wrapErr(err)
	}
	return u, nil
}

// GetUserByEmail looks a user up by exact (lowercased) email.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (model.User, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+userColumns+" FROM users WHERE email = $1", email)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	return u, wrapErr(err)
}

// GetUser looks a user up by id.
func (s *Store) GetUser(ctx context.Context, id uuid.UUID) (model.User, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+userColumns+" FROM users WHERE id = $1", id)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	return u, wrapErr(err)
}

// UpdateUserPassword replaces the stored hash. ErrNotFound if the user is gone.
func (s *Store) UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	tag, err := s.pool.Exec(ctx, "UPDATE users SET password_hash = $2 WHERE id = $1", id, passwordHash)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// getPrincipal loads the row a principal points at.
func (s *Store) getPrincipal(ctx context.Context, p model.Principal) (*model.User, *model.Identity, error) {
	switch p.Type {
	case model.PrincipalUser:
		u, err := s.GetUser(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		return &u, nil, nil
	case model.PrincipalIdentity:
		i, err := s.GetIdentity(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		return nil, &i, nil
	}
	return nil, nil, fmt.Errorf("%w: unknown principal type %q", errors.ErrUnsupported, p.Type)
}

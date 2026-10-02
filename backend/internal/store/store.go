// Package store is the data access layer over PostgreSQL. Every query the
// server runs lives here, so access rules that belong in SQL (allow patterns,
// soft deletes) are applied in one place.
package store

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a row does not exist or the caller may not see it.
var ErrNotFound = errors.New("store: not found")

// ErrConflict is returned when a unique constraint rejects a write.
var ErrConflict = errors.New("store: conflict")

// ErrTargetInvalid is a grant for the projects of an organization written on
// a membership that is not an organization's.
var ErrTargetInvalid = errors.New("store: target invalid")

// ErrRoleOutOfScope is a role assignment naming a custom role that does not
// belong where the membership may use it.
var ErrRoleOutOfScope = errors.New("store: role out of scope")

// ErrNotEmpty is returned when a folder that still holds something is
// deleted without asking for the subtree.
var ErrNotEmpty = errors.New("store: not empty")

// ErrRootFolder is returned when an environment's root folder is deleted,
// renamed or moved; it exists, unnamed, for as long as the environment does.
var ErrRootFolder = errors.New("store: root folder")

// ErrFolderIntoSelf is returned when a folder is moved into itself or into a
// folder inside it, which would cut the subtree out of the tree.
var ErrFolderIntoSelf = errors.New("store: folder moved into itself")

// Store runs queries against a connection pool.
type Store struct {
	pool *pgxpool.Pool
}

// New wraps a pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// wrapErr maps driver errors onto the package's sentinel errors.
func wrapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	// 23505 is a unique constraint; 23001 is a RESTRICT that stopped a delete,
	// which is the same answer to a caller: something already there says no.
	if errors.As(err, &pgErr) && (pgErr.Code == "23505" || pgErr.Code == "23001") {
		return ErrConflict
	}
	return err
}

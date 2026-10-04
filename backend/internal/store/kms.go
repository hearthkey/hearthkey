package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

const kmsKeyColumns = "id, version, wrapped_key, active, created_at"

// ListKMSKeys returns every data key row, oldest version first.
func (s *Store) ListKMSKeys(ctx context.Context) ([]model.KMSKey, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+kmsKeyColumns+" FROM kms_keys ORDER BY version")
	if err != nil {
		return nil, wrapErr(err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.KMSKey])
	return keys, wrapErr(err)
}

// InsertKMSKey stores a wrapped data key. It returns ErrConflict when the
// version exists or when active is true and another row is already active.
func (s *Store) InsertKMSKey(ctx context.Context, version int, wrappedKey []byte, active bool) (model.KMSKey, error) {
	rows, err := s.pool.Query(ctx,
		"INSERT INTO kms_keys (version, wrapped_key, active) VALUES ($1, $2, $3) RETURNING "+kmsKeyColumns,
		version, wrappedKey, active)
	if err != nil {
		return model.KMSKey{}, wrapErr(err)
	}
	key, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.KMSKey])
	return key, wrapErr(err)
}

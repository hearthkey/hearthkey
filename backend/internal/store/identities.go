package store

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const identityColumns = "id, name, client_id, client_secret_hash, allow_patterns, last_login_at, created_at, updated_at"

// GetIdentity looks an identity up by id.
func (s *Store) GetIdentity(ctx context.Context, id uuid.UUID) (model.Identity, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+identityColumns+" FROM identities WHERE id = $1", id)
	if err != nil {
		return model.Identity{}, wrapErr(err)
	}
	i, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Identity])
	return i, wrapErr(err)
}

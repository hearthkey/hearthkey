package store

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const photoColumns = "p.user_id, p.content_type, p.bytes, p.sha256, p.updated_at"

// SetUserPhoto stores the re-encoded photo, replacing whatever the person
// had. Only the server's own encoding is ever written here, so content_type
// is the one the constraint allows. updated_at is the database's, from the
// column default and the trigger, as everywhere else.
func (s *Store) SetUserPhoto(ctx context.Context, photo model.UserPhoto) error {
	_, err := s.pool.Exec(ctx,
		"INSERT INTO user_photos (user_id, content_type, bytes, sha256) VALUES ($1, $2, $3, $4) "+
			"ON CONFLICT (user_id) DO UPDATE SET content_type = EXCLUDED.content_type, bytes = EXCLUDED.bytes, "+
			"sha256 = EXCLUDED.sha256",
		photo.UserID, photo.ContentType, photo.Bytes, photo.SHA256)
	return wrapErr(err)
}

// GetUserPhoto returns a person's photo, or ErrNotFound when they have none.
func (s *Store) GetUserPhoto(ctx context.Context, userID uuid.UUID) (model.UserPhoto, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+photoColumns+" FROM user_photos p WHERE p.user_id = $1", userID)
	if err != nil {
		return model.UserPhoto{}, wrapErr(err)
	}
	photo, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.UserPhoto])
	return photo, wrapErr(err)
}

// DeleteUserPhoto removes a person's photo and reports whether there was one.
// Removing a photo nobody has is not a failure: the end state is what the
// caller asked for.
func (s *Store) DeleteUserPhoto(ctx context.Context, userID uuid.UUID) (bool, error) {
	tag, err := s.pool.Exec(ctx, "DELETE FROM user_photos WHERE user_id = $1", userID)
	if err != nil {
		return false, wrapErr(err)
	}
	return tag.RowsAffected() > 0, nil
}

package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

const passkeyColumns = "id, user_id, credential_id, public_key, sign_count, aaguid, transports, " +
	"backup_eligible, backup_state, name, last_used_at, created_at"

// NewPasskey is the credential a finished registration writes. Everything in
// it came from the authenticator except the name, which the person chose.
type NewPasskey struct {
	UserID         uuid.UUID
	CredentialID   []byte
	PublicKey      []byte
	SignCount      int64
	AAGUID         []byte
	Transports     []string
	BackupEligible bool
	BackupState    bool
	Name           string
}

// CreatePasskey stores a verified credential. ErrConflict means the
// credential id is already registered, which excludeCredentials is meant to
// stop the authenticator from doing and which is refused rather than moved to
// another account.
func (s *Store) CreatePasskey(ctx context.Context, in NewPasskey) (model.UserPasskey, error) {
	transports := in.Transports
	if transports == nil {
		transports = []string{}
	}
	rows, err := s.pool.Query(ctx,
		"INSERT INTO user_passkeys (user_id, credential_id, public_key, sign_count, aaguid, transports, "+
			"backup_eligible, backup_state, name) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING "+passkeyColumns,
		in.UserID, in.CredentialID, in.PublicKey, in.SignCount, in.AAGUID, transports,
		in.BackupEligible, in.BackupState, in.Name)
	if err != nil {
		return model.UserPasskey{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.UserPasskey])
	return row, wrapErr(err)
}

// ListPasskeys returns a person's credentials, oldest first, which is the
// order they were registered in and the one the account page shows.
func (s *Store) ListPasskeys(ctx context.Context, userID uuid.UUID) ([]model.UserPasskey, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+passkeyColumns+" FROM user_passkeys WHERE user_id = $1 ORDER BY created_at, id", userID)
	if err != nil {
		return nil, wrapErr(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.UserPasskey])
	return out, wrapErr(err)
}

// GetPasskeyByCredentialID finds the one credential with this id, whoever it
// belongs to. It is how a passkey-first sign-in learns who is signing in;
// credential_id is unique across the instance, so it names at most one person.
func (s *Store) GetPasskeyByCredentialID(ctx context.Context, credentialID []byte) (model.UserPasskey, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+passkeyColumns+" FROM user_passkeys WHERE credential_id = $1", credentialID)
	if err != nil {
		return model.UserPasskey{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.UserPasskey])
	return row, wrapErr(err)
}

// CountPasskeys returns how many credentials a person holds.
func (s *Store) CountPasskeys(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM user_passkeys WHERE user_id = $1", userID).Scan(&n)
	return n, wrapErr(err)
}

// CountPasskeysFor answers, for a page of people at once, how many
// credentials each of them holds, so a listing costs one query rather than
// one per person. Ids with none are absent from the map.
func (s *Store) CountPasskeysFor(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT user_id, count(*) FROM user_passkeys WHERE user_id = ANY($1) GROUP BY user_id", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id uuid.UUID
			n  int
		)
		if err := rows.Scan(&id, &n); err != nil {
			return nil, wrapErr(err)
		}
		out[id] = n
	}
	return out, wrapErr(rows.Err())
}

// RenamePasskey changes what one of a person's credentials is called. The
// query is scoped to the owner, so one person learns nothing about another's:
// somebody else's id is ErrNotFound like an unknown one.
func (s *Store) RenamePasskey(ctx context.Context, userID, id uuid.UUID, name string) (model.UserPasskey, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE user_passkeys SET name = $3 WHERE user_id = $1 AND id = $2 RETURNING "+passkeyColumns,
		userID, id, name)
	if err != nil {
		return model.UserPasskey{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.UserPasskey])
	return row, wrapErr(err)
}

// DeletePasskey removes one of a person's credentials, scoped to the owner
// for the reason RenamePasskey is.
func (s *Store) DeletePasskey(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, "DELETE FROM user_passkeys WHERE user_id = $1 AND id = $2", userID, id)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UsePasskey records one accepted assertion: the authenticator's new counter,
// the backup state it reported this time, and the moment. The counter is
// moved forward in the statement that checks it is still ahead, so two
// requests replaying one assertion cannot both win and a counter that went
// backwards is ErrNotFound — the clone signal, which the caller refuses.
//
// A counter of zero is how an authenticator says it keeps none; the predicate
// lets that case through, since it is not movement backwards.
func (s *Store) UsePasskey(ctx context.Context, id uuid.UUID, signCount int64, backupState bool, at time.Time) error {
	tag, err := s.pool.Exec(ctx,
		"UPDATE user_passkeys SET sign_count = $2, backup_state = $3, last_used_at = $4 "+
			"WHERE id = $1 AND (sign_count < $2 OR ($2 = 0 AND sign_count = 0))",
		id, signCount, backupState, at)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

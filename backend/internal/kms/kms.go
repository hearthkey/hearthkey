// Package kms manages the data keys that seal secret values.
//
// Root key (environment) → data key (kms_keys, wrapped under the root key) →
// secret values (secret_versions, sealed under a data key with the secret's
// id and version as associated data). On first start Load generates a data
// key; on every later start it unwraps the stored keys into memory and
// refuses to run if the root key cannot open them.
package kms

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/crypto"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// ErrRootKeyMismatch means the configured root key did not create this database.
var ErrRootKeyMismatch = errors.New("root key does not unwrap the stored data key")

// ErrNoActiveKey means kms_keys has rows but none is marked active.
var ErrNoActiveKey = errors.New("no active data key")

// ErrUnknownKeyVersion means a secret version names a data key that is not loaded.
var ErrUnknownKeyVersion = errors.New("unknown data key version")

// Ring holds the unwrapped data keys for the life of the process.
type Ring struct {
	active int
	keys   map[int]*crypto.Key
}

// Load unwraps every data key under root, generating the first one when the
// database is new. The returned error on a mismatch says which side is
// probably wrong so an operator restoring a backup gets a useful message.
func Load(ctx context.Context, st *store.Store, root *crypto.Key, log *slog.Logger) (*Ring, error) {
	rows, err := st.ListKMSKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("list data keys: %w", err)
	}
	if len(rows) == 0 {
		rows, err = bootstrap(ctx, st, root, log)
		if err != nil {
			return nil, err
		}
	}

	ring := &Ring{keys: make(map[int]*crypto.Key, len(rows))}
	for _, row := range rows {
		raw, err := crypto.Open(root, row.WrappedKey)
		if err != nil {
			return nil, fmt.Errorf("%w (version %d): HEARTHKEY_ROOT_ENCRYPTION_KEY is not the key this database was encrypted with; "+
				"check that the database and the root key come from the same install or backup", ErrRootKeyMismatch, row.Version)
		}
		if len(raw) != crypto.KeySize {
			return nil, fmt.Errorf("data key version %d: unwrapped to %d bytes, want %d", row.Version, len(raw), crypto.KeySize)
		}
		var k crypto.Key
		copy(k[:], raw)
		ring.keys[row.Version] = &k
		if row.Active {
			ring.active = row.Version
		}
	}
	if ring.active == 0 {
		return nil, ErrNoActiveKey
	}
	log.Info("data keys loaded", "active", ring.active, "count", len(ring.keys))
	return ring, nil
}

// bootstrap creates data key version 1. Two servers starting against an empty
// database at once race on the unique version; the loser reads the winner's row.
func bootstrap(ctx context.Context, st *store.Store, root *crypto.Key, log *slog.Logger) ([]model.KMSKey, error) {
	dataKey, err := crypto.NewKey()
	if err != nil {
		return nil, fmt.Errorf("generate data key: %w", err)
	}
	wrapped, err := crypto.Seal(root, dataKey[:])
	if err != nil {
		return nil, fmt.Errorf("wrap data key: %w", err)
	}
	row, err := st.InsertKMSKey(ctx, 1, wrapped, true)
	switch {
	case errors.Is(err, store.ErrConflict):
		rows, err := st.ListKMSKeys(ctx)
		if err != nil {
			return nil, fmt.Errorf("list data keys: %w", err)
		}
		return rows, nil
	case err != nil:
		return nil, fmt.Errorf("store data key: %w", err)
	}
	log.Info("generated data key", "version", row.Version)
	return []model.KMSKey{row}, nil
}

// ActiveVersion is the data key version new secret values are sealed under.
func (r *Ring) ActiveVersion() int { return r.active }

// secretAD is what a sealed secret value is bound to: the row that holds it,
// named by the secret's id and the version number, never by its address. It is
// unique per row, so a blob cannot be transplanted to another secret or to
// another version of the same one, and it survives a rename or a move without
// the value being opened and sealed again.
//
// "hk:v2:" is domain separation and the version a later scheme would move
// from. There is one scheme and nothing to convert: no ciphertext predates it.
func secretAD(secretID uuid.UUID, version int) string {
	return "hk:v2:" + secretID.String() + ":" + strconv.Itoa(version)
}

// SealSecret encrypts a secret value under the active data key, binding it to
// the secret's id and the version about to hold it. It returns the blob and
// the version of the data key that must be stored alongside it. The caller
// must know both before it seals, which is why a new secret's row is inserted
// first, inside the same transaction as its first version.
func (r *Ring) SealSecret(secretID uuid.UUID, version int, value []byte) ([]byte, int, error) {
	return r.Seal(secretAD(secretID, version), value)
}

// OpenSecret decrypts the value of one stored version, under the data key
// version recorded on it and bound to the secret id and version of the row it
// came from. A blob moved to another row therefore fails to open.
func (r *Ring) OpenSecret(v model.SecretVersion) ([]byte, error) {
	return r.Open(secretAD(v.SecretID, v.Version), v.KMSKeyVersion, v.Ciphertext)
}

// Seal encrypts a value under the active data key with ad as associated data,
// for the sealed things that are not secret values: a CLI login's session
// token. A secret value goes through SealSecret, which builds its associated
// data itself so that no caller can weaken the binding.
func (r *Ring) Seal(ad string, value []byte) ([]byte, int, error) {
	blob, err := crypto.SealAD(r.keys[r.active], value, []byte(ad))
	if err != nil {
		return nil, 0, err
	}
	return blob, r.active, nil
}

// Open decrypts a blob sealed by Seal under the given data key version with
// the same associated data.
func (r *Ring) Open(ad string, kmsKeyVersion int, blob []byte) ([]byte, error) {
	k, ok := r.keys[kmsKeyVersion]
	if !ok {
		return nil, fmt.Errorf("%w: %d", ErrUnknownKeyVersion, kmsKeyVersion)
	}
	return crypto.OpenAD(k, blob, []byte(ad))
}

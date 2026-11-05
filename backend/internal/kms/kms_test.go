package kms

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/crypto"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func mustKey(t *testing.T) *crypto.Key {
	t.Helper()
	k, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestLoadBootstrapsThenReuses(t *testing.T) {
	t.Parallel()
	pool := testdb.Open(t)
	ctx := context.Background()
	st := store.New(pool)
	root := mustKey(t)

	first, err := Load(ctx, st, root, quiet)
	if err != nil {
		t.Fatalf("first start: %v", err)
	}
	if first.ActiveVersion() != 1 {
		t.Fatalf("active version %d, want 1", first.ActiveVersion())
	}
	secret := uuid.New()
	blob, version, err := first.SealSecret(secret, 1, []byte("hunter2"))
	if err != nil {
		t.Fatal(err)
	}
	if version != 1 {
		t.Fatalf("sealed under version %d", version)
	}
	stored := model.SecretVersion{SecretID: secret, Version: 1, KMSKeyVersion: version, Ciphertext: blob}

	// A restart with the same root key unwraps the same data key and adds no rows.
	second, err := Load(ctx, st, root, quiet)
	if err != nil {
		t.Fatalf("second start: %v", err)
	}
	value, err := second.OpenSecret(stored)
	if err != nil || string(value) != "hunter2" {
		t.Fatalf("open after restart: %q, %v", value, err)
	}
	rows, err := st.ListKMSKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || !rows[0].Active || len(rows[0].WrappedKey) != crypto.NonceSize+crypto.KeySize+crypto.TagSize {
		t.Fatalf("unexpected kms_keys rows: %+v", rows)
	}

	// The binding is the row: another secret's id and another version of the
	// same secret both fail, and so does an unknown data key.
	elsewhere := stored
	elsewhere.SecretID = uuid.New()
	if _, err := second.OpenSecret(elsewhere); !errors.Is(err, crypto.ErrDecrypt) {
		t.Errorf("another secret: %v", err)
	}
	later := stored
	later.Version = 2
	if _, err := second.OpenSecret(later); !errors.Is(err, crypto.ErrDecrypt) {
		t.Errorf("another version: %v", err)
	}
	unknown := stored
	unknown.KMSKeyVersion = 2
	if _, err := second.OpenSecret(unknown); !errors.Is(err, ErrUnknownKeyVersion) {
		t.Errorf("unknown data key version: %v", err)
	}
}

// The associated data is exactly "hk:v2:" ‖ secret id ‖ ":" ‖ version. Its
// bytes are pinned here because changing them makes every stored value
// unreadable, and there is no second scheme to fall back to.
func TestSecretAssociatedDataIsPinned(t *testing.T) {
	t.Parallel()
	pool := testdb.Open(t)
	ctx := context.Background()
	st := store.New(pool)

	ring, err := Load(ctx, st, mustKey(t), quiet)
	if err != nil {
		t.Fatal(err)
	}
	secret := uuid.MustParse("6b9f0f1c-25a4-4d3f-9a1e-0c1d2e3f4a5b")
	blob, _, err := ring.SealSecret(secret, 7, []byte("hunter2"))
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("hk:v2:6b9f0f1c-25a4-4d3f-9a1e-0c1d2e3f4a5b:7")
	value, err := crypto.OpenAD(ring.keys[ring.ActiveVersion()], blob, want)
	if err != nil || string(value) != "hunter2" {
		t.Fatalf("associated data is not %q: %q %v", want, value, err)
	}
}

// Seal and Open are the general pair the CLI login rows use; they bind
// whatever the caller names and share the ring's data keys.
func TestSealAndOpenWithOwnAssociatedData(t *testing.T) {
	t.Parallel()
	pool := testdb.Open(t)
	ctx := context.Background()
	st := store.New(pool)

	ring, err := Load(ctx, st, mustKey(t), quiet)
	if err != nil {
		t.Fatal(err)
	}
	blob, version, err := ring.Seal("cli-login/1", []byte("token"))
	if err != nil {
		t.Fatal(err)
	}
	if v, err := ring.Open("cli-login/1", version, blob); err != nil || string(v) != "token" {
		t.Fatalf("round trip: %q %v", v, err)
	}
	if _, err := ring.Open("cli-login/2", version, blob); !errors.Is(err, crypto.ErrDecrypt) {
		t.Errorf("another login row: %v", err)
	}
}

// A database sealed under one root key must refuse to start under another,
// with a message that points at the root key.
func TestLoadRejectsWrongRootKey(t *testing.T) {
	t.Parallel()
	pool := testdb.Open(t)
	ctx := context.Background()
	st := store.New(pool)

	if _, err := Load(ctx, st, mustKey(t), quiet); err != nil {
		t.Fatal(err)
	}
	_, err := Load(ctx, st, mustKey(t), quiet)
	if !errors.Is(err, ErrRootKeyMismatch) {
		t.Fatalf("got %v, want ErrRootKeyMismatch", err)
	}
	if !strings.Contains(err.Error(), "HEARTHKEY_ROOT_ENCRYPTION_KEY") || !strings.Contains(err.Error(), "version 1") {
		t.Fatalf("message does not name the setting and version: %v", err)
	}
}

func TestLoadRequiresAnActiveKey(t *testing.T) {
	t.Parallel()
	pool := testdb.Open(t)
	ctx := context.Background()
	st := store.New(pool)
	root := mustKey(t)

	if _, err := Load(ctx, st, root, quiet); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE kms_keys SET active = false"); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(ctx, st, root, quiet); !errors.Is(err, ErrNoActiveKey) {
		t.Fatalf("got %v, want ErrNoActiveKey", err)
	}
}

// Older, inactive data keys are still loaded so their secrets stay readable.
func TestOlderKeysRemainReadable(t *testing.T) {
	t.Parallel()
	pool := testdb.Open(t)
	ctx := context.Background()
	st := store.New(pool)
	root := mustKey(t)

	ring, err := Load(ctx, st, root, quiet)
	if err != nil {
		t.Fatal(err)
	}
	secret := uuid.New()
	blob, _, err := ring.SealSecret(secret, 1, []byte("old"))
	if err != nil {
		t.Fatal(err)
	}

	// Simulate a rotation: version 2 becomes active.
	next := mustKey(t)
	wrapped, err := crypto.Seal(root, next[:])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE kms_keys SET active = false"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertKMSKey(ctx, 2, wrapped, true); err != nil {
		t.Fatal(err)
	}

	ring, err = Load(ctx, st, root, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if ring.ActiveVersion() != 2 {
		t.Fatalf("active %d, want 2", ring.ActiveVersion())
	}
	old := model.SecretVersion{SecretID: secret, Version: 1, KMSKeyVersion: 1, Ciphertext: blob}
	if v, err := ring.OpenSecret(old); err != nil || string(v) != "old" {
		t.Fatalf("old version unreadable: %q %v", v, err)
	}
	if _, v, _ := ring.SealSecret(secret, 2, []byte("new")); v != 2 {
		t.Fatalf("new value sealed under %d, want 2", v)
	}
}

package kms

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/crypto"
	"github.com/hearthkey/hearthkey-backend/internal/store"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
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
	blob, version, err := first.SealSecret("jellyfin/DB_PASSWORD", []byte("hunter2"))
	if err != nil {
		t.Fatal(err)
	}
	if version != 1 {
		t.Fatalf("sealed under version %d", version)
	}

	// A restart with the same root key unwraps the same data key and adds no rows.
	second, err := Load(ctx, st, root, quiet)
	if err != nil {
		t.Fatalf("second start: %v", err)
	}
	value, err := second.OpenSecret("jellyfin/DB_PASSWORD", 1, blob)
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

	// Moving a blob to another key name, or naming an unknown data key, fails.
	if _, err := second.OpenSecret("homeassistant/TOKEN", 1, blob); !errors.Is(err, crypto.ErrDecrypt) {
		t.Errorf("wrong key name: %v", err)
	}
	if _, err := second.OpenSecret("jellyfin/DB_PASSWORD", 2, blob); !errors.Is(err, ErrUnknownKeyVersion) {
		t.Errorf("unknown version: %v", err)
	}
}

// A database sealed under one root key must refuse to start under another,
// with a message that points at the root key.
func TestLoadRejectsWrongRootKey(t *testing.T) {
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
	pool := testdb.Open(t)
	ctx := context.Background()
	st := store.New(pool)
	root := mustKey(t)

	ring, err := Load(ctx, st, root, quiet)
	if err != nil {
		t.Fatal(err)
	}
	blob, _, err := ring.SealSecret("k", []byte("old"))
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
	if v, err := ring.OpenSecret("k", 1, blob); err != nil || string(v) != "old" {
		t.Fatalf("old version unreadable: %q %v", v, err)
	}
	if _, v, _ := ring.SealSecret("k", []byte("new")); v != 2 {
		t.Fatalf("new value sealed under %d, want 2", v)
	}
}

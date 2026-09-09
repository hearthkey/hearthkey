package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/crypto"
)

func TestLoadRootKey(t *testing.T) {
	key, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "root.key")
	if err := os.WriteFile(path, []byte(key.String()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadRootKey("", path)
	if err != nil || *got != *key {
		t.Fatalf("from file: %v", err)
	}
	got, err = loadRootKey(key.String(), "")
	if err != nil || *got != *key {
		t.Fatalf("inline: %v", err)
	}
	if _, err := loadRootKey(key.String(), path); err == nil || !strings.Contains(err.Error(), "only one") {
		t.Fatalf("both set: %v", err)
	}
	if _, err := loadRootKey("", ""); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("neither set: %v", err)
	}
	if _, err := loadRootKey("", filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing file accepted")
	}
	if err := os.WriteFile(path, []byte("not base64!"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadRootKey("", path); err == nil {
		t.Fatal("garbage file accepted")
	}
}

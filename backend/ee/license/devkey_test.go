//go:build devlicense

package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"
	"time"

	"github.com/google/uuid"
)

// A development build trusts the key the variable names, beside the
// compiled-in ones, and nothing when the variable is unset or malformed.
func TestTheDevelopmentKeyIsTrustedWithTheTag(t *testing.T) {
	pub, priv := newKey(t)
	instance := uuid.New()
	signed := mustSign(t, leaseFor(instance, time.Now()), priv)

	t.Setenv(DevKeyEnv, "")
	if c := New(Options{}); len(c.trusted) != len(TrustedKeys()) {
		t.Fatalf("unset: trusts %d keys", len(c.trusted))
	}
	t.Setenv(DevKeyEnv, "not base64")
	if c := New(Options{}); len(c.trusted) != len(TrustedKeys()) {
		t.Fatalf("malformed: trusts %d keys", len(c.trusted))
	}
	t.Setenv(DevKeyEnv, base64.StdEncoding.EncodeToString(pub))
	c := New(Options{})
	if _, err := Verify(signed, c.trusted, instance); err != nil {
		t.Fatalf("a lease signed by the development key: %v", err)
	}
	// Tests that pass their own keys are not widened by it.
	other, _ := newKey(t)
	if c := New(Options{TrustedKeys: []ed25519.PublicKey{other}}); len(c.trusted) != 1 {
		t.Fatalf("explicit keys widened: %d", len(c.trusted))
	}
}

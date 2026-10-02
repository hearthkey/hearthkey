//go:build !devlicense

package license

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// A normal build trusts the compiled-in keys alone: the development variable
// is set to a key that signed the lease, and the lease is still refused.
func TestTheDevelopmentKeyIsIgnoredWithoutTheTag(t *testing.T) {
	pub, priv := newKey(t)
	t.Setenv(DevKeyEnv, base64.StdEncoding.EncodeToString(pub))
	instance := uuid.New()
	signed := mustSign(t, leaseFor(instance, time.Now()), priv)

	c := New(Options{})
	if len(c.trusted) != len(TrustedKeys()) {
		t.Fatalf("trusts %d keys, the compiled-in list has %d", len(c.trusted), len(TrustedKeys()))
	}
	if _, err := Verify(signed, c.trusted, instance); !errors.Is(err, errUntrustedKey) {
		t.Fatalf("a lease signed by the development key: %v", err)
	}
	if keys, err := devKeys(); keys != nil || err != nil {
		t.Fatalf("devKeys read the variable: %v %v", keys, err)
	}
}

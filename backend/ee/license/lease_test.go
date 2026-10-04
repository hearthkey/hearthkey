package license

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/license"
)

// newKey is a signing key of the licence service's, for tests.
func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

// leaseFor is a lease issued at issued for instance, valid seven days, on a
// subscription that runs a year.
func leaseFor(instance uuid.UUID, issued time.Time) Lease {
	return Lease{
		LicenseID: "lic_test", InstanceID: instance, Features: []string{"organizations"},
		SubscriptionEndsAt: issued.Add(365 * 24 * time.Hour), ValidUntil: issued.Add(7 * 24 * time.Hour), IssuedAt: issued,
	}
}

func mustSign(t *testing.T, l Lease, key ed25519.PrivateKey) SignedLease {
	t.Helper()
	s, err := Sign(l, key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerify(t *testing.T) {
	pub, priv := newKey(t)
	otherPub, otherPriv := newKey(t)
	instance := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)
	good := mustSign(t, leaseFor(instance, now), priv)

	l, err := Verify(good, []ed25519.PublicKey{otherPub, pub}, instance)
	if err != nil || l.LicenseID != "lic_test" || !l.ValidUntil.Equal(now.Add(7*24*time.Hour)) {
		t.Fatalf("a good lease: %+v %v", l, err)
	}

	tampered := good
	payload, _ := base64.StdEncoding.DecodeString(good.Payload)
	payload[len(payload)-2] ^= 1
	tampered.Payload = base64.StdEncoding.EncodeToString(payload)

	for _, tc := range []struct {
		name    string
		lease   SignedLease
		trusted []ed25519.PublicKey
		want    error
	}{
		{"signed by a key this build does not trust", mustSign(t, leaseFor(instance, now), otherPriv), []ed25519.PublicKey{pub}, errUntrustedKey},
		{"no trusted keys at all", good, nil, errUntrustedKey},
		{"for another instance", mustSign(t, leaseFor(uuid.New(), now), priv), []ed25519.PublicKey{pub}, errOtherInstance},
		{"changed after signing", tampered, []ed25519.PublicKey{pub}, errUntrustedKey},
		{"no signature", SignedLease{Payload: good.Payload}, []ed25519.PublicKey{pub}, errLeaseMalformed},
		{"no payload", SignedLease{Signature: good.Signature}, []ed25519.PublicKey{pub}, errLeaseMalformed},
		{"missing fields", mustSign(t, Lease{LicenseID: "x", InstanceID: instance}, priv), []ed25519.PublicKey{pub}, errLeaseMalformed},
	} {
		if _, err := Verify(tc.lease, tc.trusted, instance); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
}

// The states, computed from the stored lease and the clock alone.
func TestStateAt(t *testing.T) {
	instance := uuid.New()
	issued := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	lease := leaseFor(instance, issued)
	ending := leaseFor(instance, issued)
	ending.SubscriptionEndsAt = issued.Add(2 * 24 * time.Hour)
	revoked := issued.Add(24 * time.Hour)
	day := 24 * time.Hour

	for _, tc := range []struct {
		name      string
		s         standing
		at        time.Time
		want      license.State
		graceEnds time.Time
	}{
		{"no key", standing{}, issued, license.StateCommunity, time.Time{}},
		{"a key and no lease that verifies", standing{key: true}, issued, license.StateLapsed, time.Time{}},
		{"a fresh lease", standing{key: true, lease: &lease}, issued.Add(day), license.StateLicensed, time.Time{}},
		{"a lease one day stale", standing{key: true, lease: &lease}, issued.Add(8 * day), license.StateGrace, issued.Add(37 * day)},
		{"a lease 37 days stale, the last moment of grace", standing{key: true, lease: &lease}, issued.Add(37*day - time.Second), license.StateGrace, issued.Add(37 * day)},
		{"a lease 38 days stale", standing{key: true, lease: &lease}, issued.Add(38 * day), license.StateLapsed, time.Time{}},
		{"a subscription that ended before the lease", standing{key: true, lease: &ending}, issued.Add(3 * day), license.StateGrace, issued.Add(32 * day)},
		{"revoked yesterday", standing{key: true, lease: &lease, revokedAt: &revoked}, issued.Add(2 * day), license.StateGrace, issued.Add(31 * day)},
		{"revoked 31 days ago", standing{key: true, lease: &lease, revokedAt: &revoked}, issued.Add(32 * day), license.StateLapsed, time.Time{}},
	} {
		got, graceEnds := stateAt(tc.s, tc.at)
		if got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
		switch {
		case tc.graceEnds.IsZero() && graceEnds != nil:
			t.Errorf("%s: grace ends %v, want none", tc.name, graceEnds)
		case !tc.graceEnds.IsZero() && (graceEnds == nil || !graceEnds.Equal(tc.graceEnds)):
			t.Errorf("%s: grace ends %v, want %v", tc.name, graceEnds, tc.graceEnds)
		}
	}
}

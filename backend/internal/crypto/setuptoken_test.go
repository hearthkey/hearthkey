package crypto

import (
	"strings"
	"testing"
)

// knownSetupKey is the key the vector below was computed with: bytes 0 to 31.
func knownSetupKey(t *testing.T) *Key {
	t.Helper()
	key, err := ParseKey("AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=")
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// TestSetupTokenKnownAnswer pins the derivation: an operator who computes the
// token from the root key must get what the server will accept, on any build.
func TestSetupTokenKnownAnswer(t *testing.T) {
	const want = "hks_GVvDoenQ1VYP_u4wVWsONRArT_czHrIXF1Yt6nvef0Q"
	if got := SetupToken(knownSetupKey(t)); got != want {
		t.Fatalf("SetupToken = %q, want %q", got, want)
	}
}

func TestSetupTokenIsStableAndKeyed(t *testing.T) {
	key := knownSetupKey(t)
	first := SetupToken(key)
	if second := SetupToken(key); second != first {
		t.Fatalf("token changed between calls: %q then %q", first, second)
	}
	if !strings.HasPrefix(first, SetupTokenPrefix) {
		t.Fatalf("token %q does not start with %q", first, SetupTokenPrefix)
	}
	other := SetupToken(mustKey(t))
	if other == first {
		t.Fatal("two root keys derived the same setup token")
	}
	if strings.Contains(first, key.String()) {
		t.Fatal("the token carries the key it was derived from")
	}
}

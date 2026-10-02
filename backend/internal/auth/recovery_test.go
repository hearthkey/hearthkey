package auth

import (
	"regexp"
	"strings"
	"testing"
)

// recoveryShape is the fixed form of a code: four groups of four lower-case
// alphanumerics.
var recoveryShape = regexp.MustCompile(`^[0-9a-z]{4}-[0-9a-z]{4}-[0-9a-z]{4}-[0-9a-z]{4}$`)

// Ten codes, in the shape every client displays and the CLI reads, all
// different, none of them digits only.
func TestNewRecoveryCodes(t *testing.T) {
	seen := map[string]bool{}
	digitsOnly := regexp.MustCompile(`^[0-9-]+$`)
	// One set is not much of a sample for "never all digits", so draw many:
	// the check is in the generator, not in luck.
	for range 200 {
		codes, err := NewRecoveryCodes()
		if err != nil {
			t.Fatal(err)
		}
		if len(codes) != RecoveryCodeCount {
			t.Fatalf("%d codes, want %d", len(codes), RecoveryCodeCount)
		}
		for _, code := range codes {
			if !recoveryShape.MatchString(code) {
				t.Fatalf("code %q is not xxxx-xxxx-xxxx-xxxx", code)
			}
			// The CLI tells a recovery code from an authenticator code by
			// shape, so a code of nothing but digits would be ambiguous there.
			if digitsOnly.MatchString(code) {
				t.Fatalf("code %q is digits only", code)
			}
			if seen[code] {
				t.Fatalf("code %q drawn twice", code)
			}
			seen[code] = true
		}
	}
	// Every character is from the alphabet, and i, l, o and u are not in it.
	for code := range seen {
		for _, r := range strings.ReplaceAll(code, "-", "") {
			if !strings.ContainsRune(recoveryAlphabet, r) {
				t.Fatalf("code %q has %q, which is not in the alphabet", code, r)
			}
		}
	}
}

// A code hashes the same however it was typed, and a wrong one hashes to
// something else.
func TestNormalizeRecoveryCode(t *testing.T) {
	const code = "f7k2-m9qx-c4vd-8rtp"
	want := HashRecoveryCode(code)
	for _, typed := range []string{code, strings.ToUpper(code), "f7k2 m9qx c4vd 8rtp", "f7k2m9qxc4vd8rtp", " F7K2-M9QX-C4VD-8RTP "} {
		if got := NormalizeRecoveryCode(typed); got != code {
			t.Errorf("%q normalised to %q", typed, got)
		}
		if string(HashRecoveryCode(typed)) != string(want) {
			t.Errorf("%q hashes differently", typed)
		}
	}
	for _, typed := range []string{"", "f7k2", "f7k2-m9qx-c4vd-8rtq", "f7k2-m9qx-c4vd-8rtpx"} {
		if string(HashRecoveryCode(typed)) == string(want) {
			t.Errorf("%q hashes like the real code", typed)
		}
	}
}

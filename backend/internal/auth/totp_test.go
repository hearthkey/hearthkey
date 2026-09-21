package auth

import (
	"strings"
	"testing"
	"time"
)

// rfc6238Secret is the shared secret of RFC 6238's appendix B, the ASCII
// string "12345678901234567890".
var rfc6238Secret = []byte("12345678901234567890")

// The SHA-1 rows of RFC 6238's test table. They are the specification of what
// an authenticator app computes, so they are the thing this implementation is
// pinned to; the six-digit code a person types is the last six digits of the
// eight the table gives.
func TestTOTPMatchesRFC6238Vectors(t *testing.T) {
	for _, tc := range []struct {
		seconds int64
		eight   string
	}{
		{59, "94287082"},
		{1111111109, "07081804"},
		{1111111111, "14050471"},
		{1234567890, "89005924"},
		{2000000000, "69279037"},
		{20000000000, "65353130"},
	} {
		at := time.Unix(tc.seconds, 0).UTC()
		step := totpStep(at)
		if got := totpCode(rfc6238Secret, step, 8); got != tc.eight {
			t.Errorf("T=%d: eight digits %q, want %q", tc.seconds, got, tc.eight)
		}
		six := tc.eight[len(tc.eight)-TOTPDigits:]
		if got := totpCode(rfc6238Secret, step, TOTPDigits); got != six {
			t.Errorf("T=%d: six digits %q, want %q", tc.seconds, got, six)
		}
		// The same code through the whole verification path, which is what a
		// sign-in actually runs.
		if gotStep, ok := verifyTOTP(rfc6238Secret, six, at, 0); !ok || gotStep != step {
			t.Errorf("T=%d: verify %d %v, want %d true", tc.seconds, gotStep, ok, step)
		}
	}
}

// One step either side is accepted, which is what tolerates a phone whose
// clock has drifted; two is not.
func TestTOTPTolerance(t *testing.T) {
	at := time.Unix(1111111111, 0).UTC()
	for _, drift := range []time.Duration{-TOTPPeriod, 0, TOTPPeriod} {
		code := totpCode(rfc6238Secret, totpStep(at.Add(drift)), TOTPDigits)
		if _, ok := verifyTOTP(rfc6238Secret, code, at, 0); !ok {
			t.Errorf("drift %s was refused", drift)
		}
	}
	for _, drift := range []time.Duration{-2 * TOTPPeriod, 2 * TOTPPeriod} {
		code := totpCode(rfc6238Secret, totpStep(at.Add(drift)), TOTPDigits)
		if _, ok := verifyTOTP(rfc6238Secret, code, at, 0); ok {
			t.Errorf("drift %s was accepted", drift)
		}
	}
}

// A step that has already been accepted is refused, whatever the clock says:
// that is the replay guard, before the store's own.
func TestTOTPRefusesAStepAlreadyUsed(t *testing.T) {
	at := time.Unix(1111111111, 0).UTC()
	step := totpStep(at)
	code := totpCode(rfc6238Secret, step, TOTPDigits)
	if _, ok := verifyTOTP(rfc6238Secret, code, at, step); ok {
		t.Fatal("the same step was accepted twice")
	}
	// The step before the current one is also spent once it has been used.
	previous := totpCode(rfc6238Secret, step-1, TOTPDigits)
	if _, ok := verifyTOTP(rfc6238Secret, previous, at, step); ok {
		t.Fatal("an older step was accepted after a newer one")
	}
}

// What a person types is forgiven for the spacing an app shows, and nothing
// else: a code of the wrong length never reaches the comparison.
func TestTOTPNormalisesWhatWasTyped(t *testing.T) {
	at := time.Unix(1234567890, 0).UTC()
	code := totpCode(rfc6238Secret, totpStep(at), TOTPDigits)
	for _, typed := range []string{code, code[:3] + " " + code[3:], code[:3] + "-" + code[3:]} {
		if _, ok := verifyTOTP(rfc6238Secret, typed, at, 0); !ok {
			t.Errorf("%q was refused", typed)
		}
	}
	for _, typed := range []string{"", "12345", "1234567", "abcdef", code + "0"} {
		if _, ok := verifyTOTP(rfc6238Secret, typed, at, 0); ok {
			t.Errorf("%q was accepted", typed)
		}
	}
}

// The secret is 160 bits, written the way every authenticator app reads it,
// and the URI carries the parameters this server actually uses.
func TestTOTPSecretAndURI(t *testing.T) {
	secret, err := newTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	if len(secret) != totpSecretBytes {
		t.Fatalf("secret is %d bytes, want %d", len(secret), totpSecretBytes)
	}
	encoded := encodeTOTPSecret(secret)
	if strings.ContainsAny(encoded, "=") || strings.ToUpper(encoded) != encoded {
		t.Fatalf("secret is not unpadded upper-case base32: %q", encoded)
	}

	uri := otpauthURI(secret, "erik@example.com")
	if !strings.HasPrefix(uri, "otpauth://totp/Hearthkey:erik%40example.com?") {
		t.Fatalf("uri %q", uri)
	}
	for _, want := range []string{"secret=" + encoded, "issuer=Hearthkey", "algorithm=SHA1", "digits=6", "period=30"} {
		if !strings.Contains(uri, want) {
			t.Errorf("uri %q does not carry %q", uri, want)
		}
	}
}

package auth

import (
	"crypto/rand"
	"fmt"
	"strings"
)

// Recovery codes are the self-service answer to a lost phone: ten single-use
// codes, shown once when the first factor is confirmed and replaced together.
// Only the SHA-256 of each is stored, because 80 bits of entropy makes a slow
// hash unnecessary.
const (
	// RecoveryCodeCount is how many codes a person holds at a time.
	RecoveryCodeCount = 10
	// recoveryGroups is how many groups a code is shown in, and
	// recoveryGroupSize how long each group is: xxxx-xxxx-xxxx-xxxx.
	recoveryGroups    = 4
	recoveryGroupSize = 4
	// recoveryAlphabet is 32 lower-case alphanumerics, so each character is
	// exactly five bits and the sixteen of a code are exactly 80. It is
	// Crockford's base32 set: i, l, o and u are left out, which removes the
	// pairs a person reads back wrongly and the one combination that spells a
	// word.
	recoveryAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"
)

// NewRecoveryCodes returns a fresh set of codes in the form they are shown
// and typed in. No code is digits only: the CLI tells a recovery code from an
// authenticator code by shape, and a code of sixteen digits would be
// ambiguous there.
func NewRecoveryCodes() ([]string, error) {
	codes := make([]string, 0, RecoveryCodeCount)
	for len(codes) < RecoveryCodeCount {
		code, err := newRecoveryCode()
		if err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, nil
}

// newRecoveryCode draws one code without modulo bias, the alphabet being
// exactly 32 characters, and never returns one that is all digits.
func newRecoveryCode() (string, error) {
	const length = recoveryGroups * recoveryGroupSize
	for {
		raw := make([]byte, length)
		if _, err := rand.Read(raw); err != nil {
			return "", fmt.Errorf("generate recovery code: %w", err)
		}
		out := make([]byte, 0, length+recoveryGroups-1)
		letters := false
		for i, b := range raw {
			if i > 0 && i%recoveryGroupSize == 0 {
				out = append(out, '-')
			}
			c := recoveryAlphabet[int(b)%len(recoveryAlphabet)]
			letters = letters || c > '9'
			out = append(out, c)
		}
		// A code of nothing but digits happens about once in 120 million and
		// would read as an authenticator code; draw again rather than serve it.
		if letters {
			return string(out), nil
		}
	}
}

// NormalizeRecoveryCode reduces what a person typed to the canonical form the
// hash was taken of: lower case, in groups of four separated by hyphens.
// Case, spaces and the hyphens themselves are forgiven; anything else is kept
// so that it fails to match.
func NormalizeRecoveryCode(typed string) string {
	var body strings.Builder
	for _, r := range strings.ToLower(typed) {
		if r == ' ' || r == '-' {
			continue
		}
		body.WriteRune(r)
	}
	s := body.String()
	if len(s) != recoveryGroups*recoveryGroupSize {
		return s
	}
	groups := make([]string, 0, recoveryGroups)
	for i := 0; i < len(s); i += recoveryGroupSize {
		groups = append(groups, s[i:i+recoveryGroupSize])
	}
	return strings.Join(groups, "-")
}

// HashRecoveryCode is the lookup key for a code as it was shown. The code is
// normalised first, so the hash does not depend on how it was typed.
func HashRecoveryCode(code string) []byte { return HashToken(NormalizeRecoveryCode(code)) }

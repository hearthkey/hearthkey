package model

import (
	"errors"
	"strings"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

// ErrPatternInvalid is returned for an allow pattern outside the grammar.
// The rejected pattern travels with it in params so a client can show which
// one it was, and "reason" names the key check that refused it; the message
// itself never carries user input.
var ErrPatternInvalid = apierr.New("pattern_invalid", "pattern may contain what a key may contain, plus * as the wildcard")

// AllowPatterns is the list of key globs an identity may read.
//
// A pattern is a key in which * stands for any run of characters, including
// the / separator. "jellyfin/*", "shared/TZ" and "*" are all valid. Matching
// happens in Go rather than SQL so the semantics live in one function.
type AllowPatterns []string

// ValidatePattern checks one allow pattern under the policy: everything the
// policy accepts in a key, plus * anywhere within a segment, including as a
// whole segment.
func ValidatePattern(policy KeyPolicy, pattern string) error {
	err := policy.ValidatePattern(pattern)
	var coded *apierr.Error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrKeyEmpty), errors.Is(err, ErrKeyTooLong):
		return err
	case errors.As(err, &coded):
		return ErrPatternInvalid.With(map[string]any{"pattern": pattern, "reason": coded.Code})
	default:
		return err
	}
}

// Validate checks every pattern in the list under the policy.
func (p AllowPatterns) Validate(policy KeyPolicy) error {
	for _, pattern := range p {
		if err := ValidatePattern(policy, pattern); err != nil {
			return err
		}
	}
	return nil
}

// Allows reports whether key matches at least one pattern. A nil or empty
// list allows nothing.
func (p AllowPatterns) Allows(key string) bool {
	for _, pattern := range p {
		if MatchPattern(pattern, key) {
			return true
		}
	}
	return false
}

// MatchPattern reports whether key matches pattern, where * matches any run
// of zero or more characters including /. Matching is exact otherwise and
// case-sensitive.
func MatchPattern(pattern, key string) bool {
	// Iterative greedy glob with backtracking on the last star; linear in
	// practice for the short patterns used here.
	var p, k int
	starP, starK := -1, 0
	for k < len(key) {
		switch {
		case p < len(pattern) && pattern[p] == '*':
			starP, starK = p, k
			p++
		case p < len(pattern) && pattern[p] == key[k]:
			p++
			k++
		case starP >= 0:
			starK++
			p, k = starP+1, starK
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}

// ToLike translates an allow pattern into a SQL LIKE pattern with the same
// meaning: * becomes %, and the LIKE metacharacters _ % and \ are escaped
// with a backslash. Use it with ESCAPE '\'. Of the three, only _ can occur in
// a valid key or pattern; the others are escaped defensively.
func ToLike(pattern string) string {
	var b strings.Builder
	b.Grow(len(pattern) + 4)
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '*':
			b.WriteByte('%')
		case '_', '%', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

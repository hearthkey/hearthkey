package model

import (
	"strings"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

// ErrPatternInvalid is returned for an allow pattern outside the grammar.
// The rejected pattern travels with it in params so a client can show which
// one it was; the message itself never carries user input.
var ErrPatternInvalid = apierr.New("pattern_invalid", "pattern may contain letters, digits, _ . - * and / as a separator")

// AllowPatterns is the list of key globs an identity may read.
//
// A pattern is a key in which * stands for any run of characters, including
// the / separator. "jellyfin/*", "shared/TZ" and "*" are all valid. Matching
// happens in Go rather than SQL so the semantics live in one function.
type AllowPatterns []string

// ValidatePattern checks one allow pattern. It accepts everything ValidateKey
// accepts plus * anywhere within a segment, including as a whole segment.
func ValidatePattern(pattern string) error {
	if pattern == "" {
		return ErrKeyEmpty
	}
	if len(pattern) > MaxKeyLength {
		return ErrKeyTooLong
	}
	for _, segment := range strings.Split(pattern, string(KeySeparator)) {
		if !validSegmentWith(segment, true) {
			return ErrPatternInvalid.With(map[string]any{"pattern": pattern})
		}
	}
	return nil
}

// Validate checks every pattern in the list.
func (p AllowPatterns) Validate() error {
	for _, pattern := range p {
		if err := ValidatePattern(pattern); err != nil {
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

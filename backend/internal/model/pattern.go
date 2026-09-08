package model

import (
	"errors"
	"strings"
)

// ErrPatternInvalid is returned for an allow pattern outside the grammar.
var ErrPatternInvalid = errors.New("pattern may contain letters, digits, _ . - * and / as a separator")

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
			return ErrPatternInvalid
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

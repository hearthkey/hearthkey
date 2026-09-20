package model

import "strings"

// MatchGlob reports whether value matches pattern under the glob rules a
// permission rule is written in: * matches any run of characters within one
// /-separated segment, and ** as a whole segment matches any number of
// segments, including none, so /jellyfin/** matches /jellyfin, /jellyfin/db
// and everything below it. A * that shares its segment with other characters
// stays inside that segment, so *_ROOT_* matches DB_ROOT_PASSWORD but
// /jellyfin/* matches neither /jellyfin nor /jellyfin/db/host. Matching is
// whole-value and case-sensitive.
//
// This function is the specification of a glob. The permission evaluator
// matches conditions with it and the SQL predicate that filters rows must
// give the same answer; the table in internal/model/globtest is run through
// both so they cannot drift.
func MatchGlob(pattern, value string) bool {
	return matchSegments(strings.Split(pattern, string(KeySeparator)), strings.Split(value, string(KeySeparator)))
}

// matchSegments matches segment by segment, greedily taking every ** and
// backtracking one segment at a time when what follows it does not line up.
// Paths here are short, so the quadratic worst case never bites.
func matchSegments(pattern, value []string) bool {
	var p, v int
	starP, starV := -1, 0
	for v < len(value) {
		switch {
		case p < len(pattern) && pattern[p] == "**":
			starP, starV = p, v
			p++
		case p < len(pattern) && matchWithinSegment(pattern[p], value[v]):
			p++
			v++
		case starP >= 0:
			// The ** last seen swallows one more segment.
			starV++
			p, v = starP+1, starV
		default:
			return false
		}
	}
	// ** matches zero segments, so trailing ones are satisfied.
	for p < len(pattern) && pattern[p] == "**" {
		p++
	}
	return p == len(pattern)
}

// matchWithinSegment matches one segment, where * is any run of characters.
// Neither side can contain the separator, so no star escapes its segment.
func matchWithinSegment(pattern, value string) bool {
	var p, v int
	starP, starV := -1, 0
	for v < len(value) {
		switch {
		case p < len(pattern) && pattern[p] == '*':
			starP, starV = p, v
			p++
		case p < len(pattern) && pattern[p] == value[v]:
			p++
			v++
		case starP >= 0:
			starV++
			p, v = starP+1, starV
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}

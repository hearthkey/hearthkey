package model

import (
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/model/globtest"
)

// The table in globtest is the specification; the SQL predicate that filters
// rows by environment, path and key runs the same cases.
func TestMatchGlob(t *testing.T) {
	for _, tc := range globtest.Cases {
		if got := MatchGlob(tc.Pattern, tc.Value); got != tc.Match {
			t.Errorf("MatchGlob(%q, %q) = %v, want %v", tc.Pattern, tc.Value, got, tc.Match)
		}
	}
}

// The design's headline example, spelled out: a folder prefix matches the
// folder itself and everything below it.
func TestMatchGlobDoubleStarIncludesTheFolderItself(t *testing.T) {
	for _, path := range []string{"/jellyfin", "/jellyfin/db", "/jellyfin/db/replicas"} {
		if !MatchGlob("/jellyfin/**", path) {
			t.Errorf("/jellyfin/** should match %q", path)
		}
	}
	for _, path := range []string{"/", "/jellyfin2", "/other/jellyfin"} {
		if MatchGlob("/jellyfin/**", path) {
			t.Errorf("/jellyfin/** should not match %q", path)
		}
	}
}

// A glob is anchored at both ends: it is not a substring search.
func TestMatchGlobIsAnchored(t *testing.T) {
	if MatchGlob("ROOT", "DB_ROOT_PASSWORD") || MatchGlob("/jellyfin", "x/jellyfin") {
		t.Error("a glob matched a substring")
	}
}

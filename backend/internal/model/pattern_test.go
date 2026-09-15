package model

import (
	"errors"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

func TestValidatePattern(t *testing.T) {
	tests := []struct {
		pattern string
		want    error
	}{
		{"*", nil},
		{"jellyfin/*", nil},
		{"shared/TZ", nil},
		{"*/TZ", nil},
		{"jellyfin/DB_*", nil},
		{"**", nil},
		{"a*b/c*", nil},
		{"", ErrKeyEmpty},
		{"/*", ErrPatternInvalid},
		{"jellyfin/", ErrPatternInvalid},
		{"a//b", ErrPatternInvalid},
		{"has space/*", ErrPatternInvalid},
		{"?", ErrPatternInvalid},
	}
	for _, tc := range tests {
		if got := ValidatePattern(DefaultKeyPolicy(), tc.pattern); !errors.Is(got, tc.want) {
			t.Errorf("ValidatePattern(%q) = %v, want %v", tc.pattern, got, tc.want)
		}
	}
	if err := (AllowPatterns{"jellyfin/*", "bad//one"}).Validate(DefaultKeyPolicy()); !errors.Is(err, ErrPatternInvalid) {
		t.Errorf("AllowPatterns.Validate: %v", err)
	}
	// The reason names the key check that refused it.
	var coded *apierr.Error
	if err := ValidatePattern(DefaultKeyPolicy(), "has space/*"); !errors.As(err, &coded) || coded.Params["reason"] != "key_whitespace" || coded.Params["pattern"] != "has space/*" {
		t.Errorf("pattern params: %v", err)
	}
	// A relaxed policy relaxes patterns the same way.
	relaxed := DefaultKeyPolicy()
	relaxed[CheckColon] = LevelWarn
	if err := ValidatePattern(relaxed, "db:*"); err != nil {
		t.Errorf("colon at warn level: %v", err)
	}
	if err := ValidatePattern(relaxed, "*"); err != nil {
		t.Errorf("bare star: %v", err)
	}
}

func TestMatchPattern(t *testing.T) {
	tests := []struct {
		pattern, key string
		want         bool
	}{
		{"*", "anything", true},
		{"*", "a/b/c", true},
		{"*", "", true},
		{"shared/TZ", "shared/TZ", true},
		{"shared/TZ", "shared/TZ2", false},
		{"shared/TZ", "shared/tz", false},
		{"jellyfin/*", "jellyfin/DB_PASSWORD", true},
		{"jellyfin/*", "jellyfin/nested/deeper", true},
		{"jellyfin/*", "jellyfin/", true},
		{"jellyfin/*", "jellyfin", false},
		{"jellyfin/*", "homeassistant/TOKEN", false},
		{"jellyfin/*", "jellyfin2/DB_PASSWORD", false},
		{"*/TZ", "shared/TZ", true},
		{"*/TZ", "a/b/TZ", true},
		{"*/TZ", "TZ", false},
		{"jellyfin/DB_*", "jellyfin/DB_PASSWORD", true},
		{"jellyfin/DB_*", "jellyfin/API_KEY", false},
		{"a*b*c", "abc", true},
		{"a*b*c", "aXXbYYc", true},
		{"a*b*c", "aXXbYY", false},
		{"**", "x/y", true},
		{"", "", true},
		{"", "a", false},
	}
	for _, tc := range tests {
		if got := MatchPattern(tc.pattern, tc.key); got != tc.want {
			t.Errorf("MatchPattern(%q, %q) = %v, want %v", tc.pattern, tc.key, got, tc.want)
		}
	}
}

func TestAllowPatternsAllows(t *testing.T) {
	jellyfin := AllowPatterns{"jellyfin/*", "shared/TZ"}
	for key, want := range map[string]bool{
		"jellyfin/DB_PASSWORD": true,
		"jellyfin/API_KEY":     true,
		"shared/TZ":            true,
		"shared/OTHER":         false,
		"homeassistant/TOKEN":  false,
	} {
		if got := jellyfin.Allows(key); got != want {
			t.Errorf("Allows(%q) = %v, want %v", key, got, want)
		}
	}
	if (AllowPatterns{}).Allows("anything") || AllowPatterns(nil).Allows("anything") {
		t.Error("empty pattern list must allow nothing")
	}
}

func TestToLike(t *testing.T) {
	tests := map[string]string{ //nolint:gosec // key names, not credentials
		"*":                    "%",
		"jellyfin/*":           "jellyfin/%",
		"shared/TZ":            "shared/TZ",
		"jellyfin/DB_PASSWORD": `jellyfin/DB\_PASSWORD`,
		"jellyfin/DB_*":        `jellyfin/DB\_%`,
		"a%b":                  `a\%b`,
		`a\b`:                  `a\\b`,
		"**":                   "%%",
	}
	for in, want := range tests {
		if got := ToLike(in); got != want {
			t.Errorf("ToLike(%q) = %q, want %q", in, got, want)
		}
	}
}

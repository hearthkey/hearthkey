package model

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateSlug(t *testing.T) {
	for _, ok := range []string{"a", "1", "homelab", "billing-service", "dev", "a-b-c", "x2", strings.Repeat("s", 64)} {
		if err := ValidateSlug(ok); err != nil {
			t.Errorf("ValidateSlug(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{
		"", "-lead", "trail-", "Upper", "has space", "under_score", "dots.", "sl/ash", "ünicode",
		strings.Repeat("s", 65),
		// Both spellings uuid.Parse accepts within the grammar: a path
		// segment must be a slug or an id, never readable as both.
		"3f2504e0-4f89-11d3-9a0c-0305e82c3301",
		"3f2504e04f8911d39a0c0305e82c3301",
	} {
		if err := ValidateSlug(bad); !errors.Is(err, ErrSlugInvalid) {
			t.Errorf("ValidateSlug(%q) = %v, want slug_invalid", bad, err)
		}
	}
}

func TestSlugFrom(t *testing.T) {
	cases := map[string]string{
		"Billing service":       "billing-service",
		"Homelab":               "homelab",
		"  spaced  out  ":       "spaced-out",
		"Jellyfin/Media!":       "jellyfin-media",
		"2024 Q1":               "2024-q1",
		"--dashes--":            "dashes",
		"ünïcodé":               "n-cod",
		"!!!":                   "",
		strings.Repeat("a", 70): strings.Repeat("a", 64),
	}
	for name, want := range cases {
		if got := SlugFrom(name); got != want {
			t.Errorf("SlugFrom(%q) = %q, want %q", name, got, want)
		}
	}
	// What it suggests is always acceptable, or empty for the caller to refuse.
	for name := range cases {
		if slug := SlugFrom(name); slug != "" {
			if err := ValidateSlug(slug); err != nil {
				t.Errorf("SlugFrom(%q) = %q, which ValidateSlug refuses: %v", name, slug, err)
			}
		}
	}
}

func TestNormalizeNameAndDescription(t *testing.T) {
	if got, err := NormalizeName("  Billing service  "); err != nil || got != "Billing service" {
		t.Fatalf("NormalizeName = %q %v", got, err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("n", 65), "bell\x07"} {
		if _, err := NormalizeName(bad); err == nil {
			t.Errorf("NormalizeName(%q) accepted", bad)
		}
	}
	if _, err := NormalizeName(strings.Repeat("n", 65)); !errors.Is(err, ErrNameTooLong) {
		t.Error("a long name is not name_too_long")
	}
	if got, err := NormalizeDescription("  what it is  "); err != nil || got != "what it is" {
		t.Fatalf("NormalizeDescription = %q %v", got, err)
	}
	if _, err := NormalizeDescription(strings.Repeat("d", 257)); !errors.Is(err, ErrDescriptionTooLong) {
		t.Error("a long description is not description_too_long")
	}
	if got, err := NormalizeDescription(strings.Repeat("d", 256)); err != nil || len(got) != 256 {
		t.Fatalf("256 characters refused: %v", err)
	}
}

package model

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestValidateKey(t *testing.T) {
	tests := []struct {
		key  string
		want error
	}{
		{"DB_PASSWORD", nil},
		{"jellyfin/DB_PASSWORD", nil},
		{"shared/TZ", nil},
		{"a/b/c/d", nil},
		{"_leading", nil},
		{"9starts.with-digit", nil},
		{"dots.and-dashes/inside.too", nil},
		{"lower/case", nil},
		{strings.Repeat("a", MaxKeyLength), nil},
		{"", ErrKeyEmpty},
		{strings.Repeat("a", MaxKeyLength+1), ErrKeyTooLong},
		{"nul\x00byte", ErrKeyNotText},
		{"\xff\xfe", ErrKeyNotText},
		{"star/*", ErrKeyWildcard},
		{"/leading-slash", ErrKeyStructure},
		{"trailing-slash/", ErrKeyStructure},
		{"double//slash", ErrKeyStructure},
		{".dot-start", ErrKeyStructure},
		{"a/-dash-start", ErrKeyStructure},
		{"has space", ErrKeyWhitespace},
		{"tab\there", ErrKeyWhitespace},
		{"ünicode", ErrKeyNonASCII},
		{"colon:here", ErrKeyColon},
		{"X=1", ErrKeyShellChars},
		{"X;curl", ErrKeyShellChars},
		{"$HOME", ErrKeyShellChars},
		{"a#b", ErrKeyShellChars},
		{"it's", ErrKeyQuotes},
		{"say\"hi", ErrKeyQuotes},
		{"me@host", ErrKeyPunctuation},
		{"100%", ErrKeyPunctuation},
		{"esc\x1b[2J", ErrKeyControlChars},
		{"line\nbreak", ErrKeyControlChars},
		{"c1\u0085", ErrKeyControlChars},
		// Several checks fire: the most severe wins.
		{"X=1 :ü", ErrKeyShellChars},
		{"a b:ü", ErrKeyWhitespace},
	}
	for _, tc := range tests {
		if got := ValidateKey(tc.key); !errors.Is(got, tc.want) {
			t.Errorf("ValidateKey(%q) = %v, want %v", tc.key, got, tc.want)
		}
	}
	// The length is counted in characters, like the database does.
	relaxed := DefaultKeyPolicy()
	relaxed[CheckNonASCII] = LevelOff
	if _, err := relaxed.Validate(strings.Repeat("ü", MaxKeyLength)); err != nil {
		t.Errorf("256 runes: %v", err)
	}
	if _, err := relaxed.Validate(strings.Repeat("ü", MaxKeyLength+1)); !errors.Is(err, ErrKeyTooLong) {
		t.Errorf("257 runes: %v", err)
	}
}

func TestKeyPolicyLevels(t *testing.T) {
	p := DefaultKeyPolicy()
	p[CheckColon] = LevelWarn
	p[CheckWhitespace] = LevelOff
	p[CheckUppercase] = LevelWarn

	warnings, err := p.Validate("db:host name/port")
	if err != nil {
		t.Fatalf("relaxed key refused: %v", err)
	}
	if len(warnings) != 2 || !errors.Is(warnings[0], ErrKeyColon) || !errors.Is(warnings[1], ErrKeyNotUppercase) {
		t.Fatalf("warnings %v", warnings)
	}
	if warnings[0].Params["found"] != ":" || warnings[1].Params["found"] != "port" {
		t.Errorf("found params %v %v", warnings[0].Params, warnings[1].Params)
	}
	// An error-level check still wins over the warnings.
	if _, err := p.Validate("db:host=x"); !errors.Is(err, ErrKeyShellChars) {
		t.Errorf("error over warn: %v", err)
	}
	// The uppercase check looks at the last segment only.
	p[CheckUppercase] = LevelError
	if _, err := p.Validate("jellyfin/DB_PASSWORD"); err != nil {
		t.Errorf("uppercase leaf with lowercase prefix: %v", err)
	}
	if _, err := p.Validate("jellyfin/db_password"); !errors.Is(err, ErrKeyNotUppercase) {
		t.Errorf("lowercase leaf: %v", err)
	}
	if _, err := p.Validate("DB_PASSWORD_2"); err != nil {
		t.Errorf("digits and underscores: %v", err)
	}
	// A structural finding carries no characters.
	p[CheckStructure] = LevelWarn
	warnings, err = p.Validate("A//B")
	if err != nil || len(warnings) != 1 || warnings[0].Params != nil {
		t.Errorf("structure warning: %v %v", warnings, err)
	}
	// Nothing turned off ever reaches the hard rules.
	for _, c := range Checks {
		p[c] = LevelOff
	}
	if _, err := p.Validate("anything goes: = ; ü \x1b"); err != nil {
		t.Errorf("all off: %v", err)
	}
	if _, err := p.Validate("but/not/*"); !errors.Is(err, ErrKeyWildcard) {
		t.Errorf("wildcard is always refused: %v", err)
	}
	if err := CheckKey("has space:ü"); err != nil {
		t.Errorf("CheckKey applies the hard rules only: %v", err)
	}
	if !IsKeyError(ErrKeyColon.With(nil)) || !IsKeyError(ErrKeyEmpty) || IsKeyError(ErrValueTooLarge) || IsKeyError(errors.New("x")) {
		t.Error("IsKeyError")
	}
}

func TestParseLevel(t *testing.T) {
	for in, want := range map[string]Level{"error": LevelError, " Warn ": LevelWarn, "OFF": LevelOff} {
		if got, err := ParseLevel(in); err != nil || got != want {
			t.Errorf("ParseLevel(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseLevel("loud"); err == nil {
		t.Error("ParseLevel accepted loud")
	}
}

func TestValidateValue(t *testing.T) {
	if err := ValidateValue(nil); err != nil {
		t.Errorf("empty value: %v", err)
	}
	if err := ValidateValue(bytes.Repeat([]byte("x"), MaxValueSize)); err != nil {
		t.Errorf("max-size value: %v", err)
	}
	if err := ValidateValue(bytes.Repeat([]byte("x"), MaxValueSize+1)); !errors.Is(err, ErrValueTooLarge) {
		t.Errorf("oversize value: %v", err)
	}
	if err := ValidateValue([]byte{0xff, 0xfe}); !errors.Is(err, ErrValueNotUTF8) {
		t.Errorf("invalid utf-8: %v", err)
	}
	if err := ValidateValue([]byte("multi-line\ncert ✓")); err != nil {
		t.Errorf("utf-8 text: %v", err)
	}
}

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
		{strings.Repeat("a", MaxKeyLength), nil},
		{"", ErrKeyEmpty},
		{strings.Repeat("a", MaxKeyLength+1), ErrKeyTooLong},
		{"/leading-slash", ErrKeyInvalid},
		{"trailing-slash/", ErrKeyInvalid},
		{"double//slash", ErrKeyInvalid},
		{".dot-start", ErrKeyInvalid},
		{"a/-dash-start", ErrKeyInvalid},
		{"has space", ErrKeyInvalid},
		{"star/*", ErrKeyInvalid},
		{"ünicode", ErrKeyInvalid},
		{"colon:here", ErrKeyInvalid},
	}
	for _, tc := range tests {
		if got := ValidateKey(tc.key); !errors.Is(got, tc.want) {
			t.Errorf("ValidateKey(%q) = %v, want %v", tc.key, got, tc.want)
		}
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

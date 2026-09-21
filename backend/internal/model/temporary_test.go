package model

import (
	"errors"
	"testing"
	"time"
)

func TestParseTemporaryRange(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want time.Duration
	}{
		{"30s", 30 * time.Second},
		{"1m", time.Minute},
		{"4h", 4 * time.Hour},
		{"7d", 7 * 24 * time.Hour},
		{"2w", 14 * 24 * time.Hour},
		{" 4h ", 4 * time.Hour},
		{"365d", MaxTemporaryRange},
	} {
		got, err := ParseTemporaryRange(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("%q: %v %v, want %v", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{"", "h", "4", "4x", "0h", "-1h", "1.5h", "4 h", "4hh", "366d", "1y",
		"9223372036854775807w", "4H"} {
		if _, err := ParseTemporaryRange(in); !errors.Is(err, ErrTemporaryRangeInvalid) {
			t.Errorf("%q: %v", in, err)
		}
	}
}

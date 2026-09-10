package model

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeIdentityName(t *testing.T) {
	cases := []struct {
		in   string
		want string
		err  error
	}{
		{"jellyfin", "jellyfin", nil},
		{"  Home Assistant ", "Home Assistant", nil},
		{"", "", ErrIdentityNameEmpty},
		{"   ", "", ErrIdentityNameEmpty},
		{strings.Repeat("a", MaxIdentityNameLength), strings.Repeat("a", MaxIdentityNameLength), nil},
		{strings.Repeat("a", MaxIdentityNameLength+1), "", ErrIdentityNameTooLong},
		{"tab\there", "", ErrIdentityNameInvalid},
		{"new\nline", "", ErrIdentityNameInvalid},
	}
	for _, tc := range cases {
		got, err := NormalizeIdentityName(tc.in)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("NormalizeIdentityName(%q) = %q, %v; want %q, %v", tc.in, got, err, tc.want, tc.err)
		}
	}
}

package model

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeNames(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
		err  error
	}{
		{" Ada ", "Ada", nil},
		{"Ada Byron", "Ada Byron", nil},
		{"Ünïcødé 名", "Ünïcødé 名", nil},
		{"", "", ErrFirstNameEmpty},
		{"   ", "", ErrFirstNameEmpty},
		{strings.Repeat("a", MaxNameLength+1), "", ErrFirstNameTooLong},
		{"Ada\x00", "", ErrFirstNameInvalid},
		{"Ada\tB", "", ErrFirstNameInvalid},
	} {
		got, err := NormalizeFirstName(tc.in)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("NormalizeFirstName(%q) = %q, %v; want %q, %v", tc.in, got, err, tc.want, tc.err)
		}
	}
	if _, err := NormalizeLastName(""); !errors.Is(err, ErrLastNameEmpty) {
		t.Errorf("last name empty: %v", err)
	}
	if _, err := NormalizeLastName("x\x01"); !errors.Is(err, ErrLastNameInvalid) {
		t.Errorf("last name invalid: %v", err)
	}
	if got := FullName("Ada", "Lovelace"); got != "Ada Lovelace" {
		t.Errorf("FullName = %q", got)
	}
	u := User{FirstName: "Ada", LastName: "Lovelace"}
	if u.Name() != "Ada Lovelace" {
		t.Errorf("Name without display name = %q", u.Name())
	}
	u.DisplayName = "Countess"
	if u.Name() != "Countess" {
		t.Errorf("Name with display name = %q", u.Name())
	}
}

// The display name is optional: empty clears it, and anything else follows
// the same rules as a name.
func TestNormalizeDisplayName(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
		err  error
	}{
		{"", "", nil},
		{"   ", "", nil},
		{" Ada L. ", "Ada L.", nil},
		{strings.Repeat("a", MaxNameLength+1), "", ErrDisplayNameTooLong},
		{"Ada\x00", "", ErrDisplayNameInvalid},
	} {
		got, err := NormalizeDisplayName(tc.in)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("NormalizeDisplayName(%q) = %q, %v; want %q, %v", tc.in, got, err, tc.want, tc.err)
		}
	}
}

// A locale is checked for its shape and nothing else: the server keeps no
// list of languages. Case is kept, because a tag is a key the web UI looks up
// (en-XA is not en-xa). This table is the Go side of users_locale_format.
func TestNormalizeLocale(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
		err  error
	}{
		{"", "", nil},
		{" en ", "en", nil},
		{"pt-BR", "pt-BR", nil},
		{"en-XA", "en-XA", nil},
		{"zh-Hans-CN", "zh-Hans-CN", nil},
		{"e", "", ErrLocaleInvalid},
		{"en_US", "", ErrLocaleInvalid},
		{"en-", "", ErrLocaleInvalid},
		{"english language", "", ErrLocaleInvalid},
		{strings.Repeat("e", MaxLocaleLength+1), "", ErrLocaleInvalid},
	} {
		got, err := NormalizeLocale(tc.in)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("NormalizeLocale(%q) = %q, %v; want %q, %v", tc.in, got, err, tc.want, tc.err)
		}
	}
}

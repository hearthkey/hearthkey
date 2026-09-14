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

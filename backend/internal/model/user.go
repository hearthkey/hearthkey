package model

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

// MaxNameLength bounds a person's first and last name, each.
const MaxNameLength = 64

var (
	// ErrFirstNameEmpty is returned for a blank first name.
	ErrFirstNameEmpty = apierr.New("first_name_empty", "first name must not be empty")
	// ErrFirstNameTooLong is returned for a first name over MaxNameLength.
	ErrFirstNameTooLong = apierr.New("first_name_too_long", fmt.Sprintf("first name must be at most %d characters", MaxNameLength)).
				With(map[string]any{"max": MaxNameLength})
	// ErrFirstNameInvalid is returned for a first name with control characters.
	ErrFirstNameInvalid = apierr.New("first_name_invalid", "first name must be printable text")
	// ErrLastNameEmpty is returned for a blank last name.
	ErrLastNameEmpty = apierr.New("last_name_empty", "last name must not be empty")
	// ErrLastNameTooLong is returned for a last name over MaxNameLength.
	ErrLastNameTooLong = apierr.New("last_name_too_long", fmt.Sprintf("last name must be at most %d characters", MaxNameLength)).
				With(map[string]any{"max": MaxNameLength})
	// ErrLastNameInvalid is returned for a last name with control characters.
	ErrLastNameInvalid = apierr.New("last_name_invalid", "last name must be printable text")
)

// NameErrors lists every error the name checks can return, for a handler
// that maps them all to one status.
var NameErrors = []error{
	ErrFirstNameEmpty, ErrFirstNameTooLong, ErrFirstNameInvalid,
	ErrLastNameEmpty, ErrLastNameTooLong, ErrLastNameInvalid,
}

// NormalizeFirstName trims a first name and checks it: non-empty, printable,
// at most MaxNameLength characters. Names are free text in any script.
func NormalizeFirstName(name string) (string, error) {
	return normalizeName(name, ErrFirstNameEmpty, ErrFirstNameTooLong, ErrFirstNameInvalid)
}

// NormalizeLastName is NormalizeFirstName for the last name.
func NormalizeLastName(name string) (string, error) {
	return normalizeName(name, ErrLastNameEmpty, ErrLastNameTooLong, ErrLastNameInvalid)
}

func normalizeName(name string, empty, tooLong, invalid error) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", empty
	case utf8.RuneCountInString(name) > MaxNameLength:
		return "", tooLong
	}
	for _, r := range name {
		if r != ' ' && !unicode.IsPrint(r) {
			return "", invalid
		}
	}
	return name, nil
}

// FullName is first and last name with a space between.
func FullName(firstName, lastName string) string {
	return strings.TrimSpace(firstName + " " + lastName)
}

// Name is what to show for the user: the display name when one was set (by
// a directory, later), else the full name. This is the one rule for naming
// a person; the SQL in the store that names actors follows it too.
func (u User) Name() string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return FullName(u.FirstName, u.LastName)
}

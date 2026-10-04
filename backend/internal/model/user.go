package model

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"time"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
)

// MaxNameLength bounds a person's first and last name, each.
const MaxNameLength = 64

// MaxLocaleLength bounds a language tag. 35 characters is more than a
// well-formed BCP 47 tag needs in practice, and the users_locale_format
// constraint agrees.
const MaxLocaleLength = 35

// localePattern is a permissive BCP 47 shape: a two-to-eight letter primary
// tag and any number of alphanumeric subtags after it, each at most eight
// characters. The server does not keep a list of languages — which ones exist
// is the web UI's business — so this checks the grammar and nothing else. It
// must stay in step with the users_locale_format constraint.
var localePattern = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)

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
	// ErrDisplayNameTooLong is returned for a display name over MaxNameLength.
	ErrDisplayNameTooLong = apierr.New("display_name_too_long", fmt.Sprintf("display name must be at most %d characters", MaxNameLength)).
				With(map[string]any{"max": MaxNameLength})
	// ErrDisplayNameInvalid is returned for a display name with control characters.
	ErrDisplayNameInvalid = apierr.New("display_name_invalid", "display name must be printable text")
	// ErrLocaleInvalid is returned for a language tag that is not a BCP 47 shape.
	ErrLocaleInvalid = apierr.New("locale_invalid", "locale must be a language tag such as en or pt-BR")
)

// NameErrors lists every error the name checks can return, for a handler
// that maps them all to one status.
var NameErrors = []error{
	ErrFirstNameEmpty, ErrFirstNameTooLong, ErrFirstNameInvalid,
	ErrLastNameEmpty, ErrLastNameTooLong, ErrLastNameInvalid,
	ErrDisplayNameTooLong, ErrDisplayNameInvalid,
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

// NormalizeDisplayName trims the optional display name. Empty is how it is
// cleared, and the first and last name are shown again; anything else follows
// the same rules as a name.
func NormalizeDisplayName(name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", nil
	}
	// The empty case is handled above, so the first error is unreachable.
	return normalizeName(name, ErrDisplayNameInvalid, ErrDisplayNameTooLong, ErrDisplayNameInvalid)
}

// NormalizeLocale trims a language tag and checks its shape. Case is kept as
// it was given, because a locale is a key the web UI looks up (en-XA is not
// en-xa), not prose. An empty tag is how a person clears their choice; the
// caller decides whether that is allowed.
func NormalizeLocale(locale string) (string, error) {
	locale = strings.TrimSpace(locale)
	if locale == "" {
		return "", nil
	}
	if len(locale) > MaxLocaleLength || !localePattern.MatchString(locale) {
		return "", ErrLocaleInvalid
	}
	return locale, nil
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

// UserWithRole is a user row with what the administrative views need beside
// it: the instance role their membership carries ("" for none) and when their
// outstanding invitation expires (nil when there is none).
type UserWithRole struct {
	User
	InstanceRole    string
	InviteExpiresAt *time.Time
}

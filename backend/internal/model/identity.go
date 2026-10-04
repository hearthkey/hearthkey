package model

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
)

// MaxIdentityNameLength bounds an identity's name.
const MaxIdentityNameLength = 64

var (
	// ErrIdentityNameEmpty is returned for a blank identity name.
	ErrIdentityNameEmpty = apierr.New("identity_name_empty", "identity name must not be empty")
	// ErrIdentityNameTooLong is returned for a name over MaxIdentityNameLength.
	ErrIdentityNameTooLong = apierr.New("identity_name_too_long", fmt.Sprintf("identity name must be at most %d characters", MaxIdentityNameLength)).
				With(map[string]any{"max": MaxIdentityNameLength})
	// ErrIdentityNameInvalid is returned for a name with control characters.
	ErrIdentityNameInvalid = apierr.New("identity_name_invalid", "identity name must be printable text")
)

// NormalizeIdentityName trims an identity name and checks it: non-empty,
// printable, at most MaxIdentityNameLength characters. Names are free text
// (Infisical's are too) so "Home Assistant" is as valid as "jellyfin".
func NormalizeIdentityName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", ErrIdentityNameEmpty
	case utf8.RuneCountInString(name) > MaxIdentityNameLength:
		return "", ErrIdentityNameTooLong
	}
	for _, r := range name {
		if r != ' ' && !unicode.IsPrint(r) {
			return "", ErrIdentityNameInvalid
		}
	}
	return name, nil
}

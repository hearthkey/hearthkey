package model

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

const (
	// MaxKeyLength bounds a secret key name.
	MaxKeyLength = 256
	// MaxValueSize bounds a secret value in bytes: enough for certificates and kubeconfigs.
	MaxValueSize = 64 * 1024
	// KeySeparator splits a key into path-like segments by convention only.
	KeySeparator = '/'
)

var (
	// ErrKeyEmpty is returned for an empty key.
	ErrKeyEmpty = apierr.New("key_empty", "key must not be empty")
	// ErrKeyTooLong is returned for a key over MaxKeyLength.
	ErrKeyTooLong = apierr.New("key_too_long", fmt.Sprintf("key must be at most %d characters", MaxKeyLength)).
			With(map[string]any{"max": MaxKeyLength})
	// ErrKeyInvalid is returned for a key with characters or structure outside the grammar.
	ErrKeyInvalid = apierr.New("key_invalid", "key may contain letters, digits, _ . - and / as a separator; each segment must start with a letter, digit or _")
	// ErrValueTooLarge is returned for a value over MaxValueSize.
	ErrValueTooLarge = apierr.New("value_too_large", fmt.Sprintf("value must be at most %d bytes", MaxValueSize)).
				With(map[string]any{"max": MaxValueSize})
	// ErrValueNotUTF8 is returned for a value that is not valid UTF-8.
	ErrValueNotUTF8 = apierr.New("value_not_utf8", "value must be valid UTF-8")
)

// ValidateKey checks a secret key name against
// ^[A-Za-z0-9_][A-Za-z0-9_.-]*(/[A-Za-z0-9_][A-Za-z0-9_.-]*)*$ and MaxKeyLength.
// The database enforces the same rule, so this exists to give a clear error
// before a write is attempted.
func ValidateKey(key string) error {
	if key == "" {
		return ErrKeyEmpty
	}
	if len(key) > MaxKeyLength {
		return ErrKeyTooLong
	}
	for _, segment := range strings.Split(key, string(KeySeparator)) {
		if !validSegment(segment) {
			return ErrKeyInvalid
		}
	}
	return nil
}

// validSegment reports whether one /-delimited part of a key or pattern is
// well formed. When allowStar is false, "*" is rejected.
func validSegment(segment string) bool {
	return validSegmentWith(segment, false)
}

func validSegmentWith(segment string, allowStar bool) bool {
	if segment == "" {
		return false
	}
	for i := 0; i < len(segment); i++ {
		c := segment[i]
		switch {
		case isKeyStart(c):
		case c == '.' || c == '-':
			if i == 0 {
				return false
			}
		case c == '*' && allowStar:
		default:
			return false
		}
	}
	return true
}

func isKeyStart(c byte) bool {
	return c == '_' ||
		(c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9')
}

// ValidateValue checks a secret value: UTF-8 text of at most MaxValueSize bytes.
func ValidateValue(value []byte) error {
	if len(value) > MaxValueSize {
		return ErrValueTooLarge
	}
	if !utf8.Valid(value) {
		return ErrValueNotUTF8
	}
	return nil
}

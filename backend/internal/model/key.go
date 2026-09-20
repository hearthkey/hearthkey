package model

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

const (
	// MaxKeyLength bounds a secret key name, in characters.
	MaxKeyLength = 256
	// MaxValueSize bounds a secret value in bytes: enough for certificates and kubeconfigs.
	MaxValueSize = 64 * 1024
	// KeySeparator joins a folder path to the segment below it. A key is the
	// last segment alone and never contains it; an allow pattern still does.
	KeySeparator = PathSeparator
)

// The rules no policy can turn off. They are what the database constraint
// enforces too: an empty key names nothing, the length bounds the index, NUL
// cannot be stored, * is the allow-pattern wildcard, and / separates a key
// from the folder it lives in.
var (
	// ErrKeyEmpty is returned for an empty key.
	ErrKeyEmpty = apierr.New("key_empty", "key must not be empty")
	// ErrKeyTooLong is returned for a key over MaxKeyLength.
	ErrKeyTooLong = apierr.New("key_too_long", fmt.Sprintf("key must be at most %d characters", MaxKeyLength)).
			With(map[string]any{"max": MaxKeyLength})
	// ErrKeyNotText is returned for a key that is not valid UTF-8 or contains NUL.
	ErrKeyNotText = apierr.New("key_not_text", "key must be valid UTF-8 without NUL")
	// ErrKeyWildcard is returned for a key containing *, which allow patterns use.
	ErrKeyWildcard = apierr.New("key_wildcard", "key must not contain *, the allow-pattern wildcard")
	// ErrKeySlash is returned for a key containing /, which now separates a
	// key from the folder it lives in.
	ErrKeySlash = apierr.New("key_slash", "key must not contain /, which separates a key from its folder")
	// ErrValueTooLarge is returned for a value over MaxValueSize.
	ErrValueTooLarge = apierr.New("value_too_large", fmt.Sprintf("value must be at most %d bytes", MaxValueSize)).
				With(map[string]any{"max": MaxValueSize})
	// ErrValueNotUTF8 is returned for a value that is not valid UTF-8.
	ErrValueNotUTF8 = apierr.New("value_not_utf8", "value must be valid UTF-8")
)

// Check names one configurable key check. Each one looks for a specific
// kind of trouble a key can cause downstream, so an operator can relax them
// one at a time rather than all or nothing.
type Check string

const (
	// CheckControl rejects control characters (below 0x20, 0x7f and
	// U+0080 to U+009F), which are terminal escape sequences waiting to happen.
	CheckControl Check = "control"
	// CheckShell rejects the characters a shell or dotenv reader treats as
	// syntax: = ; & | < > ( ) { } [ ] $ ` \ ! # ~ ? ^
	CheckShell Check = "shell"
	// CheckQuotes rejects ' and ".
	CheckQuotes Check = "quotes"
	// CheckWhitespace rejects spaces and tabs.
	CheckWhitespace Check = "whitespace"
	// CheckPunctuation rejects the remaining ASCII punctuation: @ + , %
	CheckPunctuation Check = "punctuation"
	// CheckColon rejects :, which yaml and Infisical secret names cannot carry.
	CheckColon Check = "colon"
	// CheckNonASCII rejects every character outside ASCII.
	CheckNonASCII Check = "non_ascii"
	// CheckStructure rejects a segment that is empty or starts with . or -.
	// A key and a folder name are one segment each; an allow pattern is
	// matched against a whole address and so has several.
	CheckStructure Check = "structure"
	// CheckUppercase rejects a lowercase letter in the last segment, the way
	// Infisical's uppercase project setting does. Off by default, and never
	// applied to a folder name: the convention is about key names, and a
	// folder such as jellyfin stays lowercase.
	CheckUppercase Check = "uppercase"
)

// Checks lists every check in the order they are evaluated, which is also
// the order of severity: when several fire at error level, the first wins.
var Checks = []Check{CheckControl, CheckShell, CheckQuotes, CheckWhitespace, CheckPunctuation, CheckColon, CheckNonASCII, CheckStructure, CheckUppercase}

// The failure each check reports. The offending characters travel in
// params as "found" so a client can point at them; the message never does.
var (
	ErrKeyControlChars = apierr.New("key_control_chars", "key must not contain control characters")
	ErrKeyShellChars   = apierr.New("key_shell_chars", "key must not contain shell metacharacters (= ; & | < > ( ) { } [ ] $ ` \\ ! # ~ ? ^)")
	ErrKeyQuotes       = apierr.New("key_quotes", "key must not contain quotes")
	ErrKeyWhitespace   = apierr.New("key_whitespace", "key must not contain spaces or tabs")
	ErrKeyPunctuation  = apierr.New("key_punctuation", "key must not contain @ + , or %")
	ErrKeyColon        = apierr.New("key_colon", "key must not contain a colon")
	ErrKeyNonASCII     = apierr.New("key_non_ascii", "key must contain only ASCII characters")
	ErrKeyStructure    = apierr.New("key_structure", "a key or folder name must not be empty or start with . or -")
	ErrKeyNotUppercase = apierr.New("key_not_uppercase", "the last segment of the key must be uppercase")
)

var checkErrors = map[Check]*apierr.Error{
	CheckControl:     ErrKeyControlChars,
	CheckShell:       ErrKeyShellChars,
	CheckQuotes:      ErrKeyQuotes,
	CheckWhitespace:  ErrKeyWhitespace,
	CheckPunctuation: ErrKeyPunctuation,
	CheckColon:       ErrKeyColon,
	CheckNonASCII:    ErrKeyNonASCII,
	CheckStructure:   ErrKeyStructure,
	CheckUppercase:   ErrKeyNotUppercase,
}

// IsKeyError reports whether err is one of the key validation failures, so
// a handler can answer them all with one status.
func IsKeyError(err error) bool {
	var coded *apierr.Error
	if !errors.As(err, &coded) {
		return false
	}
	switch coded.Code {
	case ErrKeyEmpty.Code, ErrKeyTooLong.Code, ErrKeyNotText.Code, ErrKeyWildcard.Code, ErrKeySlash.Code:
		return true
	}
	for _, e := range checkErrors {
		if e.Code == coded.Code {
			return true
		}
	}
	return false
}

// Level says what a check does when it fires: refuse the key, accept it
// with a warning, or nothing.
type Level string

// The three levels: refuse the write, accept it with a warning, or nothing.
const (
	LevelError Level = "error"
	LevelWarn  Level = "warn"
	LevelOff   Level = "off"
)

// ParseLevel reads a level from configuration, case-insensitively.
func ParseLevel(s string) (Level, error) {
	switch l := Level(strings.ToLower(strings.TrimSpace(s))); l {
	case LevelError, LevelWarn, LevelOff:
		return l, nil
	default:
		return "", fmt.Errorf("must be error, warn or off")
	}
}

// KeyPolicy is the level of every check. A check missing from the map is
// off, so build one with DefaultKeyPolicy and adjust.
type KeyPolicy map[Check]Level

// DefaultKeyPolicy refuses everything but letters, digits, _ . and - in a
// well-formed segment, and does not care about case.
func DefaultKeyPolicy() KeyPolicy {
	p := make(KeyPolicy, len(Checks))
	for _, c := range Checks {
		p[c] = LevelError
	}
	p[CheckUppercase] = LevelOff
	return p
}

// CheckKey applies the rules no policy can turn off. Reads use it alone, so
// a key written under a looser policy stays reachable after the policy is
// tightened. They are also the secrets_key_format constraint, and the two
// must stay in step.
func CheckKey(key string) error {
	if key == "" {
		return ErrKeyEmpty
	}
	if !utf8.ValidString(key) || strings.IndexByte(key, 0) >= 0 {
		return ErrKeyNotText
	}
	if utf8.RuneCountInString(key) > MaxKeyLength {
		return ErrKeyTooLong
	}
	if strings.IndexByte(key, '*') >= 0 {
		return ErrKeyWildcard
	}
	if strings.IndexByte(key, KeySeparator) >= 0 {
		return ErrKeySlash
	}
	return nil
}

// Validate checks a key for a write. It returns the first check that fired
// at error level, in Checks order; otherwise the checks that fired at warn
// level, for the caller to report alongside the accepted write.
func (p KeyPolicy) Validate(key string) (warnings []*apierr.Error, err error) {
	if err := CheckKey(key); err != nil {
		return nil, err
	}
	return p.run(key, modeKey)
}

// ValidatePattern checks an allow pattern the same way, with * exempt from
// the wildcard rule and / still allowed: a pattern is matched against a whole
// address, not one segment. Warn-level findings are accepted silently, since
// an identity's patterns are written by the operator who set the levels.
func (p KeyPolicy) ValidatePattern(pattern string) error {
	if pattern == "" {
		return ErrKeyEmpty
	}
	if !utf8.ValidString(pattern) || strings.IndexByte(pattern, 0) >= 0 {
		return ErrKeyNotText
	}
	if utf8.RuneCountInString(pattern) > MaxKeyLength {
		return ErrKeyTooLong
	}
	_, err := p.run(pattern, modePattern)
	return err
}

// mode says what a run of the checks is looking at: a key, a folder name, or
// an allow pattern, which is the only one of the three that spans segments
// and may hold the wildcard.
type mode int

const (
	modeKey mode = iota
	modeFolder
	modePattern
)

func (p KeyPolicy) run(key string, m mode) ([]*apierr.Error, error) {
	found := findings(key, m)
	var warnings []*apierr.Error
	for _, c := range Checks {
		chars, hit := found[c]
		if !hit {
			continue
		}
		e := checkErrors[c]
		if chars != "" {
			e = e.With(map[string]any{"found": chars})
		}
		switch p[c] {
		case LevelError:
			return nil, e
		case LevelWarn:
			warnings = append(warnings, e)
		}
	}
	return warnings, nil
}

// findings runs every check and returns, per check that fired, the distinct
// offending characters in order of appearance (empty for the structural
// checks, which have no character to show). A key and a folder name are one
// segment; only a pattern is split on the separator. The uppercase
// convention is about key names, so it is not applied to a folder name.
func findings(key string, m mode) map[Check]string {
	out := map[Check]string{}
	seen := map[rune]bool{}
	add := func(c Check, r rune) {
		if seen[r] {
			return
		}
		seen[r] = true
		out[c] += string(r)
	}
	for _, r := range key {
		switch c := classify(r); {
		case c == "":
		case r == '*' && m == modePattern:
		default:
			add(c, r)
		}
	}
	for _, segment := range strings.Split(key, string(KeySeparator)) {
		if segment == "" || segment[0] == '.' || segment[0] == '-' {
			out[CheckStructure] = ""
			break
		}
	}
	if m == modeFolder {
		return out
	}
	last := key[strings.LastIndexByte(key, KeySeparator)+1:]
	for _, r := range last {
		if unicode.IsLower(r) {
			add(CheckUppercase, r)
		}
	}
	return out
}

// classify says which check a character belongs to, or "" for the base set
// of letters, digits, _ . - and the separator, which only a pattern reaches:
// CheckKey and CheckFolderName have refused it in a key or a name already.
func classify(r rune) Check {
	switch {
	case r == '_' || r == '.' || r == '-' || r == '/',
		r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return ""
	case r == ' ' || r == '\t':
		return CheckWhitespace
	case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f):
		return CheckControl
	case r == '\'' || r == '"':
		return CheckQuotes
	case r == ':':
		return CheckColon
	case r == '@' || r == '+' || r == ',' || r == '%':
		return CheckPunctuation
	case r == '*':
		return CheckShell // unreachable for keys, which CheckKey refused first
	case r < 0x80:
		return CheckShell
	default:
		return CheckNonASCII
	}
}

// ValidateKey checks a key against the default policy, for callers that
// have no operator configuration in hand.
func ValidateKey(key string) error {
	_, err := DefaultKeyPolicy().Validate(key)
	return err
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

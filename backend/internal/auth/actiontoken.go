package auth

import (
	"crypto/rand"
	"encoding/base64"
	"strings"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// actionTokenBytes is the entropy in a single-use link, the same as a bearer
// token's.
const actionTokenBytes = 32

// The prefix each purpose's token carries. It makes a token recognisable in a
// log line or a support message, and lets a route refuse one meant for
// something else before it ever reaches the database.
const (
	invitePrefix        = "hki_"
	passwordResetPrefix = "hkr_"
	emailChangePrefix   = "hke_"
)

// actionTokenPrefixes is the purpose of each prefix. It is the whole
// vocabulary: a token whose prefix is not here belongs to nothing.
var actionTokenPrefixes = map[string]model.UserActionPurpose{
	invitePrefix:        model.PurposeInvite,
	passwordResetPrefix: model.PurposePasswordReset,
	emailChangePrefix:   model.PurposeEmailChange,
}

// TokenPrefixes is every prefix this server puts in front of a token that may
// end up in a URL, a log line or an error string: the three single-use link
// purposes above and the challenge token of a half-finished sign-in. It is the
// whole vocabulary, so that scrubbing a log line has one list to read rather
// than a copy of its own; a new prefix belongs here beside its constant.
func TokenPrefixes() []string {
	return []string{invitePrefix, passwordResetPrefix, emailChangePrefix, mfaChallengePrefix}
}

// ActionTokenPrefix is the prefix tokens for this purpose carry, or "" for a
// purpose this server does not issue.
func ActionTokenPrefix(p model.UserActionPurpose) string {
	for prefix, purpose := range actionTokenPrefixes {
		if purpose == p {
			return prefix
		}
	}
	return ""
}

// NewActionToken returns a fresh single-use token for a purpose and the
// SHA-256 that is stored for it: the prefix, then 32 random bytes in unpadded
// base64url. Only the hash ever reaches the database, and it is written to
// user_action_tokens, never to access_tokens, so a link that arrives by email
// cannot resolve to a session however the bearer middleware is later written.
func NewActionToken(p model.UserActionPurpose) (token string, hash []byte, err error) {
	prefix := ActionTokenPrefix(p)
	if prefix == "" {
		return "", nil, ErrUnauthenticated
	}
	raw := make([]byte, actionTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	token = prefix + base64.RawURLEncoding.EncodeToString(raw)
	return token, HashToken(token), nil
}

// ActionTokenPurpose reports which purpose a presented token claims, from its
// prefix alone. A token with no known prefix claims none, and the caller
// refuses it without a query.
func ActionTokenPurpose(token string) (model.UserActionPurpose, bool) {
	for prefix, purpose := range actionTokenPrefixes {
		if strings.HasPrefix(token, prefix) {
			return purpose, true
		}
	}
	return "", false
}

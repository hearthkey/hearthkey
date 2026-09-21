package server

import (
	"strings"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
)

// tokenPrefixes is the whole vocabulary of prefixes a token this server issues
// can carry, read from the package that issues them so that there is one list
// rather than a copy: hki_ an invitation, hkr_ a password reset, hke_ an email
// change, hkm_ a half-finished sign-in.
var tokenPrefixes = auth.TokenPrefixes()

// tokenElision is what a token is replaced by: its prefix says which kind of
// link it was, which is all a log reader needs, and nothing that follows can
// be used.
const tokenElision = "…"

// scrubTokens hides every token in a string about to be logged. A single-use
// link arrives as a URL path — the web UI's /invite/hki_…, /reset-password/hkr_…
// and /account/email/confirm/hke_… pages are ordinary page requests, so the
// request log sees the whole thing — and a token can reach an error string the
// same way. Whatever follows a known prefix is therefore cut, leaving the
// prefix and an ellipsis: an access log is kept for a long time by people who
// are not meant to be able to sign in with it.
func scrubTokens(s string) string {
	for _, prefix := range tokenPrefixes {
		for at := 0; ; {
			i := strings.Index(s[at:], prefix)
			if i < 0 {
				break
			}
			i += at
			end := i + len(prefix)
			for end < len(s) && tokenByte(s[end]) {
				end++
			}
			s = s[:i+len(prefix)] + tokenElision + s[end:]
			at = i + len(prefix) + len(tokenElision)
		}
	}
	return s
}

// tokenByte reports whether b can be part of a token's body, which is
// unpadded base64url.
func tokenByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	}
	return b == '-' || b == '_'
}

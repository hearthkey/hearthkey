package mail

import "strings"

// Links builds the absolute links a mailed or displayed message carries.
// It is built once at start-up from the operator's validated
// HEARTHKEY_PUBLIC_URL and takes only a token as an argument: it never
// reads a request, so a forged Host header (or a proxy's, or a browser's)
// cannot influence a link, however the server was reached.
type Links struct {
	base string
}

// NewLinks returns a builder over base, config.Load's already-validated
// HEARTHKEY_PUBLIC_URL with no trailing slash, or "" when none is
// configured (no SMTP host was set, so nothing proved a link would ever
// leave). With no base, methods return a path only, for a caller with
// some other way to make it absolute (the browser's own origin, for
// instance) — never a fallback to a request.
func NewLinks(base string) Links {
	return Links{base: strings.TrimSuffix(base, "/")}
}

// Invitation is the link an invited person follows to accept.
func (l Links) Invitation(token string) string { return l.base + "/invite/" + token }

// PasswordReset is the link a password-reset message carries.
func (l Links) PasswordReset(token string) string { return l.base + "/reset-password/" + token }

// EmailConfirm is the link an email-change confirmation message carries.
func (l Links) EmailConfirm(token string) string { return l.base + "/account/email/confirm/" + token }

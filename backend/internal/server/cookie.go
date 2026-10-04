package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/auth"
)

// A browser session is the same opaque token a bearer client would send,
// carried in an http-only cookie instead, so one access_tokens row backs
// both and revocation works the same way. The cookie is SameSite=Strict, and
// over TLS it carries the __Host- prefix, which pins it to this host and to
// Path=/. Over plain HTTP the prefix is not allowed, so a plain name is used
// without Secure and the login logs a warning.
const (
	secureCookieName   = "__Host-hearthkey_session"
	insecureCookieName = "hearthkey_session"
)

// requestIsTLS reports whether the client reached us over HTTPS, directly or
// through a proxy that says so.
func requestIsTLS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// setSessionCookie issues the browser session. Max-Age is the longest a
// session can live; the server decides the real expiry on every request.
func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, sessionCookie(r, token, int(auth.SessionMaxTTL/time.Second)))
}

// clearSessionCookie expires both cookie names with the attributes of the
// current scheme; the browser drops whichever one it holds and ignores the
// other (a __Host- cookie set without Secure is rejected outright).
func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	for _, name := range []string{secureCookieName, insecureCookieName} {
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure follows the request scheme; see the comment at the top of this file
			Name:     name,
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   requestIsTLS(r),
			SameSite: http.SameSiteStrictMode,
		})
	}
}

func sessionCookie(r *http.Request, token string, maxAge int) *http.Cookie {
	name := insecureCookieName
	if requestIsTLS(r) {
		name = secureCookieName
	}
	return &http.Cookie{ //nolint:gosec // Secure follows the request scheme; see the comment at the top of this file
		Name:     name,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   requestIsTLS(r),
		SameSite: http.SameSiteStrictMode,
	}
}

// sessionFromCookie returns the token carried by the session cookie, if any.
func sessionFromCookie(r *http.Request) (string, bool) {
	for _, name := range []string{secureCookieName, insecureCookieName} {
		if c, err := r.Cookie(name); err == nil && c.Value != "" {
			return c.Value, true
		}
	}
	return "", false
}

// sameSiteRequest reports whether a state-changing request authenticated by
// the cookie came from this site. Browsers say so in Sec-Fetch-Site; older
// ones send Origin on cross-site POSTs, which is compared with the origin the
// browser used: X-Forwarded-Host and X-Forwarded-Proto when a proxy set
// them, else the request's own Host and scheme. A request carrying neither
// header is not a browser form or fetch, and the cookie's SameSite=Strict
// already keeps browsers from sending it cross-site; this check is the
// second lock.
func sameSiteRequest(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin"
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		return strings.EqualFold(origin, requestOrigin(r))
	}
	return true
}

// requestOrigin is the origin the browser addressed, as far as we can tell.
func requestOrigin(r *http.Request) string {
	scheme := "http"
	if requestIsTLS(r) {
		scheme = "https"
	}
	host := r.Host
	if fwd := r.Header.Get("X-Forwarded-Host"); fwd != "" {
		host = fwd
	}
	return scheme + "://" + host
}

type cookieAuthKey struct{}

func withCookieAuth(ctx context.Context) context.Context {
	return context.WithValue(ctx, cookieAuthKey{}, true)
}

// authenticatedByCookie reports whether the caller arrived through the
// session cookie rather than a bearer token.
func authenticatedByCookie(ctx context.Context) bool {
	v, _ := ctx.Value(cookieAuthKey{}).(bool)
	return v
}

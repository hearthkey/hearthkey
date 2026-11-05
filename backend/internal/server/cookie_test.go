package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// do sends a request with arbitrary headers and returns the response and its
// decoded body.
func (s *dbServer) do(method, path string, headers map[string]string, body any, out any) *http.Response {
	s.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			s.t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, s.URL+path, &buf)
	if err != nil {
		s.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if out != nil {
		_ = json.NewDecoder(res.Body).Decode(out)
	}
	return res
}

func sessionCookieFrom(t *testing.T, res *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range res.Cookies() {
		if c.Name == secureCookieName || c.Name == insecureCookieName {
			return c
		}
	}
	t.Fatalf("no session cookie in %v", res.Header.Values("Set-Cookie"))
	return nil
}

func TestCookieSession(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)

	// Setup as a browser: the session arrives as a cookie, not in the body.
	var sess api.SessionResponse
	res := s.do(http.MethodPost, "/api/v1/setup", nil, map[string]any{"email": "admin@example.com", "password": "password1", "firstName": "Ada", "lastName": "Lovelace", "cookie": true}, &sess)
	if res.StatusCode != http.StatusCreated || sess.Token != "" || sess.User.Email != "admin@example.com" {
		t.Fatalf("setup: %d %+v", res.StatusCode, sess)
	}
	c := sessionCookieFrom(t, res)
	if c.Name != insecureCookieName || c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.MaxAge != int(auth.SessionMaxTTL/time.Second) || c.Value == "" {
		t.Fatalf("cookie over plain http: %+v", c)
	}

	// Login as a browser behind a TLS-terminating proxy: the __Host- form.
	res = s.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"X-Forwarded-Proto": "https"}, map[string]any{"email": "admin@example.com", "password": "password1", "cookie": true}, &sess)
	if res.StatusCode != http.StatusOK || sess.Token != "" {
		t.Fatalf("login: %d %+v", res.StatusCode, sess)
	}
	tlsCookie := sessionCookieFrom(t, res)
	if tlsCookie.Name != secureCookieName || !tlsCookie.Secure || !tlsCookie.HttpOnly {
		t.Fatalf("cookie behind tls: %+v", tlsCookie)
	}

	// Login without asking for a cookie still returns a token and sets none.
	res = s.do(http.MethodPost, "/api/v1/auth/login", nil, map[string]any{"email": "admin@example.com", "password": "password1"}, &sess)
	if res.StatusCode != http.StatusOK || sess.Token == "" || len(res.Cookies()) != 0 {
		t.Fatalf("token login: %d %+v cookies %v", res.StatusCode, sess, res.Cookies())
	}
	bearer := sess.Token
	s.project(bearer, "homelab")

	cookie := map[string]string{"Cookie": c.Name + "=" + c.Value}
	var me api.MeResponse
	if res := s.do(http.MethodGet, "/api/v1/auth/me", cookie, nil, &me); res.StatusCode != http.StatusOK || me.Email != "admin@example.com" {
		t.Fatalf("me via cookie: %d %+v", res.StatusCode, me)
	}
	if res := s.do(http.MethodGet, "/api/v1/auth/me", map[string]string{"Cookie": secureCookieName + "=" + tlsCookie.Value}, nil, &me); res.StatusCode != http.StatusOK {
		t.Fatalf("me via __Host- cookie: %d", res.StatusCode)
	}

	// Writes through the cookie must come from this site.
	put := map[string]any{"value": "v", "createFolders": true}
	var errRes httpx.ErrorResponse
	for name, extra := range map[string]map[string]string{
		"cross-site fetch": {"Sec-Fetch-Site": "cross-site"},
		"same-site fetch":  {"Sec-Fetch-Site": "same-site"},
		"foreign origin":   {"Origin": "https://evil.example"},
	} {
		h := map[string]string{"Cookie": cookie["Cookie"]}
		for k, v := range extra {
			h[k] = v
		}
		res := s.do(http.MethodPut, dev+"/secrets/app/KEY", h, put, &errRes)
		if res.StatusCode != http.StatusForbidden || errRes.Error.Code != "cross_site_request" {
			t.Errorf("%s: %d %q, want 403 cross_site_request", name, res.StatusCode, errRes.Error.Code)
		}
	}
	for name, extra := range map[string]map[string]string{
		"same-origin fetch":  {"Sec-Fetch-Site": "same-origin"},
		"matching origin":    {"Origin": "http://" + strings.TrimPrefix(s.URL, "http://")},
		"no browser headers": {},
	} {
		h := map[string]string{"Cookie": cookie["Cookie"]}
		for k, v := range extra {
			h[k] = v
		}
		res := s.do(http.MethodPut, dev+"/secrets/app/KEY", h, put, nil)
		if res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusOK {
			t.Errorf("%s: %d, want 2xx", name, res.StatusCode)
		}
	}
	// Reads through the cookie are not subject to the check (SameSite=Strict
	// keeps the cookie off cross-site GETs in the browser itself).
	if res := s.do(http.MethodGet, "/api/v1/auth/me", map[string]string{"Cookie": cookie["Cookie"], "Sec-Fetch-Site": "cross-site"}, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("cross-site GET via cookie: %d", res.StatusCode)
	}
	// Bearer tokens are not cookies; fetch metadata does not apply to them.
	if res := s.do(http.MethodPut, dev+"/secrets/app/OTHER", map[string]string{"Authorization": "Bearer " + bearer, "Sec-Fetch-Site": "cross-site"}, put, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("cross-site PUT via bearer: %d", res.StatusCode)
	}

	// Logout through the cookie revokes the session and expires the cookie.
	res = s.do(http.MethodPost, "/api/v1/auth/logout", map[string]string{"Cookie": cookie["Cookie"], "Sec-Fetch-Site": "same-origin"}, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", res.StatusCode)
	}
	cleared := false
	for _, sc := range res.Cookies() {
		if sc.Name == c.Name && sc.MaxAge < 0 && sc.Value == "" {
			cleared = true
		}
	}
	if !cleared {
		t.Fatalf("logout did not clear the cookie: %v", res.Header.Values("Set-Cookie"))
	}
	if res := s.do(http.MethodGet, "/api/v1/auth/me", cookie, nil, &errRes); res.StatusCode != http.StatusUnauthorized || errRes.Error.Code != "unauthorized" {
		t.Fatalf("me after logout: %d %q", res.StatusCode, errRes.Error.Code)
	}
	// A bearer logout sets no cookie headers at all.
	if res := s.do(http.MethodPost, "/api/v1/auth/logout", map[string]string{"Authorization": "Bearer " + bearer}, nil, nil); res.StatusCode != http.StatusNoContent || len(res.Cookies()) != 0 {
		t.Fatalf("bearer logout: %d cookies %v", res.StatusCode, res.Cookies())
	}
}

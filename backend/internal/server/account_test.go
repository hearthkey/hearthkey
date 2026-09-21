package server

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

// sessionKeys is every key a session row may carry. The test below compares
// the JSON as it goes over the wire against this list, so a field that leaks
// something derived from the token — the token itself, or its hash — fails
// here rather than in someone's browser.
var sessionKeys = []string{
	"authMethods", "createdAt", "createdFrom", "current", "expiresAt",
	"id", "kind", "label", "lastUsedAt", "pending", "userAgent",
}

// sessionRows returns the sessions as raw JSON objects, so the test can look
// at the keys and not only at the fields this package happens to decode.
func (s *dbServer) sessionRows(token string) []map[string]any {
	s.t.Helper()
	var raw struct {
		Sessions []map[string]any `json:"sessions"`
	}
	res := s.call(http.MethodGet, "/api/v1/account/sessions", token, nil, &raw)
	if res.StatusCode != http.StatusOK {
		s.t.Fatalf("list sessions: status %d", res.StatusCode)
	}
	return raw.Sessions
}

// Two sessions, one revoked from the other: the revoked one stops working at
// once, revoke-others keeps the one it was asked from, and no row ever
// carries a token or a hash.
func TestAccountSessionsListAndRevoke(t *testing.T) {
	s := newDBServer(t)
	first := s.setup()
	second, res := s.login("password1")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("second login: %d", res.StatusCode)
	}

	rows := s.sessionRows(second.Token)
	if len(rows) != 2 {
		t.Fatalf("%d sessions, want 2", len(rows))
	}
	for _, row := range rows {
		got := make([]string, 0, len(row))
		for k := range row {
			got = append(got, k)
		}
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(sessionKeys, ",") {
			t.Fatalf("session keys %v, want %v", got, sessionKeys)
		}
	}

	var list SessionListResponse
	s.call(http.MethodGet, "/api/v1/account/sessions", second.Token, nil, &list)
	var current, other SessionResponseItem
	for _, row := range list.Sessions {
		if row.Current {
			current = row
		} else {
			other = row
		}
	}
	if current.ID == "" || other.ID == "" || current.Kind != "browser" || current.Pending {
		t.Fatalf("sessions %+v", list.Sessions)
	}
	// The user agent and address of the login are what describes a session.
	if current.CreatedFrom == "" || len(current.AuthMethods) != 0 || current.Label != "" {
		t.Fatalf("current session %+v", current)
	}

	// Revoking the other one is immediate: its next request is a 401.
	res = s.call(http.MethodDelete, "/api/v1/account/sessions/"+other.ID, second.Token, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke: %d", res.StatusCode)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/auth/me", first.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	if rows := s.sessionRows(second.Token); len(rows) != 1 {
		t.Fatalf("%d sessions after revoking one", len(rows))
	}

	// Revoking it again, and anything that is not a live session of this
	// user, answer the same code and say nothing about which it was.
	for _, id := range []string{other.ID, uuid.NewString(), "not-a-uuid"} {
		res = s.call(http.MethodDelete, "/api/v1/account/sessions/"+id, second.Token, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "session_not_found")
	}

	// Signing out everywhere else keeps this session, whatever else goes.
	third, _ := s.login("password1")
	var revoked RevokedSessionsResponse
	res = s.call(http.MethodPost, "/api/v1/account/sessions:revoke-others", second.Token, nil, &revoked)
	if res.StatusCode != http.StatusOK || revoked.Revoked != 1 {
		t.Fatalf("revoke others: %d %+v", res.StatusCode, revoked)
	}
	res = s.call(http.MethodGet, "/api/v1/auth/me", third.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	if res := s.call(http.MethodGet, "/api/v1/auth/me", second.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("the calling session was revoked: %d", res.StatusCode)
	}
}

// One person's sessions are not another's: revoking by id answers the same
// not-found as an id that never existed.
func TestAccountSessionsAreNotAnotherPersonsBusiness(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup()
	_, danaToken := s.member(admin.Token)

	rows := s.sessionRows(danaToken)
	if len(rows) != 1 {
		t.Fatalf("dana sees %d sessions", len(rows))
	}
	var list SessionListResponse
	s.call(http.MethodGet, "/api/v1/account/sessions", admin.Token, nil, &list)
	if len(list.Sessions) != 1 {
		t.Fatalf("the administrator sees %d sessions", len(list.Sessions))
	}
	var bad httpx.ErrorResponse
	res := s.call(http.MethodDelete, "/api/v1/account/sessions/"+list.Sessions[0].ID, danaToken, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "session_not_found")
	if res := s.call(http.MethodGet, "/api/v1/auth/me", admin.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatal("someone else's revoke went through")
	}
}

// A CLI login waiting for a decision is listed beside the sessions, marked
// pending, and is denied through the route that already exists rather than
// revoked: there is no token behind it yet.
func TestAccountSessionsListPendingCLILogins(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup()

	var start CLILoginStartResponse
	res := s.call(http.MethodPost, "/api/v1/auth/cli", "", map[string]any{"label": "erik@thinkpad"}, &start)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("start cli login: %d", res.StatusCode)
	}
	var list SessionListResponse
	s.call(http.MethodGet, "/api/v1/account/sessions", admin.Token, nil, &list)
	var pending SessionResponseItem
	for _, row := range list.Sessions {
		if row.Pending {
			pending = row
		}
	}
	if pending.ID != start.ID || pending.Kind != "cli" || pending.Label != "erik@thinkpad" {
		t.Fatalf("pending row %+v", list.Sessions)
	}
	// It is not a session: revoking it says so.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodDelete, "/api/v1/account/sessions/"+pending.ID, admin.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "session_not_found")

	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+pending.ID+"/deny", admin.Token, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("deny: %d", res.StatusCode)
	}
	s.call(http.MethodGet, "/api/v1/account/sessions", admin.Token, nil, &list)
	for _, row := range list.Sessions {
		if row.Pending {
			t.Fatalf("a denied login is still listed: %+v", row)
		}
	}
}

// An identity has no account page: every route there is a user session's.
func TestAccountRoutesRefuseIdentities(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup()
	token := s.identityToken(admin.Token)

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/account/sessions"},
		{http.MethodDelete, "/api/v1/account/sessions/" + uuid.NewString()},
		{http.MethodPost, "/api/v1/account/sessions:revoke-others"},
	} {
		var bad httpx.ErrorResponse
		res := s.call(tc.method, tc.path, token, nil, &bad)
		errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")
	}
}

// identityToken creates an identity and logs it in, returning its token.
func (s *dbServer) identityToken(adminToken string) string {
	s.t.Helper()
	var created struct {
		ID           string `json:"id"`
		ClientID     string `json:"clientId"`
		ClientSecret string `json:"clientSecret"`
	}
	res := s.call(http.MethodPost, "/api/v1/identities", adminToken, map[string]any{"name": "jellyfin"}, &created)
	if res.StatusCode != http.StatusCreated {
		s.t.Fatalf("create identity: %d", res.StatusCode)
	}
	var login struct {
		AccessToken string `json:"accessToken"`
	}
	body, _ := json.Marshal(map[string]any{"clientId": created.ClientID, "clientSecret": created.ClientSecret})
	res = s.call(http.MethodPost, "/api/v1/auth/identity/login", "", string(body), &login)
	if res.StatusCode != http.StatusOK || login.AccessToken == "" {
		s.t.Fatalf("identity login: %d", res.StatusCode)
	}
	return login.AccessToken
}

package server

import (
	"net/http"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

func TestCLILoginRoutes(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup()

	var start CLILoginStartResponse
	res := s.call(http.MethodPost, "/api/v1/auth/cli", "", map[string]string{"label": "alice@laptop"}, &start)
	if res.StatusCode != http.StatusCreated || start.ID == "" || start.Secret == "" || start.PollInterval < 1 {
		t.Fatalf("start: %d %+v", res.StatusCode, start)
	}

	// The web UI needs a user session to look at or decide the request.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/auth/cli/"+start.ID, "", nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	var info CLILoginResponse
	res = s.call(http.MethodGet, "/api/v1/auth/cli/"+start.ID, admin.Token, nil, &info)
	if res.StatusCode != http.StatusOK || info.Label != "alice@laptop" || info.Status != "pending" {
		t.Fatalf("get: %d %+v", res.StatusCode, info)
	}
	res = s.call(http.MethodGet, "/api/v1/auth/cli/not-a-uuid", admin.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "login_request_not_found")

	var poll CLILoginPollResponse
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/poll", "", map[string]string{"secret": start.Secret}, &poll)
	if res.StatusCode != http.StatusOK || poll.Status != "pending" || poll.Token != "" {
		t.Fatalf("poll: %d %+v", res.StatusCode, poll)
	}
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/poll", "", map[string]string{"secret": "nope"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "login_request_not_found")

	var sess SessionResponse
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/approve", admin.Token, nil, &sess)
	if res.StatusCode != http.StatusOK || sess.Token == "" || sess.Token == admin.Token || sess.User.Email != "admin@example.com" {
		t.Fatalf("approve: %d %+v", res.StatusCode, sess)
	}
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/approve", admin.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "already_decided")

	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/poll", "", map[string]string{"secret": start.Secret}, &poll)
	if res.StatusCode != http.StatusOK || poll.Status != "approved" || poll.Token != sess.Token || poll.User == nil || poll.ExpiresAt == nil {
		t.Fatalf("poll approved: %d %+v", res.StatusCode, poll)
	}
	if res := s.call(http.MethodGet, "/api/v1/auth/me", poll.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("cli session: %d", res.StatusCode)
	}
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/poll", "", map[string]string{"secret": start.Secret}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "login_request_not_found")

	// Deny path.
	res = s.call(http.MethodPost, "/api/v1/auth/cli", "", nil, &start)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("start again: %d", res.StatusCode)
	}
	if res := s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/deny", admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("deny: %d", res.StatusCode)
	}
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/poll", "", map[string]string{"secret": start.Secret}, &poll)
	if res.StatusCode != http.StatusOK || poll.Status != "denied" {
		t.Fatalf("poll denied: %d %+v", res.StatusCode, poll)
	}
}

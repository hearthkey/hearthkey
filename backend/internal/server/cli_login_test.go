package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

func TestCLILoginRoutes(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup()

	var start CLILoginStartResponse
	res := s.call(http.MethodPost, "/api/v1/auth/cli", "", map[string]string{"label": "alice@laptop"}, &start)
	if res.StatusCode != http.StatusCreated || start.ID == "" || start.Secret == "" || len(start.UserCode) != 9 || start.PollInterval < 1 {
		t.Fatalf("start: %d %+v", res.StatusCode, start)
	}

	// The web UI needs a user session to look at or decide the request.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/auth/cli/"+start.ID, "", nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	// The page sees the self-reported label and the server-observed
	// addresses, never the code.
	var info CLILoginResponse
	res = s.call(http.MethodGet, "/api/v1/auth/cli/"+start.ID, admin.Token, nil, &info)
	if res.StatusCode != http.StatusOK || info.Label != "alice@laptop" || info.Status != "pending" || info.StartedFrom != "127.0.0.1" || info.ViewedFrom != "127.0.0.1" {
		t.Fatalf("get: %d %+v", res.StatusCode, info)
	}
	var raw map[string]any
	s.call(http.MethodGet, "/api/v1/auth/cli/"+start.ID, admin.Token, nil, &raw)
	if _, leaked := raw["userCode"]; leaked {
		t.Fatalf("get leaks the user code: %v", raw)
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

	// Approval needs the code the CLI printed; the link alone is not enough,
	// and the browser never receives the token.
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/approve", admin.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "body_empty")
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/approve", admin.Token, map[string]string{"userCode": "BBBB-BBBB"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "user_code_mismatch")
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/approve", admin.Token, map[string]string{"userCode": start.UserCode}, &raw)
	if res.StatusCode != http.StatusNoContent || res.ContentLength > 0 {
		t.Fatalf("approve: %d %v", res.StatusCode, raw)
	}
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/approve", admin.Token, map[string]string{"userCode": start.UserCode}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "already_decided")

	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+start.ID+"/poll", "", map[string]string{"secret": start.Secret}, &poll)
	if res.StatusCode != http.StatusOK || poll.Status != "approved" || poll.Token == "" || poll.Token == admin.Token || poll.User == nil || poll.ExpiresAt == nil {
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

// Behind a proxy the address a login started from is the one the proxy
// appended, not the proxy itself.
func TestCLILoginStartedFromProxy(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup()
	req, _ := http.NewRequest(http.MethodPost, s.URL+"/api/v1/auth/cli", nil)
	req.Header.Set("X-Forwarded-For", "10.0.0.9, 192.0.2.10")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var start CLILoginStartResponse
	if err := json.NewDecoder(res.Body).Decode(&start); err != nil || res.StatusCode != http.StatusCreated {
		t.Fatalf("start: %d %v", res.StatusCode, err)
	}
	_ = res.Body.Close()
	var info CLILoginResponse
	s.call(http.MethodGet, "/api/v1/auth/cli/"+start.ID, admin.Token, nil, &info)
	if info.StartedFrom != "192.0.2.10" || info.ViewedFrom != "127.0.0.1" {
		t.Fatalf("addresses %+v", info)
	}
}

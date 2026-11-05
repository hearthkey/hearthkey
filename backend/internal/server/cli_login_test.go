package server

import (
	"net/http"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

func TestCLILoginRoutes(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup()

	var start api.CLILoginStartResponse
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
	var info api.CLILoginResponse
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

	var poll api.CLILoginPollResponse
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

// Behind a trusted proxy the address a login started from is the one the
// proxy appended, not the proxy itself; an untrusted peer's header is ignored.
func TestCLILoginStartedFromProxy(t *testing.T) {
	t.Parallel()
	trusted, err := httpx.ParseTrustedProxies("private")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		cfg  config.Config
		want string
	}{
		{"trusted", config.Config{TrustedProxies: trusted}, "192.0.2.10"},
		{"untrusted", config.Config{}, "127.0.0.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newDBServerWith(t, tc.cfg)
			admin := s.setup()
			s.forwardedFor = "10.0.0.9, 192.0.2.10"
			var start api.CLILoginStartResponse
			if res := s.call(http.MethodPost, "/api/v1/auth/cli", "", nil, &start); res.StatusCode != http.StatusCreated {
				t.Fatalf("start: %d", res.StatusCode)
			}
			s.forwardedFor = ""
			var info api.CLILoginResponse
			s.call(http.MethodGet, "/api/v1/auth/cli/"+start.ID, admin.Token, nil, &info)
			if info.StartedFrom != tc.want || info.ViewedFrom != "127.0.0.1" {
				t.Fatalf("addresses %+v, want started from %s", info, tc.want)
			}
		})
	}
}

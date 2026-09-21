package server

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/config"
	"github.com/hearthkey/hearthkey-backend/internal/metrics"
)

// A single-use link is a page of the web UI, so its token arrives in the URL
// and would otherwise be written whole to the access log. One test per prefix,
// and one for a path that must come through untouched.
func TestScrubTokensHidesEveryPrefix(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"invitation", "/invite/hki_Zm9vYmFyLTEyMw", "/invite/hki_…"},
		{"password reset", "/reset-password/hkr_Zm9vYmFyLTEyMw", "/reset-password/hkr_…"},
		{"email change", "/account/email/confirm/hke_Zm9vYmFyLTEyMw", "/account/email/confirm/hke_…"},
		{"mfa challenge", "resolve challenge hkm_Zm9vYmFyLTEyMw: no rows", "resolve challenge hkm_…: no rows"},
		{"query string too", "/invite?token=hki_Zm9vYmFyLTEyMw&x=1", "/invite?token=hki_…&x=1"},
		{"two in one line", "hki_aaa and hkr_bbb", "hki_… and hkr_…"},
		{"an ordinary path", "/api/v1/projects/homelab/environments/dev/secrets/jellyfin/DB_PASSWORD", "/api/v1/projects/homelab/environments/dev/secrets/jellyfin/DB_PASSWORD"},
		{"a word that merely starts the same way", "/api/v1/projects/hkinvoices/environments/dev/secrets", "/api/v1/projects/hkinvoices/environments/dev/secrets"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := scrubTokens(tc.in); got != tc.want {
				t.Fatalf("scrubTokens(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// The request log and the metrics route label are the two places a page
// request for a single-use link is recorded; neither may carry the token.
func TestTheRequestLogAndTheRouteLabelCarryNoToken(t *testing.T) {
	const token = "hki_Zm9vYmFyLTEyMzQ1Njc4OTA" //nolint:gosec // a made-up token, not a credential
	logs := &syncBuffer{}
	log := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	m, err := metrics.New(nil, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(New(config.Config{}, nil, nil, log, Options{Metrics: m}))
	t.Cleanup(ts.Close)

	for _, path := range []string{"/invite/" + token, "/api/v1/invitations/" + token} {
		res, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
	}
	if strings.Contains(logs.String(), token) {
		t.Fatalf("the log carries the token:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), "path=/invite/hki_…") {
		t.Fatalf("the log does not carry the scrubbed path:\n%s", logs.String())
	}

	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if strings.Contains(rec.Body.String(), "hki_") {
		t.Fatalf("a metrics label carries a token:\n%s", rec.Body.String())
	}
}

// internalError logs the path and the error text, and both go through the
// same scrubbing: a route authenticated by a token has it in the path.
func TestInternalErrorLogsNoToken(t *testing.T) {
	const token = "hkr_Zm9vYmFyLTEyMzQ1Njc4OTA" //nolint:gosec // a made-up token, not a credential
	logs := &syncBuffer{}
	s := &Server{log: slog.New(slog.NewTextHandler(logs, nil))}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/password/reset/"+token, nil)
	s.internalError(httptest.NewRecorder(), r, errors.New("consume "+token+": no rows"))
	if strings.Contains(logs.String(), token) {
		t.Fatalf("internalError logged the token:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), "hkr_…") {
		t.Fatalf("internalError did not log the prefix:\n%s", logs.String())
	}
}

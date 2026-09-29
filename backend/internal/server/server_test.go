package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/config"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/mail"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	h := New(config.Config{}, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{})
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts
}

func TestHealthz(t *testing.T) {
	ts := newTestServer(t)
	res, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestReadyzWithoutDatabase(t *testing.T) {
	ts := newTestServer(t)
	res, err := http.Get(ts.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", res.StatusCode)
	}
}

func TestStatus(t *testing.T) {
	ts := newTestServer(t)
	res, err := http.Get(ts.URL + "/api/v1/status")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	var body api.StatusResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Name != "hearthkey" || body.Database != "unavailable" {
		t.Fatalf("unexpected body %+v", body)
	}
	if body.Mail != "log" || body.MailConfigured || body.PublicURL != "" {
		t.Fatalf("mail defaults %+v", body)
	}
}

// TestStatusReportsMailConfigured covers the fields TB-00 adds: an
// SMTP-backed Mailer and a configured public URL are both reflected.
func TestStatusReportsMailConfigured(t *testing.T) {
	cfg := config.Config{PublicURL: "https://hearthkey.example"}
	sender := mail.NewSMTPSender(mail.SMTPConfig{Host: "127.0.0.1", Port: 1, From: "a@example.com", TLS: mail.TLSNone})
	opts := Options{Mail: mail.NewMailer(sender, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))}
	h := New(cfg, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), opts)
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)

	res, err := http.Get(ts.URL + "/api/v1/status")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var body api.StatusResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Mail != "smtp" || !body.MailConfigured || body.PublicURL != "https://hearthkey.example" {
		t.Fatalf("unexpected body %+v", body)
	}
}

// Every API response, including errors, refuses caching; the UI keeps its
// own cache policy.
func TestAPIResponsesAreNotCached(t *testing.T) {
	ts := newTestServer(t)
	for _, path := range []string{"/api/v1/status", "/api/v1/nope", "/api/v1/secrets/app/KEY"} {
		res, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if cc, pr := res.Header.Get("Cache-Control"), res.Header.Get("Pragma"); cc != "no-store" || pr != "no-cache" {
			t.Errorf("%s: Cache-Control %q Pragma %q", path, cc, pr)
		}
	}
	res, err := http.Get(ts.URL + "/projects/abc")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if cc := res.Header.Get("Cache-Control"); cc != "no-cache" || res.Header.Get("Pragma") != "" {
		t.Fatalf("ui Cache-Control %q Pragma %q", cc, res.Header.Get("Pragma"))
	}
}

func TestNonAPIPathServesHTML(t *testing.T) {
	ts := newTestServer(t)
	res, err := http.Get(ts.URL + "/projects/abc")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("content-type %q", ct)
	}
}

func TestAPINotFoundIsJSON(t *testing.T) {
	ts := newTestServer(t)
	res, err := http.Get(ts.URL + "/api/v1/nope")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("status %d", res.StatusCode)
	}
	var body httpx.ErrorResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "route_not_found" {
		t.Fatalf("code %q", body.Error.Code)
	}
}

func TestExternalWebURLRedirects(t *testing.T) {
	h := New(config.Config{WebURL: "http://localhost:5173"}, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{})
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(ts.URL + "/cli-login?id=abc&port=1")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusTemporaryRedirect || res.Header.Get("Location") != "http://localhost:5173/cli-login?id=abc&port=1" {
		t.Fatalf("status %d location %q", res.StatusCode, res.Header.Get("Location"))
	}
	// API routes are unaffected and status reports the web URL.
	res, err = http.Get(ts.URL + "/api/v1/status")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var body api.StatusResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.WebURL != "http://localhost:5173" {
		t.Fatalf("webUrl %q", body.WebURL)
	}
}

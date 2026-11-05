package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/metrics"
)

// The two single-use-link counters are wired to the routes that make, replace,
// spend and refuse a link. The outcome is always one of the fixed words: a
// route that only describes a link counts nothing at all when it works.
func TestInvitationAndResetLinksAreCounted(t *testing.T) {
	t.Parallel()
	m, err := metrics.New(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })

	s := newDBServerOpts(t, config.Config{}, Options{Metrics: m})
	admin := s.setup().Token

	inv := s.invite(admin, map[string]any{"email": "dana@example.com"})
	token := tokenFrom(inv.Link)
	if res := s.call(http.MethodGet, "/api/v1/invitations/"+token, "", nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("describe: %d", res.StatusCode)
	}
	if res := s.call(http.MethodPost, "/api/v1/users/"+inv.User.ID+":resend-invite", admin, nil, &api.LinkResponse{}); res.StatusCode != http.StatusOK {
		t.Fatalf("resend: %d", res.StatusCode)
	}
	// The first link is superseded, so it is now one that will not resolve.
	if res := s.call(http.MethodGet, "/api/v1/invitations/"+token, "", nil, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("superseded: %d", res.StatusCode)
	}
	var resent api.LinkResponse
	s.call(http.MethodPost, "/api/v1/users/"+inv.User.ID+":resend-invite", admin, nil, &resent)
	if res := s.call(http.MethodPost, "/api/v1/invitations/"+tokenFrom(resent.Link)+":accept", "",
		map[string]any{"firstName": "Dana", "lastName": "Okafor", "password": memberPassword}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("accept: %d", res.StatusCode)
	}

	if res := s.call(http.MethodPost, "/api/v1/users/"+inv.User.ID+":reset-password", admin, nil, &api.LinkResponse{}); res.StatusCode != http.StatusOK {
		t.Fatalf("reset link: %d", res.StatusCode)
	}
	if res := s.call(http.MethodPost, "/api/v1/auth/password/forgot", "", map[string]any{"email": "nobody@example.com"}, nil); res.StatusCode != http.StatusAccepted {
		t.Fatalf("forgot: %d", res.StatusCode)
	}
	if res := s.call(http.MethodPost, "/api/v1/auth/password/reset", "",
		map[string]any{"token": "hkr_notone", "newPassword": "password3"}, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad reset: %d", res.StatusCode)
	}

	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	out := rec.Body.String()
	for _, want := range []string{
		`hearthkey_invitations_total{outcome="issued"} 1`,
		`hearthkey_invitations_total{outcome="resent"} 2`,
		`hearthkey_invitations_total{outcome="accepted"} 1`,
		`hearthkey_invitations_total{outcome="invalid"} 1`,
		`hearthkey_reset_links_total{outcome="issued"} 1`,
		`hearthkey_reset_links_total{outcome="requested"} 1`,
		`hearthkey_reset_links_total{outcome="invalid"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, `outcome=""`) {
		t.Errorf("a link was counted with no outcome:\n%s", out)
	}
}

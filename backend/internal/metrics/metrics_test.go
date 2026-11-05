package metrics

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

type fakeCounts struct {
	identities, users, tokens, projects, environments, folders, groups, customRoles, organizations int
	// byStatus is the people gauge's one label: a state, never a person.
	byStatus map[model.UserStatus]int
}

func (f fakeCounts) CountIdentities(context.Context) (int, error) { return f.identities, nil }
func (f fakeCounts) CountLiveTokens(context.Context, time.Time) (map[model.PrincipalType]int, error) {
	return map[model.PrincipalType]int{model.PrincipalUser: f.users, model.PrincipalIdentity: f.tokens}, nil
}
func (f fakeCounts) CountProjects(context.Context) (int, error)      { return f.projects, nil }
func (f fakeCounts) CountEnvironments(context.Context) (int, error)  { return f.environments, nil }
func (f fakeCounts) CountFolders(context.Context) (int, error)       { return f.folders, nil }
func (f fakeCounts) CountGroups(context.Context) (int, error)        { return f.groups, nil }
func (f fakeCounts) CountCustomRoles(context.Context) (int, error)   { return f.customRoles, nil }
func (f fakeCounts) CountOrganizations(context.Context) (int, error) { return f.organizations, nil }
func (f fakeCounts) CountUsersByStatus(context.Context) (map[model.UserStatus]int, error) {
	return f.byStatus, nil
}

func scrape(t *testing.T, m *Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("scrape %d", rec.Code)
	}
	return rec.Body.String()
}

func TestRequestDurationByRouteTemplate(t *testing.T) {
	m, err := New(nil, fakeCounts{identities: 3, users: 2, tokens: 5, projects: 4, environments: 9, folders: 12, groups: 2, customRoles: 7, organizations: 3,
		byStatus: map[model.UserStatus]int{model.UserInvited: 1, model.UserActive: 6, model.UserDisabled: 0}},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })

	r := chi.NewRouter()
	r.Use(m.Middleware)
	r.Route("/api", func(api chi.Router) {
		api.Route("/v1", func(v1 chi.Router) {
			v1.Get("/projects/{project}/environments/{env}/secrets/*", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			v1.Get("/identities/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
		})
	})
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	for _, req := range []struct{ method, path string }{
		{"GET", "/api/v1/projects/homelab/environments/prod/secrets/jellyfin/DB_PASSWORD"},
		{"GET", "/api/v1/projects/billing/environments/dev/secrets/homeassistant/TOKEN"},
		{"GET", "/api/v1/identities/0b3d6a56-3d5d-4a1e-9f6b-8d1c9f7b2a11"},
		{"GET", "/assets/index-abc123.js"},
		{"BREW", "/api/v1/projects/homelab/environments/prod/secrets/x"},
	} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(req.method, req.path, nil))
	}

	out := scrape(t, m)
	for _, want := range []string{
		`http_server_request_duration_seconds_count{http_request_method="GET",http_response_status_code="200",http_route="/api/v1/projects/{project}/environments/{env}/secrets/*"} 2`,
		`http_server_request_duration_seconds_count{http_request_method="GET",http_response_status_code="404",http_route="/api/v1/identities/{id}"} 1`,
		`http_server_request_duration_seconds_count{http_request_method="GET",http_response_status_code="200"} 1`,
		// chi answers an unknown method itself, before a route is matched, so no route label.
		`http_server_request_duration_seconds_count{http_request_method="_OTHER",http_response_status_code="405"} 1`,
		`hearthkey_identities 3`,
		`hearthkey_tokens{principal_type="identity"} 5`,
		`hearthkey_tokens{principal_type="user"} 2`,
		`hearthkey_projects 4`,
		`hearthkey_environments 9`,
		`hearthkey_folders 12`,
		`hearthkey_groups 2`,
		`hearthkey_custom_roles 7`,
		`hearthkey_organizations_total 3`,
		`hearthkey_users{status="invited"} 1`,
		`hearthkey_users{status="active"} 6`,
		`hearthkey_users{status="disabled"} 0`,
		`go_goroutines `,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// No label carries a project, an environment, a key name, a path with
	// one, or an id.
	for _, leak := range []string{"DB_PASSWORD", "homeassistant", "homelab", "billing", "prod", "0b3d6a56", "index-abc123", "otel_scope"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q leaked into the metrics", leak)
		}
	}
}

func TestMailAttemptsCounter(t *testing.T) {
	m, err := New(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })

	m.RecordMailAttempt("invitation", "sent")
	m.RecordMailAttempt("invitation", "failed")
	m.RecordMailAttempt("password_reset", "not_configured")

	out := scrape(t, m)
	for _, want := range []string{
		`hearthkey_mail_attempts_total{outcome="sent",template="invitation"} 1`,
		`hearthkey_mail_attempts_total{outcome="failed",template="invitation"} 1`,
		`hearthkey_mail_attempts_total{outcome="not_configured",template="password_reset"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

// The permission instruments: a decision by subject, action and outcome, and
// how long resolving a caller's rules took. Neither carries a project, a role
// or a person.
func TestPermissionInstruments(t *testing.T) {
	m, err := New(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })

	m.RecordPermissionDecision("secrets", "readValue", "allowed")
	m.RecordPermissionDecision("member", "grant-privileges", "denied")
	m.RecordPermissionResolution(0.002, false)
	m.RecordPermissionResolution(0.003, true)

	out := scrape(t, m)
	for _, want := range []string{
		`hearthkey_permission_decisions_total{action="readValue",outcome="allowed",subject="secrets"} 1`,
		`hearthkey_permission_decisions_total{action="grant-privileges",outcome="denied",subject="member"} 1`,
		`hearthkey_permission_resolution_duration_seconds_count{organization="false"} 1`,
		`hearthkey_permission_resolution_duration_seconds_count{organization="true"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestPoolGauges(t *testing.T) {
	t.Parallel()
	pool := testdb.Open(t)
	m, err := New(pool, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })
	if err := pool.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	out := scrape(t, m)
	for _, want := range []string{`hearthkey_db_pool_connections{state="idle"}`, `hearthkey_db_pool_max_connections `, `hearthkey_db_pool_acquires_total `, `hearthkey_db_pool_acquire_wait_seconds_total `} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, gauge := range []string{"hearthkey_identities", "hearthkey_projects", "hearthkey_environments", "hearthkey_folders", "hearthkey_groups", "hearthkey_custom_roles", "hearthkey_users"} {
		if strings.Contains(out, gauge) {
			t.Errorf("%s registered without a counter", gauge)
		}
	}
}

// The two single-use-link counters. Each outcome is a fixed word; neither
// carries a person, an address or a token.
func TestInvitationAndResetLinkCounters(t *testing.T) {
	m, err := New(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })

	m.RecordInvitation("issued")
	m.RecordInvitation("issued")
	m.RecordInvitation("accepted")
	m.RecordInvitation("invalid")
	m.RecordResetLink("requested")
	m.RecordResetLink("used")

	out := scrape(t, m)
	for _, want := range []string{
		`hearthkey_invitations_total{outcome="issued"} 2`,
		`hearthkey_invitations_total{outcome="accepted"} 1`,
		`hearthkey_invitations_total{outcome="invalid"} 1`,
		`hearthkey_reset_links_total{outcome="requested"} 1`,
		`hearthkey_reset_links_total{outcome="used"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

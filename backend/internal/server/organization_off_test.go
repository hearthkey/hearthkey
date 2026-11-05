package server_test

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/server"
)

// frozen is what an organization keeps once organizations are turned off: the
// ids the matrix below acts on, all made while they were on.
type frozen struct {
	admin, grace, leaver           person
	acme, empty                    api.OrganizationResponse
	wile, doomed, pending, outward string // users Acme owns
	mover, outsider                string // instance-level users
	bot, doomedBot, outBot         string // identities Acme owns
	instanceBot                    string
	team, doomedTeam, emptyTeam    string // groups Acme owns
	instanceTeam                   string
	graceMembership, botMembership string
	seat                           string // wile's seat in team
}

func newFrozen(t *testing.T, e *env) *frozen {
	t.Helper()
	l := &frozen{admin: e.setup()}
	tok := l.admin.Token
	l.grace = e.invite(tok, "grace@example.com")
	l.leaver = e.invite(tok, "leaver@example.com")
	l.mover = e.invite(tok, "mover@example.com").ID
	l.outsider = e.invite(tok, "outsider@example.com").ID
	l.acme = e.organization(tok, "acme")
	l.empty = e.organization(tok, "empty")
	e.project(tok, "web", &l.acme.ID)
	e.project(tok, "leaving", &l.acme.ID)
	e.project(tok, "homelab", nil)
	e.putSecret(tok, "web", "LANG", "C")

	l.wile = e.ownedPerson(tok, "wile@acme.example").ID
	l.doomed = e.ownedPerson(tok, "doomed@acme.example").ID
	l.outward = e.ownedPerson(tok, "outward@acme.example").ID
	var inv api.OrganizationInviteResponse
	e.call(http.MethodPost, "/api/v1/organizations/acme/users", tok, map[string]any{"email": "pending@acme.example", "sendMail": false}, &inv)
	l.pending = inv.User.ID

	bot, _ := e.identity(tok, "deployer")
	l.bot = bot.ID
	doomedBot, _ := e.identity(tok, "doomed-bot")
	l.doomedBot = doomedBot.ID
	outBot, _ := e.identity(tok, "out-bot")
	l.outBot = outBot.ID
	var ib api.IdentityCreatedResponse
	e.call(http.MethodPost, "/api/v1/identities", tok, map[string]any{"name": "instance-bot", "organizationId": nil}, &ib)
	l.instanceBot = ib.ID

	group := func(path, slug string) string {
		var g api.GroupResponse
		if res := e.call(http.MethodPost, path, tok, map[string]any{"name": slug, "slug": slug}, &g); res.StatusCode != http.StatusCreated {
			t.Fatalf("group %s: %d", slug, res.StatusCode)
		}
		return g.ID
	}
	l.team = group("/api/v1/organizations/acme/groups", "team")
	l.doomedTeam = group("/api/v1/organizations/acme/groups", "doomed-team")
	l.emptyTeam = group("/api/v1/organizations/acme/groups", "empty-team")
	l.instanceTeam = group("/api/v1/groups", "instance-team")
	var seat api.GroupMemberResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/groups/"+l.team+"/members", tok,
		map[string]any{"subject": map[string]any{"type": "user", "id": l.wile}}, &seat); res.StatusCode != http.StatusCreated {
		t.Fatalf("seat: %d", res.StatusCode)
	}
	l.seat = seat.ID

	l.graceMembership = e.orgMembership(tok, "acme", map[string]any{"type": "user", "id": l.grace.ID}, roleList("member"), roleList("viewer")).ID
	e.orgMembership(tok, "acme", map[string]any{"type": "user", "id": l.leaver.ID}, roleList("member"), nil)
	l.botMembership = e.orgMembership(tok, "acme", map[string]any{"type": "identity", "id": l.bot}, roleList("no-access"), nil).ID
	for _, slug := range []string{"keep", "drop"} {
		if res := e.call(http.MethodPost, "/api/v1/organizations/acme/memberships/"+l.graceMembership+"/privileges", tok, map[string]any{
			"slug": slug, "target": "projects", "permissions": rawJSON(`[{"subject":"secrets","action":["describeSecret"]}]`),
		}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("privilege %s: %d", slug, res.StatusCode)
		}
	}
	for _, slug := range []string{"reader", "spare"} {
		if res := e.call(http.MethodPost, "/api/v1/organizations/acme/roles", tok, map[string]any{"name": slug, "permissions": []any{}}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("role %s: %d", slug, res.StatusCode)
		}
	}
	for _, slug := range []string{"prod-human-only", "spare-rail"} {
		if res := e.call(http.MethodPost, "/api/v1/organizations/acme/guardrails", tok, map[string]any{
			"slug": slug, "appliesTo": "identities", "permissions": rawJSON(prodHumanOnly),
		}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("guardrail %s: %d", slug, res.StatusCode)
		}
	}
	if res := e.call(http.MethodDelete, "/api/v1/organizations/empty?confirm=empty", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete empty: %d", res.StatusCode)
	}
	return l
}

// offCase is one request to make once organizations are turned off. route is
// the route it exercises as the router names it, with a note after a space and
// a parenthesis when one route has more than one case; growth says the frozen
// state refuses it with organizations_disabled, and otherwise want is the
// status it answers as it always would.
type offCase struct {
	route  string
	growth bool
	want   int
	call   func(e *env, l *frozen) (int, string)
}

// answer makes a request and reads the status and, on a refusal, the code.
func answer(e *env, method, path, token string, body any) (int, string) {
	var out httpx.ErrorResponse
	res := e.call(method, "/api/v1"+path, token, body, &out)
	return res.StatusCode, out.Error.Code
}

func get(path func(*frozen) string) func(*env, *frozen) (int, string) {
	return func(e *env, l *frozen) (int, string) { return answer(e, http.MethodGet, path(l), l.admin.Token, nil) }
}

func send(method string, path func(*frozen) string, body func(*frozen) any) func(*env, *frozen) (int, string) {
	return func(e *env, l *frozen) (int, string) {
		var b any
		if body != nil {
			b = body(l)
		}
		return answer(e, method, path(l), l.admin.Token, b)
	}
}

func fixed(p string) func(*frozen) string { return func(*frozen) string { return p } }

const org = "/organizations/acme"

// offMatrix is the frozen state across every organization route, and the
// other routes where an organization grows or is left, in the order they run.
// Growth is refused; reading, access, enforcement, every reduction and every
// way out keep working. Destructive cases come after whatever they would take
// away.
var offMatrix = []offCase{
	{"GET /organizations", false, http.StatusOK, get(fixed("/organizations"))},
	{"POST /organizations", true, 0, send(http.MethodPost, fixed("/organizations"), func(*frozen) any { return map[string]any{"name": "globex"} })},
	{"GET /organizations/{org}", false, http.StatusOK, get(fixed(org))},
	{"PATCH /organizations/{org}", false, http.StatusOK, send(http.MethodPatch, fixed(org), func(*frozen) any { return map[string]any{"description": "frozen"} })},
	{"POST /organizations/{org}:join", true, 0, send(http.MethodPost, fixed(org+":join"), nil)},
	{"POST /organizations/{org}:restore", true, 0, send(http.MethodPost, fixed("/organizations/empty:restore"), nil)},
	{"GET /organizations/{org}/projects", false, http.StatusOK, get(fixed(org + "/projects"))},
	{"GET /organizations/{org}/policy", false, http.StatusOK, get(fixed(org + "/policy"))},
	{"PATCH /organizations/{org}/policy (loosening)", true, 0, send(http.MethodPatch, fixed(org+"/policy"), func(*frozen) any { return map[string]any{"sessionMaxLifetime": nil} })},
	{"PATCH /organizations/{org}/policy (tightening)", true, 0, send(http.MethodPatch, fixed(org+"/policy"), func(*frozen) any { return map[string]any{"sessionIdleTimeout": 3600} })},

	{"GET /organizations/{org}/guardrails", false, http.StatusOK, get(fixed(org + "/guardrails"))},
	{"POST /organizations/{org}/guardrails", true, 0, send(http.MethodPost, fixed(org+"/guardrails"), func(*frozen) any {
		return map[string]any{"slug": "more", "appliesTo": "all", "permissions": []any{}}
	})},
	{"GET /organizations/{org}/guardrails/{slug}", false, http.StatusOK, get(fixed(org + "/guardrails/prod-human-only"))},
	{"PATCH /organizations/{org}/guardrails/{slug}", true, 0, send(http.MethodPatch, fixed(org+"/guardrails/prod-human-only"), func(*frozen) any { return map[string]any{"appliesTo": "users"} })},
	{"DELETE /organizations/{org}/guardrails/{slug}", false, http.StatusNoContent, send(http.MethodDelete, fixed(org+"/guardrails/spare-rail"), nil)},

	{"GET /organizations/{org}/users", false, http.StatusOK, get(fixed(org + "/users"))},
	{"POST /organizations/{org}/users", true, 0, send(http.MethodPost, fixed(org+"/users"), func(*frozen) any { return map[string]any{"email": "new@acme.example", "sendMail": false} })},
	{"GET /organizations/{org}/users/{id}", false, http.StatusOK, get(func(l *frozen) string { return org + "/users/" + l.wile })},
	{"PATCH /organizations/{org}/users/{id}", false, http.StatusOK, send(http.MethodPatch, func(l *frozen) string { return org + "/users/" + l.wile }, func(*frozen) any { return map[string]any{"firstName": "Wile E."} })},
	{"PATCH /organizations/{org}/users/{id} (disable)", false, http.StatusOK, send(http.MethodPatch, func(l *frozen) string { return org + "/users/" + l.doomed }, func(*frozen) any { return map[string]any{"status": "disabled"} })},
	// A fresh link for somebody already invited invites nobody new.
	{"POST /organizations/{org}/users/{id}:resend-invite", false, http.StatusOK, send(http.MethodPost, func(l *frozen) string { return org + "/users/" + l.pending + ":resend-invite" }, nil)},
	{"POST /organizations/{org}/users/{id}:reset-password", false, http.StatusOK, send(http.MethodPost, func(l *frozen) string { return org + "/users/" + l.wile + ":reset-password" }, nil)},
	{"POST /organizations/{org}/users/{id}:reset-mfa", false, http.StatusNoContent, send(http.MethodPost, func(l *frozen) string { return org + "/users/" + l.wile + ":reset-mfa" }, nil)},
	{"DELETE /organizations/{org}/users/{id}", false, http.StatusNoContent, send(http.MethodDelete, func(l *frozen) string { return org + "/users/" + l.doomed + "?confirm=doomed@acme.example" }, nil)},

	{"GET /organizations/{org}/identities", false, http.StatusOK, get(fixed(org + "/identities"))},
	{"POST /organizations/{org}/identities", true, 0, send(http.MethodPost, fixed(org+"/identities"), func(*frozen) any { return map[string]any{"name": "new-bot"} })},
	{"POST /identities (into an organization)", true, 0, send(http.MethodPost, fixed("/identities"), func(l *frozen) any { return map[string]any{"name": "new-bot-2", "organizationId": l.acme.ID} })},
	{"GET /organizations/{org}/identities/{id}", false, http.StatusOK, get(func(l *frozen) string { return org + "/identities/" + l.bot })},
	{"PATCH /organizations/{org}/identities/{id}", false, http.StatusOK, send(http.MethodPatch, func(l *frozen) string { return org + "/identities/" + l.bot }, func(*frozen) any { return map[string]any{"name": "deployer-2"} })},
	{"POST /organizations/{org}/identities/{id}/rotate", false, http.StatusOK, send(http.MethodPost, func(l *frozen) string { return org + "/identities/" + l.bot + "/rotate" }, nil)},
	{"DELETE /organizations/{org}/identities/{id}", false, http.StatusNoContent, send(http.MethodDelete, func(l *frozen) string { return org + "/identities/" + l.doomedBot }, nil)},

	{"GET /organizations/{org}/groups", false, http.StatusOK, get(fixed(org + "/groups"))},
	{"POST /organizations/{org}/groups", true, 0, send(http.MethodPost, fixed(org+"/groups"), func(*frozen) any { return map[string]any{"name": "more", "slug": "more"} })},
	{"GET /organizations/{org}/groups/{id}", false, http.StatusOK, get(func(l *frozen) string { return org + "/groups/" + l.team })},
	{"PATCH /organizations/{org}/groups/{id}", false, http.StatusOK, send(http.MethodPatch, func(l *frozen) string { return org + "/groups/" + l.team }, func(*frozen) any { return map[string]any{"name": "Team"} })},
	{"GET /organizations/{org}/groups/{id}/members", false, http.StatusOK, get(func(l *frozen) string { return org + "/groups/" + l.team + "/members" })},
	{"POST /organizations/{org}/groups/{id}/members (external)", true, 0, send(http.MethodPost, func(l *frozen) string { return org + "/groups/" + l.team + "/members" }, func(l *frozen) any {
		return map[string]any{"subject": map[string]any{"type": "user", "id": l.outsider}}
	})},
	{"POST /organizations/{org}/groups/{id}/members (its own)", false, http.StatusCreated, send(http.MethodPost, func(l *frozen) string { return org + "/groups/" + l.team + "/members" }, func(l *frozen) any {
		return map[string]any{"subject": map[string]any{"type": "identity", "id": l.bot}}
	})},
	{"DELETE /organizations/{org}/groups/{id}/members/{memberId}", false, http.StatusNoContent, send(http.MethodDelete, func(l *frozen) string { return org + "/groups/" + l.team + "/members/" + l.seat }, nil)},
	{"DELETE /organizations/{org}/groups/{id}", false, http.StatusNoContent, send(http.MethodDelete, func(l *frozen) string { return org + "/groups/" + l.doomedTeam }, nil)},

	{"GET /organizations/{org}/memberships", false, http.StatusOK, get(fixed(org + "/memberships"))},
	{"POST /organizations/{org}/memberships", true, 0, send(http.MethodPost, fixed(org+"/memberships"), func(l *frozen) any {
		return map[string]any{"subject": map[string]any{"type": "user", "id": l.outsider}, "roles": roleList("member")}
	})},
	{"GET /organizations/{org}/memberships/{id}", false, http.StatusOK, get(func(l *frozen) string { return org + "/memberships/" + l.graceMembership })},
	{"PATCH /organizations/{org}/memberships/{id} (adding)", true, 0, send(http.MethodPatch, func(l *frozen) string { return org + "/memberships/" + l.graceMembership }, func(*frozen) any {
		return map[string]any{"projectRoles": roleList("viewer", "member")}
	})},
	{"PATCH /organizations/{org}/memberships/{id} (taking away)", false, http.StatusOK, send(http.MethodPatch, func(l *frozen) string { return org + "/memberships/" + l.graceMembership }, func(*frozen) any {
		return map[string]any{"projectRoles": []any{}}
	})},
	{"GET /organizations/{org}/memberships/{id}/privileges", false, http.StatusOK, get(func(l *frozen) string { return org + "/memberships/" + l.graceMembership + "/privileges" })},
	{"POST /organizations/{org}/memberships/{id}/privileges", true, 0, send(http.MethodPost, func(l *frozen) string { return org + "/memberships/" + l.graceMembership + "/privileges" }, func(*frozen) any {
		return map[string]any{"slug": "more", "target": "projects", "permissions": []any{}}
	})},
	{"PATCH /organizations/{org}/memberships/{id}/privileges/{slug}", true, 0, send(http.MethodPatch, func(l *frozen) string { return org + "/memberships/" + l.graceMembership + "/privileges/keep" }, func(*frozen) any {
		return map[string]any{"permissions": []any{}}
	})},
	{"DELETE /organizations/{org}/memberships/{id}/privileges/{slug}", false, http.StatusNoContent, send(http.MethodDelete, func(l *frozen) string { return org + "/memberships/" + l.graceMembership + "/privileges/drop" }, nil)},
	{"DELETE /organizations/{org}/memberships/{id}", false, http.StatusNoContent, send(http.MethodDelete, func(l *frozen) string { return org + "/memberships/" + l.botMembership }, nil)},

	{"GET /organizations/{org}/roles", false, http.StatusOK, get(fixed(org + "/roles"))},
	{"POST /organizations/{org}/roles", true, 0, send(http.MethodPost, fixed(org+"/roles"), func(*frozen) any { return map[string]any{"name": "more", "permissions": []any{}} })},
	{"GET /organizations/{org}/roles/{slug}", false, http.StatusOK, get(fixed(org + "/roles/reader"))},
	{"PATCH /organizations/{org}/roles/{slug}", true, 0, send(http.MethodPatch, fixed(org+"/roles/reader"), func(*frozen) any { return map[string]any{"description": "narrower"} })},
	{"DELETE /organizations/{org}/roles/{slug}", false, http.StatusNoContent, send(http.MethodDelete, fixed(org+"/roles/spare"), nil)},

	{"GET /organizations/{org}/permissions", false, http.StatusOK, get(fixed(org + "/permissions"))},
	{"POST /organizations/{org}/permissions:check", false, http.StatusOK, send(http.MethodPost, fixed(org+"/permissions:check"), func(l *frozen) any {
		return map[string]any{"subject": map[string]any{"type": "user", "id": l.grace.ID}, "on": "member", "action": "read"}
	})},

	// Projects: creating one in an organization and moving one in grow it;
	// work inside them, their own memberships included, and moving out do not.
	{"POST /projects (in an organization)", true, 0, send(http.MethodPost, fixed("/projects"), func(l *frozen) any { return map[string]any{"name": "more", "organizationId": l.acme.ID} })},
	{"PATCH /projects/{project} (moving in)", true, 0, send(http.MethodPatch, fixed("/projects/homelab"), func(l *frozen) any { return map[string]any{"organizationId": l.acme.ID} })},
	{"PATCH /projects/{project} (moving out)", false, http.StatusOK, send(http.MethodPatch, fixed("/projects/leaving"), func(*frozen) any { return map[string]any{"organizationId": nil} })},
	{"PUT /projects/{project}/environments/{env}/secrets/{path} (inside)", false, http.StatusOK, send(http.MethodPut, fixed("/projects/web/environments/dev/secrets/LANG"), func(*frozen) any { return map[string]any{"value": "en_GB"} })},
	{"POST /projects/{project}/memberships (its own)", false, http.StatusCreated, send(http.MethodPost, fixed("/projects/web/memberships"), func(l *frozen) any {
		return map[string]any{"subject": map[string]any{"type": "user", "id": l.outward}, "roles": roleList("viewer")}
	})},
	{"POST /projects/{project}/memberships (external)", true, 0, send(http.MethodPost, fixed("/projects/web/memberships"), func(l *frozen) any {
		return map[string]any{"subject": map[string]any{"type": "user", "id": l.outsider}, "roles": roleList("viewer")}
	})},

	// Transfers: into an organization is growth, out of it a way out.
	{"POST /users/{id}:transfer (in)", true, 0, send(http.MethodPost, func(l *frozen) string { return "/users/" + l.mover + ":transfer" }, func(l *frozen) any { return map[string]any{"organizationId": l.acme.ID} })},
	{"POST /users/{id}:transfer (out)", false, http.StatusOK, send(http.MethodPost, func(l *frozen) string { return "/users/" + l.outward + ":transfer" }, func(*frozen) any { return map[string]any{"organizationId": nil} })},
	{"POST /identities/{id}:transfer (in)", true, 0, send(http.MethodPost, func(l *frozen) string { return "/identities/" + l.instanceBot + ":transfer" }, func(l *frozen) any { return map[string]any{"organizationId": l.acme.ID} })},
	{"POST /identities/{id}:transfer (out)", false, http.StatusOK, send(http.MethodPost, func(l *frozen) string { return "/identities/" + l.outBot + ":transfer" }, func(*frozen) any { return map[string]any{"organizationId": nil} })},
	{"POST /groups/{id}:transfer (in)", true, 0, send(http.MethodPost, func(l *frozen) string { return "/groups/" + l.instanceTeam + ":transfer" }, func(l *frozen) any { return map[string]any{"organizationId": l.acme.ID} })},
	{"POST /groups/{id}:transfer (out)", false, http.StatusOK, send(http.MethodPost, func(l *frozen) string { return "/groups/" + l.emptyTeam + ":transfer" }, func(*frozen) any { return map[string]any{"organizationId": nil} })},

	// Leaving, deleting and purging are ways out.
	{"POST /organizations/{org}:leave", false, http.StatusNoContent, func(e *env, l *frozen) (int, string) {
		return answer(e, http.MethodPost, org+":leave", l.leaver.Token, nil)
	}},
	{"POST /organizations/{org}:purge", false, http.StatusNoContent, send(http.MethodPost, fixed("/organizations/empty:purge?confirm=empty"), nil)},
	{"DELETE /organizations/{org}", false, http.StatusConflict, send(http.MethodDelete, fixed(org+"?confirm=acme"), nil)},
}

// The frozen state, route by route: with organizations off every organization
// route and every other route where an organization grows answers growth with
// 403 organizations_disabled, and reading, access, enforcement, every
// reduction and every way out as they always do — and the table names every
// organization route and transfer, so a new one cannot be added without
// saying what turning organizations off does to it.
func TestOrganizationsOffFreezeGrowthAlone(t *testing.T) {
	t.Parallel()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	var mounted []string
	for _, r := range walk(t, server.New(config.Config{}, nil, nil, log, server.Options{})) {
		_, path, _ := strings.Cut(r, " ")
		if strings.HasPrefix(path, "/organizations") || strings.HasSuffix(path, ":transfer") {
			mounted = append(mounted, r)
		}
	}
	covered := map[string]bool{}
	for _, c := range offMatrix {
		route, _, _ := strings.Cut(c.route, " (")
		covered[route] = true
	}
	for _, r := range mounted {
		if !covered[r] {
			t.Errorf("%s is not in the organizations-off matrix", r)
		}
	}

	e := newEnv(t)
	l := newFrozen(t, e)
	e.setOrganizations(false)
	for _, c := range offMatrix {
		status, code := c.call(e, l)
		switch {
		case c.growth && (status != http.StatusForbidden || code != "organizations_disabled"):
			t.Errorf("%s: %d %q, want 403 organizations_disabled", c.route, status, code)
		case !c.growth && status != c.want:
			t.Errorf("%s: %d %q, want %d", c.route, status, code, c.want)
		}
	}

	// Each refusal was the switch's alone: with organizations on again, the
	// same requests succeed. Restoring is left out, because the organization it would
	// restore has been purged since.
	e.setOrganizations(true)
	for _, c := range offMatrix {
		if !c.growth || strings.HasSuffix(c.route, ":restore") {
			continue
		}
		if status, code := c.call(e, l); status >= http.StatusMultipleChoices {
			t.Errorf("%s, on again: %d %q", c.route, status, code)
		}
	}
}

// walk lists the API routes a handler serves, as "METHOD /path" below /api/v1.
func walk(t *testing.T, h http.Handler) []string {
	t.Helper()
	routes, ok := h.(chi.Routes)
	if !ok {
		t.Fatalf("the handler is a %T, not a chi router", h)
	}
	var out []string
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if after, found := strings.CutPrefix(route, "/api/v1"); found {
			out = append(out, method+" "+after)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

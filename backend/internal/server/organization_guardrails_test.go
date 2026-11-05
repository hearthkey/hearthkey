package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// identity makes a machine identity Acme owns and signs it in.
func (e *env) identity(token, name string) (api.IdentityCreatedResponse, string) {
	e.t.Helper()
	var bot api.IdentityCreatedResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/identities", token, map[string]any{"name": name}, &bot); res.StatusCode != http.StatusCreated {
		e.t.Fatalf("create identity %s: %d", name, res.StatusCode)
	}
	return bot, e.identityLogin(bot)
}

// identityLogin signs an identity in and returns its token.
func (e *env) identityLogin(bot api.IdentityCreatedResponse) string {
	e.t.Helper()
	var login api.IdentityLoginResponse
	if res := e.call(http.MethodPost, "/api/v1/auth/identity/login", "",
		map[string]any{"clientId": bot.ClientID, "clientSecret": bot.ClientSecret}, &login); res.StatusCode != http.StatusOK {
		e.t.Fatalf("identity login %s: %d", bot.Name, res.StatusCode)
	}
	return login.AccessToken
}

// addIdentity gives an identity a membership of a project with one role.
func (e *env) addIdentity(token, project, id, role string) {
	e.t.Helper()
	res := e.call(http.MethodPost, "/api/v1/projects/"+project+"/memberships", token, map[string]any{
		"subject": map[string]any{"type": "identity", "id": id},
		"roles":   roleList(role),
	}, nil)
	if res.StatusCode != http.StatusCreated {
		e.t.Fatalf("add identity %s to %s: %d", id, project, res.StatusCode)
	}
}

// putTZ writes TZ=UTC into an environment of a project.
func (e *env) putTZ(token, project, env string) {
	e.t.Helper()
	if res := e.call(http.MethodPut, "/api/v1/projects/"+project+"/environments/"+env+"/secrets/TZ", token,
		map[string]any{"value": "UTC"}, nil); res.StatusCode != http.StatusCreated {
		e.t.Fatalf("put TZ in %s/%s: %d", project, env, res.StatusCode)
	}
}

// readTZ answers the status of reading TZ's value in an environment: a secret the caller
// may describe and not read answers 200 with the value hidden, which is
// reported here as 403.
func (e *env) readTZ(token, project, env string) int {
	e.t.Helper()
	var s api.SecretResponse
	res := e.call(http.MethodGet, "/api/v1/projects/"+project+"/environments/"+env+"/secrets/TZ", token, nil, &s)
	if res.StatusCode == http.StatusOK && s.SecretValueHidden {
		return http.StatusForbidden
	}
	return res.StatusCode
}

// rawJSON is a document written out as a client sends it.
func rawJSON(s string) json.RawMessage { return json.RawMessage(s) }

const prodHumanOnly = `[{"subject":"secrets","action":["readValue"],"inverted":true,"conditions":{"environment":"prod"}}]`

// Guardrails are part of an organization's policy: read by its members,
// written by its administrators, forbid-only, bound to one kind of principal
// in every project the organization owns whatever they hold there, explained
// as the organization's, never reaching the organization's own
// administration, and editable only while organizations are on.
func TestGuardrails(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	acme := e.organization(admin.Token, "acme")
	e.project(admin.Token, "web", &acme.ID)
	e.putTZ(admin.Token, "web", "prod")
	e.putTZ(admin.Token, "web", "dev")
	bot, botToken := e.identity(admin.Token, "deployer")
	e.addIdentity(admin.Token, "web", bot.ID, "viewer")
	e.project(admin.Token, "api", &acme.ID)
	e.putTZ(admin.Token, "api", "prod")
	e.addIdentity(admin.Token, "api", bot.ID, "admin")
	if got := e.readTZ(botToken, "web", "prod"); got != http.StatusOK {
		t.Fatalf("before any guardrail: %d", got)
	}
	e.orgMembership(admin.Token, "acme", map[string]any{"type": "user", "id": grace.ID}, roleList("member"), nil)

	var bad httpx.ErrorResponse
	// A rule that allows is refused, naming it.
	res := e.call(http.MethodPost, "/api/v1/organizations/acme/guardrails", admin.Token, map[string]any{
		"slug": "mixed", "appliesTo": "all",
		"permissions": []map[string]any{{"subject": "environments", "action": "delete", "inverted": true}, {"subject": "secrets", "action": "readValue"}},
	}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "guardrail_allows")
	if bad.Error.Params["index"] != float64(1) {
		t.Fatalf("params: %+v", bad.Error.Params)
	}
	e.want(e.call(http.MethodPost, "/api/v1/organizations/acme/guardrails", admin.Token, map[string]any{
		"slug": "x", "appliesTo": "robots", "permissions": []any{},
	}, &bad), &bad, http.StatusBadRequest, "setting_invalid")
	// A member reads the policy and may not write it.
	e.want(e.call(http.MethodPost, "/api/v1/organizations/acme/guardrails", grace.Token, map[string]any{
		"slug": "prod-human-only", "appliesTo": "identities", "permissions": []any{},
	}, &bad), &bad, http.StatusForbidden, "permission_denied")

	var g api.GuardrailResponse
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/guardrails", admin.Token, map[string]any{
		"slug": "prod-human-only", "appliesTo": "identities", "permissions": rawJSON(prodHumanOnly),
	}, &g)
	if res.StatusCode != http.StatusCreated || g.Name != "prod-human-only" || g.AppliesTo != "identities" || len(g.Permissions) != 1 ||
		g.CreatedBy == nil || g.CreatedBy.ID != admin.ID {
		t.Fatalf("create: %d %+v", res.StatusCode, g)
	}
	e.want(e.call(http.MethodPost, "/api/v1/organizations/acme/guardrails", admin.Token, map[string]any{
		"slug": "prod-human-only", "appliesTo": "all", "permissions": []any{},
	}, &bad), &bad, http.StatusConflict, "guardrail_slug_taken")
	var list api.GuardrailListResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/guardrails", grace.Token, nil, &list); res.StatusCode != http.StatusOK ||
		list.TotalCount != 1 || list.Guardrails[0].Slug != "prod-human-only" {
		t.Fatalf("a member's list: %d %+v", res.StatusCode, list)
	}
	e.want(e.call(http.MethodGet, "/api/v1/organizations/acme/guardrails/nope", admin.Token, nil, &bad), &bad, http.StatusNotFound, "guardrail_not_found")

	// It binds the identity, even though a project admin granted it directly,
	// and not the person.
	if got := e.readTZ(botToken, "web", "prod"); got != http.StatusForbidden {
		t.Fatalf("the identity read prod: %d", got)
	}
	if got := e.readTZ(botToken, "web", "dev"); got != http.StatusOK {
		t.Fatalf("the identity read dev: %d", got)
	}
	if got := e.readTZ(botToken, "api", "prod"); got != http.StatusForbidden {
		t.Fatalf("the identity, an admin there, read prod in another of its projects: %d", got)
	}
	if got := e.readTZ(admin.Token, "web", "prod"); got != http.StatusOK {
		t.Fatalf("a person read prod: %d", got)
	}
	var check api.CheckResponse
	if res := e.call(http.MethodPost, "/api/v1/projects/web/permissions:check", admin.Token, map[string]any{
		"subject": map[string]any{"type": "identity", "id": bot.ID}, "on": "secrets", "action": "readValue", "environment": "prod", "secretPath": "/", "secretName": "TZ",
	}, &check); res.StatusCode != http.StatusOK || check.Allowed {
		t.Fatalf("explainer: %d %+v", res.StatusCode, check)
	}
	found := false
	for _, m := range check.Matched {
		if m.Effect == "forbid" && m.Source == "guardrail" && m.Slug == "prod-human-only" && m.Via == "guardrail:acme/prod-human-only" {
			found = true
		}
	}
	if !found {
		t.Fatalf("matched: %+v", check.Matched)
	}

	// Widened to everybody, it binds the person too.
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/guardrails/prod-human-only", admin.Token, map[string]any{"appliesTo": "all"}, &g); res.StatusCode != http.StatusOK || g.AppliesTo != "all" {
		t.Fatalf("patch: %d %+v", res.StatusCode, g)
	}
	if got := e.readTZ(admin.Token, "web", "prod"); got != http.StatusForbidden {
		t.Fatalf("a person read prod under an all guardrail: %d", got)
	}

	// Never the organization's own administration: a guardrail forbidding
	// role edits stops project roles, not the organization's.
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/guardrails", admin.Token, map[string]any{
		"slug": "roles-by-platform", "appliesTo": "all",
		"permissions": rawJSON(`[{"subject":"role","action":["create","edit","delete"],"inverted":true}]`),
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("create roles-by-platform: %d", res.StatusCode)
	}
	e.want(e.call(http.MethodPost, "/api/v1/projects/web/roles", admin.Token, map[string]any{"name": "Reader", "permissions": []any{}}, &bad),
		&bad, http.StatusForbidden, "permission_denied")
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/roles", admin.Token, map[string]any{"name": "Reader", "permissions": []any{}}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("an organization role under the guardrail: %d", res.StatusCode)
	}

	// Off: still enforced and readable; editing and writing are refused,
	// loosening included; deleting is a way out.
	e.setOrganizations(false)
	if got := e.readTZ(botToken, "web", "prod"); got != http.StatusForbidden {
		t.Fatalf("off, the identity read prod: %d", got)
	}
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/guardrails/prod-human-only", grace.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("off, read: %d", res.StatusCode)
	}
	e.want(e.call(http.MethodPatch, "/api/v1/organizations/acme/guardrails/prod-human-only", admin.Token, map[string]any{"appliesTo": "identities"}, &bad),
		&bad, http.StatusForbidden, "organizations_disabled")
	e.want(e.call(http.MethodPost, "/api/v1/organizations/acme/guardrails", admin.Token, map[string]any{
		"slug": "more", "appliesTo": "all", "permissions": []any{},
	}, &bad), &bad, http.StatusForbidden, "organizations_disabled")
	if res := e.call(http.MethodDelete, "/api/v1/organizations/acme/guardrails/prod-human-only", admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("off, delete: %d", res.StatusCode)
	}
	if got := e.readTZ(botToken, "web", "prod"); got != http.StatusOK {
		t.Fatalf("after delete, the identity read prod: %d", got)
	}
	if !strings.Contains(e.logs.String(), "action=guardrail.created") || !strings.Contains(e.logs.String(), "action=guardrail.deleted") {
		t.Fatal("guardrail events not recorded")
	}
}

// The directory opens to somebody who may add a member in some project, and
// that is asked project by project with every rule in force there: an
// organization's guardrail forbidding member: create closes it to somebody
// whose only member: create is in that organization's projects, and a
// project elsewhere opens it again.
func TestAGuardrailClosesTheDirectory(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	acme := e.organization(admin.Token, "acme")
	e.project(admin.Token, "web", &acme.ID)
	e.addMember(admin.Token, "web", grace.ID, "admin")
	directory := func() *http.Response {
		var out httpx.ErrorResponse
		res := e.call(http.MethodGet, "/api/v1/directory/users?query=Ada", grace.Token, nil, &out)
		if res.StatusCode == http.StatusForbidden && out.Error.Code != "permission_denied" {
			t.Fatalf("refused with %q", out.Error.Code)
		}
		return res
	}
	if res := directory(); res.StatusCode != http.StatusOK {
		t.Fatalf("an admin of web: %d", res.StatusCode)
	}
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/guardrails", admin.Token, map[string]any{
		"slug": "no-new-members", "appliesTo": "users",
		"permissions": rawJSON(`[{"subject":"member","action":["create"],"inverted":true}]`),
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("guardrail: %d", res.StatusCode)
	}
	if res := directory(); res.StatusCode != http.StatusForbidden {
		t.Fatalf("under the guardrail: %d", res.StatusCode)
	}
	e.project(admin.Token, "homelab", nil)
	e.addMember(admin.Token, "homelab", grace.ID, "admin")
	if res := directory(); res.StatusCode != http.StatusOK {
		t.Fatalf("an admin of homelab too: %d", res.StatusCode)
	}
}

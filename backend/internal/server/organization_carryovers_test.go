package server_test

import (
	"net/http"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// A project does not leave its organization while its own memberships hold
// the organization's custom roles, which would grant nothing outside it and
// come back to life on its return: role_in_use with the count, until they are
// changed.
func TestMovingOutRefusedWhileOrganizationRolesAreHeld(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	acme := e.organization(admin.Token, "acme")
	e.project(admin.Token, "web", &acme.ID)
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/roles", admin.Token, map[string]any{"name": "Reader", "slug": "reader", "permissions": []any{}}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("role: %d", res.StatusCode)
	}
	e.addMember(admin.Token, "web", grace.ID, "reader")

	var bad httpx.ErrorResponse
	e.want(e.call(http.MethodPatch, "/api/v1/projects/web", admin.Token, map[string]any{"organizationId": nil}, &bad), &bad, http.StatusConflict, "role_in_use")
	if bad.Error.Params["count"] != float64(1) {
		t.Fatalf("params: %+v", bad.Error.Params)
	}
	var members struct {
		Memberships []struct {
			ID      string `json:"id"`
			Subject struct {
				ID string `json:"id"`
			} `json:"subject"`
		} `json:"memberships"`
	}
	e.call(http.MethodGet, "/api/v1/projects/web/memberships", admin.Token, nil, &members)
	for _, m := range members.Memberships {
		if m.Subject.ID == grace.ID {
			if res := e.call(http.MethodPatch, "/api/v1/projects/web/memberships/"+m.ID, admin.Token, map[string]any{"roles": roleList("viewer")}, nil); res.StatusCode != http.StatusOK {
				t.Fatalf("change role: %d", res.StatusCode)
			}
		}
	}
	if res := e.call(http.MethodPatch, "/api/v1/projects/web", admin.Token, map[string]any{"organizationId": nil}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("move out: %d", res.StatusCode)
	}
}

// Renaming an environment of an organization's project counts the documents
// its organization applies there — custom roles, project privileges,
// guardrails — beside the project's own, and never rewrites them from the
// project, so a project cannot rename its way out of a guardrail.
func TestEnvironmentRenameSeesTheOrganizationsRules(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	acme := e.organization(admin.Token, "acme")
	e.project(admin.Token, "web", &acme.ID)
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/guardrails", admin.Token, map[string]any{
		"slug": "prod-human-only", "appliesTo": "identities", "permissions": rawJSON(prodHumanOnly),
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("guardrail: %d", res.StatusCode)
	}
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/roles", admin.Token, map[string]any{
		"name": "Staging reader", "permissions": rawJSON(`[{"subject":"secrets","action":["readValue"],"conditions":{"environment":"staging"}}]`),
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("organization role: %d", res.StatusCode)
	}
	m := e.orgMembership(admin.Token, "acme", map[string]any{"type": "user", "id": grace.ID}, roleList("member"), nil)
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/memberships/"+m.ID+"/privileges", admin.Token, map[string]any{
		"slug": "staging-tz", "target": "projects", "permissions": rawJSON(`[{"subject":"secrets","action":["readValue"],"conditions":{"environment":"staging"}}]`),
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("privilege: %d", res.StatusCode)
	}
	if res := e.call(http.MethodPost, "/api/v1/projects/web/roles", admin.Token, map[string]any{
		"name": "Dev reader", "permissions": rawJSON(`[{"subject":"secrets","action":["readValue"],"conditions":{"environment":"dev"}}]`),
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("project role: %d", res.StatusCode)
	}

	var bad httpx.ErrorResponse
	rename := func(from, to string, rewrite bool) int {
		bad = httpx.ErrorResponse{}
		return e.call(http.MethodPatch, "/api/v1/projects/web/environments/"+from, admin.Token,
			map[string]any{"slug": to, "rewriteRules": rewrite}, &bad).StatusCode
	}
	counts := func(roles, privileges, orgRoles, orgPrivileges, guardrails float64) {
		t.Helper()
		p := bad.Error.Params
		if bad.Error.Code != "environment_slug_in_use" || p["roles"] != roles || p["privileges"] != privileges ||
			p["organizationRoles"] != orgRoles || p["organizationPrivileges"] != orgPrivileges || p["guardrails"] != guardrails {
			t.Fatalf("refusal: %+v", bad.Error)
		}
	}
	if got := rename("prod", "production", true); got != http.StatusConflict {
		t.Fatalf("renaming the guardrail's environment: %d", got)
	}
	counts(0, 0, 0, 0, 1)
	if got := rename("staging", "stage", true); got != http.StatusConflict {
		t.Fatalf("renaming the organization's environment: %d", got)
	}
	counts(0, 0, 1, 1, 0)
	// The project's own are rewritten on request, as before.
	if got := rename("dev", "development", false); got != http.StatusConflict {
		t.Fatalf("renaming dev without rewriting: %d", got)
	}
	counts(1, 0, 0, 0, 0)
	if got := rename("dev", "development", true); got != http.StatusOK {
		t.Fatalf("renaming dev rewriting: %d %+v", got, bad.Error)
	}
}

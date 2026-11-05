package server_test

import (
	"net/http"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// An organization's hidden roles join the instance's and each project's own
// in every project it owns and in its memberships' project roles: a hidden
// role cannot be newly assigned there, a project cannot show it again, its
// holders keep it, and a project outside the organization is untouched.
func TestOrganizationHiddenRoles(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	ada := e.invite(admin.Token, "ada@example.com")
	acme := e.organization(admin.Token, "acme")
	e.project(admin.Token, "web", &acme.ID)
	e.project(admin.Token, "homelab", nil)
	e.addMember(admin.Token, "web", ada.ID, "viewer")

	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{"hiddenRoles": []string{"viewer"}}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("hide viewer: %d", res.StatusCode)
	}

	var bad httpx.ErrorResponse
	res := e.call(http.MethodPost, "/api/v1/projects/web/memberships", admin.Token, map[string]any{
		"subject": map[string]any{"type": "user", "id": grace.ID}, "roles": roleList("viewer"),
	}, &bad)
	e.want(res, &bad, http.StatusConflict, "role_hidden")
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/memberships", admin.Token, map[string]any{
		"subject": map[string]any{"type": "user", "id": grace.ID}, "roles": roleList("member"), "projectRoles": roleList("viewer"),
	}, &bad)
	e.want(res, &bad, http.StatusConflict, "role_hidden")
	// Somewhere else in the instance it is still offered.
	e.addMember(admin.Token, "homelab", grace.ID, "viewer")
	// Its holder keeps it.
	if got := e.call(http.MethodGet, "/api/v1/projects/web", ada.Token, nil, nil).StatusCode; got != http.StatusOK {
		t.Fatalf("the holder lost the project: %d", got)
	}

	var roles api.RoleListResponse
	if res := e.call(http.MethodGet, "/api/v1/projects/web/roles", admin.Token, nil, &roles); res.StatusCode != http.StatusOK {
		t.Fatalf("roles: %d", res.StatusCode)
	}
	found := false
	for _, r := range roles.Roles {
		if r.Slug == "viewer" {
			found = r.Hidden && r.HiddenBy != nil && *r.HiddenBy == "organization"
		}
	}
	if !found {
		t.Fatalf("viewer not hidden by the organization: %+v", roles.Roles)
	}
	// A project cannot show what its organization hides.
	e.want(e.call(http.MethodPatch, "/api/v1/projects/web/roles/viewer", admin.Token, map[string]any{"hidden": false}, &bad),
		&bad, http.StatusConflict, "role_hidden")

	// Unhidden by the organization, it is offered again.
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{"hiddenRoles": []string{}}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("show viewer: %d", res.StatusCode)
	}
	e.addMember(admin.Token, "web", grace.ID, "viewer")
}

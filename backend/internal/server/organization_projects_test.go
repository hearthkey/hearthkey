package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// A project is created in an organization by somebody holding its
// project: create, and moved in by somebody holding that and project: edit;
// out by somebody holding its organization: edit; never straight from one
// organization to another. Placing one in needs organizations on, and taking
// one out never does.
func TestPlacingAndMovingProjects(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	stranger := e.invite(admin.Token, "linus@example.com")
	acme := e.organization(admin.Token, "acme")
	other := e.organization(admin.Token, "other")
	e.grantRole(acme.ID, model.PrincipalSubject(grace.principal()), "member")
	var bad httpx.ErrorResponse

	// Created in it by its administrator, and listed under it with the
	// caller's standing.
	p := e.project(admin.Token, "anvils", &acme.ID)
	if p.Organization == nil || p.Organization.ID != acme.ID || p.Organization.Slug != "acme" || p.Organization.Name != "acme" {
		t.Fatalf("created: %+v", p)
	}
	e.project(admin.Token, "homelab", nil)
	var list api.ProjectListResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/projects", grace.Token, nil, &list); res.StatusCode != http.StatusOK ||
		list.TotalCount != 1 || list.Projects[0].Slug != "anvils" || list.Projects[0].IsMember || len(list.Projects[0].Roles) != 0 {
		t.Fatalf("organization's projects for a member: %d %+v", res.StatusCode, list)
	}
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/projects?search=ANV", admin.Token, nil, &list); res.StatusCode != http.StatusOK ||
		list.TotalCount != 1 || !list.Projects[0].IsMember || list.Projects[0].Roles[0] != "admin" {
		t.Fatalf("organization's projects for its admin: %d %+v", res.StatusCode, list)
	}

	// An organization member holds no project: create there, a stranger cannot
	// tell the organization is there, and neither can anybody naming one that
	// does not exist.
	for _, tc := range []struct {
		who    person
		org    string
		status int
		code   string
	}{
		{grace, acme.ID, http.StatusForbidden, "permission_denied"},
		{stranger, acme.ID, http.StatusNotFound, "organization_not_found"},
		{admin, uuid.NewString(), http.StatusNotFound, "organization_not_found"},
	} {
		res := e.call(http.MethodPost, "/api/v1/projects", tc.who.Token, map[string]any{"name": "x", "organizationId": tc.org}, &bad)
		e.want(res, &bad, tc.status, tc.code)
	}
	e.setOrganizations(false)
	res := e.call(http.MethodPost, "/api/v1/projects", admin.Token, map[string]any{"name": "x", "organizationId": acme.ID}, &bad)
	e.want(res, &bad, http.StatusForbidden, "organizations_disabled")
	res = e.call(http.MethodPatch, "/api/v1/projects/homelab", admin.Token, map[string]any{"organizationId": acme.ID}, &bad)
	e.want(res, &bad, http.StatusForbidden, "organizations_disabled")
	e.setOrganizations(true)

	// Naming the organization it is already in, or none for a project in
	// none, is not a move, with organizations on or off.
	for _, on := range []bool{true, false} {
		e.setOrganizations(on)
		res = e.call(http.MethodPatch, "/api/v1/projects/anvils", admin.Token, map[string]any{"organizationId": acme.ID}, &bad)
		e.want(res, &bad, http.StatusBadRequest, "nothing_to_change")
		res = e.call(http.MethodPatch, "/api/v1/projects/homelab", admin.Token, map[string]any{"organizationId": nil}, &bad)
		e.want(res, &bad, http.StatusBadRequest, "nothing_to_change")
	}
	e.setOrganizations(true)

	// Straight from one organization to another is two moves.
	res = e.call(http.MethodPatch, "/api/v1/projects/anvils", admin.Token, map[string]any{"organizationId": other.ID}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")

	// Moving in: an organization that keeps external members out refuses a
	// project with instance-level members, naming itself.
	off := false
	if res := e.call(http.MethodPatch, "/api/v1/organizations/other/policy", admin.Token, map[string]any{"allowExternalMembers": off}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("policy: %d", res.StatusCode)
	}
	res = e.call(http.MethodPatch, "/api/v1/projects/homelab", admin.Token, map[string]any{"organizationId": other.ID}, &bad)
	e.want(res, &bad, http.StatusConflict, "external_members_not_allowed")
	if bad.Error.Params["organizationSlug"] != "other" {
		t.Fatalf("params: %+v", bad.Error)
	}
	var moved api.ProjectResponse
	if res := e.call(http.MethodPatch, "/api/v1/projects/homelab", admin.Token, map[string]any{"organizationId": acme.ID}, &moved); res.StatusCode != http.StatusOK ||
		moved.Organization == nil || moved.Organization.Slug != "acme" {
		t.Fatalf("move in: %d %+v", res.StatusCode, moved)
	}
	if !strings.Contains(e.logs.String(), "action=project.organization_changed") {
		t.Fatal("the move was not recorded")
	}

	// Moving out needs the organization's organization: edit: a project
	// administrator who is only a member of the organization may not.
	e.addMember(admin.Token, "homelab", grace.ID, "admin")
	res = e.call(http.MethodPatch, "/api/v1/projects/homelab", grace.Token, map[string]any{"organizationId": nil}, &bad)
	e.want(res, &bad, http.StatusForbidden, "permission_denied")
	if bad.Error.Params["subject"] != "organization" || bad.Error.Params["action"] != "edit" {
		t.Fatalf("params: %+v", bad.Error)
	}
	// A way out works with organizations off.
	e.setOrganizations(false)
	if res := e.call(http.MethodPatch, "/api/v1/projects/homelab", admin.Token, map[string]any{"organizationId": nil}, &moved); res.StatusCode != http.StatusOK || moved.Organization != nil {
		t.Fatalf("move out while off: %d %+v", res.StatusCode, moved)
	}
}

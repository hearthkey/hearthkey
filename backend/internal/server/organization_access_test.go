package server_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// group creates an instance-level group and puts a person in it.
func (e *env) group(adminToken, slug, userID string) string {
	e.t.Helper()
	var g api.GroupResponse
	if res := e.call(http.MethodPost, "/api/v1/groups", adminToken, map[string]any{"name": slug, "slug": slug}, &g); res.StatusCode != http.StatusCreated {
		e.t.Fatalf("create group %s: %d", slug, res.StatusCode)
	}
	if res := e.call(http.MethodPost, "/api/v1/groups/"+g.ID+"/members", adminToken,
		map[string]any{"subject": map[string]any{"type": "user", "id": userID}}, nil); res.StatusCode != http.StatusCreated {
		e.t.Fatalf("add to group %s: %d", slug, res.StatusCode)
	}
	return g.ID
}

// putSecret writes one secret into a project's dev environment.
func (e *env) putSecret(token, project, key, value string) {
	e.t.Helper()
	if res := e.call(http.MethodPut, "/api/v1/projects/"+project+"/environments/dev/secrets/"+key, token,
		map[string]any{"value": value}, nil); res.StatusCode != http.StatusCreated {
		e.t.Fatalf("put %s in %s: %d", key, project, res.StatusCode)
	}
}

// orgMembership adds an organization membership through its route.
func (e *env) orgMembership(token, org string, subject map[string]any, roles, projectRoles []map[string]any) api.MembershipResponse {
	e.t.Helper()
	body := map[string]any{"subject": subject, "roles": roles}
	if projectRoles != nil {
		body["projectRoles"] = projectRoles
	}
	var m api.MembershipResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations/"+org+"/memberships", token, body, &m); res.StatusCode != http.StatusCreated {
		e.t.Fatalf("add organization membership: %d", res.StatusCode)
	}
	return m
}

func roleList(slugs ...string) []map[string]any {
	out := make([]map[string]any, 0, len(slugs))
	for _, s := range slugs {
		out = append(out, map[string]any{"role": s})
	}
	return out
}

// The acceptance: a group holds viewer on thirty projects through one
// organization membership. Every person in it reads in all thirty and writes
// in none; each project lists the membership as inherited and refuses to
// change it there; and the explainer names where the rule came from.
func TestAGroupHoldsViewerOnThirtyProjectsThroughOneMembership(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ada := e.setup()
	acme := e.organization(ada.Token, "acme")
	grace := e.invite(ada.Token, "grace@example.com")
	platform := e.group(ada.Token, "platform", grace.ID)

	var projects []string
	for i := range 30 {
		p := e.project(ada.Token, fmt.Sprintf("app-%02d", i), &acme.ID)
		e.putSecret(ada.Token, p.Slug, "TZ", "UTC")
		projects = append(projects, p.Slug)
	}
	// Before: grace is a stranger to every one of them.
	var bad httpx.ErrorResponse
	e.want(e.call(http.MethodGet, "/api/v1/projects/app-00/environments/dev/secrets/TZ", grace.Token, nil, &bad), &bad, http.StatusNotFound, "project_not_found")

	m := e.orgMembership(ada.Token, "acme", map[string]any{"type": "group", "id": platform}, roleList("no-access"), roleList("viewer"))
	if m.Scope != "organization" || m.Organization == nil || m.Organization.Slug != "acme" || len(m.ProjectRoles) != 1 ||
		m.ProjectRoles[0].Role != "viewer" || len(m.Roles) != 1 || m.Roles[0].Role != "no-access" || !m.External || m.Inherited {
		t.Fatalf("membership: %+v", m)
	}

	var list api.ProjectListResponse
	e.call(http.MethodGet, "/api/v1/projects?limit=100", grace.Token, nil, &list)
	if list.TotalCount != 30 {
		t.Fatalf("grace lists %d projects", list.TotalCount)
	}
	for _, p := range list.Projects {
		if !p.IsMember || !slices.Equal(p.Roles, []string{"viewer"}) || !slices.Equal(p.ViaGroups, []string{"platform"}) {
			t.Fatalf("%s: %+v", p.Slug, p)
		}
	}
	for _, slug := range projects {
		var s api.SecretResponse
		if res := e.call(http.MethodGet, "/api/v1/projects/"+slug+"/environments/dev/secrets/TZ", grace.Token, nil, &s); res.StatusCode != http.StatusOK {
			t.Fatalf("read in %s: %d", slug, res.StatusCode)
		}
	}
	res := e.call(http.MethodPut, "/api/v1/projects/app-07/environments/dev/secrets/TZ", grace.Token, map[string]any{"value": "CET"}, &bad)
	e.want(res, &bad, http.StatusForbidden, "permission_denied")

	// Each project shows the membership after its own, inherited, and
	// refuses to change it there.
	var ms api.MembershipListResponse
	e.call(http.MethodGet, "/api/v1/projects/app-12/memberships", ada.Token, nil, &ms)
	if ms.TotalCount != 2 || ms.Memberships[0].Inherited || !ms.Memberships[1].Inherited || ms.Memberships[1].ID != m.ID ||
		ms.Memberships[1].Scope != "organization" || ms.Memberships[1].Organization == nil ||
		len(ms.Memberships[1].Roles) != 1 || ms.Memberships[1].Roles[0].Role != "viewer" || len(ms.Memberships[1].ProjectRoles) != 0 {
		t.Fatalf("project memberships: %+v", ms)
	}
	var one api.MembershipResponse
	if res := e.call(http.MethodGet, "/api/v1/projects/app-12/memberships/"+m.ID, ada.Token, nil, &one); res.StatusCode != http.StatusOK || !one.Inherited {
		t.Fatalf("read inherited: %d %+v", res.StatusCode, one)
	}
	for _, write := range []struct{ method, path string }{
		{http.MethodPatch, "/memberships/" + m.ID}, {http.MethodDelete, "/memberships/" + m.ID},
		{http.MethodPost, "/memberships/" + m.ID + "/privileges"},
	} {
		res := e.call(write.method, "/api/v1/projects/app-12"+write.path, ada.Token, map[string]any{"roles": roleList("admin"), "slug": "x"}, &bad)
		e.want(res, &bad, http.StatusConflict, "membership_inherited")
		if bad.Error.Params["organizationSlug"] != "acme" {
			t.Fatalf("params: %+v", bad.Error.Params)
		}
	}
	// A person's view of the group names the organization too.
	e.call(http.MethodGet, "/api/v1/projects/app-12/memberships?type=user", ada.Token, nil, &ms)
	if ms.TotalCount != 1 {
		t.Fatalf("users: %+v", ms)
	}

	var check api.CheckResponse
	e.call(http.MethodPost, "/api/v1/projects/app-03/permissions:check", ada.Token, map[string]any{
		"subject": map[string]any{"type": "user", "id": grace.ID}, "on": "secrets", "action": "readValue",
		"environment": "dev", "secretPath": "/", "secretName": "TZ",
	}, &check)
	if !check.Allowed || len(check.Matched) == 0 || check.Matched[0].Via != "organization:acme group:platform" || check.Matched[0].Slug != "viewer" {
		t.Fatalf("explain: %+v", check)
	}

	// One write takes it away everywhere.
	if res := e.call(http.MethodDelete, "/api/v1/organizations/acme/memberships/"+m.ID, ada.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("remove: %d", res.StatusCode)
	}
	e.want(e.call(http.MethodGet, "/api/v1/projects/app-29/environments/dev/secrets/TZ", grace.Token, nil, &bad), &bad, http.StatusNotFound, "project_not_found")
}

// The acceptance: an organization administrator without project roles reads
// no secret. An organization role alone makes nobody a member of a project, so
// every project of the organization answers them project_not_found, as it
// answers any stranger. Once they give themselves project roles, which their
// grant-privileges lets them, it is recorded and every project shows it.
func TestAnOrganizationAdminWithoutProjectRolesReadsNoSecret(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ada := e.setup()
	acme := e.organization(ada.Token, "acme")
	bob := e.invite(ada.Token, "bob@example.com")
	for _, slug := range []string{"web", "api", "db"} {
		e.project(ada.Token, slug, &acme.ID)
		e.putSecret(ada.Token, slug, "TZ", "UTC")
	}
	m := e.orgMembership(ada.Token, "acme", map[string]any{"type": "user", "id": bob.ID}, roleList("admin"), nil)

	var bad httpx.ErrorResponse
	for _, slug := range []string{"web", "api", "db"} {
		res := e.call(http.MethodGet, "/api/v1/projects/"+slug+"/environments/dev/secrets/TZ", bob.Token, nil, &bad)
		e.want(res, &bad, http.StatusNotFound, "project_not_found")
		res = e.call(http.MethodGet, "/api/v1/projects/"+slug+"/memberships", bob.Token, nil, &bad)
		e.want(res, &bad, http.StatusNotFound, "project_not_found")
	}
	// Bob administers the organization all the same.
	var o api.OrganizationResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme", bob.Token, nil, &o); res.StatusCode != http.StatusOK ||
		!slices.Equal(o.Roles, []string{"admin"}) || len(o.ProjectRoles) != 0 {
		t.Fatalf("organization: %d %+v", res.StatusCode, o)
	}

	// He gives himself viewer in every project.
	var updated api.MembershipResponse
	res := e.call(http.MethodPatch, "/api/v1/organizations/acme/memberships/"+m.ID, bob.Token,
		map[string]any{"projectRoles": roleList("viewer")}, &updated)
	if res.StatusCode != http.StatusOK || len(updated.ProjectRoles) != 1 || len(updated.Roles) != 1 || updated.Roles[0].Role != "admin" {
		t.Fatalf("self grant: %d %+v", res.StatusCode, updated)
	}
	if !strings.Contains(e.logs.String(), "action=membership.roles_updated") || !strings.Contains(e.logs.String(), "organization="+acme.ID) {
		t.Fatalf("not recorded: %s", e.logs.String())
	}
	for _, slug := range []string{"web", "api", "db"} {
		if res := e.call(http.MethodGet, "/api/v1/projects/"+slug+"/environments/dev/secrets/TZ", bob.Token, nil, nil); res.StatusCode != http.StatusOK {
			t.Fatalf("read in %s: %d", slug, res.StatusCode)
		}
		var ms api.MembershipListResponse
		e.call(http.MethodGet, "/api/v1/projects/"+slug+"/memberships", ada.Token, nil, &ms)
		if !slices.ContainsFunc(ms.Memberships, func(r api.MembershipResponse) bool {
			return r.Inherited && r.User != nil && r.User.ID == bob.ID
		}) {
			t.Fatalf("%s does not show bob's inherited roles: %+v", slug, ms)
		}
	}
	e.call(http.MethodGet, "/api/v1/organizations/acme", bob.Token, nil, &o)
	if !slices.Equal(o.ProjectRoles, []string{"viewer"}) {
		t.Fatalf("project roles: %+v", o)
	}
	// Inherited roles never keep a project administered: ada is still the
	// last administrator of each.
	var mine api.MembershipListResponse
	e.call(http.MethodGet, "/api/v1/projects/web/memberships?type=user", ada.Token, nil, &mine)
	adaRow := mine.Memberships[0]
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/memberships/"+m.ID, bob.Token, map[string]any{"projectRoles": roleList("admin")}, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("project admin for bob: %d", res.StatusCode)
	}
	res = e.call(http.MethodDelete, "/api/v1/projects/web/memberships/"+adaRow.ID, ada.Token, nil, &bad)
	e.want(res, &bad, http.StatusConflict, "last_admin")
}

// Organization roles, privileges and custom roles: what the organization
// routes take and refuse, what organizations being off refuses and never refuses, and the
// organization's last administrator.
func TestOrganizationMembershipsRolesAndPrivileges(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ada := e.setup()
	acme := e.organization(ada.Token, "acme")
	carol := e.invite(ada.Token, "carol@example.com")
	web := e.project(ada.Token, "web", &acme.ID)
	e.putSecret(ada.Token, "web", "TZ", "UTC")
	var bad httpx.ErrorResponse

	// Organization roles are the three built-ins, exactly one permanent.
	sub := map[string]any{"type": "user", "id": carol.ID}
	for _, roles := range [][]map[string]any{roleList("viewer"), roleList("member", "admin"), {}} {
		res := e.call(http.MethodPost, "/api/v1/organizations/acme/memberships", ada.Token, map[string]any{"subject": sub, "roles": roles}, &bad)
		if res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusBadRequest {
			t.Fatalf("roles %v: %d %+v", roles, res.StatusCode, bad)
		}
	}
	m := e.orgMembership(ada.Token, "acme", sub, roleList("member"), nil)
	if res := e.call(http.MethodPost, "/api/v1/projects/web/memberships", ada.Token,
		map[string]any{"subject": sub, "roles": roleList("viewer"), "projectRoles": roleList("viewer")}, &bad); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("project roles on a project: %d", res.StatusCode)
	}

	// A custom role of the organization, in the project grammar.
	var role api.RoleResponse
	res := e.call(http.MethodPost, "/api/v1/organizations/acme/roles", ada.Token, map[string]any{
		"name": "Reader", "slug": "reader", "permissions": []map[string]any{{"subject": "secrets", "action": []string{"describeSecret", "readValue"}}},
	}, &role)
	if res.StatusCode != http.StatusCreated || role.Scope != "project" || role.Organization == nil || role.Organization.Slug != "acme" {
		t.Fatalf("create role: %d %+v", res.StatusCode, role)
	}
	var roles api.RoleListResponse
	e.call(http.MethodGet, "/api/v1/organizations/acme/roles", ada.Token, nil, &roles)
	if roles.TotalCount != 4 || roles.Roles[0].Slug != "admin" || roles.Roles[0].Scope != "organization" || !roles.Roles[0].BuiltIn ||
		roles.Roles[3].Slug != "reader" {
		t.Fatalf("organization roles: %+v", roles)
	}
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/roles/admin", ada.Token, map[string]any{"hidden": true}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "field_not_supported")
	// The project lists it after its own, marked, and it is edited only at
	// the organization.
	e.call(http.MethodGet, "/api/v1/projects/web/roles", ada.Token, nil, &roles)
	if last := roles.Roles[len(roles.Roles)-1]; last.Slug != "reader" || last.Organization == nil {
		t.Fatalf("project roles: %+v", roles)
	}
	res = e.call(http.MethodDelete, "/api/v1/projects/web/roles/reader", ada.Token, nil, &bad)
	e.want(res, &bad, http.StatusNotFound, "role_not_found")

	// Used as a project role and as a direct role in its project.
	var updated api.MembershipResponse
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/memberships/"+m.ID, ada.Token,
		map[string]any{"projectRoles": roleList("reader")}, &updated)
	if res.StatusCode != http.StatusOK || len(updated.ProjectRoles) != 1 || updated.ProjectRoles[0].CustomRoleSlug == nil {
		t.Fatalf("custom project role: %d %+v", res.StatusCode, updated)
	}
	if res := e.call(http.MethodGet, "/api/v1/projects/web/environments/dev/secrets/TZ", carol.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("read through the custom role: %d", res.StatusCode)
	}
	homelab := e.project(ada.Token, "homelab", nil)
	res = e.call(http.MethodPost, "/api/v1/projects/"+homelab.Slug+"/memberships", ada.Token, map[string]any{"subject": sub, "roles": roleList("reader")}, &bad)
	e.want(res, &bad, http.StatusNotFound, "role_not_found")
	res = e.call(http.MethodDelete, "/api/v1/organizations/acme/roles/reader", ada.Token, nil, &bad)
	e.want(res, &bad, http.StatusConflict, "role_in_use")

	// An organization privilege: creating projects there.
	var me api.MeResponse
	e.call(http.MethodGet, "/api/v1/auth/me", carol.Token, nil, &me)
	if len(me.Organizations) != 1 || me.Organizations[0].CanCreateProjects {
		t.Fatalf("before the grant: %+v", me.Organizations)
	}
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/memberships/"+m.ID+"/privileges", ada.Token, map[string]any{
		"slug": "secret-read", "permissions": []map[string]any{{"subject": "secrets", "action": []string{"readValue"}}},
	}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "permissions_invalid")
	var p api.PrivilegeResponse
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/memberships/"+m.ID+"/privileges", ada.Token, map[string]any{
		"slug": "make-projects", "permissions": []map[string]any{{"subject": "project", "action": []string{"create"}}},
	}, &p)
	if res.StatusCode != http.StatusCreated || p.Target != "scope" {
		t.Fatalf("grant: %d %+v", res.StatusCode, p)
	}
	e.call(http.MethodGet, "/api/v1/auth/me", carol.Token, nil, &me)
	if !me.Organizations[0].CanCreateProjects || me.Organizations[0].CanCreateIdentities {
		t.Fatalf("after the grant: %+v", me.Organizations)
	}
	var o api.OrganizationResponse
	e.call(http.MethodGet, "/api/v1/organizations/acme", carol.Token, nil, &o)
	if len(o.Privileges) != 1 || !slices.Equal(o.ProjectRoles, []string{"reader"}) {
		t.Fatalf("organization as carol sees it: %+v", o)
	}
	if res := e.call(http.MethodPost, "/api/v1/projects", carol.Token, map[string]any{"name": "carols", "organizationId": acme.ID}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("carol creates a project: %d", res.StatusCode)
	}
	// A project privilege, applied in every project.
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/memberships/"+m.ID+"/privileges", ada.Token, map[string]any{
		"slug": "write-tz", "target": "projects",
		"permissions": []map[string]any{{"subject": "secrets", "action": []string{"edit"}, "conditions": map[string]any{"secretName": "TZ"}}},
	}, &p)
	if res.StatusCode != http.StatusCreated || p.Target != "projects" {
		t.Fatalf("project privilege: %d %+v", res.StatusCode, p)
	}
	if res := e.call(http.MethodPut, "/api/v1/projects/web/environments/dev/secrets/TZ", carol.Token, map[string]any{"value": "CET"}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("write through the project privilege: %d", res.StatusCode)
	}
	res = e.call(http.MethodPost, "/api/v1/projects/web/memberships/"+mustDirect(t, e, ada.Token, web.Slug)+"/privileges", ada.Token, map[string]any{
		"slug": "x", "target": "projects", "permissions": []map[string]any{},
	}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "setting_invalid")
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/memberships/"+m.ID+"/privileges/write-tz", ada.Token, map[string]any{"target": "scope"}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "field_not_supported")

	// The organization explainer names the grant and how it is held.
	var check api.CheckResponse
	e.call(http.MethodPost, "/api/v1/organizations/acme/permissions:check", ada.Token, map[string]any{
		"subject": map[string]any{"type": "user", "id": carol.ID}, "on": "project", "action": "create",
	}, &check)
	if !check.Allowed || len(check.Matched) != 1 || check.Matched[0].Source != "privilege" || check.Matched[0].Via != "direct" {
		t.Fatalf("explain: %+v", check)
	}
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/permissions:check", ada.Token, map[string]any{
		"subject": map[string]any{"type": "user", "id": carol.ID}, "on": "project", "action": "create", "environment": "dev",
	}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "field_not_supported")
	var perms api.PermissionsResponse
	e.call(http.MethodGet, "/api/v1/organizations/acme/permissions", carol.Token, nil, &perms)
	if !slices.Equal(perms.Roles, []string{"member"}) || len(perms.Permissions) == 0 {
		t.Fatalf("permissions: %+v", perms)
	}

	// Organizations off refuse growth and never a reduction.
	e.setOrganizations(false)
	for _, write := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPatch, "/memberships/" + m.ID, map[string]any{"projectRoles": roleList("reader", "viewer")}},
		{http.MethodPost, "/memberships/" + m.ID + "/privileges", map[string]any{"slug": "ids", "permissions": []map[string]any{{"subject": "identity", "action": []string{"create"}}}}},
		{http.MethodPatch, "/memberships/" + m.ID + "/privileges/make-projects", map[string]any{"temporaryRange": "1h"}},
		{http.MethodPost, "/roles", map[string]any{"name": "Writer"}},
		{http.MethodPatch, "/roles/reader", map[string]any{"name": "Readers"}},
	} {
		res := e.call(write.method, "/api/v1/organizations/acme"+write.path, ada.Token, write.body, &bad)
		e.want(res, &bad, http.StatusForbidden, "organizations_disabled")
	}
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/memberships/"+m.ID, ada.Token, map[string]any{"projectRoles": []any{}}, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("taking project roles away while off: %d", res.StatusCode)
	}
	if res := e.call(http.MethodDelete, "/api/v1/organizations/acme/memberships/"+m.ID+"/privileges/write-tz", ada.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("revoking while off: %d", res.StatusCode)
	}
	if res := e.call(http.MethodDelete, "/api/v1/organizations/acme/roles/reader", ada.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("deleting a role while off: %d", res.StatusCode)
	}
	e.setOrganizations(true)

	// The organization's last administrator stays.
	var list api.MembershipListResponse
	e.call(http.MethodGet, "/api/v1/organizations/acme/memberships?type=user&role=admin", ada.Token, nil, &list)
	if list.TotalCount != 1 || list.Memberships[0].User == nil || list.Memberships[0].User.ID != ada.ID {
		t.Fatalf("administrators: %+v", list)
	}
	adaRow := list.Memberships[0].ID
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/memberships/"+adaRow, ada.Token, map[string]any{"roles": roleList("member")}, &bad)
	e.want(res, &bad, http.StatusConflict, "last_admin")
	res = e.call(http.MethodDelete, "/api/v1/organizations/acme/memberships/"+adaRow, ada.Token, nil, &bad)
	e.want(res, &bad, http.StatusConflict, "last_admin")
	// A member without member: grant-privileges cannot grant.
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/memberships/"+m.ID, carol.Token, map[string]any{"roles": roleList("admin")}, &bad)
	e.want(res, &bad, http.StatusForbidden, "permission_denied")
	e.call(http.MethodGet, "/api/v1/organizations/acme/memberships?external=true", ada.Token, nil, &list)
	if list.TotalCount != 2 {
		t.Fatalf("external members: %+v", list)
	}
}

// mustDirect is the id of the caller's own membership of a project.
func mustDirect(t *testing.T, e *env, token, project string) string {
	t.Helper()
	var ms api.MembershipListResponse
	e.call(http.MethodGet, "/api/v1/projects/"+project+"/memberships?type=user", token, nil, &ms)
	if len(ms.Memberships) == 0 {
		t.Fatal("no membership")
	}
	return ms.Memberships[0].ID
}

// A person's home membership is not removed through the membership routes,
// and the external member reached only through project roles is among the
// organization's people.
func TestHomeMembershipsAndPeopleReachedThroughProjectRoles(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ada := e.setup()
	acme, boss := e.acmeWithOwnedAdmin(ada.Token)
	grace := e.invite(ada.Token, "grace@example.com")
	platform := e.group(ada.Token, "platform", grace.ID)
	e.orgMembership(boss.Token, acme.Slug, map[string]any{"type": "group", "id": platform}, roleList("no-access"), roleList("viewer"))

	var people api.OrganizationUserListResponse
	e.call(http.MethodGet, "/api/v1/organizations/"+acme.Slug+"/users?external=true", boss.Token, nil, &people)
	if people.TotalCount != 1 || people.Users[0].Email != "grace@example.com" || !people.Users[0].External {
		t.Fatalf("external people: %+v", people)
	}

	var list api.MembershipListResponse
	e.call(http.MethodGet, "/api/v1/organizations/"+acme.Slug+"/memberships?type=user", boss.Token, nil, &list)
	if list.TotalCount != 1 || list.Memberships[0].External {
		t.Fatalf("home: %+v", list)
	}
	var bad httpx.ErrorResponse
	res := e.call(http.MethodDelete, "/api/v1/organizations/"+acme.Slug+"/memberships/"+list.Memberships[0].ID, boss.Token, nil, &bad)
	e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")
	// The home membership was recorded when the person was invited.
	if !strings.Contains(e.logs.String(), "action=membership.created") {
		t.Fatalf("home membership not recorded: %s", e.logs.String())
	}
}

// GET /groups/{id} lists, after the projects a group is attached to itself,
// the projects it reaches through an organization's project roles, marked and
// naming the organization, each with those project roles alone; a project it
// reaches both ways is listed both ways.
func TestAGroupListsTheProjectsItInherits(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ada := e.setup()
	acme := e.organization(ada.Token, "acme")
	grace := e.invite(ada.Token, "grace@example.com")
	platform := e.group(ada.Token, "platform", grace.ID)
	e.project(ada.Token, "web", &acme.ID)
	e.project(ada.Token, "api", &acme.ID)
	e.project(ada.Token, "homelab", nil)
	for _, p := range []struct{ project, role string }{{"homelab", "viewer"}, {"web", "member"}} {
		if res := e.call(http.MethodPost, "/api/v1/projects/"+p.project+"/memberships", ada.Token, map[string]any{
			"subject": map[string]any{"type": "group", "id": platform}, "roles": roleList(p.role),
		}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("attach to %s: %d", p.project, res.StatusCode)
		}
	}
	detail := func() []api.GroupProjectResponse {
		t.Helper()
		var d api.GroupDetailResponse
		if res := e.call(http.MethodGet, "/api/v1/groups/"+platform, ada.Token, nil, &d); res.StatusCode != http.StatusOK {
			t.Fatalf("group detail: %d", res.StatusCode)
		}
		return d.Projects
	}
	// An organization role alone reaches no project.
	m := e.orgMembership(ada.Token, "acme", map[string]any{"type": "group", "id": platform}, roleList("no-access"), nil)
	if got := detail(); len(got) != 2 {
		t.Fatalf("with an organization role alone: %+v", got)
	}
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/memberships/"+m.ID, ada.Token,
		map[string]any{"projectRoles": roleList("admin")}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("give it project roles: %d", res.StatusCode)
	}
	got := detail()
	type row struct {
		slug, role, org string
		inherited       bool
	}
	var rows []row
	for _, p := range got {
		r := row{slug: p.Slug, inherited: p.Inherited}
		if p.Organization != nil {
			r.org = p.Organization.Slug
		}
		if p.Inherited != (p.Organization != nil) || len(p.Roles) != 1 {
			t.Fatalf("a row: %+v", p)
		}
		r.role = p.Roles[0].Role
		rows = append(rows, r)
	}
	want := []row{
		{"homelab", "viewer", "", false}, {"web", "member", "", false},
		{"api", "admin", "acme", true}, {"web", "admin", "acme", true},
	}
	if !slices.Equal(rows, want) {
		t.Fatalf("projects:\n got %+v\nwant %+v", rows, want)
	}
	// A deleted project drops out of both lists.
	if res := e.call(http.MethodDelete, "/api/v1/projects/api?confirm=api", ada.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete api: %d", res.StatusCode)
	}
	if got := detail(); len(got) != 3 || got[2].Slug != "web" || !got[2].Inherited {
		t.Fatalf("after deleting api: %+v", got)
	}
}

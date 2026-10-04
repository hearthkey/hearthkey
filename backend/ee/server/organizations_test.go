package server

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// An organization from creation to purge: its creator administers it, a
// stranger cannot tell it is there, an instance administrator sees it exists
// and joins it on the record, it cannot be deleted while it owns a project,
// and once deleted it is gone from every route until restored or purged.
func TestOrganizationLifecycle(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	ada := e.invite(admin.Token, "ada@example.com")
	stranger := e.invite(admin.Token, "grace@example.com")
	// Ada may create organizations without administering the instance.
	if res := e.call(http.MethodPost, "/api/v1/instance/privileges", admin.Token, map[string]any{
		"subject": map[string]any{"type": "user", "id": ada.ID}, "permissions": []map[string]any{{"subject": "organization", "action": []string{"create"}}},
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("grant: %d", res.StatusCode)
	}

	var created api.CreateOrganizationResponse
	res := e.call(http.MethodPost, "/api/v1/organizations", ada.Token, map[string]any{"name": "Acme Corp", "description": "anvils"}, &created)
	o := created.Organization
	if res.StatusCode != http.StatusCreated || o.Slug != "acme-corp" || o.Name != "Acme Corp" || o.Description != "anvils" ||
		!o.IsMember || !slices.Equal(o.Roles, []string{"admin"}) || o.CreatedBy == nil || o.CreatedBy.ID != ada.ID ||
		created.Invite != nil || o.Privileges == nil || len(o.Privileges) != 0 || o.ProjectRoles == nil || o.Admins != nil {
		t.Fatalf("create: %d %+v", res.StatusCode, created)
	}
	var bad httpx.ErrorResponse
	res = e.call(http.MethodPost, "/api/v1/organizations", ada.Token, map[string]any{"name": "Acme", "slug": "acme-corp"}, &bad)
	e.want(res, &bad, http.StatusConflict, "organization_slug_taken")
	res = e.call(http.MethodPost, "/api/v1/organizations", ada.Token, map[string]any{"name": "Bad", "slug": uuid.NewString()}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "slug_invalid")

	// Listed for its members, by id or slug; nobody else can tell it exists.
	var list api.OrganizationListResponse
	e.call(http.MethodGet, "/api/v1/organizations", ada.Token, nil, &list)
	if list.TotalCount != 1 || list.Organizations[0].ID != o.ID || list.License.State != "licensed" || list.License.LapsesAt != nil {
		t.Fatalf("member's list: %+v", list)
	}
	e.call(http.MethodGet, "/api/v1/organizations?all=true", stranger.Token, nil, &list)
	if list.TotalCount != 0 {
		t.Fatalf("stranger's list: %+v", list)
	}
	for _, ref := range []string{o.ID, o.Slug} {
		var got api.OrganizationResponse
		if res := e.call(http.MethodGet, "/api/v1/organizations/"+ref, ada.Token, nil, &got); res.StatusCode != http.StatusOK || got.ID != o.ID {
			t.Fatalf("get %s: %d %+v", ref, res.StatusCode, got)
		}
	}
	for _, path := range []string{"", "/projects", "/policy"} {
		res := e.call(http.MethodGet, "/api/v1/organizations/acme-corp"+path, stranger.Token, nil, &bad)
		e.want(res, &bad, http.StatusNotFound, "organization_not_found")
	}
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme-corp", stranger.Token, map[string]any{"name": "Mine"}, &bad)
	e.want(res, &bad, http.StatusNotFound, "organization_not_found")
	res = e.call(http.MethodPost, "/api/v1/organizations/acme-corp:join", stranger.Token, nil, &bad)
	e.want(res, &bad, http.StatusNotFound, "organization_not_found")

	// Renamed by its administrator.
	var patched api.OrganizationResponse
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme-corp", ada.Token, map[string]any{"name": "Acme", "slug": "acme"}, &patched)
	if res.StatusCode != http.StatusOK || patched.Slug != "acme" || patched.Name != "Acme" {
		t.Fatalf("patch: %d %+v", res.StatusCode, patched)
	}
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme", ada.Token, map[string]any{}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "nothing_to_change")

	// An instance administrator sees every organization and who administers
	// it, and reads it and its projects without joining; its policy and
	// anything that changes it wait for :join.
	e.call(http.MethodGet, "/api/v1/organizations?all=true", admin.Token, nil, &list)
	if list.TotalCount != 1 || list.Organizations[0].IsMember || list.Organizations[0].Admins == nil ||
		len(*list.Organizations[0].Admins) != 1 || (*list.Organizations[0].Admins)[0].ID != ada.ID {
		t.Fatalf("instance admin's list: %+v", list)
	}
	e.call(http.MethodGet, "/api/v1/organizations", admin.Token, nil, &list)
	if list.TotalCount != 0 {
		t.Fatalf("instance admin's own list: %+v", list)
	}
	var seen api.OrganizationResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme", admin.Token, nil, &seen); res.StatusCode != http.StatusOK || seen.IsMember || len(seen.Roles) != 0 {
		t.Fatalf("instance admin's get: %d %+v", res.StatusCode, seen)
	}
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/projects", admin.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("instance admin's project list: %d", res.StatusCode)
	}
	res = e.call(http.MethodGet, "/api/v1/organizations/acme/policy", admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusForbidden, "permission_denied")
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme", admin.Token, map[string]any{"name": "Taken"}, &bad)
	e.want(res, &bad, http.StatusForbidden, "permission_denied")
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme:join", admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("join: %d", res.StatusCode)
	}
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme", admin.Token, nil, &seen); res.StatusCode != http.StatusOK || !seen.IsMember || !slices.Equal(seen.Roles, []string{"admin"}) {
		t.Fatalf("after join: %d %+v", res.StatusCode, seen)
	}
	if !strings.Contains(e.logs.String(), "action=organization.joined_by_admin") {
		t.Fatal("joining was not recorded")
	}

	// Not deleted while it owns a live project, and only with its slug.
	acmeID := o.ID
	e.project(ada.Token, "anvils", &acmeID)
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme", ada.Token, nil, &seen); seen.Counts.Projects != 1 {
		t.Fatalf("counts: %d %+v", res.StatusCode, seen)
	}
	res = e.call(http.MethodDelete, "/api/v1/organizations/acme?confirm=acme", ada.Token, nil, &bad)
	e.want(res, &bad, http.StatusConflict, "organization_not_empty")
	if bad.Error.Params["projects"] != float64(1) || bad.Error.Params["users"] != float64(0) {
		t.Fatalf("counts in params: %+v", bad.Error)
	}
	var moved api.ProjectResponse
	if res := e.call(http.MethodPatch, "/api/v1/projects/anvils", ada.Token, map[string]any{"organizationId": nil}, &moved); res.StatusCode != http.StatusOK || moved.Organization != nil {
		t.Fatalf("move out: %d %+v", res.StatusCode, moved)
	}
	res = e.call(http.MethodDelete, "/api/v1/organizations/acme?confirm=nope", ada.Token, nil, &bad)
	e.want(res, &bad, http.StatusBadRequest, "confirmation_mismatch")
	if res := e.call(http.MethodDelete, "/api/v1/organizations/acme?confirm=acme", ada.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	res = e.call(http.MethodGet, "/api/v1/organizations/acme", ada.Token, nil, &bad)
	e.want(res, &bad, http.StatusNotFound, "organization_not_found")
	e.call(http.MethodGet, "/api/v1/organizations?all=true", admin.Token, nil, &list)
	if list.TotalCount != 1 || list.Organizations[0].DeletedAt == nil {
		t.Fatalf("deleted in the instance admin's list: %+v", list)
	}

	// Restored and purged by an instance administrator alone.
	res = e.call(http.MethodPost, "/api/v1/organizations/acme:restore", ada.Token, nil, &bad)
	e.want(res, &bad, http.StatusNotFound, "organization_not_found")
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme:restore", admin.Token, map[string]any{"slug": "acme-again"}, &seen); res.StatusCode != http.StatusOK || seen.Slug != "acme-again" || seen.DeletedAt != nil {
		t.Fatalf("restore: %d %+v", res.StatusCode, seen)
	}
	res = e.call(http.MethodPost, "/api/v1/organizations/acme-again:purge?confirm=acme-again", admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusNotFound, "organization_not_found")
	e.call(http.MethodDelete, "/api/v1/organizations/acme-again?confirm=acme-again", admin.Token, nil, nil)
	res = e.call(http.MethodPost, "/api/v1/organizations/"+o.ID+":purge?confirm=acme", admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusBadRequest, "confirmation_mismatch")
	if res := e.call(http.MethodPost, "/api/v1/organizations/"+o.ID+":purge?confirm=acme-again", admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("purge: %d", res.StatusCode)
	}
	e.call(http.MethodGet, "/api/v1/organizations?all=true", admin.Token, nil, &list)
	if list.TotalCount != 0 {
		t.Fatalf("after purge: %+v", list)
	}
	for _, action := range []string{"created", "updated", "deleted", "restored", "purged"} {
		if !strings.Contains(e.logs.String(), "action=organization."+action) || !strings.Contains(e.logs.String(), "organization="+o.ID) {
			t.Errorf("organization.%s was not recorded with the organization", action)
		}
	}
}

// Creating an organization is the instance's organization: create, and a
// licence that lets organizations grow; the first administrator is the
// creator, or an instance-level user named by id.
func TestCreatingAnOrganization(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	var bad httpx.ErrorResponse

	res := e.call(http.MethodPost, "/api/v1/organizations", grace.Token, map[string]any{"name": "Acme"}, &bad)
	e.want(res, &bad, http.StatusForbidden, "permission_denied")
	if bad.Error.Params["subject"] != "organization" || bad.Error.Params["action"] != "create" {
		t.Fatalf("params: %+v", bad.Error)
	}

	e.lic.set(false)
	res = e.call(http.MethodPost, "/api/v1/organizations", admin.Token, map[string]any{"name": "Acme"}, &bad)
	e.want(res, &bad, http.StatusForbidden, "license_required")
	if bad.Error.Params["feature"] != "organizations" {
		t.Fatalf("params: %+v", bad.Error)
	}
	var list api.OrganizationListResponse
	e.call(http.MethodGet, "/api/v1/organizations", admin.Token, nil, &list)
	if list.License.State != "lapsed" || list.Organizations == nil {
		t.Fatalf("banner: %+v", list)
	}
	e.lic.set(true)

	// Somebody else as the first administrator: they hold the role, the
	// creator holds nothing there.
	var created api.CreateOrganizationResponse
	res = e.call(http.MethodPost, "/api/v1/organizations", admin.Token, map[string]any{
		"name": "Acme", "firstAdmin": map[string]any{"type": "user", "id": grace.ID},
	}, &created)
	if res.StatusCode != http.StatusCreated || created.Organization.IsMember || created.Organization.CreatedBy.ID != admin.ID {
		t.Fatalf("for somebody else: %d %+v", res.StatusCode, created)
	}
	var got api.OrganizationResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme", grace.Token, nil, &got); res.StatusCode != http.StatusOK || !slices.Equal(got.Roles, []string{"admin"}) {
		t.Fatalf("first admin: %d %+v", res.StatusCode, got)
	}
	res = e.call(http.MethodPost, "/api/v1/organizations", admin.Token, map[string]any{
		"name": "Nobody", "firstAdmin": map[string]any{"type": "user", "id": uuid.NewString()},
	}, &bad)
	e.want(res, &bad, http.StatusNotFound, "user_not_found")
	// An address invites a new person the organization owns, as its first
	// administrator, with the organization; the link comes back with it,
	// mailed or not, and the person signs in as anybody does.
	res = e.call(http.MethodPost, "/api/v1/organizations", admin.Token, map[string]any{
		"name": "Invited", "firstAdmin": map[string]any{"type": "email", "email": "New@Example.com"}, "sendMail": false,
	}, &created)
	if res.StatusCode != http.StatusCreated || created.Invite == nil || created.Invite.Link == "" || created.Invite.MailSent ||
		created.Invite.User.Email != "new@example.com" || created.Invite.User.Status != "invited" ||
		created.Invite.User.Organization == nil || created.Invite.User.Organization.Slug != "invited" ||
		created.Invite.User.InstanceRole != nil || created.Organization.Counts.Users != 1 {
		t.Fatalf("emailed first admin: %d %+v %+v", res.StatusCode, created.Organization, created.Invite)
	}
	token := created.Invite.Link[strings.LastIndex(created.Invite.Link, "/")+1:]
	var inv api.InvitationResponse
	if res := e.call(http.MethodGet, "/api/v1/invitations/"+token, "", nil, &inv); res.StatusCode != http.StatusOK ||
		inv.Organization == nil || inv.Organization.Slug != "invited" {
		t.Fatalf("invitation page: %d %+v", res.StatusCode, inv)
	}
	var sess api.SessionResponse
	if res := e.call(http.MethodPost, "/api/v1/invitations/"+token+":accept", "",
		map[string]any{"firstName": "Nia", "lastName": "New", "password": adminPassword}, &sess); res.StatusCode != http.StatusOK {
		t.Fatalf("accept: %d", res.StatusCode)
	}
	var me api.MeResponse
	if res := e.call(http.MethodGet, "/api/v1/auth/me", sess.Token, nil, &me); res.StatusCode != http.StatusOK ||
		me.Organization == nil || me.Organization.Slug != "invited" || !me.InstanceRole.Present || me.InstanceRole.Value != nil ||
		len(me.Organizations) != 1 || !me.Organizations[0].Owner || !slices.Equal(me.Organizations[0].Roles, []string{"admin"}) ||
		!me.Organizations[0].CanCreateProjects || !me.CanCreateProjects || !me.CanCreateIdentities || me.CanCreateOrganizations {
		t.Fatalf("the invited admin's me: %d %+v", res.StatusCode, me)
	}
	res = e.call(http.MethodPost, "/api/v1/organizations", admin.Token, map[string]any{
		"name": "Again", "firstAdmin": map[string]any{"type": "email", "email": "new@example.com"},
	}, &bad)
	e.want(res, &bad, http.StatusConflict, "email_taken")
	if res := e.call(http.MethodGet, "/api/v1/organizations/again", admin.Token, nil, &bad); res.StatusCode != http.StatusNotFound {
		t.Fatalf("an organization was left behind by a refused invitation: %d", res.StatusCode)
	}
	res = e.call(http.MethodPost, "/api/v1/organizations", admin.Token, map[string]any{
		"name": "Odd", "firstAdmin": map[string]any{"type": "robot"},
	}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "setting_invalid")

	// A lapsed licence refuses growth and nothing else: the organization
	// still reads, and a way out still works.
	e.lic.set(false)
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme", grace.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("read while lapsed: %d", res.StatusCode)
	}
	res = e.call(http.MethodPost, "/api/v1/organizations/acme:join", admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusForbidden, "license_required")
	if res := e.call(http.MethodDelete, "/api/v1/organizations/acme?confirm=acme", grace.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete while lapsed: %d", res.StatusCode)
	}
}

// An organization keeps one administrator: the last one may not leave, and
// one who is not alone may.
func TestLeavingAnOrganization(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	acme := e.organization(admin.Token, "acme")
	var bad httpx.ErrorResponse
	res := e.call(http.MethodPost, "/api/v1/organizations/acme:leave", admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusConflict, "last_admin")

	e.grantRole(acme.ID, model.PrincipalSubject(grace.principal()), "admin")
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme:leave", admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("leave: %d", res.StatusCode)
	}
	// Still an instance administrator, who can tell it exists, and no longer
	// a member of it.
	var got api.OrganizationResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme", admin.Token, nil, &got); res.StatusCode != http.StatusOK || got.IsMember {
		t.Fatalf("after leaving: %d %+v", res.StatusCode, got)
	}
	res = e.call(http.MethodPost, "/api/v1/organizations/acme:leave", admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusNotFound, "membership_not_found")
	res = e.call(http.MethodPost, "/api/v1/organizations/acme:leave", grace.Token, nil, &bad)
	e.want(res, &bad, http.StatusConflict, "last_admin")
}

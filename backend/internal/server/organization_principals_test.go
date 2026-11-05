package server_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// accept spends an invitation link and signs the person in.
func (e *env) accept(link, first string) string {
	e.t.Helper()
	token := link[strings.LastIndex(link, "/")+1:]
	var sess api.SessionResponse
	res := e.call(http.MethodPost, "/api/v1/invitations/"+token+":accept", "",
		map[string]any{"firstName": first, "lastName": "Tester", "password": adminPassword}, &sess)
	if res.StatusCode != http.StatusOK || sess.Token == "" {
		e.t.Fatalf("accept: %d", res.StatusCode)
	}
	return sess.Token
}

// acmeWithOwnedAdmin creates Acme with a first administrator it owns, invited
// by address, and signs them in.
func (e *env) acmeWithOwnedAdmin(adminToken string) (api.OrganizationResponse, person) {
	e.t.Helper()
	var out api.CreateOrganizationResponse
	res := e.call(http.MethodPost, "/api/v1/organizations", adminToken, map[string]any{
		"name": "Acme", "firstAdmin": map[string]any{"type": "email", "email": "boss@acme.example"},
	}, &out)
	if res.StatusCode != http.StatusCreated || out.Invite == nil {
		e.t.Fatalf("create acme: %d", res.StatusCode)
	}
	token := e.accept(out.Invite.Link, "Bea")
	return out.Organization, person{ID: out.Invite.User.ID, Email: "boss@acme.example", Token: token}
}

// The acceptance: an Acme administrator with no secret access of their own
// invites a person and creates a machine identity, both owned by Acme, and
// neither can be added to an instance-level project — by the instance
// administrator, who administers that project, or by anybody.
func TestAnAcmeAdminInvitesAndCreatesConfinedPrincipals(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	acme, boss := e.acmeWithOwnedAdmin(admin.Token)
	var bad httpx.ErrorResponse

	// Acme's administrator reads no secret: a project Acme owns that they hold
	// no role in is not found to them, and an instance-level one neither. The
	// instance administrator joins Acme to make one there.
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme:join", admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("join: %d", res.StatusCode)
	}
	anvils := e.project(admin.Token, "anvils", &acme.ID)
	homelab := e.project(admin.Token, "homelab", nil)
	for _, p := range []string{anvils.Slug, homelab.Slug} {
		res := e.call(http.MethodGet, "/api/v1/projects/"+p+"/environments/dev/secrets", boss.Token, nil, &bad)
		e.want(res, &bad, http.StatusNotFound, "project_not_found")
	}

	// They invite a person Acme owns.
	var inv api.OrganizationInviteResponse
	res := e.call(http.MethodPost, "/api/v1/organizations/acme/users", boss.Token, map[string]any{
		"email": "wile@acme.example", "sendMail": false,
	}, &inv)
	if res.StatusCode != http.StatusCreated || inv.User.Organization == nil || inv.User.Organization.ID != acme.ID ||
		inv.User.External || inv.User.InstanceRole != nil || inv.Link == "" || inv.MailSent {
		t.Fatalf("invite: %d %+v", res.StatusCode, inv)
	}
	// And a machine identity Acme owns.
	var bot api.IdentityCreatedResponse
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/identities", boss.Token, map[string]any{"name": "rocket-skates"}, &bot)
	if res.StatusCode != http.StatusCreated || bot.ClientSecret == "" || bot.Organization == nil || bot.Organization.ID != acme.ID ||
		bot.CreatedBy == nil || bot.CreatedBy.ID != boss.ID {
		t.Fatalf("identity: %d %+v", res.StatusCode, bot)
	}

	// Neither can be added to an instance-level project, even by the instance
	// administrator who administers it.
	for _, subject := range []map[string]any{
		{"type": "user", "id": inv.User.ID},
		{"type": "identity", "id": bot.ID},
	} {
		res := e.call(http.MethodPost, "/api/v1/projects/homelab/memberships", admin.Token, map[string]any{
			"subject": subject, "roles": []map[string]any{{"role": "viewer"}},
		}, &bad)
		e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")
		// Acme's own project takes both.
		if res := e.call(http.MethodPost, "/api/v1/projects/anvils/memberships", admin.Token, map[string]any{
			"subject": subject, "roles": []map[string]any{{"role": "viewer"}},
		}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("own project %v: %d", subject, res.StatusCode)
		}
	}
	// Nor given anything on the instance.
	res = e.call(http.MethodPatch, "/api/v1/users/"+inv.User.ID, admin.Token, map[string]any{"instanceRole": "admin"}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")
	res = e.call(http.MethodPost, "/api/v1/instance/privileges", admin.Token, map[string]any{
		"subject": map[string]any{"type": "user", "id": inv.User.ID}, "permissions": []map[string]any{{"subject": "project", "action": []string{"create"}}},
	}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")
	if n, err := e.st.ConfinementViolations(context.Background()); err != nil || n != 0 {
		t.Fatalf("violations: %d %v", n, err)
	}

	// The invited person signs in as anybody does, owned by Acme, holding
	// nothing on the instance, and creates projects only in Acme.
	wile := e.accept(inv.Link, "Wile")
	var me api.MeResponse
	if res := e.call(http.MethodGet, "/api/v1/auth/me", wile, nil, &me); res.StatusCode != http.StatusOK ||
		me.Organization == nil || me.Organization.ID != acme.ID || !me.InstanceRole.Present || me.InstanceRole.Value != nil ||
		len(me.Organizations) != 1 || !me.Organizations[0].Owner || !slices.Equal(me.Organizations[0].Roles, []string{"member"}) ||
		me.CanCreateProjects || me.CanCreateIdentities {
		t.Fatalf("wile's me: %d %+v", res.StatusCode, me)
	}
	res = e.call(http.MethodPost, "/api/v1/projects", wile, map[string]any{"name": "x"}, &bad)
	e.want(res, &bad, http.StatusForbidden, "permission_denied")
	// Acme's administrator, owned too, makes a project in Acme by default,
	// and nowhere else.
	var made api.ProjectResponse
	if res := e.call(http.MethodPost, "/api/v1/projects", boss.Token, map[string]any{"name": "tnt"}, &made); res.StatusCode != http.StatusCreated ||
		made.Organization == nil || made.Organization.ID != acme.ID {
		t.Fatalf("owned admin's project: %d %+v", res.StatusCode, made)
	}
	res = e.call(http.MethodPost, "/api/v1/projects", boss.Token, map[string]any{"name": "y", "organizationId": nil}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")
	// And they cannot leave it.
	res = e.call(http.MethodPost, "/api/v1/organizations/acme:leave", boss.Token, nil, &bad)
	e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")
}

// An organization's people are the ones it owns, then its external members,
// each by name. A member reads their names, status and second factors; an
// administrator also their last sign-in and invitation; nobody but the
// instance administrator changes an external member's account.
func TestAnOrganizationsPeople(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	acme, boss := e.acmeWithOwnedAdmin(admin.Token)
	grace := e.invite(admin.Token, "grace@example.com")
	e.grantRole(acme.ID, model.PrincipalSubject(grace.principal()), "member")
	var bad httpx.ErrorResponse

	var inv api.OrganizationInviteResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/users", boss.Token, map[string]any{
		"email": "zed@acme.example", "orgRole": "no-access",
	}, &inv); res.StatusCode != http.StatusCreated {
		t.Fatalf("invite: %d", res.StatusCode)
	}
	var list api.OrganizationUserListResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/users", boss.Token, nil, &list); res.StatusCode != http.StatusOK ||
		list.TotalCount != 3 || list.Users[0].Email != "boss@acme.example" || list.Users[1].Email != "zed@acme.example" ||
		list.Users[2].Email != "grace@example.com" || !list.Users[2].External || list.Users[2].Organization != nil ||
		list.Users[1].InviteExpiresAt == nil || list.Users[0].LastLoginAt == nil {
		t.Fatalf("admin's list: %d %+v", res.StatusCode, list)
	}
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/users?external=true", boss.Token, nil, &list); res.StatusCode != http.StatusOK ||
		list.TotalCount != 1 || list.Users[0].Email != "grace@example.com" {
		t.Fatalf("external only: %d %+v", res.StatusCode, list)
	}
	// Paging walks the same order.
	var first api.OrganizationUserListResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/users?limit=2", boss.Token, nil, &first); res.StatusCode != http.StatusOK ||
		len(first.Users) != 2 || first.NextCursor == nil {
		t.Fatalf("first page: %d %+v", res.StatusCode, first)
	}
	var second api.OrganizationUserListResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/users?limit=2&cursor="+*first.NextCursor, boss.Token, nil, &second); res.StatusCode != http.StatusOK ||
		len(second.Users) != 1 || second.Users[0].Email != "grace@example.com" || second.Offset != 2 {
		t.Fatalf("second page: %d %+v", res.StatusCode, second)
	}
	// A member sees less.
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/users", grace.Token, nil, &list); res.StatusCode != http.StatusOK ||
		list.TotalCount != 3 || list.Users[0].LastLoginAt != nil || list.Users[1].InviteExpiresAt != nil {
		t.Fatalf("member's list: %d %+v", res.StatusCode, list)
	}
	res := e.call(http.MethodPost, "/api/v1/organizations/acme/users", grace.Token, map[string]any{"email": "x@example.com"}, &bad)
	e.want(res, &bad, http.StatusForbidden, "permission_denied")

	// Account actions reach the organization's own and not its external
	// members, whom only the instance's administrators manage.
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/users/"+grace.ID, boss.Token, map[string]any{"status": "disabled"}, &bad)
	e.want(res, &bad, http.StatusForbidden, "permission_denied")
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/users/"+grace.ID+":reset-password", boss.Token, nil, &bad)
	e.want(res, &bad, http.StatusForbidden, "permission_denied")
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/users/"+inv.User.ID, boss.Token, map[string]any{"instanceRole": "admin"}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "field_not_supported")
	var link api.LinkResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/users/"+inv.User.ID+":resend-invite", boss.Token, map[string]any{"sendMail": false}, &link); res.StatusCode != http.StatusOK || link.Link == "" {
		t.Fatalf("resend: %d", res.StatusCode)
	}
	var patched api.OrganizationUserResponse
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/users/"+inv.User.ID, boss.Token, map[string]any{"status": "disabled"}, &patched); res.StatusCode != http.StatusOK ||
		patched.Status != "disabled" {
		t.Fatalf("disable: %d %+v", res.StatusCode, patched)
	}
	// Somebody outside the organization is not found there.
	res = e.call(http.MethodGet, "/api/v1/organizations/acme/users/"+admin.ID, boss.Token, nil, &bad)
	e.want(res, &bad, http.StatusNotFound, "user_not_found")
	// The instance administrator uses these routes without joining.
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/users/"+grace.ID, admin.Token, nil, &patched); res.StatusCode != http.StatusOK || !patched.External {
		t.Fatalf("instance admin reading: %d %+v", res.StatusCode, patched)
	}
	// The last administrator of an organization is kept, as the instance's is.
	res = e.call(http.MethodPatch, "/api/v1/users/"+boss.ID, admin.Token, map[string]any{"status": "disabled"}, &bad)
	e.want(res, &bad, http.StatusConflict, "last_admin")
	res = e.call(http.MethodDelete, "/api/v1/users/"+boss.ID+"?confirm=boss@acme.example", admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusConflict, "last_admin")
	// Deleting one of its own anonymises them and lets go of them.
	if res := e.call(http.MethodDelete, "/api/v1/organizations/acme/users/"+inv.User.ID+"?confirm=zed@acme.example", boss.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	var org api.OrganizationResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme", boss.Token, nil, &org); res.StatusCode != http.StatusOK || org.Counts.Users != 1 {
		t.Fatalf("counts after delete: %d %+v", res.StatusCode, org.Counts)
	}

	// Inviting into an organization grows it, which organizations being off refuses.
	e.setOrganizations(false)
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/users", boss.Token, map[string]any{"email": "late@acme.example"}, &bad)
	e.want(res, &bad, http.StatusForbidden, "organizations_disabled")
	e.setOrganizations(true)
	// A person it owns cannot be put in an instance-level group by an
	// invitation, which then leaves nothing behind.
	var group api.GroupResponse
	if res := e.call(http.MethodPost, "/api/v1/groups", admin.Token, map[string]any{"name": "Platform"}, &group); res.StatusCode != http.StatusCreated {
		t.Fatalf("group: %d", res.StatusCode)
	}
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/users", boss.Token, map[string]any{"email": "g@acme.example", "groups": []string{group.ID}}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")
	var found api.DirectoryListResponse
	if res := e.call(http.MethodGet, "/api/v1/directory/users?query=g@acme.example", admin.Token, nil, &found); res.StatusCode != http.StatusOK || len(found.Users) != 0 {
		t.Fatalf("a refused invitation left an account: %d %+v", res.StatusCode, found)
	}
}

// An organization's groups and identities are its own: made there, read and
// changed there, and an external member is let into one of its groups while
// its policy allows them and organizations are on.
func TestAnOrganizationsGroupsAndIdentities(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	acme, boss := e.acmeWithOwnedAdmin(admin.Token)
	e.organization(admin.Token, "other")
	grace := e.invite(admin.Token, "grace@example.com")
	var bad httpx.ErrorResponse

	res := e.call(http.MethodPost, "/api/v1/organizations/acme/groups", boss.Token, map[string]any{"name": "Ops", "instanceRole": "member"}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")
	var ops api.GroupResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/groups", boss.Token, map[string]any{"name": "Ops"}, &ops); res.StatusCode != http.StatusCreated ||
		ops.Organization == nil || ops.Organization.ID != acme.ID || ops.InstanceRole != nil {
		t.Fatalf("group: %d %+v", res.StatusCode, ops)
	}
	var groups api.GroupListResponse
	if res := e.call(http.MethodGet, "/api/v1/groups?organization=acme", admin.Token, nil, &groups); res.StatusCode != http.StatusOK || groups.TotalCount != 1 {
		t.Fatalf("instance listing narrowed to acme: %d %+v", res.StatusCode, groups)
	}
	if res := e.call(http.MethodGet, "/api/v1/groups?organization=none", admin.Token, nil, &groups); res.StatusCode != http.StatusOK || groups.TotalCount != 0 {
		t.Fatalf("instance-level groups: %d %+v", res.StatusCode, groups)
	}
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/groups/"+ops.ID, boss.Token, map[string]any{"instanceRole": "admin"}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")
	// Its own people go in; an external member goes in while it takes them.
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/groups/"+ops.ID+"/members", boss.Token, map[string]any{
		"subject": map[string]any{"type": "user", "id": boss.ID},
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("own member: %d", res.StatusCode)
	}
	e.setOrganizations(false)
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/groups/"+ops.ID+"/members", boss.Token, map[string]any{
		"subject": map[string]any{"type": "user", "id": grace.ID},
	}, &bad)
	e.want(res, &bad, http.StatusForbidden, "organizations_disabled")
	e.setOrganizations(true)
	off := false
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{"allowExternalMembers": off}, &bad); res.StatusCode != http.StatusForbidden {
		t.Fatalf("an instance admin edits a policy only after joining: %d", res.StatusCode)
	}
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", boss.Token, map[string]any{"allowExternalMembers": off}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("policy: %d", res.StatusCode)
	}
	res = e.call(http.MethodPost, "/api/v1/organizations/acme/groups/"+ops.ID+"/members", boss.Token, map[string]any{
		"subject": map[string]any{"type": "user", "id": grace.ID},
	}, &bad)
	e.want(res, &bad, http.StatusConflict, "external_members_not_allowed")
	if bad.Error.Params["organizationSlug"] != "acme" {
		t.Fatalf("params: %+v", bad.Error)
	}
	// A group of another organization is not found here.
	var otherGroup api.GroupResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations/other/groups", admin.Token, map[string]any{"name": "Theirs"}, &otherGroup); res.StatusCode != http.StatusCreated {
		t.Fatalf("other's group: %d", res.StatusCode)
	}
	res = e.call(http.MethodGet, "/api/v1/organizations/acme/groups/"+otherGroup.ID, boss.Token, nil, &bad)
	e.want(res, &bad, http.StatusNotFound, "group_not_found")

	// Identities: made in the organization, managed there, listed on the
	// instance route to whoever manages them.
	var bot api.IdentityCreatedResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/identities", boss.Token, map[string]any{"name": "acme-bot"}, &bot); res.StatusCode != http.StatusCreated {
		t.Fatalf("identity: %d", res.StatusCode)
	}
	var other api.IdentityCreatedResponse
	if res := e.call(http.MethodPost, "/api/v1/identities", admin.Token, map[string]any{"name": "other-bot", "organizationId": nil}, &other); res.StatusCode != http.StatusCreated || other.Organization != nil {
		t.Fatalf("instance identity: %d %+v", res.StatusCode, other)
	}
	var ids api.IdentityListResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/identities", boss.Token, nil, &ids); res.StatusCode != http.StatusOK ||
		ids.TotalCount != 1 || ids.Identities[0].ID != bot.ID {
		t.Fatalf("acme's identities: %d %+v", res.StatusCode, ids)
	}
	if res := e.call(http.MethodGet, "/api/v1/identities", boss.Token, nil, &ids); res.StatusCode != http.StatusOK || ids.TotalCount != 1 {
		t.Fatalf("the identities boss manages: %d %+v", res.StatusCode, ids)
	}
	if res := e.call(http.MethodGet, "/api/v1/identities?organization=none", admin.Token, nil, &ids); res.StatusCode != http.StatusOK ||
		ids.TotalCount != 1 || ids.Identities[0].ID != other.ID {
		t.Fatalf("instance-level identities: %d %+v", res.StatusCode, ids)
	}
	res = e.call(http.MethodGet, "/api/v1/organizations/acme/identities/"+other.ID, admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusNotFound, "identity_not_found")
	var rotated api.IdentityCreatedResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/identities/"+bot.ID+"/rotate", boss.Token, nil, &rotated); res.StatusCode != http.StatusOK || rotated.ClientSecret == "" {
		t.Fatalf("rotate: %d", res.StatusCode)
	}
	// Through the instance route, with organizationId, the organization layer
	// decides; an owned person may name only their own organization.
	var viaInstance api.IdentityCreatedResponse
	if res := e.call(http.MethodPost, "/api/v1/identities", boss.Token, map[string]any{"name": "acme-bot-2"}, &viaInstance); res.StatusCode != http.StatusCreated ||
		viaInstance.Organization == nil || viaInstance.Organization.ID != acme.ID {
		t.Fatalf("owned person's default: %d %+v", res.StatusCode, viaInstance)
	}
	res = e.call(http.MethodPost, "/api/v1/identities", boss.Token, map[string]any{"name": "nope", "organizationId": nil}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")
	res = e.call(http.MethodPost, "/api/v1/identities", grace.Token, map[string]any{"name": "nope", "organizationId": acme.ID}, &bad)
	e.want(res, &bad, http.StatusNotFound, "organization_not_found")
	if res := e.call(http.MethodDelete, "/api/v1/organizations/acme/identities/"+bot.ID, boss.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete identity: %d", res.StatusCode)
	}

	// An organization that owns people, identities or groups is not empty.
	res = e.call(http.MethodDelete, "/api/v1/organizations/acme?confirm=acme", admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusConflict, "organization_not_empty")
	if bad.Error.Params["users"] != float64(1) || bad.Error.Params["identities"] != float64(1) || bad.Error.Params["groups"] != float64(1) {
		t.Fatalf("not-empty counts: %+v", bad.Error.Params)
	}
}

// Transfers are an instance administrator's alone: into an organization while
// nothing outside it is reached, out to the instance keeping what it has there
// as an external member's, never straight across.
func TestTransfers(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	acme := e.organization(admin.Token, "acme")
	other := e.organization(admin.Token, "other")
	grace := e.invite(admin.Token, "grace@example.com")
	homelab := e.project(admin.Token, "homelab", nil)
	anvils := e.project(admin.Token, "anvils", &acme.ID)
	transfer := func(token, kind, id string, org any) (*http.Response, *httpx.ErrorResponse) {
		var out httpx.ErrorResponse
		res := e.call(http.MethodPost, "/api/v1/"+kind+"/"+id+":transfer", token, map[string]any{"organizationId": org}, &out)
		return res, &out
	}

	// Only an instance administrator.
	res, body := transfer(grace.Token, "users", grace.ID, acme.ID)
	e.want(res, body, http.StatusForbidden, "permission_denied")
	// The instance administrator stays instance-level.
	res, body = transfer(admin.Token, "users", admin.ID, acme.ID)
	e.want(res, body, http.StatusConflict, "principal_has_outside_access")
	if body.Error.Params["instanceAdmin"] != true {
		t.Fatalf("params: %+v", body.Error.Params)
	}
	// Grace is in an instance-level project: in the way.
	e.addMember(admin.Token, homelab.Slug, grace.ID, "viewer")
	e.addMember(admin.Token, anvils.Slug, grace.ID, "viewer")
	res, body = transfer(admin.Token, "users", grace.ID, acme.ID)
	e.want(res, body, http.StatusConflict, "principal_has_outside_access")
	if body.Error.Params["memberships"] != float64(1) {
		t.Fatalf("params: %+v", body.Error.Params)
	}
	var list api.MembershipListResponse
	e.call(http.MethodGet, "/api/v1/projects/homelab/memberships?type=user&search=grace", admin.Token, nil, &list)
	if res := e.call(http.MethodDelete, "/api/v1/projects/homelab/memberships/"+list.Memberships[0].ID, admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("remove: %d", res.StatusCode)
	}
	// Into an organization grows it.
	e.setOrganizations(false)
	res, body = transfer(admin.Token, "users", grace.ID, acme.ID)
	e.want(res, body, http.StatusForbidden, "organizations_disabled")
	e.setOrganizations(true)
	var moved api.AdminUserResponse
	if res := e.call(http.MethodPost, "/api/v1/users/"+grace.ID+":transfer", admin.Token, map[string]any{"organizationId": acme.ID}, &moved); res.StatusCode != http.StatusOK ||
		moved.Organization == nil || moved.Organization.ID != acme.ID || moved.InstanceRole != nil {
		t.Fatalf("in: %d %+v", res.StatusCode, moved)
	}
	if strings.Contains(e.logs.String(), "action=user.transferred") == false {
		t.Fatal("no user.transferred event")
	}
	// Grace keeps the project she had there and is now one of Acme's.
	var me api.MeResponse
	e.call(http.MethodGet, "/api/v1/auth/me", grace.Token, nil, &me)
	if me.Organization == nil || me.Organization.ID != acme.ID || len(me.Organizations) != 1 || !me.Organizations[0].Owner {
		t.Fatalf("grace's me after: %+v", me)
	}
	res, body = transfer(admin.Token, "users", grace.ID, acme.ID)
	e.want(res, body, http.StatusBadRequest, "nothing_to_change")
	res, body = transfer(admin.Token, "users", grace.ID, other.ID)
	e.want(res, body, http.StatusBadRequest, "principal_out_of_scope")

	// Out, while Acme keeps external members out: refused; then let out,
	// keeping what she has there as an external member's — with organizations
	// off, because it is a way out.
	off := false
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{"allowExternalMembers": off}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("policy: %d", res.StatusCode)
	}
	res, body = transfer(admin.Token, "users", grace.ID, nil)
	e.want(res, body, http.StatusConflict, "external_members_not_allowed")
	on := true
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{"allowExternalMembers": on}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("policy: %d", res.StatusCode)
	}
	e.setOrganizations(false)
	if res := e.call(http.MethodPost, "/api/v1/users/"+grace.ID+":transfer", admin.Token, map[string]any{"organizationId": nil}, &moved); res.StatusCode != http.StatusOK ||
		moved.Organization != nil || moved.InstanceRole == nil || *moved.InstanceRole != "member" {
		t.Fatalf("out: %d %+v", res.StatusCode, moved)
	}
	e.setOrganizations(true)

	// An identity and a group, the same way.
	var bot api.IdentityCreatedResponse
	e.call(http.MethodPost, "/api/v1/identities", admin.Token, map[string]any{"name": "bot"}, &bot)
	var botAfter api.IdentityResponse
	if res := e.call(http.MethodPost, "/api/v1/identities/"+bot.ID+":transfer", admin.Token, map[string]any{"organizationId": acme.ID}, &botAfter); res.StatusCode != http.StatusOK ||
		botAfter.Organization == nil || botAfter.Organization.ID != acme.ID {
		t.Fatalf("identity in: %d %+v", res.StatusCode, botAfter)
	}
	var group api.GroupResponse
	e.call(http.MethodPost, "/api/v1/groups", admin.Token, map[string]any{"name": "Platform", "instanceRole": "member"}, &group)
	res, body = transfer(admin.Token, "groups", group.ID, acme.ID)
	e.want(res, body, http.StatusConflict, "principal_has_outside_access")
	if body.Error.Params["memberships"] != float64(1) || body.Error.Params["members"] != float64(0) {
		t.Fatalf("group params: %+v", body.Error.Params)
	}
	if res := e.call(http.MethodPatch, "/api/v1/groups/"+group.ID, admin.Token, map[string]any{"instanceRole": ""}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("clear role: %d", res.StatusCode)
	}
	var groupAfter api.GroupResponse
	if res := e.call(http.MethodPost, "/api/v1/groups/"+group.ID+":transfer", admin.Token, map[string]any{"organizationId": acme.ID}, &groupAfter); res.StatusCode != http.StatusOK ||
		groupAfter.Organization == nil || groupAfter.Organization.ID != acme.ID {
		t.Fatalf("group in: %d %+v", res.StatusCode, groupAfter)
	}
	// An Acme identity in an Acme group: the group cannot leave with it.
	if res := e.call(http.MethodPost, "/api/v1/groups/"+group.ID+"/members", admin.Token, map[string]any{
		"subject": map[string]any{"type": "identity", "id": bot.ID},
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("member: %d", res.StatusCode)
	}
	res, body = transfer(admin.Token, "groups", group.ID, nil)
	e.want(res, body, http.StatusBadRequest, "principal_out_of_scope")
	if n, err := e.st.ConfinementViolations(context.Background()); err != nil || n != 0 {
		t.Fatalf("violations: %d %v", n, err)
	}
}

// The directory, projects moving out with the organization's own as members,
// and a project whose organization was deleted.
func TestDirectoryAndProjectsAroundOwnedPrincipals(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	acme, boss := e.acmeWithOwnedAdmin(admin.Token)
	grace := e.invite(admin.Token, "grace@example.com")
	linus := e.invite(admin.Token, "linus@example.com")
	var bad httpx.ErrorResponse

	// Grace can add members somewhere, so she may ask the directory: she
	// finds instance-level people and nobody Acme owns until she belongs to
	// Acme.
	e.project(admin.Token, "graces", nil)
	e.addMember(admin.Token, "graces", grace.ID, "admin")
	var found api.DirectoryListResponse
	e.call(http.MethodGet, "/api/v1/directory/users?query=boss@acme.example", grace.Token, nil, &found)
	if len(found.Users) != 0 {
		t.Fatalf("an outsider found acme's admin: %+v", found)
	}
	e.call(http.MethodGet, "/api/v1/directory/users?query=linus@example.com", grace.Token, nil, &found)
	if len(found.Users) != 1 {
		t.Fatalf("instance-level person: %+v", found)
	}
	e.grantRole(acme.ID, model.PrincipalSubject(grace.principal()), "member")
	e.call(http.MethodGet, "/api/v1/directory/users?query=boss@acme.example", grace.Token, nil, &found)
	if len(found.Users) != 1 {
		t.Fatalf("an acme member did not find acme's admin: %+v", found)
	}
	// Acme's admin finds Acme's people and its external members, nobody else.
	anvils := e.project(boss.Token, "anvils", nil)
	e.call(http.MethodGet, "/api/v1/directory/users?query=grace@example.com", boss.Token, nil, &found)
	if len(found.Users) != 1 {
		t.Fatalf("external member: %+v", found)
	}
	e.call(http.MethodGet, "/api/v1/directory/users?query=linus@example.com", boss.Token, nil, &found)
	if len(found.Users) != 0 {
		t.Fatalf("acme's admin found an outsider: %+v", found)
	}
	_ = linus

	// A project Acme's own are members of cannot move out to the instance.
	if anvils.Organization == nil {
		t.Fatalf("an owned person's project is their organization's: %+v", anvils)
	}
	res := e.call(http.MethodPatch, "/api/v1/projects/anvils", boss.Token, map[string]any{"organizationId": nil}, &bad)
	e.want(res, &bad, http.StatusBadRequest, "principal_out_of_scope")
	if bad.Error.Params["users"] != float64(1) {
		t.Fatalf("params: %+v", bad.Error.Params)
	}

	// A project whose organization was deleted does not come back.
	temp := e.organization(admin.Token, "temp")
	e.project(admin.Token, "relic", &temp.ID)
	if res := e.call(http.MethodDelete, "/api/v1/projects/relic?confirm=relic", admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete project: %d", res.StatusCode)
	}
	if res := e.call(http.MethodDelete, "/api/v1/organizations/temp?confirm=temp", admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete organization: %d", res.StatusCode)
	}
	res = e.call(http.MethodPost, "/api/v1/projects/relic:restore", admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusNotFound, "organization_not_found")

	// The account page says who manages the account.
	var acct api.AccountResponse
	if res := e.call(http.MethodGet, "/api/v1/account", boss.Token, nil, &acct); res.StatusCode != http.StatusOK ||
		acct.Organization == nil || acct.Organization.ID != acme.ID || acct.User.Organization == nil || acct.User.InstanceRole != nil ||
		len(acct.Organizations) != 1 || !acct.Organizations[0].Owner || len(acct.Projects) != 1 ||
		acct.Projects[0].Organization == nil || acct.Projects[0].Organization.ID != acme.ID {
		t.Fatalf("account: %d %+v", res.StatusCode, acct)
	}
	var users api.UserListResponse
	if res := e.call(http.MethodGet, "/api/v1/users?organization=acme", admin.Token, nil, &users); res.StatusCode != http.StatusOK ||
		users.TotalCount != 1 || users.Users[0].ID != boss.ID || !users.Users[0].CanCreateProjects {
		t.Fatalf("users of acme: %d %+v", res.StatusCode, users)
	}
	if res := e.call(http.MethodGet, "/api/v1/users?organization=none", admin.Token, nil, &users); res.StatusCode != http.StatusOK || users.TotalCount != 3 {
		t.Fatalf("instance-level users: %d %+v", res.StatusCode, users)
	}
	res = e.call(http.MethodGet, "/api/v1/users?organization=nope", admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusNotFound, "organization_not_found")
}

// Every change to an identity an organization owns is an audit event that
// carries the organization, whichever route made it.
func TestOwnedIdentityEventsCarryTheOrganization(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	acme := e.organization(admin.Token, "acme")
	bot, _ := e.identity(admin.Token, "deployer")
	base := "/api/v1/organizations/acme/identities/" + bot.ID
	if res := e.call(http.MethodPatch, base, admin.Token, map[string]any{"name": "deployer-2"}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("rename: %d", res.StatusCode)
	}
	if res := e.call(http.MethodPost, base+"/rotate", admin.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("rotate: %d", res.StatusCode)
	}
	if res := e.call(http.MethodDelete, base, admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	logs := e.logs.String()
	for _, action := range []string{"identity.created", "identity.updated", "identity.secret_rotated", "identity.deleted"} {
		found := false
		for line := range strings.Lines(logs) {
			if strings.Contains(line, "msg=audit action="+action+" ") {
				found = true
				if !strings.Contains(line, "organization="+acme.ID) || !strings.Contains(line, "target_id="+bot.ID) ||
					strings.Contains(line, bot.ClientSecret) {
					t.Fatalf("%s: %s", action, line)
				}
			}
		}
		if !found {
			t.Fatalf("no %s event in\n%s", action, logs)
		}
	}
}

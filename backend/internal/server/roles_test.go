package server

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// role writes a custom role of the project these tests work in and returns it.
func (s *dbServer) role(token string, body map[string]any) api.RoleResponse {
	s.t.Helper()
	var role api.RoleResponse
	res := s.call(http.MethodPost, homelab+"/roles", token, body, &role)
	if res.StatusCode != http.StatusCreated {
		s.t.Fatalf("create role %v: %d", body["slug"], res.StatusCode)
	}
	return role
}

// The role routes: the built-in roles are listed first and marked, a custom
// role is written and edited, the reserved slugs are refused, and a role that
// is assigned cannot be deleted.
func TestRoleRoutes(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	var bad httpx.ErrorResponse

	var list api.RoleListResponse
	if res := s.call(http.MethodGet, homelab+"/roles", admin, nil, &list); res.StatusCode != http.StatusOK || len(list.Roles) != 4 {
		t.Fatalf("built-ins: %d %+v", res.StatusCode, list.Roles)
	}
	for i, want := range []string{"admin", "member", "viewer", "no-access"} {
		got := list.Roles[i]
		if got.Slug != want || !got.BuiltIn || got.ID != nil || got.Hidden || got.HiddenBy != nil {
			t.Fatalf("built-in %d: %+v", i, got)
		}
		if len(got.Permissions) == 0 && want != "no-access" {
			t.Errorf("%s carries no rules", want)
		}
		if got.CreatedAt != nil || got.UpdatedAt != nil {
			t.Errorf("%s has timestamps: %+v", want, got)
		}
	}

	role := s.role(admin, map[string]any{
		"slug": "jellyfin-operator", "name": "Jellyfin operator", "description": "reads prod",
		"permissions": []map[string]any{{"subject": "secrets", "action": []string{"describeSecret", "readValue"},
			"conditions": map[string]any{"environment": "prod"}}},
	})
	if role.ID == nil || role.BuiltIn || len(role.Permissions) != 1 || role.AssignedCount != 0 {
		t.Fatalf("created %+v", role)
	}

	// The five reserved slugs, and a document outside the grammar.
	for _, slug := range []string{"admin", "member", "viewer", "no-access", "custom"} {
		res := s.call(http.MethodPost, homelab+"/roles", admin,
			map[string]any{"slug": slug, "name": "X", "permissions": []any{}}, &bad)
		errorCode(t, res, &bad, http.StatusBadRequest, "role_slug_reserved")
	}
	res := s.call(http.MethodPost, homelab+"/roles", admin, map[string]any{
		"slug": "broken", "name": "Broken",
		"permissions": []map[string]any{{"subject": "secrets", "action": []string{"readValue"},
			"conditions": map[string]any{"environment": map[string]any{"$like": "prod"}}}},
	}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "permissions_invalid")
	if bad.Error.Params["reason"] != "unknown_operator" || bad.Error.Params["index"] != float64(0) {
		t.Fatalf("params %v", bad.Error.Params)
	}

	// A built-in role cannot be edited, only hidden; a custom role cannot be
	// hidden, only deleted.
	res = s.call(http.MethodPatch, homelab+"/roles/viewer", admin, map[string]any{"name": "Reader"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "role_slug_reserved")
	res = s.call(http.MethodPatch, homelab+"/roles/jellyfin-operator", admin, map[string]any{"hidden": true}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "field_not_supported")
	res = s.call(http.MethodDelete, homelab+"/roles/viewer", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "role_slug_reserved")

	var renamed api.RoleResponse
	if res := s.call(http.MethodPatch, homelab+"/roles/jellyfin-operator", admin,
		map[string]any{"name": "Jellyfin", "slug": "jellyfin"}, &renamed); res.StatusCode != http.StatusOK ||
		renamed.Slug != "jellyfin" || renamed.Name != "Jellyfin" {
		t.Fatalf("patched: %d %+v", res.StatusCode, renamed)
	}
	// One membership names it, so it cannot be deleted and the count says so.
	m := s.addMember(admin, "homelab", danaID, "jellyfin")
	if len(m.Roles) != 1 || m.Roles[0].Role != "custom" || m.Roles[0].CustomRoleID == nil ||
		m.Roles[0].CustomRoleSlug == nil || *m.Roles[0].CustomRoleSlug != "jellyfin" {
		t.Fatalf("assignment %+v", m.Roles)
	}
	res = s.call(http.MethodDelete, homelab+"/roles/jellyfin", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "role_in_use")
	if bad.Error.Params["count"] != float64(1) {
		t.Fatalf("count %v", bad.Error.Params)
	}
	// The holder's own permissions carry what the role says, by its own slug.
	var permissions api.PermissionsResponse
	if res := s.call(http.MethodGet, homelab+"/permissions", dana, nil, &permissions); res.StatusCode != http.StatusOK ||
		len(permissions.Roles) != 1 || permissions.Roles[0] != "jellyfin" || len(permissions.Permissions) != 1 {
		t.Fatalf("resolved: %d %+v", res.StatusCode, permissions)
	}
	// A role of another project is not this one's.
	s.project(admin, "billing")
	res = s.call(http.MethodGet, "/api/v1/projects/billing/roles/jellyfin", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "role_not_found")

	// And the listing shows the custom role after the built-ins, with its count.
	s.call(http.MethodGet, homelab+"/roles", admin, nil, &list)
	if len(list.Roles) != 5 || list.Roles[4].Slug != "jellyfin" || list.Roles[4].AssignedCount != 1 {
		t.Fatalf("listing %+v", list.Roles)
	}
}

// Hiding a built-in role in a project: it is marked in the listing, cannot be
// newly assigned, and takes nothing away from whoever holds it.
func TestHidingARoleThroughTheRoutes(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	s.addMember(admin, "homelab", danaID, "viewer")
	var bad httpx.ErrorResponse

	var role api.RoleResponse
	if res := s.call(http.MethodPatch, homelab+"/roles/viewer", admin, map[string]any{"hidden": true}, &role); res.StatusCode != http.StatusOK ||
		!role.Hidden || role.HiddenBy == nil || *role.HiddenBy != "project" {
		t.Fatalf("hidden: %d %+v", res.StatusCode, role)
	}
	// The holder still reads, and their resolved roles still name it.
	var permissions api.PermissionsResponse
	if res := s.call(http.MethodGet, homelab+"/permissions", dana, nil, &permissions); res.StatusCode != http.StatusOK ||
		len(permissions.Roles) != 1 || permissions.Roles[0] != "viewer" {
		t.Fatalf("the holder lost the role: %d %+v", res.StatusCode, permissions)
	}
	// Nobody new gets it, here or through an invitation.
	erikID, _ := s.invited(admin, "erik@example.com", "Erik", "Steinke")
	res := s.call(http.MethodPost, homelab+"/memberships", admin, map[string]any{
		"subject": map[string]any{"type": "user", "id": erikID}, "roles": []map[string]any{{"role": "viewer"}}}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "role_hidden")
	if bad.Error.Params["role"] != "viewer" {
		t.Fatalf("params %v", bad.Error.Params)
	}
	res = s.call(http.MethodPost, "/api/v1/users", admin, map[string]any{
		"email": "nobody@example.com", "projects": []map[string]any{{"project": "homelab", "roles": []string{"viewer"}}}}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "role_hidden")

	// admin cannot be hidden.
	res = s.call(http.MethodPatch, homelab+"/roles/admin", admin, map[string]any{"hidden": true}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "role_cannot_be_hidden")
	// A PATCH naming nothing changes nothing.
	res = s.call(http.MethodPatch, homelab+"/roles/viewer", admin, map[string]any{}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")

	// Showing it again puts the choice back.
	if res := s.call(http.MethodPatch, homelab+"/roles/viewer", admin, map[string]any{"hidden": false}, &role); res.StatusCode != http.StatusOK ||
		role.Hidden || role.HiddenBy != nil {
		t.Fatalf("shown: %d %+v", res.StatusCode, role)
	}
	s.addMember(admin, "homelab", erikID, "viewer")
}

// The privilege routes: a rule list on one membership, granted, changed,
// listed while it runs out, and revoked.
func TestPrivilegeRoutes(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	m := s.addMember(admin, "homelab", danaID, "no-access")
	privileges := homelab + "/memberships/" + m.ID + "/privileges"
	var bad httpx.ErrorResponse

	// A no-access member reads nothing.
	if res := s.call(http.MethodGet, dev+"/secrets", dana, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("list as a no-access member: %d", res.StatusCode)
	}
	if res := s.call(http.MethodPut, dev+"/secrets/shared/TZ", admin, write("Europe/Berlin"), nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("seed: %d", res.StatusCode)
	}
	var val api.SecretValueResponse
	res := s.call(http.MethodGet, dev+"/secrets/shared/TZ", dana, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")

	// One privilege, and the membership says it carries one.
	var granted api.PrivilegeResponse
	if res := s.call(http.MethodPost, privileges, admin, map[string]any{
		"slug": "shared-tz",
		"permissions": []map[string]any{{"subject": "secrets", "action": []string{"describeSecret", "readValue"},
			"conditions": map[string]any{"secretPath": "/shared"}}},
	}, &granted); res.StatusCode != http.StatusCreated || granted.Slug != "shared-tz" || granted.IsTemporary || granted.Expired {
		t.Fatalf("granted: %d %+v", res.StatusCode, granted)
	}
	if res := s.call(http.MethodGet, dev+"/secrets/shared/TZ", dana, nil, &val); res.StatusCode != http.StatusOK || plain(val) != "Europe/Berlin" {
		t.Fatalf("read through the privilege: %d %+v", res.StatusCode, val)
	}
	var one api.MembershipResponse
	s.call(http.MethodGet, homelab+"/memberships/"+m.ID, admin, nil, &one)
	if one.PrivilegeCount != 1 {
		t.Fatalf("privilegeCount %+v", one)
	}
	// The holder may read the list of what they hold; a second privilege with
	// the same slug is a conflict.
	var list api.PrivilegeListResponse
	if res := s.call(http.MethodGet, privileges, admin, nil, &list); res.StatusCode != http.StatusOK || len(list.Privileges) != 1 {
		t.Fatalf("listing: %d %+v", res.StatusCode, list)
	}
	res = s.call(http.MethodPost, privileges, admin, map[string]any{"slug": "shared-tz", "permissions": []any{}}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "privilege_exists")
	res = s.call(http.MethodPatch, privileges+"/nope", admin, map[string]any{"slug": "other"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "privilege_not_found")

	// A temporary one carries its window; an invalid range is refused.
	res = s.call(http.MethodPost, privileges, admin, map[string]any{
		"slug": "whenever", "permissions": []any{}, "temporaryRange": "soon"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "temporary_range_invalid")
	var temporary api.PrivilegeResponse
	if res := s.call(http.MethodPost, privileges, admin, map[string]any{
		"slug": "for-now", "permissions": []any{}, "temporaryRange": "4h"}, &temporary); res.StatusCode != http.StatusCreated ||
		!temporary.IsTemporary || temporary.TemporaryMode != "relative" || temporary.TemporaryRange != "4h" ||
		temporary.TemporaryAccessEndTime == nil || temporary.Expired {
		t.Fatalf("temporary: %d %+v", res.StatusCode, temporary)
	}

	// Revoking takes the access away on the next request.
	if res := s.call(http.MethodDelete, privileges+"/shared-tz", admin, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke: %d", res.StatusCode)
	}
	res = s.call(http.MethodGet, dev+"/secrets/shared/TZ", dana, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")

	// A Developer may read who is in the project and what they hold, and may
	// not grant anything: writing a privilege is grant-privileges.
	s.call(http.MethodPatch, homelab+"/memberships/"+m.ID, admin,
		map[string]any{"roles": []map[string]any{{"role": "member"}}}, nil)
	if res := s.call(http.MethodGet, privileges, dana, nil, &list); res.StatusCode != http.StatusOK {
		t.Fatalf("a Developer reading privileges: %d", res.StatusCode)
	}
	res = s.call(http.MethodPost, privileges, dana, map[string]any{"slug": "mine", "permissions": []any{}}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	if bad.Error.Params["action"] != "grant-privileges" {
		t.Fatalf("refusal %v", bad.Error.Params)
	}
}

// A member without grant-privileges cannot change anyone's roles, including
// their own, and cannot write a privilege for themselves either.
func TestGrantingNeedsGrantPrivileges(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	m := s.addMember(admin, "homelab", danaID, "member")
	var bad httpx.ErrorResponse

	for _, tc := range []struct {
		method, path string
		body         map[string]any
	}{
		{http.MethodPatch, homelab + "/memberships/" + m.ID, map[string]any{"roles": []map[string]any{{"role": "admin"}}}},
		{http.MethodPost, homelab + "/memberships", map[string]any{
			"subject": map[string]any{"type": "user", "id": danaID}, "roles": []map[string]any{{"role": "admin"}}}},
		{http.MethodPost, homelab + "/memberships/" + m.ID + "/privileges", map[string]any{
			"slug": "everything", "permissions": []map[string]any{{"subject": "secrets", "action": []string{"readValue"}}}}},
		{http.MethodPost, homelab + "/roles", map[string]any{"slug": "mine", "name": "Mine", "permissions": []any{}}},
	} {
		res := s.call(tc.method, tc.path, dana, tc.body, &bad)
		errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	}
	// Their roles are unchanged, which is the point.
	var one api.MembershipResponse
	s.call(http.MethodGet, homelab+"/memberships/"+m.ID, admin, nil, &one)
	if len(one.Roles) != 1 || one.Roles[0].Role != "member" {
		t.Fatalf("roles after the refusals: %+v", one.Roles)
	}
}

// The access explainer: for a named principal, an action and an address, what
// the answer is and which rule decided it.
func TestPermissionsCheckNamesTheRuleThatDecided(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	var bad httpx.ErrorResponse

	// A role that reads prod, and a forbid on *_ROOT_*.
	s.role(admin, map[string]any{
		"slug": "prod-reader", "name": "Prod reader",
		"permissions": []map[string]any{{"subject": "secrets", "action": []string{"describeSecret", "readValue"},
			"conditions": map[string]any{"environment": "prod"}}},
	})
	s.role(admin, map[string]any{
		"slug": "no-roots", "name": "No roots",
		"permissions": []map[string]any{{"subject": "secrets", "inverted": true, "action": []string{"readValue"},
			"conditions": map[string]any{"secretName": map[string]any{"$glob": "*_ROOT_*"}}}},
	})
	if res := s.call(http.MethodPost, homelab+"/memberships", admin, map[string]any{
		"subject": map[string]any{"type": "user", "id": danaID},
		"roles":   []map[string]any{{"role": "prod-reader"}, {"role": "no-roots"}},
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("membership: %d", res.StatusCode)
	}

	ask := func(token, name string, out any) *http.Response {
		return s.call(http.MethodPost, homelab+"/permissions:check", token, map[string]any{
			"subject": map[string]any{"type": "user", "id": danaID},
			"on":      "secrets", "action": "readValue",
			"environment": "prod", "secretPath": "/jellyfin", "secretName": name,
		}, out)
	}
	var check api.CheckResponse
	if res := ask(admin, "DB_ROOT_PASSWORD", &check); res.StatusCode != http.StatusOK || check.Allowed || check.Reason != "forbidden" {
		t.Fatalf("root password: %d %+v", res.StatusCode, check)
	}
	var forbid *api.MatchedRuleResponse
	for i, matched := range check.Matched {
		if matched.Effect == "forbid" {
			forbid = &check.Matched[i]
		}
	}
	if forbid == nil || forbid.Source != "role" || forbid.Slug != "no-roots" || forbid.Via != "direct" || forbid.RuleIndex != 0 {
		t.Fatalf("the forbid rule: %+v", check.Matched)
	}
	if len(forbid.Rule.Action) != 1 || !forbid.Rule.Inverted {
		t.Fatalf("the rule itself: %+v", forbid.Rule)
	}
	// Another key of the same folder is allowed, by the other role.
	if res := ask(admin, "DB_PASSWORD", &check); res.StatusCode != http.StatusOK || !check.Allowed || check.Reason != "allowed" {
		t.Fatalf("another key: %d %+v", res.StatusCode, check)
	}
	if len(check.Matched) != 1 || check.Matched[0].Slug != "prod-reader" || check.Matched[0].Effect != "allow" {
		t.Fatalf("matched %+v", check.Matched)
	}
	// Somewhere no rule reaches is "no_rule" rather than "forbidden".
	if res := s.call(http.MethodPost, homelab+"/permissions:check", admin, map[string]any{
		"subject": map[string]any{"type": "user", "id": danaID}, "on": "secrets", "action": "readValue",
		"environment": "dev", "secretPath": "/", "secretName": "TZ"}, &check); res.StatusCode != http.StatusOK ||
		check.Allowed || check.Reason != "no_rule" || len(check.Matched) != 0 {
		t.Fatalf("another environment: %d %+v", res.StatusCode, check)
	}

	// It needs member: read, which a Developer has and a no-access member has
	// not; the principal has to be one this server has.
	if res := ask(dana, "DB_PASSWORD", &check); res.StatusCode != http.StatusForbidden {
		t.Fatalf("a member with no member: read asked: %d", res.StatusCode)
	}
	res := s.call(http.MethodPost, homelab+"/permissions:check", admin, map[string]any{
		"subject": map[string]any{"type": "user", "id": uuid.New().String()}, "on": "secrets", "action": "readValue"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "user_not_found")
	res = s.call(http.MethodPost, homelab+"/permissions:check", admin, map[string]any{
		"subject": map[string]any{"type": "user", "id": danaID}, "on": "widgets", "action": "readValue"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "field_not_supported")
	if bad.Error.Params["field"] != "on" {
		t.Fatalf("field %v", bad.Error.Params)
	}
	res = s.call(http.MethodPost, homelab+"/permissions:check", admin, map[string]any{
		"subject": map[string]any{"type": "user", "id": danaID}, "on": "secrets", "action": "conjure"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "field_not_supported")
}

// Renaming an environment through the routes: refused while rules name the
// slug, done with rewriteRules, and the rules follow.
func TestRenamingAnEnvironmentThroughTheRoutes(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	var bad httpx.ErrorResponse

	s.role(admin, map[string]any{
		"slug": "prod-reader", "name": "Prod reader",
		"permissions": []map[string]any{{"subject": "secrets", "action": []string{"readValue"},
			"conditions": map[string]any{"environment": map[string]any{"$in": []string{"dev", "prod"}}}}},
	})
	res := s.call(http.MethodPatch, homelab+"/environments/prod", admin, map[string]any{"slug": "live"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "environment_slug_in_use")
	if bad.Error.Params["roles"] != float64(1) || bad.Error.Params["privileges"] != float64(0) {
		t.Fatalf("counts %v", bad.Error.Params)
	}
	if res := s.call(http.MethodPatch, homelab+"/environments/prod", admin,
		map[string]any{"slug": "live", "rewriteRules": true}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("rewrite: %d", res.StatusCode)
	}
	var role api.RoleResponse
	s.call(http.MethodGet, homelab+"/roles/prod-reader", admin, nil, &role)
	if len(role.Permissions) != 1 {
		t.Fatalf("role %+v", role)
	}
	cond := role.Permissions[0].Conditions["environment"]
	if len(cond.In) != 2 || cond.In[1] != "live" {
		t.Fatalf("the rewritten condition: %+v", cond)
	}
}

// A forbid rule in one of somebody's roles hides those values even though
// another of their roles allows them, in the query that lists the rows as well
// as in the answer to one address.
func TestAForbidInACustomRoleHidesValuesFromItsHolder(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	for _, key := range []string{"DB_ROOT_PASSWORD", "DB_PASSWORD"} {
		if res := s.call(http.MethodPut, dev+"/secrets/jellyfin/"+key, admin, write("v:"+key), nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("seed %s: %d", key, res.StatusCode)
		}
	}
	s.role(admin, map[string]any{
		"slug": "no-roots", "name": "No roots",
		"permissions": []map[string]any{{"subject": "secrets", "inverted": true, "action": []string{"readValue"},
			"conditions": map[string]any{"secretName": map[string]any{"$glob": "*_ROOT_*"}}}},
	})
	if res := s.call(http.MethodPost, homelab+"/memberships", admin, map[string]any{
		"subject": map[string]any{"type": "user", "id": danaID},
		"roles":   []map[string]any{{"role": "member"}, {"role": "no-roots"}},
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("membership: %d", res.StatusCode)
	}

	// Both keys are listed — describing them is not forbidden — and the root
	// one carries no value.
	var list api.SecretListResponse
	if res := s.call(http.MethodGet, dev+"/secrets?recursive=true", dana, nil, &list); res.StatusCode != http.StatusOK || len(list.Secrets) != 2 {
		t.Fatalf("listing: %d %+v", res.StatusCode, list)
	}
	for _, sec := range list.Secrets {
		if sec.SecretValueHidden != (sec.Key == "DB_ROOT_PASSWORD") {
			t.Errorf("%s secretValueHidden=%v", sec.Key, sec.SecretValueHidden)
		}
	}
	var val api.SecretValueResponse
	if res := s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_ROOT_PASSWORD", dana, nil, &val); res.StatusCode != http.StatusOK ||
		!val.SecretValueHidden || val.Value != nil {
		t.Fatalf("the forbidden value: %d %+v", res.StatusCode, val)
	}
	if res := s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", dana, nil, &val); res.StatusCode != http.StatusOK ||
		plain(val) != "v:DB_PASSWORD" {
		t.Fatalf("the value beside it: %d %+v", res.StatusCode, val)
	}
	// An export leaves the forbidden key out entirely.
	var export api.ExportSecretsResponse
	if res := s.call(http.MethodPost, dev+"/secrets:export", dana, map[string]any{"recursive": true}, &export); res.StatusCode != http.StatusOK ||
		len(export.Secrets) != 1 || export.Secrets[0].Key != "DB_PASSWORD" {
		t.Fatalf("export: %d %+v", res.StatusCode, export)
	}
}

// A temporary assignment is what the account page shows beside the role: the
// moment it runs out, so somebody can see how long they have.
func TestTheAccountShowsWhenATemporaryRoleEnds(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	if res := s.call(http.MethodPost, homelab+"/memberships", admin, map[string]any{
		"subject": map[string]any{"type": "user", "id": danaID},
		"roles":   []map[string]any{{"role": "viewer", "temporaryRange": "4h"}},
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("membership: %d", res.StatusCode)
	}
	var account api.AccountResponse
	if res := s.call(http.MethodGet, "/api/v1/account", dana, nil, &account); res.StatusCode != http.StatusOK ||
		len(account.Projects) != 1 || len(account.Projects[0].Roles) != 1 {
		t.Fatalf("account: %d %+v", res.StatusCode, account.Projects)
	}
	if account.Projects[0].Roles[0].TemporaryAccessEndTime == nil {
		t.Fatalf("no end time on a temporary role: %+v", account.Projects[0].Roles[0])
	}
}

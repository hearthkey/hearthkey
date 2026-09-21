package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

// createProjects is the one document a grant may carry.
var createProjects = []map[string]any{{"subject": "project", "action": []string{"create"}}}

// identityToken creates a machine identity and logs it in.
func (s *dbServer) identityToken(adminToken string) string {
	s.t.Helper()
	var created IdentityCreatedResponse
	if res := s.call(http.MethodPost, "/api/v1/identities", adminToken,
		createIdentityRequest{Name: "jellyfin"}, &created); res.StatusCode != http.StatusCreated {
		s.t.Fatalf("create identity: %d", res.StatusCode)
	}
	var login IdentityLoginResponse
	if res := s.call(http.MethodPost, "/api/v1/auth/identity/login", "",
		identityLoginRequest{ClientID: created.ClientID, ClientSecret: created.ClientSecret}, &login); res.StatusCode != http.StatusOK {
		s.t.Fatalf("identity login: %d", res.StatusCode)
	}
	return login.AccessToken
}

// grant gives a user the permission to create projects and returns the grant.
func (s *dbServer) grant(token, userID string, body map[string]any) InstancePrivilegeResponse {
	s.t.Helper()
	req := map[string]any{"subject": map[string]any{"type": "user", "id": userID}, "permissions": createProjects}
	for k, v := range body {
		req[k] = v
	}
	var res InstancePrivilegeResponse
	got := s.call(http.MethodPost, "/api/v1/instance/privileges", token, req, &res)
	if got.StatusCode != http.StatusCreated {
		s.t.Fatalf("grant: status %d", got.StatusCode)
	}
	return res
}

// A member with no grant cannot create a project, with one they can and are
// its administrator, and after the revocation they are refused again.
func TestInstancePrivilegeOverHTTP(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup().Token
	id, member := s.member(admin)

	var bad httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/projects", member, map[string]any{"name": "Theirs"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	if bad.Error.Params["subject"] != "project" || bad.Error.Params["action"] != "create" {
		t.Fatalf("params %+v", bad.Error.Params)
	}

	granted := s.grant(admin, id, nil)
	if granted.Subject.Type != "user" || granted.Subject.ID != id || granted.User == nil || granted.User.Name != "Dana Okafor" {
		t.Fatalf("granted %+v", granted)
	}
	if granted.Group != nil || granted.IsTemporary || granted.Expired || granted.TemporaryAccessEndTime != nil {
		t.Fatalf("granted %+v", granted)
	}
	if granted.CreatedBy == nil || granted.CreatedBy.Name != "Ada Lovelace" || len(granted.Permissions) != 1 {
		t.Fatalf("granted %+v", granted)
	}
	// The holder is named, never addressed: a grant says nothing about email.
	body, err := json.Marshal(granted)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "@") {
		t.Fatalf("the grant carries an address: %s", body)
	}

	var project ProjectResponse
	res = s.call(http.MethodPost, "/api/v1/projects", member, map[string]any{"name": "Theirs"}, &project)
	if res.StatusCode != http.StatusCreated || project.Roles[0] != "admin" {
		t.Fatalf("create: %d %+v", res.StatusCode, project)
	}
	// Their own answer to "may I" says so too, and an identity's never does.
	var me MeResponse
	s.call(http.MethodGet, "/api/v1/auth/me", member, nil, &me)
	if !me.CanCreateProjects {
		t.Fatalf("me %+v", me)
	}
	var user AdminUserResponse
	s.call(http.MethodGet, "/api/v1/users/"+id, admin, nil, &user)
	if !user.CanCreateProjects || user.InstanceRole != "member" {
		t.Fatalf("user %+v", user)
	}

	res = s.call(http.MethodDelete, "/api/v1/instance/privileges/"+granted.ID, admin, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke: %d", res.StatusCode)
	}
	res = s.call(http.MethodPost, "/api/v1/projects", member, map[string]any{"name": "Again"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	s.call(http.MethodGet, "/api/v1/auth/me", member, nil, &me)
	if me.CanCreateProjects {
		t.Fatalf("me after the revocation %+v", me)
	}
	res = s.call(http.MethodDelete, "/api/v1/instance/privileges/"+granted.ID, admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "instance_privilege_not_found")
	res = s.call(http.MethodDelete, "/api/v1/instance/privileges/not-a-uuid", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "instance_privilege_not_found")
}

// The listing, its filters and its paging.
func TestListInstancePrivilegesOverHTTP(t *testing.T) {
	s := newDBServer(t)
	adminSession := s.setup()
	admin := adminSession.Token
	id, _ := s.member(admin)

	first := s.grant(admin, id, nil)
	second := s.grant(admin, adminSession.User.ID, map[string]any{"temporaryRange": "7d"})
	if !second.IsTemporary || second.TemporaryMode != "relative" || second.TemporaryRange != "7d" ||
		second.TemporaryAccessStartTime == nil || second.TemporaryAccessEndTime == nil || second.Expired {
		t.Fatalf("temporary %+v", second)
	}

	var list InstancePrivilegeListResponse
	res := s.call(http.MethodGet, "/api/v1/instance/privileges", admin, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Privileges) != 2 || list.NextCursor != nil {
		t.Fatalf("listing: %d %+v", res.StatusCode, list)
	}
	s.call(http.MethodGet, "/api/v1/instance/privileges?type=user&subjectId="+id, admin, nil, &list)
	if len(list.Privileges) != 1 || list.Privileges[0].ID != first.ID {
		t.Fatalf("by subject %+v", list)
	}
	// Nothing else can hold one yet, and a holder nobody is holds nothing.
	s.call(http.MethodGet, "/api/v1/instance/privileges?type=group", admin, nil, &list)
	if len(list.Privileges) != 0 {
		t.Fatalf("groups %+v", list)
	}
	s.call(http.MethodGet, "/api/v1/instance/privileges?subjectId=nobody", admin, nil, &list)
	if len(list.Privileges) != 0 {
		t.Fatalf("a subject id that is not one %+v", list)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/instance/privileges?type=identity", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "field_not_supported")

	// It pages like every other listing.
	s.call(http.MethodGet, "/api/v1/instance/privileges?limit=1", admin, nil, &list)
	if len(list.Privileges) != 1 || list.Privileges[0].ID != first.ID || list.NextCursor == nil {
		t.Fatalf("first page %+v", list)
	}
	s.call(http.MethodGet, "/api/v1/instance/privileges?limit=1&cursor="+*list.NextCursor, admin, nil, &list)
	if len(list.Privileges) != 1 || list.Privileges[0].ID != second.ID {
		t.Fatalf("second page %+v", list)
	}
	res = s.call(http.MethodGet, "/api/v1/instance/privileges?limit=0", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "limit_invalid")

	// An empty listing is a list, not null.
	var raw map[string]json.RawMessage
	s.call(http.MethodGet, "/api/v1/instance/privileges?type=group", admin, nil, &raw)
	if string(raw["privileges"]) != "[]" || string(raw["nextCursor"]) != "null" {
		t.Fatalf("empty listing %s %s", raw["privileges"], raw["nextCursor"])
	}
}

// What a grant may say and who may ask for one.
func TestInstancePrivilegeValidationOverHTTP(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup().Token
	id, member := s.member(admin)
	subject := map[string]any{"type": "user", "id": id}

	for _, tc := range []struct {
		name   string
		body   map[string]any
		status int
		code   string
		reason string
	}{
		{"another subject", map[string]any{"subject": subject,
			"permissions": []map[string]any{{"subject": "member", "action": []string{"create"}}}},
			http.StatusBadRequest, "permissions_invalid", "not_grantable"},
		{"another action", map[string]any{"subject": subject,
			"permissions": []map[string]any{{"subject": "project", "action": []string{"delete"}}}},
			http.StatusBadRequest, "permissions_invalid", "not_grantable"},
		{"a forbid rule", map[string]any{"subject": subject,
			"permissions": []map[string]any{{"subject": "project", "action": []string{"create"}, "inverted": true}}},
			http.StatusBadRequest, "permissions_invalid", "inverted_invalid"},
		{"a condition", map[string]any{"subject": subject,
			"permissions": []map[string]any{{"subject": "project", "action": []string{"create"}, "conditions": map[string]any{"environment": "dev"}}}},
			http.StatusBadRequest, "permissions_invalid", "unknown_condition"},
		{"no permissions at all", map[string]any{"subject": subject},
			http.StatusBadRequest, "permissions_invalid", "not_grantable"},
		{"a range that is not one", map[string]any{"subject": subject, "permissions": createProjects, "temporaryRange": "soon"},
			http.StatusBadRequest, "temporary_range_invalid", ""},
		{"nobody", map[string]any{"subject": map[string]any{"type": "user", "id": "3f2504e0-4f89-11d3-9a0c-0305e82c3301"},
			"permissions": createProjects}, http.StatusNotFound, "user_not_found", ""},
		{"a group", map[string]any{"subject": map[string]any{"type": "group", "id": id}, "permissions": createProjects},
			http.StatusBadRequest, "field_not_supported", ""},
	} {
		var bad httpx.ErrorResponse
		res := s.call(http.MethodPost, "/api/v1/instance/privileges", admin, tc.body, &bad)
		if res.StatusCode != tc.status || bad.Error.Code != tc.code {
			t.Errorf("%s: status %d code %q, want %d %q", tc.name, res.StatusCode, bad.Error.Code, tc.status, tc.code)
			continue
		}
		if tc.reason != "" && bad.Error.Params["reason"] != tc.reason {
			t.Errorf("%s: params %+v, want reason %q", tc.name, bad.Error.Params, tc.reason)
		}
	}

	// A member may not grant, list or revoke anything.
	granted := s.grant(admin, id, nil)
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/instance/privileges", nil},
		{http.MethodPost, "/api/v1/instance/privileges", map[string]any{"subject": subject, "permissions": createProjects}},
		{http.MethodDelete, "/api/v1/instance/privileges/" + granted.ID, nil},
	} {
		var bad httpx.ErrorResponse
		res := s.call(tc.method, tc.path, member, tc.body, &bad)
		if res.StatusCode != http.StatusForbidden || bad.Error.Code != "permission_denied" {
			t.Errorf("%s %s: status %d code %q", tc.method, tc.path, res.StatusCode, bad.Error.Code)
		}
	}
	// Holding the permission to create projects is not holding the permission
	// to hand it out.
	var bad httpx.ErrorResponse
	res := s.call(http.MethodGet, "/api/v1/instance/privileges", member, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
}

// An identity gets nowhere near these routes, and never creates a project.
func TestInstancePrivilegesAreUserOnly(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup().Token
	token := s.identityToken(admin)

	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/instance/privileges", nil},
		{http.MethodPost, "/api/v1/instance/privileges", map[string]any{
			"subject": map[string]any{"type": "user", "id": "3f2504e0-4f89-11d3-9a0c-0305e82c3301"}, "permissions": createProjects}},
		{http.MethodDelete, "/api/v1/instance/privileges/3f2504e0-4f89-11d3-9a0c-0305e82c3301", nil},
		{http.MethodPost, "/api/v1/projects", map[string]any{"name": "Theirs"}},
	} {
		var bad httpx.ErrorResponse
		res := s.call(tc.method, tc.path, token, tc.body, &bad)
		if res.StatusCode != http.StatusForbidden || bad.Error.Code != "user_session_required" {
			t.Errorf("%s %s: status %d code %q", tc.method, tc.path, res.StatusCode, bad.Error.Code)
		}
	}
	var me MeResponse
	if res := s.call(http.MethodGet, "/api/v1/auth/me", token, nil, &me); res.StatusCode != http.StatusOK {
		t.Fatalf("me: %d", res.StatusCode)
	}
	if me.CanCreateProjects {
		t.Fatal("an identity may create projects")
	}
}

// Deleting (anonymising) a person takes their grants with them.
func TestDeletingAUserRemovesTheirPrivileges(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup().Token
	id, _ := s.member(admin)
	s.grant(admin, id, nil)

	res := s.call(http.MethodDelete, "/api/v1/users/"+id+"?confirm=dana@example.com", admin, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	var list InstancePrivilegeListResponse
	s.call(http.MethodGet, "/api/v1/instance/privileges", admin, nil, &list)
	if len(list.Privileges) != 0 {
		t.Fatalf("grants of a deleted person %+v", list)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodPost, "/api/v1/instance/privileges", admin,
		map[string]any{"subject": map[string]any{"type": "user", "id": id}, "permissions": createProjects}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "user_not_found")
}

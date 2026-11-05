package server

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// group makes a group and returns it.
func (s *dbServer) group(token string, body map[string]any) api.GroupResponse {
	s.t.Helper()
	var g api.GroupResponse
	res := s.call(http.MethodPost, "/api/v1/groups", token, body, &g)
	if res.StatusCode != http.StatusCreated {
		s.t.Fatalf("create group %v: %d", body, res.StatusCode)
	}
	return g
}

// addToGroup puts a principal in a group and returns the member row the
// route answered with.
func (s *dbServer) addToGroup(token, groupID, kind, subjectID string) api.GroupMemberResponse {
	s.t.Helper()
	var m api.GroupMemberResponse
	res := s.call(http.MethodPost, "/api/v1/groups/"+groupID+"/members", token,
		map[string]any{"subject": map[string]any{"type": kind, "id": subjectID}}, &m)
	if res.StatusCode != http.StatusCreated {
		s.t.Fatalf("add %s %s to %s: %d", kind, subjectID, groupID, res.StatusCode)
	}
	return m
}

// Adding somebody to a group gives them what it reaches on their next
// request, and taking them out takes it away, with nothing having run in
// between: resolution is a query per request and is cached nowhere.
func TestAGroupGivesAndTakesAwayItsProjectsAtOnce(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	var bad httpx.ErrorResponse

	platform := s.group(admin, map[string]any{"name": "Platform"})
	if platform.Slug != "platform" || platform.Source != "local" || platform.MemberCount != 0 {
		t.Fatalf("created: %+v", platform)
	}
	membership := s.addMemberOfKind(admin, "homelab", "group", platform.ID, "viewer")
	if membership.Group == nil || membership.Group.Slug != "platform" || membership.Subject.Type != "group" {
		t.Fatalf("the group's membership: %+v", membership)
	}

	// Not in it, she is a stranger to the project: it does not exist for her.
	res := s.call(http.MethodGet, homelab, dana, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")

	// The route answers the member it created, which is what a client shows.
	member := s.addToGroup(admin, platform.ID, "user", danaID)
	if member.User == nil || member.User.ID != danaID || member.Subject.Type != "user" {
		t.Fatalf("the created member: %+v", member)
	}

	// On her next request the project is hers, with the roles the group holds
	// and the group named as where they came from.
	var p api.ProjectResponse
	if res := s.call(http.MethodGet, homelab, dana, nil, &p); res.StatusCode != http.StatusOK {
		t.Fatalf("after joining: %d", res.StatusCode)
	}
	if !slices.Equal(p.Roles, []string{"viewer"}) || !slices.Equal(p.ViaGroups, []string{"platform"}) {
		t.Fatalf("what she holds: %+v", p)
	}
	var list api.ProjectListResponse
	if res := s.call(http.MethodGet, "/api/v1/projects", dana, nil, &list); res.StatusCode != http.StatusOK || len(list.Projects) != 1 {
		t.Fatalf("her projects: %d %+v", res.StatusCode, list)
	}
	if !slices.Equal(list.Projects[0].ViaGroups, []string{"platform"}) {
		t.Fatalf("viaGroups in the listing: %+v", list.Projects[0])
	}
	var account api.AccountResponse
	if res := s.call(http.MethodGet, "/api/v1/account", dana, nil, &account); res.StatusCode != http.StatusOK {
		t.Fatalf("account: %d", res.StatusCode)
	}
	if len(account.Groups) != 1 || account.Groups[0].Slug != "platform" {
		t.Fatalf("the groups on her account: %+v", account.Groups)
	}
	if len(account.Projects) != 1 || !slices.Equal(account.Projects[0].ViaGroups, []string{"platform"}) ||
		account.Projects[0].Color != list.Projects[0].Color {
		t.Fatalf("the projects on her account: %+v", account.Projects)
	}
	// And a viewer reads and writes nothing, exactly as a direct one does.
	res = s.call(http.MethodPut, dev+"/secrets/TZ", dana, map[string]any{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")

	// GET /groups/{id} says where the group reaches, so an administrator can
	// see what being in it is worth.
	var detail api.GroupDetailResponse
	if res := s.call(http.MethodGet, "/api/v1/groups/"+platform.ID, admin, nil, &detail); res.StatusCode != http.StatusOK {
		t.Fatalf("group detail: %d", res.StatusCode)
	}
	if detail.MemberCount != 1 || len(detail.Projects) != 1 || detail.Projects[0].Slug != "homelab" ||
		detail.Projects[0].Inherited || detail.Projects[0].Organization != nil {
		t.Fatalf("what the group reaches: %+v", detail)
	}
	if len(detail.Projects[0].Roles) != 1 || detail.Projects[0].Roles[0].Role != "viewer" {
		t.Fatalf("the roles it carries: %+v", detail.Projects[0].Roles)
	}

	// Taking her out takes the project away on the next call.
	if res := s.call(http.MethodDelete, "/api/v1/groups/"+platform.ID+"/members/"+member.ID, admin, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("remove: %d", res.StatusCode)
	}
	res = s.call(http.MethodGet, homelab, dana, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	res = s.call(http.MethodDelete, "/api/v1/groups/"+platform.ID+"/members/"+member.ID, admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "group_member_not_found")
}

// A project administrator may attach a group and detach it, because that is
// their project's business; who is in the group is the instance's, so they
// are refused that whatever they hold in the project.
func TestAProjectAdminUsesAGroupAndCannotChangeIt(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	s.addMember(admin, "homelab", danaID, "admin")
	samID, _ := s.invited(admin, "sam@example.com", "Sam", "Okonkwo")
	platform := s.group(admin, map[string]any{"name": "Platform"})
	var bad httpx.ErrorResponse

	// Attaching and detaching: hers to do.
	var m api.MembershipResponse
	res := s.call(http.MethodPost, homelab+"/memberships", dana, map[string]any{
		"subject": map[string]any{"type": "group", "id": platform.ID},
		"roles":   []map[string]any{{"role": "viewer"}},
	}, &m)
	if res.StatusCode != http.StatusCreated || m.Group == nil {
		t.Fatalf("attach: %d %+v", res.StatusCode, m)
	}
	var listed api.MembershipListResponse
	if res := s.call(http.MethodGet, homelab+"/memberships?type=group", dana, nil, &listed); res.StatusCode != http.StatusOK || len(listed.Memberships) != 1 {
		t.Fatalf("the group memberships: %d %+v", res.StatusCode, listed)
	}

	// Who is in it: not hers, however much she administers the project.
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/groups"},
		{http.MethodPost, "/api/v1/groups"},
		{http.MethodGet, "/api/v1/groups/" + platform.ID},
		{http.MethodPatch, "/api/v1/groups/" + platform.ID},
		{http.MethodDelete, "/api/v1/groups/" + platform.ID},
		{http.MethodGet, "/api/v1/groups/" + platform.ID + "/members"},
		{http.MethodPost, "/api/v1/groups/" + platform.ID + "/members"},
		{http.MethodDelete, "/api/v1/groups/" + platform.ID + "/members/" + uuid.New().String()},
	} {
		body := map[string]any{"name": "Theirs", "subject": map[string]any{"type": "user", "id": samID}}
		res := s.call(tc.method, tc.path, dana, body, &bad)
		errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
		if bad.Error.Params["subject"] != "groups" {
			t.Errorf("%s %s: params %+v, want subject groups", tc.method, tc.path, bad.Error.Params)
		}
	}

	if res := s.call(http.MethodDelete, homelab+"/memberships/"+m.ID, dana, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("detach: %d", res.StatusCode)
	}
}

// Somebody in a project directly and through two groups holds all three sets
// of roles, and a membership listing says which came from where.
func TestRulesAreTheUnionOfDirectAndGroupMemberships(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	platform := s.group(admin, map[string]any{"name": "Platform"})
	oncall := s.group(admin, map[string]any{"name": "On call", "slug": "oncall"})

	s.addMemberOfKind(admin, "homelab", "group", platform.ID, "viewer")
	s.addMemberOfKind(admin, "homelab", "group", oncall.ID, "member")
	own := s.addMember(admin, "homelab", danaID, "no-access")
	s.addToGroup(admin, platform.ID, "user", danaID)
	s.addToGroup(admin, oncall.ID, "user", danaID)

	var perms api.PermissionsResponse
	if res := s.call(http.MethodGet, homelab+"/permissions", dana, nil, &perms); res.StatusCode != http.StatusOK {
		t.Fatalf("permissions: %d", res.StatusCode)
	}
	roles := slices.Clone(perms.Roles)
	slices.Sort(roles)
	if !slices.Equal(roles, []string{"member", "no-access", "viewer"}) {
		t.Fatalf("the union: %v", roles)
	}
	// The Developer role the on-call group brings is what lets her write; her
	// own membership brings nothing, and takes nothing away.
	if res := s.call(http.MethodPut, dev+"/secrets/TZ", dana, map[string]any{"value": "x"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("writing with the union: %d", res.StatusCode)
	}

	// Her own row says what she holds and where the rest comes from.
	var one api.MembershipResponse
	if res := s.call(http.MethodGet, homelab+"/memberships/"+own.ID, admin, nil, &one); res.StatusCode != http.StatusOK {
		t.Fatalf("her membership: %d", res.StatusCode)
	}
	if len(one.ViaGroups) != 2 || one.ViaGroups[0].Slug != "oncall" || one.ViaGroups[1].Slug != "platform" {
		t.Fatalf("viaGroups: %+v", one.ViaGroups)
	}
	if !slices.Equal(one.ViaGroups[1].Roles, []string{"viewer"}) {
		t.Fatalf("what platform brings: %+v", one.ViaGroups[1])
	}
	// A group's own row carries no viaGroups: a group reaches a project
	// directly or not at all.
	var all api.MembershipListResponse
	if res := s.call(http.MethodGet, homelab+"/memberships", admin, nil, &all); res.StatusCode != http.StatusOK {
		t.Fatalf("listing: %d", res.StatusCode)
	}
	for _, m := range all.Memberships {
		if m.Group != nil && len(m.ViaGroups) != 0 {
			t.Errorf("a group's row has viaGroups: %+v", m)
		}
		if m.Group != nil && m.Group.MemberCount != 1 {
			t.Errorf("the group's member count: %+v", m.Group)
		}
	}
}

// Creating projects can be granted to a group, which reaches its user members
// and nobody else, and stops the moment they leave it or it is revoked.
func TestAGrantToAGroupReachesItsPeople(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	danaID, dana := s.member(admin)
	platform := s.group(admin, map[string]any{"name": "Platform"})
	var bad httpx.ErrorResponse

	res := s.call(http.MethodPost, "/api/v1/projects", dana, map[string]any{"name": "hers"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")

	var grant api.InstancePrivilegeResponse
	res = s.call(http.MethodPost, "/api/v1/instance/privileges", admin, map[string]any{
		"subject": map[string]any{"type": "group", "id": platform.ID}, "permissions": createProjects,
	}, &grant)
	if res.StatusCode != http.StatusCreated || grant.Group == nil || grant.Subject.Type != "group" {
		t.Fatalf("grant: %d %+v", res.StatusCode, grant)
	}
	if grant.User != nil || grant.Group.MemberCount != 0 {
		t.Fatalf("the grant's holder: %+v", grant.Group)
	}
	// Nobody is in it yet, so nothing changed for anybody.
	res = s.call(http.MethodPost, "/api/v1/projects", dana, map[string]any{"name": "hers"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")

	member := s.addToGroup(admin, platform.ID, "user", danaID)
	if res := s.call(http.MethodPost, "/api/v1/projects", dana, map[string]any{"name": "hers"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("with the grant: %d", res.StatusCode)
	}
	var me api.MeResponse
	if res := s.call(http.MethodGet, "/api/v1/auth/me", dana, nil, &me); res.StatusCode != http.StatusOK || !me.CanCreateProjects {
		t.Fatalf("canCreateProjects: %d %+v", res.StatusCode, me)
	}
	// The group's own shape says so too, so no client evaluates the document.
	var named api.GroupResponse
	if res := s.call(http.MethodGet, "/api/v1/groups/"+platform.ID, admin, nil, &named); res.StatusCode != http.StatusOK || !named.CanCreateProjects {
		t.Fatalf("the group's answer: %d %+v", res.StatusCode, named)
	}
	// A listing narrowed to groups finds it; one narrowed to users does not.
	var grants api.InstancePrivilegeListResponse
	if res := s.call(http.MethodGet, "/api/v1/instance/privileges?type=group", admin, nil, &grants); res.StatusCode != http.StatusOK || len(grants.Privileges) != 1 {
		t.Fatalf("group grants: %d %+v", res.StatusCode, grants)
	}
	grants = api.InstancePrivilegeListResponse{}
	if res := s.call(http.MethodGet, "/api/v1/instance/privileges?type=user", admin, nil, &grants); res.StatusCode != http.StatusOK || len(grants.Privileges) != 0 {
		t.Fatalf("user grants: %d %+v", res.StatusCode, grants)
	}

	// Leaving the group takes it away on the next request.
	if res := s.call(http.MethodDelete, "/api/v1/groups/"+platform.ID+"/members/"+member.ID, admin, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("remove: %d", res.StatusCode)
	}
	res = s.call(http.MethodPost, "/api/v1/projects", dana, map[string]any{"name": "again"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")

	// And so does revoking, for somebody who is still in it.
	s.addToGroup(admin, platform.ID, "user", danaID)
	if res := s.call(http.MethodPost, "/api/v1/projects", dana, map[string]any{"name": "again"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("back in the group: %d", res.StatusCode)
	}
	if res := s.call(http.MethodDelete, "/api/v1/instance/privileges/"+grant.ID, admin, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke: %d", res.StatusCode)
	}
	res = s.call(http.MethodPost, "/api/v1/projects", dana, map[string]any{"name": "once more"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
}

// The group routes over HTTP: what each one answers, and the refusals.
func TestGroupRoutes(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	danaID, _ := s.member(admin)
	var bad httpx.ErrorResponse

	platform := s.group(admin, map[string]any{"name": "Platform team", "description": "the rack"})
	if platform.Slug != "platform-team" || platform.InstanceRole != nil || platform.CanCreateProjects {
		t.Fatalf("created: %+v", platform)
	}
	res := s.call(http.MethodPost, "/api/v1/groups", admin, map[string]any{"name": "Other", "slug": "platform-team"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "group_slug_taken")
	res = s.call(http.MethodPost, "/api/v1/groups", admin, map[string]any{"name": "Bad", "slug": "Not A Slug"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "slug_invalid")
	res = s.call(http.MethodPost, "/api/v1/groups", admin, map[string]any{"name": ""}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "name_empty")
	res = s.call(http.MethodPost, "/api/v1/groups", admin, map[string]any{"name": "Ops", "instanceRole": "superuser"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "role_not_found")

	// An id that is not a UUID is a group that is not there, as it is on
	// every other route that takes one.
	for _, path := range []string{"/api/v1/groups/not-a-uuid", "/api/v1/groups/" + uuid.New().String()} {
		res := s.call(http.MethodGet, path, admin, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "group_not_found")
	}

	// A patch naming nothing changes nothing; one naming an instance role
	// gives it, and one naming none takes it away.
	res = s.call(http.MethodPatch, "/api/v1/groups/"+platform.ID, admin, map[string]any{}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")
	var patched api.GroupResponse
	res = s.call(http.MethodPatch, "/api/v1/groups/"+platform.ID, admin,
		map[string]any{"slug": "platform", "instanceRole": "admin"}, &patched)
	if res.StatusCode != http.StatusOK || patched.Slug != "platform" || patched.InstanceRole == nil ||
		*patched.InstanceRole != "admin" || !patched.CanCreateProjects {
		t.Fatalf("patched: %d %+v", res.StatusCode, patched)
	}
	patched = api.GroupResponse{}
	res = s.call(http.MethodPatch, "/api/v1/groups/"+platform.ID, admin, map[string]any{"instanceRole": ""}, &patched)
	if res.StatusCode != http.StatusOK || patched.InstanceRole != nil || patched.CanCreateProjects {
		t.Fatalf("role cleared: %d %+v", res.StatusCode, patched)
	}

	// Members: a person, a machine identity, and never another group.
	identityID, _ := s.identity(admin)
	s.addToGroup(admin, platform.ID, "user", danaID)
	s.addToGroup(admin, platform.ID, "identity", identityID)
	res = s.call(http.MethodPost, "/api/v1/groups/"+platform.ID+"/members", admin,
		map[string]any{"subject": map[string]any{"type": "group", "id": platform.ID}}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "field_not_supported")
	if bad.Error.Params["field"] != "subject" {
		t.Fatalf("field: %+v", bad.Error.Params)
	}
	res = s.call(http.MethodPost, "/api/v1/groups/"+platform.ID+"/members", admin,
		map[string]any{"subject": map[string]any{"type": "user", "id": danaID}}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "group_member_exists")

	var members api.GroupMemberListResponse
	if res := s.call(http.MethodGet, "/api/v1/groups/"+platform.ID+"/members", admin, nil, &members); res.StatusCode != http.StatusOK || len(members.Members) != 2 {
		t.Fatalf("members: %d %+v", res.StatusCode, members)
	}
	var list api.GroupListResponse
	if res := s.call(http.MethodGet, "/api/v1/groups", admin, nil, &list); res.StatusCode != http.StatusOK || len(list.Groups) != 1 {
		t.Fatalf("listing: %d %+v", res.StatusCode, list)
	}
	if list.Groups[0].MemberCount != 2 || list.NextCursor != nil {
		t.Fatalf("the listed group: %+v", list.Groups[0])
	}
	// A person's record names the groups they are in.
	var person api.AdminUserResponse
	if res := s.call(http.MethodGet, "/api/v1/users/"+danaID, admin, nil, &person); res.StatusCode != http.StatusOK {
		t.Fatalf("user: %d", res.StatusCode)
	}
	if len(person.Groups) != 1 || person.Groups[0].Slug != "platform" {
		t.Fatalf("their groups: %+v", person.Groups)
	}

	// Deleting the group takes its members with it.
	if res := s.call(http.MethodDelete, "/api/v1/groups/"+platform.ID, admin, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	res = s.call(http.MethodDelete, "/api/v1/groups/"+platform.ID, admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "group_not_found")
	person = api.AdminUserResponse{}
	if res := s.call(http.MethodGet, "/api/v1/users/"+danaID, admin, nil, &person); res.StatusCode != http.StatusOK || len(person.Groups) != 0 {
		t.Fatalf("after the delete: %d %+v", res.StatusCode, person.Groups)
	}
}

// An invitation can carry the groups to put somebody in, so a person arrives
// with their team's access already.
func TestInviteIntoAGroupOverHTTP(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	platform := s.group(admin, map[string]any{"name": "Platform"})
	s.addMemberOfKind(admin, "homelab", "group", platform.ID, "viewer")

	inv := s.invite(admin, map[string]any{"email": "dana@example.com", "groups": []string{platform.ID}})
	if len(inv.User.Groups) != 1 || inv.User.Groups[0].Slug != "platform" {
		t.Fatalf("invited into: %+v", inv.User.Groups)
	}
	var sess api.SessionResponse
	res := s.call(http.MethodPost, "/api/v1/invitations/"+tokenFrom(inv.Link)+":accept", "",
		map[string]any{"firstName": "Dana", "lastName": "Okafor", "password": memberPassword}, &sess)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("accept: %d", res.StatusCode)
	}
	// The access was there before they ever signed in.
	var list api.ProjectListResponse
	if res := s.call(http.MethodGet, "/api/v1/projects", sess.Token, nil, &list); res.StatusCode != http.StatusOK || len(list.Projects) != 1 {
		t.Fatalf("their projects: %d %+v", res.StatusCode, list)
	}
}

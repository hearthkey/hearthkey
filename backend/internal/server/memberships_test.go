package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// homelab is the project these tests work in, and dev one of its
// environments (the constant above, shared with the secret tests).
const homelab = "/api/v1/projects/homelab"

// A viewer reads and changes nothing; a Developer writes secrets and cannot
// change who has access; somebody with no membership is told the project does
// not exist, whatever they ask for.
func TestWhatEachBuiltInRoleMayDo(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	if res := s.call(http.MethodPut, dev+"/secrets/jellyfin/DB_PASSWORD", admin, write("hunter2"), nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("seed: %d", res.StatusCode)
	}
	danaID, dana := s.member(admin)
	var bad httpx.ErrorResponse

	// Not a member: every project route is project_not_found, so a slug
	// cannot be probed.
	for _, path := range []string{homelab, homelab + "/environments", homelab + "/permissions",
		homelab + "/memberships", dev + "/secrets", homelabFolders} {
		res := s.call(http.MethodGet, path, dana, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	}

	// A viewer lists and reads.
	membership := s.addMember(admin, "homelab", danaID, "viewer")
	var list api.SecretListResponse
	if res := s.call(http.MethodGet, dev+"/secrets?recursive=true", dana, nil, &list); res.StatusCode != http.StatusOK || len(list.Secrets) != 1 {
		t.Fatalf("viewer list: %d %+v", res.StatusCode, list)
	}
	var val api.SecretValueResponse
	if res := s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", dana, nil, &val); res.StatusCode != http.StatusOK || plain(val) != "hunter2" {
		t.Fatalf("viewer get: %d %+v", res.StatusCode, val)
	}
	if res := s.call(http.MethodGet, homelabFolders, dana, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("viewer folders: %d", res.StatusCode)
	}
	// And changes nothing, in the project or in it.
	for _, tc := range []struct{ method, path string }{
		{http.MethodPut, dev + "/secrets/jellyfin/NEW"},
		{http.MethodDelete, dev + "/secrets/jellyfin/DB_PASSWORD"},
		{http.MethodPost, homelabFolders},
		{http.MethodPatch, homelab},
		{http.MethodDelete, homelab + "?confirm=homelab"},
		{http.MethodPost, homelab + "/environments"},
	} {
		body := map[string]any{"value": "x", "name": "x", "path": "/"}
		res := s.call(tc.method, tc.path, dana, body, &bad)
		errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	}

	// A Developer writes secrets and folders.
	if res := s.call(http.MethodPatch, homelab+"/memberships/"+membership.ID, admin,
		map[string]any{"roles": []map[string]any{{"role": "member"}}}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("promote to Developer: %d", res.StatusCode)
	}
	if res := s.call(http.MethodPut, dev+"/secrets/jellyfin/NEW", dana, map[string]any{"value": "x"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("developer write: %d", res.StatusCode)
	}
	if res := s.call(http.MethodPost, homelabFolders, dana, map[string]any{"path": "/", "name": "media"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("developer folder: %d", res.StatusCode)
	}
	// And cannot change who has access, nor the project itself.
	res := s.call(http.MethodPost, homelab+"/memberships", dana,
		map[string]any{"subject": map[string]any{"type": "user", "id": danaID}, "roles": []map[string]any{{"role": "admin"}}}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	if bad.Error.Params["subject"] != "member" || bad.Error.Params["action"] != "create" {
		t.Fatalf("refusal params: %v", bad.Error.Params)
	}
	res = s.call(http.MethodPatch, homelab+"/memberships/"+membership.ID, dana,
		map[string]any{"roles": []map[string]any{{"role": "admin"}}}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	if bad.Error.Params["action"] != "grant-privileges" {
		t.Fatalf("a Developer granted a role: %v", bad.Error.Params)
	}
	// A Developer may still see who is in the project: member: read is part
	// of the role.
	var members api.MembershipListResponse
	if res := s.call(http.MethodGet, homelab+"/memberships", dana, nil, &members); res.StatusCode != http.StatusOK || len(members.Memberships) != 2 {
		t.Fatalf("developer membership list: %d %+v", res.StatusCode, members)
	}

	// Removing the membership takes effect on the next request; nothing is
	// cached between them.
	if res := s.call(http.MethodDelete, homelab+"/memberships/"+membership.ID, admin, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("remove: %d", res.StatusCode)
	}
	res = s.call(http.MethodGet, dev+"/secrets", dana, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
}

// Every route under /projects/{project} answers a caller who is not a member
// with project_not_found: each one resolves the memberships before it does
// anything, so none can be reached by knowing a slug. The route table is
// walked rather than listed, so a route added later is covered too.
func TestEveryProjectRouteResolvesMembershipFirst(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	_, stranger := s.member(admin)

	fill := strings.NewReplacer(
		"{project}", "homelab",
		"{env}", "dev",
		"{id}", uuid.New().String(),
		"*", "jellyfin/DB_PASSWORD",
	)
	type endpoint struct{ method, route string }
	var walked []endpoint
	err := chi.Walk(s.handler(), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.Contains(route, "/projects/{project}") {
			walked = append(walked, endpoint{method, route})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(walked) < 20 {
		t.Fatalf("the walk found only %d project routes", len(walked))
	}
	for _, e := range walked {
		var bad httpx.ErrorResponse
		// Every body a project route takes is a JSON object; what is in it
		// never gets as far as mattering here.
		res := s.call(e.method, fill.Replace(e.route), stranger, map[string]any{}, &bad)
		if res.StatusCode != http.StatusNotFound || bad.Error.Code != "project_not_found" {
			t.Errorf("%s %s: %d %q, want 404 project_not_found", e.method, e.route, res.StatusCode, bad.Error.Code)
		}
	}
}

// A project keeps one administrator: the last one cannot be removed,
// demoted or walked out of.
func TestTheLastAdministratorStays(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	var bad httpx.ErrorResponse

	var mine api.MembershipListResponse
	s.call(http.MethodGet, homelab+"/memberships?type=user", admin, nil, &mine)
	if len(mine.Memberships) != 1 || len(mine.Memberships[0].Roles) != 1 || mine.Memberships[0].Roles[0].Role != "admin" {
		t.Fatalf("the creator's membership: %+v", mine)
	}
	id := mine.Memberships[0].ID

	res := s.call(http.MethodDelete, homelab+"/memberships/"+id, admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "last_admin")
	res = s.call(http.MethodPatch, homelab+"/memberships/"+id, admin,
		map[string]any{"roles": []map[string]any{{"role": "member"}}}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "last_admin")
	res = s.call(http.MethodPost, homelab+":leave", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "last_admin")

	// A second administrator has to be somebody who can sign in: an invited
	// account is not one to leave the project to.
	s.addMember(admin, "homelab", danaID, "admin")
	res = s.call(http.MethodPost, homelab+":leave", admin, nil, &bad)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("leave with a second administrator: %d %q", res.StatusCode, bad.Error.Code)
	}
	// Having left, the project is gone from the listing and from every route.
	var mineNow api.ProjectListResponse
	s.call(http.MethodGet, "/api/v1/projects", admin, nil, &mineNow)
	if len(mineNow.Projects) != 0 {
		t.Fatalf("left project still listed: %+v", mineNow)
	}
	res = s.call(http.MethodGet, homelab, admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	// And the one who stayed still administers it.
	if res := s.call(http.MethodGet, homelab, dana, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("the remaining administrator: %d", res.StatusCode)
	}
}

// An instance administrator sees that a project exists and cannot read it
// until they join, which is recorded and visible to its other members.
func TestAnInstanceAdministratorJoinsRatherThanReads(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	danaID, dana := s.member(admin)
	// Dana holds the instance privilege to make a project, and makes one.
	if res := s.call(http.MethodPatch, "/api/v1/users/"+danaID, admin, map[string]any{"instanceRole": "admin"}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("promote: %d", res.StatusCode)
	}
	s.project(dana, "homelab")
	if res := s.call(http.MethodPut, dev+"/secrets/jellyfin/DB_PASSWORD", dana, write("hunter2"), nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("seed: %d", res.StatusCode)
	}

	// The other administrator is not a member, so the project is not theirs
	// to read, however much of the instance they administer.
	var bad httpx.ErrorResponse
	res := s.call(http.MethodGet, dev+"/secrets", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	// They can see it exists, which is what ?all=true is for.
	var all api.ProjectListResponse
	s.call(http.MethodGet, "/api/v1/projects?all=true", admin, nil, &all)
	if len(all.Projects) != 1 || all.Projects[0].IsMember || len(all.Projects[0].Roles) != 0 {
		t.Fatalf("?all=true: %+v", all)
	}
	var mine api.ProjectListResponse
	s.call(http.MethodGet, "/api/v1/projects", admin, nil, &mine)
	if len(mine.Projects) != 0 {
		t.Fatalf("their own projects: %+v", mine)
	}

	if res := s.call(http.MethodPost, homelab+":join", admin, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("join: %d", res.StatusCode)
	}
	if res := s.call(http.MethodGet, dev+"/secrets", admin, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("read after joining: %d", res.StatusCode)
	}
	if !strings.Contains(s.logs.String(), "action=project.joined_by_admin") {
		t.Errorf("the join was not audited: %s", s.logs.String())
	}
	// The membership is an ordinary one, and the project's own members see it.
	var members api.MembershipListResponse
	s.call(http.MethodGet, homelab+"/memberships?type=user", dana, nil, &members)
	if len(members.Memberships) != 2 {
		t.Fatalf("memberships after the join: %+v", members)
	}
	// Joining twice is a conflict rather than a second membership.
	res = s.call(http.MethodPost, homelab+":join", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "membership_exists")
	// A member who does not administer the instance cannot join anything.
	_, erik := s.invited(admin, "erik@example.com", "Erik", "Steinke")
	res = s.call(http.MethodPost, homelab+":join", erik, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
}

// The membership routes: who is in a project, what they hold, and what the
// bodies this server cannot act on yet answer.
func TestMembershipRoutes(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	identityID, _ := s.identity(admin)
	var bad httpx.ErrorResponse

	m := s.addMember(admin, "homelab", danaID, "viewer")
	if m.Subject.Type != "user" || m.User == nil || m.User.Name != "Dana Okafor" ||
		m.User.Email != "dana@example.com" || m.Identity != nil || m.Group != nil {
		t.Fatalf("membership shape: %+v", m)
	}
	if len(m.Roles) != 1 || m.Roles[0].Role != "viewer" || m.Roles[0].IsTemporary || m.Roles[0].Expired ||
		m.Roles[0].CustomRoleID != nil || m.PrivilegeCount != 0 || len(m.ViaGroups) != 0 {
		t.Fatalf("role assignment shape: %+v", m.Roles)
	}
	// One membership per principal and project.
	res := s.call(http.MethodPost, homelab+"/memberships", admin,
		map[string]any{"subject": map[string]any{"type": "user", "id": danaID}, "roles": []map[string]any{{"role": "viewer"}}}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "membership_exists")

	// A listing is by kind, and the kinds this server cannot hold yet are
	// named rather than guessed at.
	identity := s.addMemberOfKind(admin, "homelab", "identity", identityID, "member")
	for _, tc := range []struct {
		query string
		want  int
	}{{"", 3}, {"?type=user", 2}, {"?type=identity", 1}, {"?type=group", 0}} {
		var list api.MembershipListResponse
		if res := s.call(http.MethodGet, homelab+"/memberships"+tc.query, admin, nil, &list); res.StatusCode != http.StatusOK || len(list.Memberships) != tc.want {
			t.Fatalf("list %q: %d %d rows", tc.query, res.StatusCode, len(list.Memberships))
		}
		// A person in the listing carries their address.
		for _, row := range list.Memberships {
			if row.User != nil && row.User.Email == "" {
				t.Fatalf("list %q: no email on %+v", tc.query, row.User)
			}
		}
	}
	res = s.call(http.MethodGet, homelab+"/memberships?type=robot", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "field_not_supported")
	if bad.Error.Params["field"] != "type" {
		t.Fatalf("field: %v", bad.Error.Params)
	}

	// A group that is not there is not found, as an unknown person is.
	res = s.call(http.MethodPost, homelab+"/memberships", admin,
		map[string]any{"subject": map[string]any{"type": "group", "id": uuid.New().String()},
			"roles": []map[string]any{{"role": "viewer"}}}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "group_not_found")

	// A custom role that is not there is no role, whichever way it is named,
	// and a range outside the grammar is refused rather than rounded.
	res = s.call(http.MethodPost, homelab+"/memberships", admin,
		map[string]any{"subject": map[string]any{"type": "user", "id": uuid.New().String()},
			"roles": []map[string]any{{"role": "custom", "customRoleId": uuid.New().String()}}}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "role_not_found")
	res = s.call(http.MethodPost, homelab+"/memberships", admin,
		map[string]any{"subject": map[string]any{"type": "user", "id": uuid.New().String()},
			"roles": []map[string]any{{"role": "viewer", "temporaryRange": "soon"}}}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "temporary_range_invalid")
	// A role slug this server has no role for is not found, and a body with
	// no role at all names nothing to do.
	erikID, _ := s.invited(admin, "erik@example.com", "Erik", "Steinke")
	res = s.call(http.MethodPost, homelab+"/memberships", admin,
		map[string]any{"subject": map[string]any{"type": "user", "id": erikID}, "roles": []map[string]any{{"role": "superuser"}}}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "role_not_found")
	res = s.call(http.MethodPost, homelab+"/memberships", admin,
		map[string]any{"subject": map[string]any{"type": "user", "id": erikID}, "roles": []map[string]any{}}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")
	// A principal that does not exist is not found by its own kind's code.
	res = s.call(http.MethodPost, homelab+"/memberships", admin,
		map[string]any{"subject": map[string]any{"type": "identity", "id": uuid.New().String()}, "roles": []map[string]any{{"role": "viewer"}}}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "identity_not_found")

	// A PATCH replaces the set of roles rather than adding to it.
	var updated api.MembershipResponse
	if res := s.call(http.MethodPatch, homelab+"/memberships/"+m.ID, admin,
		map[string]any{"roles": []map[string]any{{"role": "member"}, {"role": "viewer"}}}, &updated); res.StatusCode != http.StatusOK || len(updated.Roles) != 2 {
		t.Fatalf("patch: %d %+v", res.StatusCode, updated)
	}
	var permissions api.PermissionsResponse
	if res := s.call(http.MethodGet, homelab+"/permissions", dana, nil, &permissions); res.StatusCode != http.StatusOK {
		t.Fatalf("permissions: %d", res.StatusCode)
	}
	if strings.Join(permissions.Roles, ",") != "member,viewer" || len(permissions.Permissions) == 0 {
		t.Fatalf("resolved permissions: %+v", permissions)
	}
	// The document is the rule list of the roles, in the shape a role stores.
	raw, err := json.Marshal(permissions.Permissions[0])
	if err != nil || !strings.Contains(string(raw), `"subject":"secrets"`) {
		t.Fatalf("permissions shape: %s %v", raw, err)
	}

	// One membership by id, and an id from another project is not this
	// project's membership.
	var one api.MembershipResponse
	if res := s.call(http.MethodGet, homelab+"/memberships/"+m.ID, admin, nil, &one); res.StatusCode != http.StatusOK || one.ID != m.ID {
		t.Fatalf("get one: %d %+v", res.StatusCode, one)
	}
	s.project(admin, "billing")
	res = s.call(http.MethodGet, "/api/v1/projects/billing/memberships/"+m.ID, admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "membership_not_found")
	res = s.call(http.MethodDelete, "/api/v1/projects/billing/memberships/"+m.ID, admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "membership_not_found")
	res = s.call(http.MethodDelete, homelab+"/memberships/"+uuid.New().String(), admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "membership_not_found")
	if res := s.call(http.MethodDelete, homelab+"/memberships/"+identity.ID, admin, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
}

// An invitation may hand out memberships, checked against what the inviter
// may grant in each project named.
func TestInvitingSomebodyIntoProjects(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	var bad httpx.ErrorResponse

	inv := s.invite(admin, map[string]any{
		"email":    "dana@example.com",
		"projects": []map[string]any{{"project": "homelab", "roles": []string{"member"}}},
	})
	var members api.MembershipListResponse
	s.call(http.MethodGet, homelab+"/memberships?type=user", admin, nil, &members)
	if len(members.Memberships) != 2 {
		t.Fatalf("memberships after the invitation: %+v", members)
	}
	// The access is there before the invitation is accepted, which is the
	// point of creating the row first.
	var sess api.SessionResponse
	if res := s.call(http.MethodPost, "/api/v1/invitations/"+tokenFrom(inv.Link)+":accept", "",
		map[string]any{"firstName": "Dana", "lastName": "Okafor", "password": memberPassword}, &sess); res.StatusCode != http.StatusOK {
		t.Fatalf("accept: %d", res.StatusCode)
	}
	if res := s.call(http.MethodPut, dev+"/secrets/jellyfin/NEW", sess.Token, write("x"), nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("write as the invited Developer: %d", res.StatusCode)
	}

	// An inviter who cannot grant access there is refused, and nothing is
	// created: administering the instance is not membership of a project.
	erikID, erik := s.invited(admin, "erik@example.com", "Erik", "Steinke")
	if res := s.call(http.MethodPatch, "/api/v1/users/"+erikID, admin, map[string]any{"instanceRole": "admin"}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("promote: %d", res.StatusCode)
	}
	res := s.call(http.MethodPost, "/api/v1/users", erik, map[string]any{
		"email":    "nobody@example.com",
		"projects": []map[string]any{{"project": "homelab", "roles": []string{"admin"}}},
	}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	var users api.UserListResponse
	s.call(http.MethodGet, "/api/v1/users?search=nobody", admin, nil, &users)
	if len(users.Users) != 0 {
		t.Fatalf("a refused invitation created an account: %+v", users)
	}
}

// invited invites somebody, accepts for them and returns their id and token.
// It is member() for a second and third person.
func (s *dbServer) invited(adminToken, email, first, last string) (string, string) {
	s.t.Helper()
	inv := s.invite(adminToken, map[string]any{"email": email})
	var sess api.SessionResponse
	res := s.call(http.MethodPost, "/api/v1/invitations/"+tokenFrom(inv.Link)+":accept", "",
		map[string]any{"firstName": first, "lastName": last, "password": memberPassword}, &sess)
	if res.StatusCode != http.StatusOK || sess.Token == "" {
		s.t.Fatalf("accept for %s: %d", email, res.StatusCode)
	}
	return inv.User.ID, sess.Token
}

// The account page lists what its owner can reach, which is their
// memberships: the roles they hold in each project, read-only.
func TestTheAccountListsTheProjectsItsOwnerBelongsTo(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	s.project(admin, "billing")
	danaID, dana := s.member(admin)

	var account api.AccountResponse
	if res := s.call(http.MethodGet, "/api/v1/account", dana, nil, &account); res.StatusCode != http.StatusOK || len(account.Projects) != 0 {
		t.Fatalf("before any membership: %d %+v", res.StatusCode, account.Projects)
	}
	s.addMember(admin, "homelab", danaID, "viewer")
	s.call(http.MethodGet, "/api/v1/account", dana, nil, &account)
	if len(account.Projects) != 1 || account.Projects[0].Slug != "homelab" ||
		len(account.Projects[0].Roles) != 1 || account.Projects[0].Roles[0].Role != "viewer" {
		t.Fatalf("after one: %+v", account.Projects)
	}
	if account.Projects[0].Roles[0].TemporaryAccessEndTime != nil || len(account.Projects[0].ViaGroups) != 0 {
		t.Fatalf("the shape of a role assignment: %+v", account.Projects[0])
	}
	// The administrator sees both of their own, and nobody else's.
	var theirs api.AccountResponse
	s.call(http.MethodGet, "/api/v1/account", admin, nil, &theirs)
	if len(theirs.Projects) != 2 {
		t.Fatalf("the creator's projects: %+v", theirs.Projects)
	}
}

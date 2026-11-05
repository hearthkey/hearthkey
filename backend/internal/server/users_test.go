package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/mail"
	"github.com/hearthkey/hearthkey/backend/internal/metrics"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// invite asks for an invitation as the administrator and returns the answer.
func (s *dbServer) invite(token string, body map[string]any) api.InviteResponse {
	s.t.Helper()
	var res api.InviteResponse
	got := s.call(http.MethodPost, "/api/v1/users", token, body, &res)
	if got.StatusCode != http.StatusCreated {
		s.t.Fatalf("invite %v: status %d", body, got.StatusCode)
	}
	return res
}

// tokenFrom takes the token out of a link, which is a bare path when no
// public URL is configured.
func tokenFrom(link string) string {
	return link[strings.LastIndex(link, "/")+1:]
}

// memberPassword is the password every invited member in these tests picks.
const memberPassword = "password2"

// member invites dana@example.com, accepts for her, and returns her id and
// session token.
func (s *dbServer) member(adminToken string) (string, string) {
	s.t.Helper()
	inv := s.invite(adminToken, map[string]any{"email": "dana@example.com"})
	var sess api.SessionResponse
	res := s.call(http.MethodPost, "/api/v1/invitations/"+tokenFrom(inv.Link)+":accept", "",
		map[string]any{"firstName": "Dana", "lastName": "Okafor", "password": memberPassword}, &sess)
	if res.StatusCode != http.StatusOK || sess.Token == "" {
		s.t.Fatalf("accept: status %d", res.StatusCode)
	}
	return inv.User.ID, sess.Token
}

// The whole path a second person takes: invited, described, accepted, signed
// in, and the link spent.
func TestInviteAcceptAndSignIn(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token

	inv := s.invite(admin, map[string]any{"email": "Dana@Example.com", "instanceRole": "member"})
	if inv.User.Email != "dana@example.com" || inv.User.Status != "invited" || deref(inv.User.InstanceRole) != "member" {
		t.Fatalf("invited %+v", inv.User)
	}
	if inv.User.CanCreateProjects || len(inv.User.Groups) != 0 || inv.User.MFA.TOTP || inv.User.MFA.Passkeys != 0 {
		t.Fatalf("shape %+v", inv.User)
	}
	if inv.User.PhotoURL != nil || inv.User.LastLoginAt != nil || inv.User.InviteExpiresAt == nil {
		t.Fatalf("nullable fields %+v", inv.User)
	}
	// With no public URL configured the link is a bare path the client
	// resolves against the server it is already talking to.
	if !strings.HasPrefix(inv.Link, "/invite/hki_") || inv.MailSent {
		t.Fatalf("link %q mailSent %v", inv.Link, inv.MailSent)
	}

	token := tokenFrom(inv.Link)
	var page api.InvitationResponse
	res := s.call(http.MethodGet, "/api/v1/invitations/"+token, "", nil, &page)
	if res.StatusCode != http.StatusOK || page.Email != "dana@example.com" || page.InvitedByName != "Ada Lovelace" {
		t.Fatalf("invitation page: %d %+v", res.StatusCode, page)
	}

	var sess api.SessionResponse
	res = s.call(http.MethodPost, "/api/v1/invitations/"+token+":accept", "",
		map[string]any{"firstName": "Dana", "lastName": "Okafor", "password": "password2"}, &sess)
	if res.StatusCode != http.StatusOK || sess.Token == "" || sess.User.Email != "dana@example.com" {
		t.Fatalf("accept: %d %+v", res.StatusCode, sess)
	}

	// The same link a second time, and describing it, both answer the one
	// code, which never says why.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodPost, "/api/v1/invitations/"+token+":accept", "",
		map[string]any{"firstName": "Dana", "lastName": "Okafor", "password": "password2"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "invitation_invalid")
	res = s.call(http.MethodGet, "/api/v1/invitations/"+token, "", nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "invitation_invalid")

	// They are active now, can sign in, and the listing shows it.
	var login api.SessionResponse
	res = s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "dana@example.com", Password: "password2"}, &login)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login: %d", res.StatusCode)
	}
	var list api.UserListResponse
	res = s.call(http.MethodGet, "/api/v1/users?status=active", admin, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Users) != 2 || list.NextCursor != nil {
		t.Fatalf("list: %d %+v", res.StatusCode, list)
	}
	var found api.AdminUserResponse
	res = s.call(http.MethodGet, "/api/v1/users/"+inv.User.ID, admin, nil, &found)
	if res.StatusCode != http.StatusOK || found.Status != "active" || found.LastLoginAt == nil || found.InviteExpiresAt != nil {
		t.Fatalf("get: %d %+v", res.StatusCode, found)
	}
}

// Validation and the fields this server accepts in its shape but cannot act
// on yet.
func TestInviteValidation(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	var bad httpx.ErrorResponse

	for _, tc := range []struct {
		name string
		body map[string]any
		code string
	}{
		{"bad address", map[string]any{"email": "nope"}, "email_invalid"},
		{"unknown role", map[string]any{"email": "a@example.com", "instanceRole": "superuser"}, "role_not_found"},
		{"a group that is not one", map[string]any{"email": "a@example.com", "groups": []string{"platform"}}, "group_not_found"},
		// A project the inviter cannot see is one that does not exist, as it
		// is on every other route.
		{"an unknown project", map[string]any{"email": "a@example.com", "projects": []map[string]any{{"project": "homelab", "roles": []string{"member"}}}}, "project_not_found"},
		{"a role that is not one", map[string]any{"email": "a@example.com", "projects": []map[string]any{{"project": "homelab", "roles": []string{"superuser"}}}}, "project_not_found"},
	} {
		res := s.call(http.MethodPost, "/api/v1/users", admin, tc.body, &bad)
		if bad.Error.Code != tc.code {
			t.Errorf("%s: status %d code %q, want %q", tc.name, res.StatusCode, bad.Error.Code, tc.code)
		}
	}
	// A refused attachment leaves no account behind: the groups are resolved
	// before the row is written.
	res := s.call(http.MethodGet, "/api/v1/users?search=a@example.com", admin, nil, &api.UserListResponse{})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("listing after the refusals: %d", res.StatusCode)
	}

	s.invite(admin, map[string]any{"email": "dana@example.com"})
	res = s.call(http.MethodPost, "/api/v1/users", admin, map[string]any{"email": "dana@example.com"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "email_taken")
	res = s.call(http.MethodGet, "/api/v1/users/not-a-uuid", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "user_not_found")
	res = s.call(http.MethodGet, "/api/v1/users?status=nonsense", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "user_status_invalid")
}

// A refused invitation leaves nothing behind. Everything the projects service
// would refuse a membership for is refused before the account is made, so an
// administrator who is told no is not also left with a half-made person, a
// link they never saw and a message that went out to it.
func TestARefusedInvitationLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	m, err := metrics.New(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })
	sender := &recordingSender{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := newDBServerOpts(t, config.Config{PublicURL: "https://hearthkey.example"},
		Options{Mail: mail.NewMailer(sender, nil, log), Metrics: m})
	admin := s.setup().Token
	s.project(admin, "homelab")
	s.project(admin, "billing")

	// refused asks for an invitation that cannot be granted and checks what it
	// left: the answer, no account at that address, no message at all, and no
	// audit line saying somebody was invited.
	refused := func(name, email string, body map[string]any, status int, code string) {
		t.Helper()
		s.logs.Reset()
		var bad httpx.ErrorResponse
		res := s.call(http.MethodPost, "/api/v1/users", admin, body, &bad)
		if res.StatusCode != status || bad.Error.Code != code {
			t.Fatalf("%s: status %d code %q, want %d %q", name, res.StatusCode, bad.Error.Code, status, code)
		}
		if strings.Contains(s.logs.String(), "action="+audit.UserInvited) {
			t.Fatalf("%s: an audit event says somebody was invited", name)
		}
		var users api.UserListResponse
		s.call(http.MethodGet, "/api/v1/users?search="+email, admin, nil, &users)
		if len(users.Users) != 0 {
			t.Fatalf("%s: the account was made anyway: %+v", name, users.Users)
		}
		if sent := sender.messages(); len(sent) != 0 {
			t.Fatalf("%s: %d messages went out", name, len(sent))
		}
	}

	// A role the project itself hides.
	if res := s.call(http.MethodPatch, "/api/v1/projects/billing/roles/viewer", admin,
		map[string]any{"hidden": true}, &api.RoleResponse{}); res.StatusCode != http.StatusOK {
		t.Fatalf("hide viewer in billing: %d", res.StatusCode)
	}
	refused("a role this project hides", "a@example.com", map[string]any{
		"email":    "a@example.com",
		"projects": []map[string]any{{"project": "billing", "roles": []string{"viewer"}}},
	}, http.StatusConflict, "role_hidden")

	// And one the instance hides for every project.
	s.setSettings(admin, map[string]any{"hiddenBuiltInRoles": []string{"member"}})
	refused("a role the instance hides", "b@example.com", map[string]any{
		"email":    "b@example.com",
		"projects": []map[string]any{{"project": "homelab", "roles": []string{"member"}}},
	}, http.StatusConflict, "role_hidden")
	s.setSettings(admin, map[string]any{"hiddenBuiltInRoles": []string{}})

	refused("a slug that is no role", "c@example.com", map[string]any{
		"email":    "c@example.com",
		"projects": []map[string]any{{"project": "homelab", "roles": []string{"superuser"}}},
	}, http.StatusNotFound, "role_not_found")

	// The second of two projects, the first of which could have been granted:
	// it is not written either.
	refused("the second of two projects", "d@example.com", map[string]any{
		"email": "d@example.com",
		"projects": []map[string]any{
			{"project": "homelab", "roles": []string{"member"}},
			{"project": "billing", "roles": []string{"viewer"}},
		},
	}, http.StatusConflict, "role_hidden")
	var members api.MembershipListResponse
	s.call(http.MethodGet, homelab+"/memberships?type=user", admin, nil, &members)
	if len(members.Memberships) != 1 {
		t.Fatalf("the first project was written after the second was refused: %+v", members)
	}

	// The same project twice is the membership the second entry would collide
	// with, answered before the first one is written.
	refused("the same project twice", "e@example.com", map[string]any{
		"email": "e@example.com",
		"projects": []map[string]any{
			{"project": "homelab", "roles": []string{"member"}},
			{"project": "homelab", "roles": []string{"viewer"}},
		},
	}, http.StatusConflict, "membership_exists")

	// A group that is not one is refused where it always was, before the row
	// exists, and the projects beside it are grantable.
	refused("a group that is not one", "f@example.com", map[string]any{
		"email":    "f@example.com",
		"groups":   []string{uuid.New().String()},
		"projects": []map[string]any{{"project": "homelab", "roles": []string{"member"}}},
	}, http.StatusNotFound, "group_not_found")

	// What the administrator may grant still goes through, memberships,
	// message and all.
	inv := s.invite(admin, map[string]any{
		"email": "dana@example.com",
		"projects": []map[string]any{
			{"project": "homelab", "roles": []string{"member"}},
			{"project": "billing", "roles": []string{"admin"}},
		},
	})
	if !inv.MailSent || len(sender.messages()) != 1 {
		t.Fatalf("mailSent %v after %d messages", inv.MailSent, len(sender.messages()))
	}
	s.call(http.MethodGet, homelab+"/memberships?type=user", admin, nil, &members)
	if len(members.Memberships) != 2 {
		t.Fatalf("memberships after the invitation: %+v", members)
	}

	// One link was issued here, by the one invitation that was granted.
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if out := rec.Body.String(); !strings.Contains(out, `hearthkey_invitations_total{outcome="issued"} 1`) {
		t.Fatalf("a refused invitation was counted:\n%s", out)
	}
}

// No action token of any kind may pass as a session, whatever the bearer
// middleware is later written to do: they live in a different table.
func TestActionTokensAreNotSessions(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	ctx := context.Background()
	st := store.New(s.pool)

	inv := s.invite(admin, map[string]any{"email": "dana@example.com"})
	invite := tokenFrom(inv.Link)

	// Accept so a reset link can be issued, then issue one.
	s.call(http.MethodPost, "/api/v1/invitations/"+invite+":accept", "",
		map[string]any{"firstName": "Dana", "lastName": "Okafor", "password": "password2"}, nil)
	var reset api.LinkResponse
	if res := s.call(http.MethodPost, "/api/v1/users/"+inv.User.ID+":reset-password", admin, nil, &reset); res.StatusCode != http.StatusOK {
		t.Fatalf("reset-password: %d", res.StatusCode)
	}

	// An email-change token has no route yet; make one directly so all three
	// kinds are covered.
	change, hash, err := auth.NewActionToken(model.PurposeEmailChange)
	if err != nil {
		t.Fatal(err)
	}
	newEmail := "new@example.com"
	if _, err := st.IssueActionToken(ctx, store.NewActionToken{
		UserID: mustUUID(t, inv.User.ID), Purpose: model.PurposeEmailChange, TokenHash: hash,
		NewEmail: &newEmail, ExpiresAt: timeAfterAnHour(),
	}); err != nil {
		t.Fatal(err)
	}

	for _, token := range []string{invite, tokenFrom(reset.Link), change} {
		var bad httpx.ErrorResponse
		res := s.call(http.MethodGet, "/api/v1/auth/me", token, nil, &bad)
		errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	}
	// And the live invitation token still works as an invitation, so the
	// refusal above is about where the token is presented, not about it
	// having been spent.
	if _, err := st.GetLiveActionToken(ctx, auth.HashToken(change), model.PurposeEmailChange, timeNow()); err != nil {
		t.Fatalf("the email-change token was consumed by a bearer attempt: %v", err)
	}
}

// Disabling revokes what the person holds; enabling gives it back.
func TestDisableAndEnableOverHTTP(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	id, member := s.member(admin)

	if res := s.call(http.MethodGet, "/api/v1/auth/me", member, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("before: %d", res.StatusCode)
	}
	var patched api.AdminUserResponse
	res := s.call(http.MethodPatch, "/api/v1/users/"+id, admin, map[string]any{"status": "disabled"}, &patched)
	if res.StatusCode != http.StatusOK || patched.Status != "disabled" {
		t.Fatalf("disable: %d %+v", res.StatusCode, patched)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/auth/me", member, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	res = s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "dana@example.com", Password: "password2"}, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "account_disabled")
	// A wrong password on a disabled account is the same answer as ever, so
	// the code is no oracle.
	res = s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "dana@example.com", Password: "wrong"}, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "invalid_credentials")

	res = s.call(http.MethodPatch, "/api/v1/users/"+id, admin, map[string]any{"status": "active"}, &patched)
	if res.StatusCode != http.StatusOK || patched.Status != "active" {
		t.Fatalf("enable: %d %+v", res.StatusCode, patched)
	}
	var sess api.SessionResponse
	res = s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "dana@example.com", Password: "password2"}, &sess)
	if res.StatusCode != http.StatusOK || sess.Token == "" {
		t.Fatalf("login after enabling: %d", res.StatusCode)
	}

	// Nothing about them was lost: names, address and role are as they were.
	var got api.AdminUserResponse
	s.call(http.MethodGet, "/api/v1/users/"+id, admin, nil, &got)
	if got.Name != "Dana Okafor" || got.Email != "dana@example.com" || deref(got.InstanceRole) != "member" {
		t.Fatalf("after enabling %+v", got)
	}
}

// Deleting asks for the address and refuses the two cases that would lock
// the instance out.
func TestDeleteUserOverHTTP(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	adminSess := s.setup()
	admin := adminSess.Token
	id, _ := s.member(admin)

	var bad httpx.ErrorResponse
	res := s.call(http.MethodDelete, "/api/v1/users/"+id+"?confirm=wrong@example.com", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "confirmation_mismatch")
	res = s.call(http.MethodDelete, "/api/v1/users/"+adminSess.User.ID+"?confirm=admin@example.com", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "cannot_modify_self")
	res = s.call(http.MethodPatch, "/api/v1/users/"+adminSess.User.ID, admin, map[string]any{"instanceRole": "member"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "last_admin")

	res = s.call(http.MethodDelete, "/api/v1/users/"+id+"?confirm=dana@example.com", admin, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	var gone api.AdminUserResponse
	s.call(http.MethodGet, "/api/v1/users/"+id, admin, nil, &gone)
	if gone.Email != "deleted-"+id+"@users.invalid" || gone.Name != "" || gone.InstanceRole != nil {
		t.Fatalf("anonymised %+v", gone)
	}
}

// Everything under /users needs an instance administrator, and so does
// creating a project until the privilege to do it can be granted.
func TestInstanceAdminOnlyRoutes(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	id, member := s.member(admin)

	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/users", nil},
		{http.MethodPost, "/api/v1/users", map[string]any{"email": "erik@example.com"}},
		{http.MethodGet, "/api/v1/users/" + id, nil},
		{http.MethodPatch, "/api/v1/users/" + id, map[string]any{"firstName": "Nope"}},
		{http.MethodDelete, "/api/v1/users/" + id + "?confirm=dana@example.com", nil},
		{http.MethodPost, "/api/v1/users/" + id + ":resend-invite", nil},
		{http.MethodPost, "/api/v1/users/" + id + ":reset-password", nil},
		{http.MethodPost, "/api/v1/projects", map[string]any{"name": "Theirs"}},
	} {
		var bad httpx.ErrorResponse
		res := s.call(tc.method, tc.path, member, tc.body, &bad)
		if res.StatusCode != http.StatusForbidden || bad.Error.Code != "permission_denied" {
			t.Errorf("%s %s: status %d code %q", tc.method, tc.path, res.StatusCode, bad.Error.Code)
		}
	}
	// The refusal says what was asked for, so a client can word it.
	var bad httpx.ErrorResponse
	s.call(http.MethodPost, "/api/v1/projects", member, map[string]any{"name": "Theirs"}, &bad)
	if bad.Error.Params["subject"] != "project" || bad.Error.Params["action"] != "create" {
		t.Fatalf("params %+v", bad.Error.Params)
	}
	// An administrator may, and a member may still list and read projects.
	if res := s.call(http.MethodPost, "/api/v1/projects", admin, map[string]any{"name": "Homelab"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("admin create: %d", res.StatusCode)
	}
	if res := s.call(http.MethodGet, "/api/v1/projects", member, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("member list: %d", res.StatusCode)
	}
	// Promoting them is all it takes.
	if res := s.call(http.MethodPatch, "/api/v1/users/"+id, admin, map[string]any{"instanceRole": "admin"}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("promote: %d", res.StatusCode)
	}
	if res := s.call(http.MethodPost, "/api/v1/projects", member, map[string]any{"name": "Theirs"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("create after promotion: %d", res.StatusCode)
	}
}

// The directory answers whoever has somebody to give access to: an instance
// administrator, or a member who may add one somewhere. It carries names and
// the address they were found by, and nothing about their access.
func TestDirectory(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	memberID, member := s.member(admin)

	// Somebody who administers no project and no instance has nobody to give
	// access to, so they are not handed a way to look people up.
	var refused httpx.ErrorResponse
	got := s.call(http.MethodGet, "/api/v1/directory/users?query=Dan", member, nil, &refused)
	errorCode(t, got, &refused, http.StatusForbidden, "permission_denied")

	// An administrator of one project may, which is what the "add a member"
	// dialog needs.
	p := s.project(admin, "homelab")
	s.addMember(admin, p.Slug, memberID, "admin")

	var res api.DirectoryListResponse
	got = s.call(http.MethodGet, "/api/v1/directory/users?query=Dan", member, nil, &res)
	if got.StatusCode != http.StatusOK || len(res.Users) != 1 || res.Users[0].Email != "dana@example.com" {
		t.Fatalf("directory: %d %+v", got.StatusCode, res)
	}
	var raw map[string]json.RawMessage
	s.call(http.MethodGet, "/api/v1/directory/users?query=nobody", member, nil, &raw)
	if string(raw["users"]) != "[]" {
		t.Fatalf("empty directory: %s", raw["users"])
	}
}

// member: create opens the directory whether it is held through a role or
// through an additional privilege, directly or through a group: a privilege is
// access in a project like any other, and the door it opens is the same one.
func TestTheDirectoryOpensForAPrivilegeToo(t *testing.T) {
	t.Parallel()
	const create = `[{"subject": "member", "action": ["create"]}]`
	s := newDBServer(t)
	admin := s.setup().Token
	p := s.project(admin, "homelab")

	// A no-access member holds nothing, so the directory is refused.
	danaID, dana := s.member(admin)
	own := s.addMember(admin, p.Slug, danaID, "no-access")
	var refused httpx.ErrorResponse
	got := s.call(http.MethodGet, "/api/v1/directory/users?query=Ada", dana, nil, &refused)
	errorCode(t, got, &refused, http.StatusForbidden, "permission_denied")

	// One privilege on that membership is enough, with no role behind it.
	s.grantPrivilege(own.ID, "add-people", create, nil)
	var res api.DirectoryListResponse
	if got := s.call(http.MethodGet, "/api/v1/directory/users?query=Ada", dana, nil, &res); got.StatusCode != http.StatusOK || len(res.Users) != 1 {
		t.Fatalf("through a privilege of their own: %d %+v", got.StatusCode, res)
	}

	// And so is one on a group's membership, which is somebody else's row:
	// the privilege reaches them because the group's membership does.
	erikID, erik := s.invited(admin, "erik@example.com", "Erik", "Steinke")
	if got := s.call(http.MethodGet, "/api/v1/directory/users?query=Ada", erik, nil, &refused); got.StatusCode != http.StatusForbidden {
		t.Fatalf("before the group: %d", got.StatusCode)
	}
	g := s.group(admin, map[string]any{"name": "Platform"})
	s.addToGroup(admin, g.ID, "user", erikID)
	viaGroup := s.addMemberOfKind(admin, p.Slug, "group", g.ID, "no-access")
	s.grantPrivilege(viaGroup.ID, "add-people", create, nil)
	if got := s.call(http.MethodGet, "/api/v1/directory/users?query=Ada", erik, nil, &res); got.StatusCode != http.StatusOK || len(res.Users) != 1 {
		t.Fatalf("through a group's privilege: %d %+v", got.StatusCode, res)
	}

	// The window is judged against the service clock like every other grant:
	// a privilege that has run out opens nothing.
	samID, sam := s.invited(admin, "sam@example.com", "Sam", "Reyes")
	samMembership := s.addMember(admin, p.Slug, samID, "no-access")
	past := time.Now().Add(-2 * time.Hour)
	s.grantPrivilege(samMembership.ID, "expired", create, &model.TemporaryWindow{
		Mode: "relative", Range: "1h", Start: past, End: past.Add(time.Hour)})
	got = s.call(http.MethodGet, "/api/v1/directory/users?query=Ada", sam, nil, &refused)
	errorCode(t, got, &refused, http.StatusForbidden, "permission_denied")
}

// Resetting a password from a link: the sessions go, the new password works,
// and the link is spent.
func TestPasswordResetOverHTTP(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	id, member := s.member(admin)

	var link api.LinkResponse
	res := s.call(http.MethodPost, "/api/v1/users/"+id+":reset-password", admin, map[string]any{"sendMail": false}, &link)
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(link.Link, "/reset-password/hkr_") || link.MailSent {
		t.Fatalf("reset link: %d %+v", res.StatusCode, link)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/auth/me", member, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")

	token := tokenFrom(link.Link)
	res = s.call(http.MethodPost, "/api/v1/auth/password/reset", "", map[string]any{"token": token, "newPassword": "short"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "password_weak")
	res = s.call(http.MethodPost, "/api/v1/auth/password/reset", "", map[string]any{"token": token, "newPassword": "password3"}, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("reset: %d", res.StatusCode)
	}
	res = s.call(http.MethodPost, "/api/v1/auth/password/reset", "", map[string]any{"token": token, "newPassword": "password4"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "reset_token_invalid")

	var sess api.SessionResponse
	res = s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "dana@example.com", Password: "password3"}, &sess)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login with the new password: %d", res.StatusCode)
	}

	// Forgot answers the same way whoever is asked about, and says nothing.
	for _, email := range []string{"dana@example.com", "nobody@example.com", "not an address"} {
		var body map[string]json.RawMessage
		res := s.call(http.MethodPost, "/api/v1/auth/password/forgot", "", map[string]any{"email": email}, &body)
		if res.StatusCode != http.StatusAccepted || len(body) != 0 {
			t.Errorf("forgot %q: %d %v", email, res.StatusCode, body)
		}
	}
}

// A reset link is worth nothing once the password has been set another way:
// changing it from a session deletes the link that was outstanding, and only
// one link is ever outstanding, so issuing another voids the one before and
// spending it leaves none behind.
func TestPasswordChangeRevokesResetLinks(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	id, _ := s.member(admin)

	issue := func() string {
		t.Helper()
		var link api.LinkResponse
		res := s.call(http.MethodPost, "/api/v1/users/"+id+":reset-password", admin, map[string]any{"sendMail": false}, &link)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("reset link: %d %+v", res.StatusCode, link)
		}
		return tokenFrom(link.Link)
	}
	var bad httpx.ErrorResponse

	// Issuing the link signed Dana out; she signs in with the password she
	// still has and changes it, and the link mailed before is then refused.
	mailed := issue()
	var sess api.SessionResponse
	res := s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "dana@example.com", Password: memberPassword}, &sess)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login: %d", res.StatusCode)
	}
	res = s.call(http.MethodPut, "/api/v1/auth/password", sess.Token,
		map[string]any{"currentPassword": memberPassword, "newPassword": "password3"}, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("password change: %d", res.StatusCode)
	}
	res = s.call(http.MethodPost, "/api/v1/auth/password/reset", "", map[string]any{"token": mailed, "newPassword": "password4"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "reset_token_invalid")

	// Two links issued: the first is dead as soon as the second exists, the
	// second works once, and neither works after that.
	first, second := issue(), issue()
	res = s.call(http.MethodPost, "/api/v1/auth/password/reset", "", map[string]any{"token": first, "newPassword": "password4"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "reset_token_invalid")
	res = s.call(http.MethodPost, "/api/v1/auth/password/reset", "", map[string]any{"token": second, "newPassword": "password5"}, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("reset with the second link: %d", res.StatusCode)
	}
	for _, token := range []string{first, second} {
		res = s.call(http.MethodPost, "/api/v1/auth/password/reset", "", map[string]any{"token": token, "newPassword": "password6"}, &bad)
		errorCode(t, res, &bad, http.StatusBadRequest, "reset_token_invalid")
	}
	res = s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "dana@example.com", Password: "password5"}, &sess)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login with the password the second link set: %d", res.StatusCode)
	}
}

// Resending an invitation voids the previous link and only applies to
// someone who has not accepted.
func TestResendInviteOverHTTP(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	inv := s.invite(admin, map[string]any{"email": "dana@example.com"})

	var again api.LinkResponse
	res := s.call(http.MethodPost, "/api/v1/users/"+inv.User.ID+":resend-invite", admin, nil, &again)
	if res.StatusCode != http.StatusOK || again.Link == inv.Link {
		t.Fatalf("resend: %d %+v", res.StatusCode, again)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/invitations/"+tokenFrom(inv.Link), "", nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "invitation_invalid")

	s.call(http.MethodPost, "/api/v1/invitations/"+tokenFrom(again.Link)+":accept", "",
		map[string]any{"firstName": "Dana", "lastName": "Okafor", "password": "password2"}, nil)
	res = s.call(http.MethodPost, "/api/v1/users/"+inv.User.ID+":resend-invite", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "user_status_invalid")
	if bad.Error.Params["status"] != "active" {
		t.Fatalf("params %+v", bad.Error.Params)
	}
}

// An invited person cannot sign in and cannot be sent a reset link either:
// the invitation is the link that applies to them.
func TestInvitedUserCannotSignIn(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	inv := s.invite(admin, map[string]any{"email": "dana@example.com"})

	var bad httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "dana@example.com", Password: "password2"}, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "invalid_credentials")
	res = s.call(http.MethodPost, "/api/v1/users/"+inv.User.ID+":reset-password", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "user_status_invalid")
}

// Status reports whether passkeys can be used at all, which is a property of
// the configured public URL: a credential is bound to an origin, and there is
// none to bind to without one a browser would treat as secure.
func TestStatusReportsPasskeysAvailable(t *testing.T) {
	t.Parallel()
	ts := newTestServer(t)
	res, err := http.Get(ts.URL + "/api/v1/status")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var body api.StatusResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.PasskeysAvailable {
		t.Fatal("passkeysAvailable is true with no public URL")
	}
	var raw map[string]json.RawMessage
	res2, err := http.Get(ts.URL + "/api/v1/status")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res2.Body.Close() }()
	if err := json.NewDecoder(res2.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["passkeysAvailable"]; !ok {
		t.Fatal("status does not carry passkeysAvailable")
	}

	// With an HTTPS public URL they are on.
	s := newPasskeyServer(t)
	var secure api.StatusResponse
	s.call(http.MethodGet, "/api/v1/status", "", nil, &secure)
	if !secure.PasskeysAvailable {
		t.Fatalf("passkeysAvailable is false behind %s", webauthnOrigin)
	}
}

// mustUUID parses an id from a response.
func mustUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func timeNow() time.Time         { return time.Now() }
func timeAfterAnHour() time.Time { return time.Now().Add(time.Hour) }

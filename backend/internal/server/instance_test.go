package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/webauthntest"
)

// decodeTOTPSecret reads the base32 an otpauth secret is written in, which is
// what a phone would do with it.
func decodeTOTPSecret(t *testing.T, secret string) []byte {
	t.Helper()
	raw, err := base32NoPad.DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// principalID is the id of whoever holds this session.
func (s *dbServer) principalID(token string) string {
	s.t.Helper()
	var me api.MeResponse
	if res := s.call(http.MethodGet, "/api/v1/auth/me", token, nil, &me); res.StatusCode != http.StatusOK {
		s.t.Fatalf("auth/me: %d", res.StatusCode)
	}
	return me.ID
}

// settings reads the instance settings as an administrator.
func (s *dbServer) settings(token, scope string) api.InstanceSettingsResponse {
	s.t.Helper()
	path := "/api/v1/instance/settings"
	if scope != "" {
		path += "?for=" + scope
	}
	var out api.InstanceSettingsResponse
	if res := s.call(http.MethodGet, path, token, nil, &out); res.StatusCode != http.StatusOK {
		s.t.Fatalf("get settings: %d", res.StatusCode)
	}
	return out
}

// setSettings patches them and returns what came back.
func (s *dbServer) setSettings(token string, body map[string]any) api.InstanceSettingsResponse {
	s.t.Helper()
	var out api.InstanceSettingsResponse
	if res := s.call(http.MethodPatch, "/api/v1/instance/settings", token, body, &out); res.StatusCode != http.StatusOK {
		s.t.Fatalf("patch settings %v: %d", body, res.StatusCode)
	}
	return out
}

// The settings route: what it carries, what it writes, and who may ask.
func TestInstanceSettingsRoute(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	_, member := s.member(admin)

	got := s.settings(admin, "")
	if got.ID == "" || got.RequireMFA != "off" {
		t.Fatalf("settings %+v", got)
	}
	if got.HiddenBuiltInRoles == nil || len(got.HiddenBuiltInRoles) != 0 {
		t.Fatalf("hiddenBuiltInRoles %v", got.HiddenBuiltInRoles)
	}
	if got.HiddenRoleAssignments == nil {
		t.Fatal("hiddenRoleAssignments is null rather than {}")
	}
	if got.UsersWithoutMFA != 2 {
		t.Fatalf("usersWithoutMfa %d", got.UsersWithoutMFA)
	}
	// The id is the instance's own and does not move.
	if again := s.settings(admin, ""); again.ID != got.ID {
		t.Fatalf("instance id %s then %s", got.ID, again.ID)
	}
	// ?for= scopes the count to the people that level would apply to, which
	// is what the CLI shows before it turns the policy on.
	if scoped := s.settings(admin, "admins"); scoped.UsersWithoutMFA != 1 {
		t.Fatalf("for=admins: %d", scoped.UsersWithoutMFA)
	}
	if scoped := s.settings(admin, "everyone"); scoped.UsersWithoutMFA != 2 {
		t.Fatalf("for=everyone: %d", scoped.UsersWithoutMFA)
	}
	var bad httpx.ErrorResponse
	res := s.call(http.MethodGet, "/api/v1/instance/settings?for=nobody", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "setting_invalid")

	// hiddenBuiltInRoles round-trips; admin is refused by name and anything
	// else unknown is a value the setting does not have.
	after := s.setSettings(admin, map[string]any{"hiddenBuiltInRoles": []string{"viewer"}})
	if len(after.HiddenBuiltInRoles) != 1 || after.HiddenBuiltInRoles[0] != "viewer" {
		t.Fatalf("hidden %v", after.HiddenBuiltInRoles)
	}
	if s.settings(admin, "").HiddenBuiltInRoles[0] != "viewer" {
		t.Fatal("hiddenBuiltInRoles did not round-trip")
	}
	res = s.call(http.MethodPatch, "/api/v1/instance/settings", admin, map[string]any{"hiddenBuiltInRoles": []string{"admin"}}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "role_cannot_be_hidden")
	res = s.call(http.MethodPatch, "/api/v1/instance/settings", admin, map[string]any{"hiddenBuiltInRoles": []string{"nonsense"}}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "setting_invalid")
	res = s.call(http.MethodPatch, "/api/v1/instance/settings", admin, map[string]any{"requireMfa": "sometimes"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "setting_invalid")
	if bad.Error.Params["setting"] != "requireMfa" {
		t.Fatalf("params %v", bad.Error.Params)
	}
	res = s.call(http.MethodPatch, "/api/v1/instance/settings", admin, map[string]any{}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")

	// Only an instance administrator, and only a person.
	res = s.call(http.MethodGet, "/api/v1/instance/settings", member, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	if bad.Error.Params["subject"] != "settings" || bad.Error.Params["action"] != "read" {
		t.Fatalf("refusal names %v", bad.Error.Params)
	}
	res = s.call(http.MethodPatch, "/api/v1/instance/settings", member, map[string]any{"requireMfa": "off"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	res = s.call(http.MethodGet, "/api/v1/instance/settings", s.identityToken(admin), nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")
	res = s.call(http.MethodGet, "/api/v1/instance/settings", "", nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
}

// The whole path: turning the policy on signs nobody out,
// the next sign-in of somebody without a factor sets one up inside the login
// flow, and they end up with a session.
func TestEnrolmentInsideLoginOverTheAPI(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	_, member := s.member(admin)

	s.setSettings(admin, map[string]any{"requireMfa": "everyone"})
	// Nobody was signed out.
	if res := s.call(http.MethodGet, "/api/v1/auth/me", member, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("the session held before the change stopped working: %d", res.StatusCode)
	}

	var first loginResult
	res := s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "dana@example.com", "password": memberPassword}, &first)
	if res.StatusCode != http.StatusOK || !first.MFAEnrollmentRequired || first.MFAToken == "" {
		t.Fatalf("password step: %d %+v", res.StatusCode, first)
	}
	if first.Token != "" || first.MFARequired {
		t.Fatalf("a session came back with the enrolment: %+v", first)
	}
	// The enrolment token is not a session.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/auth/me", first.MFAToken, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")

	var setup api.TOTPSetupResponse
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/enroll/totp", "", map[string]any{"mfaToken": first.MFAToken}, &setup)
	if res.StatusCode != http.StatusOK || setup.Secret == "" {
		t.Fatalf("enrol: %d %+v", res.StatusCode, setup)
	}
	secret := decodeTOTPSecret(t, setup.Secret)
	var out api.EnrolledResponse
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/enroll/totp:confirm", "",
		map[string]any{"mfaToken": first.MFAToken, "code": totpCodeAt(secret, time.Now())}, &out)
	if res.StatusCode != http.StatusOK || out.Token == "" || len(out.RecoveryCodes) != auth.RecoveryCodeCount {
		t.Fatalf("confirm: %d %+v", res.StatusCode, out)
	}
	if res := s.call(http.MethodGet, "/api/v1/auth/me", out.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("the session the enrolment issued: %d", res.StatusCode)
	}
	// The account page now says the factor is there and that it must stay.
	var status api.MFAStatusResponse
	s.call(http.MethodGet, "/api/v1/account/mfa", out.Token, nil, &status)
	if !status.Enabled || !status.RequiredByPolicy {
		t.Fatalf("account/mfa %+v", status)
	}
	// So the last factor cannot be taken away.
	s.stepUp(out.Token, memberPassword, secret)
	res = s.call(http.MethodDelete, "/api/v1/account/mfa/totp", out.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "mfa_required_by_policy")

	// And the next sign-in is an ordinary second step.
	var again loginResult
	s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "dana@example.com", "password": memberPassword}, &again)
	if !again.MFARequired || again.MFAEnrollmentRequired {
		t.Fatalf("second login: %+v", again)
	}
}

// With admins, a member with no factor signs in normally.
func TestPolicyForAdminsLetsAMemberIn(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.member(admin)
	s.setSettings(admin, map[string]any{"requireMfa": "admins"})

	var member loginResult
	res := s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "dana@example.com", "password": memberPassword}, &member)
	if res.StatusCode != http.StatusOK || member.Token == "" || member.MFAEnrollmentRequired {
		t.Fatalf("member: %d %+v", res.StatusCode, member)
	}
	var superuser loginResult
	s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "admin@example.com", "password": "password1"}, &superuser)
	if !superuser.MFAEnrollmentRequired || superuser.Token != "" {
		t.Fatalf("administrator: %+v", superuser)
	}
}

// The two kinds of challenge are not interchangeable on the routes either,
// and an enrolment token is no bearer token.
func TestEnrolmentRoutesTakeOnlyTheirOwnToken(t *testing.T) {
	t.Parallel()
	// A server that can host passkeys, so the passkey routes answer about the
	// token rather than about the server.
	s := newPasskeyServer(t)
	admin := s.setup().Token
	s.member(admin)
	s.setSettings(admin, map[string]any{"requireMfa": "everyone"})

	var enrol loginResult
	s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "dana@example.com", "password": memberPassword}, &enrol)
	if !enrol.MFAEnrollmentRequired {
		t.Fatalf("login: %+v", enrol)
	}
	var setup api.TOTPSetupResponse
	s.call(http.MethodPost, "/api/v1/auth/mfa/enroll/totp", "", map[string]any{"mfaToken": enrol.MFAToken}, &setup)
	secret := decodeTOTPSecret(t, setup.Secret)
	code := totpCodeAt(secret, time.Now())

	// The enrolment token on the second-step routes.
	var bad httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/auth/mfa/totp", "",
		map[string]any{"mfaToken": enrol.MFAToken, "code": code}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "mfa_token_invalid")
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/recovery", "",
		map[string]any{"mfaToken": enrol.MFAToken, "code": "whatever"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "mfa_token_invalid")
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/passkey/options", "",
		map[string]any{"mfaToken": enrol.MFAToken}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "mfa_token_invalid")

	// Finish, then try the enrolment routes with the second-step token the
	// next sign-in hands out.
	var out api.EnrolledResponse
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/enroll/totp:confirm", "",
		map[string]any{"mfaToken": enrol.MFAToken, "code": code}, &out)
	if res.StatusCode != http.StatusOK || out.Token == "" {
		t.Fatalf("confirm: %d %+v", res.StatusCode, out)
	}
	var login loginResult
	s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "dana@example.com", "password": memberPassword}, &login)
	if !login.MFARequired {
		t.Fatalf("second login: %+v", login)
	}
	for _, path := range []string{"/api/v1/auth/mfa/enroll/totp", "/api/v1/auth/mfa/enroll/passkey/options"} {
		res = s.call(http.MethodPost, path, "", map[string]any{"mfaToken": login.MFAToken}, &bad)
		errorCode(t, res, &bad, http.StatusBadRequest, "mfa_token_invalid")
	}
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/enroll/totp:confirm", "",
		map[string]any{"mfaToken": login.MFAToken, "code": "000000"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "mfa_token_invalid")
	// Neither token resolves as a bearer.
	for _, token := range []string{enrol.MFAToken, login.MFAToken} {
		res = s.call(http.MethodGet, "/api/v1/auth/me", token, nil, &bad)
		errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	}
}

// Enrolling with a passkey inside the login flow, on a server that can host
// one: the same three shapes, and the session at the end says a passkey was
// the second step.
func TestEnrolPasskeyInsideLoginOverTheAPI(t *testing.T) {
	t.Parallel()
	s := newPasskeyServer(t)
	admin := s.setup().Token
	s.member(admin)
	s.setSettings(admin, map[string]any{"requireMfa": "everyone"})
	a := webauthntest.New(webauthnOrigin)

	var enrol loginResult
	s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "dana@example.com", "password": memberPassword}, &enrol)
	if !enrol.MFAEnrollmentRequired || !slices.Equal(enrol.Methods, []string{"passkey", "totp"}) {
		t.Fatalf("login: %+v", enrol)
	}
	var options creationOptions
	res := s.call(http.MethodPost, "/api/v1/auth/mfa/enroll/passkey/options", "",
		map[string]any{"mfaToken": enrol.MFAToken}, &options)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("options: %d", res.StatusCode)
	}
	_, response := a.Register(t, options.creation(), webauthntest.Ceremony{})
	var out api.EnrolledResponse
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/enroll/passkey", "",
		map[string]any{"mfaToken": enrol.MFAToken, "credential": json.RawMessage(response), "name": "ThinkPad"}, &out)
	if res.StatusCode != http.StatusOK || out.Token == "" || len(out.RecoveryCodes) != auth.RecoveryCodeCount {
		t.Fatalf("finish: %d %+v", res.StatusCode, out)
	}
	var me api.MeResponse
	s.call(http.MethodGet, "/api/v1/auth/me", out.Token, nil, &me)
	if !slices.Equal(me.AuthMethods, []string{"pwd", "passkey"}) {
		t.Fatalf("authMethods %v", me.AuthMethods)
	}
	var list api.PasskeyListResponse
	s.call(http.MethodGet, "/api/v1/account/passkeys", out.Token, nil, &list)
	if len(list.Passkeys) != 1 || list.Passkeys[0].Name != "ThinkPad" {
		t.Fatalf("passkeys %+v", list.Passkeys)
	}
}

// :reset-mfa takes every factor away, revokes the sessions and is refused for
// your own account.
func TestResetMFARoute(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	adminID := s.principalID(admin)
	danaID, member := s.member(admin)
	s.enrolTOTP(member)

	var bad httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/users/"+adminID+":reset-mfa", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "cannot_modify_self")
	res = s.call(http.MethodPost, "/api/v1/users/not-a-uuid:reset-mfa", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "user_not_found")
	res = s.call(http.MethodPost, "/api/v1/users/"+danaID+":reset-mfa", member, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")

	if res := s.call(http.MethodPost, "/api/v1/users/"+danaID+":reset-mfa", admin, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("reset: %d", res.StatusCode)
	}
	// Their session is gone and their factors with it.
	res = s.call(http.MethodGet, "/api/v1/auth/me", member, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	var again loginResult
	s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "dana@example.com", "password": memberPassword}, &again)
	if again.MFARequired || again.Token == "" {
		t.Fatalf("still in two steps: %+v", again)
	}

	// Under enforcement they enrol again at the next sign-in.
	s.setSettings(admin, map[string]any{"requireMfa": "everyone"})
	var enrol loginResult
	s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "dana@example.com", "password": memberPassword}, &enrol)
	if !enrol.MFAEnrollmentRequired {
		t.Fatalf("after the reset under enforcement: %+v", enrol)
	}
}

package server

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

func TestIdentitiesCRUD(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	var bad httpx.ErrorResponse

	var list api.IdentityListResponse
	res := s.call(http.MethodGet, "/api/v1/identities", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Identities) != 0 {
		t.Fatalf("empty list: %d %+v", res.StatusCode, list)
	}

	// Create returns the secret once; nothing else ever does.
	var created api.IdentityCreatedResponse
	res = s.call(http.MethodPost, "/api/v1/identities", tok, api.IdentityRequest{Name: "jellyfin"}, &created)
	if res.StatusCode != http.StatusCreated || created.Name != "jellyfin" || created.ClientSecret == "" || created.LastLoginAt != nil {
		t.Fatalf("create: %d %+v", res.StatusCode, created)
	}
	if _, err := uuid.Parse(created.ClientID); err != nil {
		t.Fatalf("client id %q is not a UUID", created.ClientID)
	}
	res = s.call(http.MethodPost, "/api/v1/identities", tok, api.IdentityRequest{Name: "jellyfin"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "identity_name_taken")
	res = s.call(http.MethodPost, "/api/v1/identities", tok, api.IdentityRequest{Name: " "}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "identity_name_empty")

	// An identity's record carries no access of its own: it is a name, a
	// client id, who made it and who owns it, and when it last signed in, and
	// the secret is never in it.
	var listed struct {
		Identities []map[string]json.RawMessage `json:"identities"`
	}
	s.call(http.MethodGet, "/api/v1/identities", tok, nil, &listed)
	if len(listed.Identities) != 1 {
		t.Fatalf("list: %+v", listed)
	}
	fields := slices.Sorted(maps.Keys(listed.Identities[0]))
	if strings.Join(fields, ",") != "clientId,createdAt,createdBy,id,lastLoginAt,name,organization,updatedAt" {
		t.Fatalf("identity fields: %v", fields)
	}
	var one api.IdentityResponse
	res = s.call(http.MethodGet, "/api/v1/identities/"+created.ID, tok, nil, &one)
	if res.StatusCode != http.StatusOK || one.ID != created.ID || one.ClientID != created.ClientID {
		t.Fatalf("get: %d %+v", res.StatusCode, one)
	}
	res = s.call(http.MethodGet, "/api/v1/identities/not-a-uuid", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "identity_not_found")
	res = s.call(http.MethodGet, "/api/v1/identities/"+uuid.NewString(), tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "identity_not_found")

	// Login with the secret; universal-auth-shaped response.
	var login api.IdentityLoginResponse
	res = s.call(http.MethodPost, "/api/v1/auth/identity/login", "", api.IdentityLoginRequest{ClientID: created.ClientID, ClientSecret: created.ClientSecret}, &login)
	if res.StatusCode != http.StatusOK || login.AccessToken == "" || login.ExpiresIn != 3600 || login.AccessTokenMaxTTL != 3600 || login.TokenType != "Bearer" {
		t.Fatalf("identity login: %d %+v", res.StatusCode, login)
	}
	res = s.call(http.MethodPost, "/api/v1/auth/identity/login", "", api.IdentityLoginRequest{ClientID: created.ClientID, ClientSecret: "wrong"}, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "invalid_credentials")
	var me api.MeResponse
	res = s.call(http.MethodGet, "/api/v1/auth/me", login.AccessToken, nil, &me)
	if res.StatusCode != http.StatusOK || me.Type != model.PrincipalIdentity || me.Name != "jellyfin" || me.ClientID != created.ClientID {
		t.Fatalf("me: %d %+v", res.StatusCode, me)
	}
	s.call(http.MethodGet, "/api/v1/identities/"+created.ID, tok, nil, &one)
	if one.LastLoginAt == nil {
		t.Fatal("last login not recorded")
	}

	// Patch: the name is the only field there is; a token issued earlier sees it.
	name := "Jellyfin"
	res = s.call(http.MethodPatch, "/api/v1/identities/"+created.ID, tok, api.PatchIdentityRequest{Name: &name}, &one)
	if res.StatusCode != http.StatusOK || one.Name != "Jellyfin" || one.ClientID != created.ClientID {
		t.Fatalf("rename: %d %+v", res.StatusCode, one)
	}
	s.call(http.MethodGet, "/api/v1/auth/me", login.AccessToken, nil, &me)
	if me.Name != "Jellyfin" {
		t.Fatalf("token did not see the patch: %+v", me)
	}
	res = s.call(http.MethodPatch, "/api/v1/identities/"+created.ID, tok, map[string]any{}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")

	// Rotate: old secret fails, new one works, the earlier token still lives.
	var rotated api.IdentityCreatedResponse
	res = s.call(http.MethodPost, "/api/v1/identities/"+created.ID+"/rotate", tok, nil, &rotated)
	if res.StatusCode != http.StatusOK || rotated.ClientSecret == "" || rotated.ClientSecret == created.ClientSecret || rotated.ClientID != created.ClientID {
		t.Fatalf("rotate: %d %+v", res.StatusCode, rotated)
	}
	res = s.call(http.MethodPost, "/api/v1/auth/identity/login", "", api.IdentityLoginRequest{ClientID: created.ClientID, ClientSecret: created.ClientSecret}, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "invalid_credentials")
	if res := s.call(http.MethodPost, "/api/v1/auth/identity/login", "", api.IdentityLoginRequest{ClientID: created.ClientID, ClientSecret: rotated.ClientSecret}, &login); res.StatusCode != http.StatusOK {
		t.Fatalf("login after rotate: %d", res.StatusCode)
	}

	// Identities may not manage identities.
	res = s.call(http.MethodGet, "/api/v1/identities", login.AccessToken, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")
	res = s.call(http.MethodPost, "/api/v1/identities", login.AccessToken, api.IdentityRequest{Name: "evil"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")

	// Delete revokes the identity's tokens.
	if res := s.call(http.MethodDelete, "/api/v1/identities/"+created.ID, tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	res = s.call(http.MethodGet, "/api/v1/auth/me", login.AccessToken, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	res = s.call(http.MethodDelete, "/api/v1/identities/"+created.ID, tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "identity_not_found")
}

// An identity reaches a project through its memberships, like every other
// principal: what it holds there is the whole of what it may do.
func TestAnIdentityIsScopedByItsMemberships(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	for _, kv := range [][2]string{{"jellyfin/DB_PASSWORD", "jf-db"}, {"jellyfin/API_KEY", "jf-api"}, {"homeassistant/TOKEN", "ha-token"}, {"shared/TZ", "UTC"}} {
		if res := s.call(http.MethodPut, dev+"/secrets/"+kv[0], tok, map[string]any{"value": kv[1], "createFolders": true}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("seed %s: %d", kv[0], res.StatusCode)
		}
	}
	var created api.IdentityCreatedResponse
	s.call(http.MethodPost, "/api/v1/identities", tok, api.IdentityRequest{Name: "jellyfin"}, &created)
	var login api.IdentityLoginResponse
	s.call(http.MethodPost, "/api/v1/auth/identity/login", "", api.IdentityLoginRequest{ClientID: created.ClientID, ClientSecret: created.ClientSecret}, &login)
	itok := login.AccessToken
	var bad httpx.ErrorResponse

	// Before it is a member the project is not there, whichever route it asks.
	for _, path := range []string{dev + "/secrets?recursive=true", homelabFolders, "/api/v1/projects/homelab"} {
		res := s.call(http.MethodGet, path, itok, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	}

	// As a viewer it reads everything in the project.
	s.addMemberOfKind(tok, "homelab", "identity", created.ID, "viewer")
	var list api.SecretListResponse
	s.call(http.MethodGet, dev+"/secrets?recursive=true", itok, nil, &list)
	keys := make([]string, 0, len(list.Secrets))
	for _, sec := range list.Secrets {
		keys = append(keys, strings.TrimPrefix(sec.Path+"/"+sec.Key, "/"))
	}
	if strings.Join(keys, ",") != "homeassistant/TOKEN,jellyfin/API_KEY,jellyfin/DB_PASSWORD,shared/TZ" {
		t.Fatalf("list as a viewer: %v", keys)
	}
	var exp api.ExportSecretsResponse
	s.call(http.MethodPost, dev+"/secrets:export", itok, nil, &exp)
	if len(exp.Secrets) != 4 || exp.Secrets[0].Value != "ha-token" {
		t.Fatalf("export as a viewer: %+v", exp)
	}
	var val api.SecretValueResponse
	if res := s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", itok, nil, &val); res.StatusCode != http.StatusOK || plain(val) != "jf-db" {
		t.Fatalf("get: %d %+v", res.StatusCode, val)
	}

	// A viewer changes nothing, and the refusal says what was refused. A write
	// to a caller who holds neither create nor edit is refused before the
	// server looks at whether the key is there, so the action it names is
	// create; which of the two applies is settled only once that is known.
	res := s.call(http.MethodPut, dev+"/secrets/jellyfin/DB_PASSWORD", itok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	if bad.Error.Params["subject"] != "secrets" || bad.Error.Params["action"] != "create" {
		t.Fatalf("refusal params: %v", bad.Error.Params)
	}
	res = s.call(http.MethodDelete, dev+"/secrets/jellyfin/DB_PASSWORD", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	if res := s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", tok, nil, &val); res.StatusCode != http.StatusOK || val.Version != 1 {
		t.Fatalf("a refused write changed something: %+v", val)
	}

	// As a Developer it writes, which is what an identity in a deployment
	// pipeline needs.
	var membership api.MembershipResponse
	var listed api.MembershipListResponse
	s.call(http.MethodGet, "/api/v1/projects/homelab/memberships?type=identity", tok, nil, &listed)
	if len(listed.Memberships) != 1 {
		t.Fatalf("memberships: %+v", listed)
	}
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab/memberships/"+listed.Memberships[0].ID, tok,
		map[string]any{"roles": []map[string]any{{"role": "member"}}}, &membership)
	if res.StatusCode != http.StatusOK || len(membership.Roles) != 1 || membership.Roles[0].Role != "member" {
		t.Fatalf("promote the identity: %d %+v", res.StatusCode, membership)
	}
	if res := s.call(http.MethodPut, dev+"/secrets/jellyfin/NEW", itok, map[string]string{"value": "x"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("write as a Developer: %d", res.StatusCode)
	}
	// Taking the membership away takes effect on the next request.
	if res := s.call(http.MethodDelete, "/api/v1/projects/homelab/memberships/"+listed.Memberships[0].ID, tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("remove the membership: %d", res.StatusCode)
	}
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
}

// Making a machine identity is a grant: a member without identity: create is
// refused naming it, a member granted it makes one and manages only their
// own, and the administrator manages every one. /auth/me and /account carry
// the resolved answer so a client offers the button rather than working the
// rule out.
func TestCreatingAnIdentityIsAGrantOverHTTP(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	id, member := s.member(admin)
	var bad httpx.ErrorResponse

	var me api.MeResponse
	s.call(http.MethodGet, "/api/v1/auth/me", admin, nil, &me)
	if !me.CanCreateIdentities {
		t.Fatalf("the administrator's me: %+v", me)
	}
	s.call(http.MethodGet, "/api/v1/auth/me", member, nil, &me)
	if me.CanCreateIdentities {
		t.Fatalf("the member's me before the grant: %+v", me)
	}
	res := s.call(http.MethodPost, "/api/v1/identities", member, api.IdentityRequest{Name: "danas-bot"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	if bad.Error.Params["subject"] != "identity" || bad.Error.Params["action"] != "create" {
		t.Fatalf("params %+v", bad.Error.Params)
	}

	var adminBot api.IdentityCreatedResponse
	s.call(http.MethodPost, "/api/v1/identities", admin, api.IdentityRequest{Name: "admins-bot"}, &adminBot)
	if adminBot.CreatedBy == nil || adminBot.CreatedBy.Name != "Ada Lovelace" {
		t.Fatalf("the administrator's: %+v", adminBot)
	}

	s.grant(admin, id, map[string]any{"permissions": []map[string]any{{"subject": "identity", "action": []string{"create"}}}})
	s.call(http.MethodGet, "/api/v1/auth/me", member, nil, &me)
	if !me.CanCreateIdentities || me.CanCreateProjects {
		t.Fatalf("the member's me after the grant: %+v", me)
	}
	var account api.AccountResponse
	s.call(http.MethodGet, "/api/v1/account", member, nil, &account)
	if !account.User.CanCreateIdentities {
		t.Fatalf("the member's account after the grant: %+v", account.User)
	}

	var mine api.IdentityCreatedResponse
	res = s.call(http.MethodPost, "/api/v1/identities", member, api.IdentityRequest{Name: "danas-bot"}, &mine)
	if res.StatusCode != http.StatusCreated || mine.CreatedBy == nil || mine.CreatedBy.ID != id {
		t.Fatalf("granted: %d %+v", res.StatusCode, mine)
	}

	var list api.IdentityListResponse
	s.call(http.MethodGet, "/api/v1/identities", member, nil, &list)
	if len(list.Identities) != 1 || list.Identities[0].ID != mine.ID || list.TotalCount != 1 {
		t.Fatalf("the member's listing: %+v", list)
	}
	name := "taken-over"
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/identities/" + adminBot.ID},
		{http.MethodPatch, "/api/v1/identities/" + adminBot.ID},
		{http.MethodPost, "/api/v1/identities/" + adminBot.ID + "/rotate"},
		{http.MethodDelete, "/api/v1/identities/" + adminBot.ID},
	} {
		res := s.call(tc.method, tc.path, member, api.PatchIdentityRequest{Name: &name}, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "identity_not_found")
	}
	if res := s.call(http.MethodPost, "/api/v1/identities/"+mine.ID+"/rotate", member, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("rotating their own: %d", res.StatusCode)
	}

	s.call(http.MethodGet, "/api/v1/identities", admin, nil, &list)
	if list.TotalCount != 2 {
		t.Fatalf("the administrator's listing: %+v", list)
	}
	if res := s.call(http.MethodDelete, "/api/v1/identities/"+mine.ID, admin, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("the administrator deleting the member's: %d", res.StatusCode)
	}
}

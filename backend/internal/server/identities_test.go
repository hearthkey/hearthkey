package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

func TestIdentitiesCRUD(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	var bad httpx.ErrorResponse

	var list IdentityListResponse
	res := s.call(http.MethodGet, "/api/v1/identities", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Identities) != 0 {
		t.Fatalf("empty list: %d %+v", res.StatusCode, list)
	}

	// Create returns the secret once; nothing else ever does.
	var created IdentityCreatedResponse
	res = s.call(http.MethodPost, "/api/v1/identities", tok, createIdentityRequest{Name: "jellyfin", AllowPatterns: model.AllowPatterns{"jellyfin/*", "shared/TZ"}}, &created)
	if res.StatusCode != http.StatusCreated || created.Name != "jellyfin" || created.ClientSecret == "" || created.LastLoginAt != nil || len(created.AllowPatterns) != 2 {
		t.Fatalf("create: %d %+v", res.StatusCode, created)
	}
	if _, err := uuid.Parse(created.ClientID); err != nil {
		t.Fatalf("client id %q is not a UUID", created.ClientID)
	}
	res = s.call(http.MethodPost, "/api/v1/identities", tok, createIdentityRequest{Name: "jellyfin"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "identity_name_taken")
	res = s.call(http.MethodPost, "/api/v1/identities", tok, createIdentityRequest{Name: " "}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "identity_name_empty")
	res = s.call(http.MethodPost, "/api/v1/identities", tok, createIdentityRequest{Name: "x", AllowPatterns: model.AllowPatterns{"bad pattern"}}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "pattern_invalid")
	if bad.Error.Params["pattern"] != "bad pattern" {
		t.Fatalf("pattern_invalid params %+v", bad.Error.Params)
	}

	raw := map[string]json.RawMessage{}
	s.call(http.MethodGet, "/api/v1/identities", tok, nil, &raw)
	if body := string(raw["identities"]); strings.Contains(body, "clientSecret") || strings.Contains(body, created.ClientSecret) || !strings.Contains(body, `"allowPatterns":["jellyfin/*","shared/TZ"]`) {
		t.Fatalf("list: %s", body)
	}
	var one IdentityResponse
	res = s.call(http.MethodGet, "/api/v1/identities/"+created.ID, tok, nil, &one)
	if res.StatusCode != http.StatusOK || one.ID != created.ID || one.ClientID != created.ClientID {
		t.Fatalf("get: %d %+v", res.StatusCode, one)
	}
	res = s.call(http.MethodGet, "/api/v1/identities/not-a-uuid", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "identity_not_found")
	res = s.call(http.MethodGet, "/api/v1/identities/"+uuid.NewString(), tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "identity_not_found")

	// Login with the secret; universal-auth-shaped response.
	var login IdentityLoginResponse
	res = s.call(http.MethodPost, "/api/v1/auth/identity/login", "", identityLoginRequest{ClientID: created.ClientID, ClientSecret: created.ClientSecret}, &login)
	if res.StatusCode != http.StatusOK || login.AccessToken == "" || login.ExpiresIn != 3600 || login.AccessTokenMaxTTL != 3600 || login.TokenType != "Bearer" {
		t.Fatalf("identity login: %d %+v", res.StatusCode, login)
	}
	res = s.call(http.MethodPost, "/api/v1/auth/identity/login", "", identityLoginRequest{ClientID: created.ClientID, ClientSecret: "wrong"}, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "invalid_credentials")
	var me MeResponse
	res = s.call(http.MethodGet, "/api/v1/auth/me", login.AccessToken, nil, &me)
	if res.StatusCode != http.StatusOK || me.Type != model.PrincipalIdentity || me.Name != "jellyfin" || me.ClientID != created.ClientID {
		t.Fatalf("me: %d %+v", res.StatusCode, me)
	}
	s.call(http.MethodGet, "/api/v1/identities/"+created.ID, tok, nil, &one)
	if one.LastLoginAt == nil {
		t.Fatal("last login not recorded")
	}

	// Patch: rename, then replace patterns; a token issued earlier sees them.
	name := "Jellyfin"
	res = s.call(http.MethodPatch, "/api/v1/identities/"+created.ID, tok, patchIdentityRequest{Name: &name}, &one)
	if res.StatusCode != http.StatusOK || one.Name != "Jellyfin" || len(one.AllowPatterns) != 2 {
		t.Fatalf("rename: %d %+v", res.StatusCode, one)
	}
	pats := model.AllowPatterns{"shared/*"}
	res = s.call(http.MethodPatch, "/api/v1/identities/"+created.ID, tok, patchIdentityRequest{AllowPatterns: &pats}, &one)
	if res.StatusCode != http.StatusOK || one.Name != "Jellyfin" || len(one.AllowPatterns) != 1 || one.AllowPatterns[0] != "shared/*" {
		t.Fatalf("patterns: %d %+v", res.StatusCode, one)
	}
	s.call(http.MethodGet, "/api/v1/auth/me", login.AccessToken, nil, &me)
	if len(me.AllowPatterns) != 1 || me.AllowPatterns[0] != "shared/*" || me.Name != "Jellyfin" {
		t.Fatalf("token did not see the patch: %+v", me)
	}
	res = s.call(http.MethodPatch, "/api/v1/identities/"+created.ID, tok, map[string]any{}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")
	empty := model.AllowPatterns{}
	res = s.call(http.MethodPatch, "/api/v1/identities/"+created.ID, tok, patchIdentityRequest{AllowPatterns: &empty}, &one)
	if res.StatusCode != http.StatusOK || len(one.AllowPatterns) != 0 {
		t.Fatalf("clear patterns: %d %+v", res.StatusCode, one)
	}

	// Rotate: old secret fails, new one works, the earlier token still lives.
	var rotated IdentityCreatedResponse
	res = s.call(http.MethodPost, "/api/v1/identities/"+created.ID+"/rotate", tok, nil, &rotated)
	if res.StatusCode != http.StatusOK || rotated.ClientSecret == "" || rotated.ClientSecret == created.ClientSecret || rotated.ClientID != created.ClientID {
		t.Fatalf("rotate: %d %+v", res.StatusCode, rotated)
	}
	res = s.call(http.MethodPost, "/api/v1/auth/identity/login", "", identityLoginRequest{ClientID: created.ClientID, ClientSecret: created.ClientSecret}, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "invalid_credentials")
	if res := s.call(http.MethodPost, "/api/v1/auth/identity/login", "", identityLoginRequest{ClientID: created.ClientID, ClientSecret: rotated.ClientSecret}, &login); res.StatusCode != http.StatusOK {
		t.Fatalf("login after rotate: %d", res.StatusCode)
	}

	// Identities may not manage identities.
	res = s.call(http.MethodGet, "/api/v1/identities", login.AccessToken, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")
	res = s.call(http.MethodPost, "/api/v1/identities", login.AccessToken, createIdentityRequest{Name: "evil"}, &bad)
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

// The milestone's acceptance check: an identity with jellyfin/* cannot read
// homeassistant/* and cannot write anything.
func TestIdentityScopeIsEnforced(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	for _, kv := range [][2]string{{"jellyfin/DB_PASSWORD", "jf-db"}, {"jellyfin/API_KEY", "jf-api"}, {"homeassistant/TOKEN", "ha-token"}, {"shared/TZ", "UTC"}} {
		if res := s.call(http.MethodPut, dev+"/secrets/"+kv[0], tok, map[string]any{"value": kv[1], "createFolders": true}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("seed %s: %d", kv[0], res.StatusCode)
		}
	}
	var created IdentityCreatedResponse
	s.call(http.MethodPost, "/api/v1/identities", tok, createIdentityRequest{Name: "jellyfin", AllowPatterns: model.AllowPatterns{"jellyfin/*", "shared/TZ"}}, &created)
	var login IdentityLoginResponse
	s.call(http.MethodPost, "/api/v1/auth/identity/login", "", identityLoginRequest{ClientID: created.ClientID, ClientSecret: created.ClientSecret}, &login)
	itok := login.AccessToken
	var bad httpx.ErrorResponse

	// List and export show only the allowed keys.
	var list SecretListResponse
	s.call(http.MethodGet, dev+"/secrets?recursive=true", itok, nil, &list)
	keys := make([]string, 0, len(list.Secrets))
	for _, sec := range list.Secrets {
		keys = append(keys, strings.TrimPrefix(sec.Path+"/"+sec.Key, "/"))
	}
	if strings.Join(keys, ",") != "jellyfin/API_KEY,jellyfin/DB_PASSWORD,shared/TZ" {
		t.Fatalf("list as identity: %v", keys)
	}
	var exp ExportResponse
	s.call(http.MethodPost, dev+"/secrets:export", itok, nil, &exp)
	if len(exp.Secrets) != 3 || exp.Secrets[0].Value != "jf-api" || exp.Secrets[2].Key != "TZ" || exp.Secrets[2].Path != "/shared" {
		t.Fatalf("export as identity: %+v", exp)
	}
	s.call(http.MethodPost, dev+"/secrets:export", itok, ExportRequest{Paths: []string{"/homeassistant"}}, &exp)
	if len(exp.Secrets) != 0 {
		t.Fatalf("export outside scope: %+v", exp)
	}

	// Reads: in scope yes, out of scope indistinguishable from missing.
	var val SecretValueResponse
	if res := s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", itok, nil, &val); res.StatusCode != http.StatusOK || val.Value != "jf-db" {
		t.Fatalf("get in scope: %d %+v", res.StatusCode, val)
	}
	res := s.call(http.MethodGet, dev+"/secrets/homeassistant/TOKEN", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodGet, dev+"/secrets/homeassistant/TOKEN/versions", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")

	// Writes: refused even inside the allowed patterns.
	res = s.call(http.MethodPut, dev+"/secrets/jellyfin/DB_PASSWORD", itok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")
	res = s.call(http.MethodPut, dev+"/secrets/jellyfin/NEW", itok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")
	res = s.call(http.MethodDelete, dev+"/secrets/jellyfin/DB_PASSWORD", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")
	if res := s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", tok, nil, &val); res.StatusCode != http.StatusOK || val.Version != 1 {
		t.Fatalf("secret changed by identity: %+v", val)
	}
}

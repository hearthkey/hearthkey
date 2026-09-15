package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/config"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

func TestSecretsWithoutKeyRing(t *testing.T) {
	ts := newTestServer(t)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/secrets", nil)
	req.Header.Set("Authorization", "Bearer x")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestSecretsCRUD(t *testing.T) {
	s := newDBServer(t)
	sess := s.setup()
	tok := sess.Token

	// Empty list.
	var list SecretListResponse
	res := s.call(http.MethodGet, "/api/v1/secrets", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Secrets) != 0 || list.Limit != store.MaxListRows || list.Truncated {
		t.Fatalf("empty list: %d %+v", res.StatusCode, list)
	}

	// Create, then update, then no-op.
	var sec SecretResponse
	res = s.call(http.MethodPut, "/api/v1/secrets/jellyfin/DB_PASSWORD", tok, map[string]string{"value": "hunter2", "comment": "db"}, &sec)
	if res.StatusCode != http.StatusCreated || sec.Key != "jellyfin/DB_PASSWORD" || sec.Version != 1 || sec.Comment != "db" {
		t.Fatalf("create: %d %+v", res.StatusCode, sec)
	}
	res = s.call(http.MethodPut, "/api/v1/secrets/jellyfin/DB_PASSWORD", tok, map[string]string{"value": "hunter3"}, &sec)
	if res.StatusCode != http.StatusOK || sec.Version != 2 || sec.Comment != "db" {
		t.Fatalf("update: %d %+v", res.StatusCode, sec)
	}
	res = s.call(http.MethodPut, "/api/v1/secrets/jellyfin/DB_PASSWORD", tok, map[string]string{"value": "hunter3"}, &sec)
	if res.StatusCode != http.StatusOK || sec.Version != 2 {
		t.Fatalf("idempotent: %d %+v", res.StatusCode, sec)
	}
	s.call(http.MethodPut, "/api/v1/secrets/shared/TZ", tok, map[string]string{"value": "UTC"}, nil)

	// Validation.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodPut, "/api/v1/secrets/jellyfin/DB_PASSWORD", tok, map[string]string{"comment": "no value"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "value_required")
	res = s.call(http.MethodPut, "/api/v1/secrets/bad%20key", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_whitespace")
	res = s.call(http.MethodPut, "/api/v1/secrets/big", tok, map[string]string{"value": strings.Repeat("x", model.MaxValueSize+1)}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "value_too_large")
	if bad.Error.Params["max"] != float64(model.MaxValueSize) {
		t.Fatalf("value_too_large params %+v", bad.Error.Params)
	}
	res = s.call(http.MethodPut, "/api/v1/secrets/"+strings.Repeat("k", model.MaxKeyLength+1), tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_too_long")
	if bad.Error.Params["max"] != float64(model.MaxKeyLength) {
		t.Fatalf("key_too_long params %+v", bad.Error.Params)
	}

	// Read current and historical values.
	var val SecretValueResponse
	res = s.call(http.MethodGet, "/api/v1/secrets/jellyfin/DB_PASSWORD", tok, nil, &val)
	if res.StatusCode != http.StatusOK || val.Value != "hunter3" || val.Version != 2 || val.CurrentVersion != 2 || val.CreatedBy.ID.String() != sess.User.ID || val.Comment != "db" {
		t.Fatalf("get: %d %+v", res.StatusCode, val)
	}
	res = s.call(http.MethodGet, "/api/v1/secrets/jellyfin/DB_PASSWORD?version=1", tok, nil, &val)
	if res.StatusCode != http.StatusOK || val.Value != "hunter2" || val.Version != 1 || val.CurrentVersion != 2 {
		t.Fatalf("get v1: %d %+v", res.StatusCode, val)
	}
	res = s.call(http.MethodGet, "/api/v1/secrets/jellyfin/DB_PASSWORD?version=7", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodGet, "/api/v1/secrets/jellyfin/DB_PASSWORD?version=zero", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "version_invalid")
	res = s.call(http.MethodGet, "/api/v1/secrets/nope", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")

	// History.
	var hist SecretVersionsResponse
	res = s.call(http.MethodGet, "/api/v1/secrets/jellyfin/DB_PASSWORD/versions", tok, nil, &hist)
	if res.StatusCode != http.StatusOK || hist.Key != "jellyfin/DB_PASSWORD" || hist.CurrentVersion != 2 || len(hist.Versions) != 2 || hist.Versions[0].Version != 2 || hist.Versions[0].CreatedByName != "Ada Lovelace" {
		t.Fatalf("versions: %d %+v", res.StatusCode, hist)
	}
	res = s.call(http.MethodPut, "/api/v1/secrets/jellyfin/DB_PASSWORD/versions", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusMethodNotAllowed, "versions_read_only")

	// List with prefix.
	res = s.call(http.MethodGet, "/api/v1/secrets?prefix=jellyfin/", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Secrets) != 1 || list.Secrets[0].Key != "jellyfin/DB_PASSWORD" || list.Secrets[0].Version != 2 {
		t.Fatalf("list prefix: %d %+v", res.StatusCode, list)
	}
	raw := map[string]json.RawMessage{}
	s.call(http.MethodGet, "/api/v1/secrets", tok, nil, &raw)
	if strings.Contains(string(raw["secrets"]), "hunter") {
		t.Fatal("list leaks values")
	}

	// Export.
	var exp ExportResponse
	res = s.call(http.MethodPost, "/api/v1/secrets:export", tok, ExportRequest{Prefixes: []string{"jellyfin/", "shared/"}}, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 2 || exp.Secrets[0].Value != "hunter3" || exp.Secrets[1].Key != "shared/TZ" {
		t.Fatalf("export: %d %+v", res.StatusCode, exp)
	}
	res = s.call(http.MethodPost, "/api/v1/secrets:export", tok, nil, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 2 {
		t.Fatalf("export all: %d %+v", res.StatusCode, exp)
	}
	// The prefix list is bounded in count and length before it reaches the database.
	var body httpx.ErrorResponse
	res = s.call(http.MethodPost, "/api/v1/secrets:export", tok, ExportRequest{Prefixes: make([]string, MaxExportPrefixes+1)}, &body)
	errorCode(t, res, &body, http.StatusBadRequest, "too_many_prefixes")
	res = s.call(http.MethodPost, "/api/v1/secrets:export", tok, ExportRequest{Prefixes: []string{strings.Repeat("a", model.MaxKeyLength+1)}}, &body)
	errorCode(t, res, &body, http.StatusBadRequest, "prefix_too_long")
	res = s.call(http.MethodPost, "/api/v1/secrets:export", tok, ExportRequest{Prefixes: make([]string, MaxExportPrefixes)}, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 2 {
		t.Fatalf("export with empty prefixes: %d %+v", res.StatusCode, exp)
	}

	// Delete, then the key is gone and its history with it.
	if res := s.call(http.MethodDelete, "/api/v1/secrets/jellyfin/DB_PASSWORD", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	res = s.call(http.MethodDelete, "/api/v1/secrets/jellyfin/DB_PASSWORD", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodGet, "/api/v1/secrets/jellyfin/DB_PASSWORD", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodGet, "/api/v1/secrets/jellyfin/DB_PASSWORD/versions", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodPut, "/api/v1/secrets/jellyfin/DB_PASSWORD", tok, map[string]string{"value": "fresh"}, &sec)
	if res.StatusCode != http.StatusCreated || sec.Version != 1 {
		t.Fatalf("recreate: %d %+v", res.StatusCode, sec)
	}

	// Unauthenticated.
	res = s.call(http.MethodGet, "/api/v1/secrets", "", nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
}

// A percent-encoded slash keeps a key whose last segment is "versions"
// addressable as a secret rather than as the history sub-resource.
func TestSecretKeyNamedVersions(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	var sec SecretResponse
	res := s.call(http.MethodPut, "/api/v1/secrets/app%2Fversions", tok, map[string]string{"value": "1.2.3"}, &sec)
	if res.StatusCode != http.StatusCreated || sec.Key != "app/versions" {
		t.Fatalf("create: %d %+v", res.StatusCode, sec)
	}
	var val SecretValueResponse
	res = s.call(http.MethodGet, "/api/v1/secrets/app%2Fversions", tok, nil, &val)
	if res.StatusCode != http.StatusOK || val.Value != "1.2.3" {
		t.Fatalf("get: %d %+v", res.StatusCode, val)
	}
	var hist SecretVersionsResponse
	res = s.call(http.MethodGet, "/api/v1/secrets/app%2Fversions/versions", tok, nil, &hist)
	if res.StatusCode != http.StatusOK || hist.Key != "app/versions" || len(hist.Versions) != 1 {
		t.Fatalf("versions: %d %+v", res.StatusCode, hist)
	}
	// Unencoded, the same path is the history of "app", which does not exist.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/secrets/app/versions", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
}

func TestIdentitySecretsAccess(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	for _, k := range []string{"jellyfin/DB_PASSWORD", "homeassistant/TOKEN", "shared/TZ"} {
		if res := s.call(http.MethodPut, "/api/v1/secrets/"+k, tok, map[string]string{"value": "v:" + k}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("put %s: %d", k, res.StatusCode)
		}
	}
	ctx := context.Background()
	var identityID model.Identity
	if err := s.pool.QueryRow(ctx, "INSERT INTO identities (name, client_secret_hash, allow_patterns) VALUES ('jellyfin', '$h', '{jellyfin/*,shared/TZ}') RETURNING id").Scan(&identityID.ID); err != nil {
		t.Fatal(err)
	}
	itok, hash, _ := auth.NewToken()
	if _, err := store.New(s.pool).InsertAccessToken(ctx, hash, model.Principal{Type: model.PrincipalIdentity, ID: identityID.ID}, time.Now(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	var list SecretListResponse
	res := s.call(http.MethodGet, "/api/v1/secrets", itok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Secrets) != 2 || list.Secrets[0].Key != "jellyfin/DB_PASSWORD" || list.Secrets[1].Key != "shared/TZ" {
		t.Fatalf("identity list: %d %+v", res.StatusCode, list)
	}
	var val SecretValueResponse
	if res := s.call(http.MethodGet, "/api/v1/secrets/jellyfin/DB_PASSWORD", itok, nil, &val); res.StatusCode != http.StatusOK || val.Value != "v:jellyfin/DB_PASSWORD" {
		t.Fatalf("identity get: %d %+v", res.StatusCode, val)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/secrets/homeassistant/TOKEN", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodGet, "/api/v1/secrets/homeassistant/TOKEN/versions", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	var exp ExportResponse
	if res := s.call(http.MethodPost, "/api/v1/secrets:export", itok, nil, &exp); res.StatusCode != http.StatusOK || len(exp.Secrets) != 2 {
		t.Fatalf("identity export: %d %+v", res.StatusCode, exp)
	}
	res = s.call(http.MethodPut, "/api/v1/secrets/jellyfin/NEW", itok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")
	res = s.call(http.MethodDelete, "/api/v1/secrets/jellyfin/DB_PASSWORD", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")
	if res := s.call(http.MethodGet, "/api/v1/secrets/jellyfin/DB_PASSWORD", tok, nil, &val); res.StatusCode != http.StatusOK {
		t.Fatalf("still there for the user: %d", res.StatusCode)
	}
}

// A relaxed key policy accepts what the default refuses, reports the
// warn-level checks in the response and the log, and leaves reads alone.
func TestSecretsKeyPolicy(t *testing.T) {
	policy := model.DefaultKeyPolicy()
	policy[model.CheckColon] = model.LevelWarn
	policy[model.CheckNonASCII] = model.LevelOff
	policy[model.CheckUppercase] = model.LevelWarn
	s := newDBServerWith(t, config.Config{KeyPolicy: policy})
	tok := s.setup().Token

	// The first attempt is refused with the warnings and writes nothing.
	var bad httpx.ErrorResponse
	res := s.call(http.MethodPut, "/api/v1/secrets/db:h%C3%B6st", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_acknowledgement_required")
	flagged, _ := bad.Error.Params["warnings"].([]any)
	if len(flagged) != 2 {
		t.Fatalf("warnings in params: %+v", bad.Error.Params)
	}
	first, _ := flagged[0].(map[string]any)
	if first["code"] != "key_colon" || first["params"].(map[string]any)["found"] != ":" || flagged[1].(map[string]any)["code"] != "key_not_uppercase" {
		t.Fatalf("warnings %+v", flagged)
	}
	res = s.call(http.MethodGet, "/api/v1/secrets/db:h%C3%B6st", tok, nil, nil)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("refused write still created the secret: %d", res.StatusCode)
	}

	// Acknowledged, it is written and the warnings come back with it.
	var put PutSecretResponse
	res = s.call(http.MethodPut, "/api/v1/secrets/db:h%C3%B6st", tok, map[string]any{"value": "x", "acknowledgeWarnings": true}, &put)
	if res.StatusCode != http.StatusCreated || put.Key != "db:höst" {
		t.Fatalf("relaxed create: %d %+v", res.StatusCode, put)
	}
	if len(put.Warnings) != 2 || put.Warnings[0].Code != "key_colon" || put.Warnings[0].Params["found"] != ":" || put.Warnings[1].Code != "key_not_uppercase" {
		t.Fatalf("warnings %+v", put.Warnings)
	}
	if logs := s.logs.String(); !strings.Contains(logs, "secret key check") || !strings.Contains(logs, "code=key_colon") {
		t.Fatalf("warning not logged:\n%s", logs)
	}
	// A clean key carries no warnings field at all.
	var raw map[string]json.RawMessage
	res = s.call(http.MethodPut, "/api/v1/secrets/CLEAN", tok, map[string]string{"value": "x"}, &raw)
	if _, present := raw["warnings"]; res.StatusCode != http.StatusCreated || present {
		t.Fatalf("clean key: %d %v", res.StatusCode, raw)
	}
	// Error-level checks still refuse, naming the check, acknowledged or not.
	res = s.call(http.MethodPut, "/api/v1/secrets/X%3D1", tok, map[string]any{"value": "x", "acknowledgeWarnings": true}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_shell_chars")
	res = s.call(http.MethodPut, "/api/v1/secrets/X%3D1", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_shell_chars")
	if bad.Error.Params["found"] != "=" {
		t.Fatalf("key_shell_chars params %+v", bad.Error.Params)
	}
	res = s.call(http.MethodPut, "/api/v1/secrets/a%2F*", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_wildcard")

	// Reads and deletes apply only the rules no policy can turn off, so the
	// relaxed key stays reachable.
	var val SecretValueResponse
	res = s.call(http.MethodGet, "/api/v1/secrets/db:h%C3%B6st", tok, nil, &val)
	if res.StatusCode != http.StatusOK || val.Value != "x" {
		t.Fatalf("read relaxed key: %d %+v", res.StatusCode, val)
	}
	res = s.call(http.MethodDelete, "/api/v1/secrets/db:h%C3%B6st", tok, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete relaxed key: %d", res.StatusCode)
	}

	// Identity patterns follow the same policy.
	var ident IdentityCreatedResponse
	res = s.call(http.MethodPost, "/api/v1/identities", tok, map[string]any{"name": "db", "allowPatterns": []string{"db:*"}}, &ident)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("relaxed pattern: %d", res.StatusCode)
	}
	res = s.call(http.MethodPost, "/api/v1/identities", tok, map[string]any{"name": "shell", "allowPatterns": []string{"x=*"}}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "pattern_invalid")
	if bad.Error.Params["reason"] != "key_shell_chars" || bad.Error.Params["pattern"] != "x=*" {
		t.Fatalf("pattern_invalid params %+v", bad.Error.Params)
	}
}

package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// dev is the path prefix of one environment of one project: every secret
// route hangs below it.
const dev = "/api/v1/projects/homelab/environments/dev"

// homelabFolders is the folder tree of the same project, which every one of
// its environments shares.
const homelabFolders = "/api/v1/projects/homelab/folders"

// write is a PUT body that creates the folders of the address on the way.
func write(value string) map[string]any {
	return map[string]any{"value": value, "createFolders": true}
}

// plain is the value a response carried. The field is absent exactly when the
// caller may describe the secret and not read it, which is what
// secretValueHidden says beside it.
func plain(v api.SecretValueResponse) string {
	if v.Value == nil {
		return ""
	}
	return *v.Value
}

func TestSecretsWithoutKeyRing(t *testing.T) {
	ts := newTestServer(t)
	for _, path := range []string{dev + "/secrets", homelabFolders} {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+path, nil)
		req.Header.Set("Authorization", "Bearer x")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("%s: status %d", path, res.StatusCode)
		}
	}
}

// The flat routes are gone, with no alias and no redirect.
func TestFlatSecretRoutesAreGone(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	var bad httpx.ErrorResponse
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/secrets"},
		{http.MethodGet, "/api/v1/secrets/jellyfin/DB_PASSWORD"},
		{http.MethodGet, "/api/v1/secrets/jellyfin/DB_PASSWORD/versions"},
		{http.MethodPut, "/api/v1/secrets/jellyfin/DB_PASSWORD"},
		{http.MethodDelete, "/api/v1/secrets/jellyfin/DB_PASSWORD"},
		{http.MethodPost, "/api/v1/secrets:export"},
	} {
		res := s.call(tc.method, tc.path, tok, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "route_not_found")
	}
}

func TestSecretsCRUD(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	sess := s.setup()
	tok := sess.Token
	s.project(tok, "homelab")

	// Empty list.
	var list api.SecretListResponse
	res := s.call(http.MethodGet, dev+"/secrets", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Secrets) != 0 || list.NextCursor != nil {
		t.Fatalf("empty list: %d %+v", res.StatusCode, list)
	}

	// Create, then update, then no-op. The address is the folder path and
	// the key, and the response says where it landed and who wrote it.
	var sec api.PutSecretResponse
	res = s.call(http.MethodPut, dev+"/secrets/jellyfin/DB_PASSWORD", tok, map[string]any{"value": "hunter2", "comment": "db", "createFolders": true}, &sec)
	if res.StatusCode != http.StatusCreated || sec.Key != "DB_PASSWORD" || sec.Path != "/jellyfin" || sec.Version != 1 || sec.Comment != "db" {
		t.Fatalf("create: %d %+v", res.StatusCode, sec)
	}
	if len(sec.CreatedFolders) != 1 || sec.CreatedFolders[0] != "/jellyfin" {
		t.Fatalf("createdFolders: %+v", sec.CreatedFolders)
	}
	if sec.UpdatedBy.ID.String() != sess.User.ID || sec.UpdatedByName != "Ada Lovelace" || sec.SecretValueHidden {
		t.Fatalf("updated by: %+v", sec)
	}
	res = s.call(http.MethodPut, dev+"/secrets/jellyfin/DB_PASSWORD", tok, map[string]string{"value": "hunter3"}, &sec)
	if res.StatusCode != http.StatusOK || sec.Version != 2 || sec.Comment != "db" || len(sec.CreatedFolders) != 0 {
		t.Fatalf("update: %d %+v", res.StatusCode, sec)
	}
	res = s.call(http.MethodPut, dev+"/secrets/jellyfin/DB_PASSWORD", tok, map[string]string{"value": "hunter3"}, &sec)
	if res.StatusCode != http.StatusOK || sec.Version != 2 {
		t.Fatalf("idempotent: %d %+v", res.StatusCode, sec)
	}
	s.call(http.MethodPut, dev+"/secrets/shared/TZ", tok, write("UTC"), nil)
	// createdFolders is a list even when nothing was created.
	raw := map[string]json.RawMessage{}
	s.call(http.MethodPut, dev+"/secrets/shared/TZ2", tok, map[string]string{"value": "UTC"}, &raw)
	if string(raw["createdFolders"]) != "[]" {
		t.Fatalf("createdFolders shape: %s", raw["createdFolders"])
	}

	// Validation.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodPut, dev+"/secrets/jellyfin/DB_PASSWORD", tok, map[string]string{"comment": "no value"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "value_required")
	res = s.call(http.MethodPut, dev+"/secrets/bad%20key", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_whitespace")
	res = s.call(http.MethodPut, dev+"/secrets/big", tok, map[string]string{"value": strings.Repeat("x", model.MaxValueSize+1)}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "value_too_large")
	if bad.Error.Params["max"] != float64(model.MaxValueSize) {
		t.Fatalf("value_too_large params %+v", bad.Error.Params)
	}
	res = s.call(http.MethodPut, dev+"/secrets/"+strings.Repeat("k", model.MaxKeyLength+1), tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_too_long")
	if bad.Error.Params["max"] != float64(model.MaxKeyLength) {
		t.Fatalf("key_too_long params %+v", bad.Error.Params)
	}
	// A folder that is not there, named at the level it goes missing.
	res = s.call(http.MethodPut, dev+"/secrets/new/deep/KEY", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")
	if bad.Error.Params["path"] != "/new" {
		t.Fatalf("folder_not_found params %+v", bad.Error.Params)
	}
	var folders api.FolderListResponse
	s.call(http.MethodGet, homelabFolders+"?recursive=true", tok, nil, &folders)
	for _, folder := range folders.Folders {
		if strings.HasPrefix(folder.Path, "/new") {
			t.Fatalf("the refused write created %s", folder.Path)
		}
	}
	// Asking for them creates both levels and says so.
	res = s.call(http.MethodPut, dev+"/secrets/new/deep/KEY", tok, write("x"), &sec)
	if res.StatusCode != http.StatusCreated || len(sec.CreatedFolders) != 2 ||
		sec.CreatedFolders[0] != "/new" || sec.CreatedFolders[1] != "/new/deep" {
		t.Fatalf("createFolders: %d %+v", res.StatusCode, sec)
	}

	// Read current and historical values.
	var val api.SecretValueResponse
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", tok, nil, &val)
	if res.StatusCode != http.StatusOK || plain(val) != "hunter3" || val.Version != 2 || val.CurrentVersion != 2 ||
		val.Path != "/jellyfin" || val.Key != "DB_PASSWORD" || val.CreatedBy.ID.String() != sess.User.ID || val.Comment != "db" {
		t.Fatalf("get: %d %+v", res.StatusCode, val)
	}
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD?version=1", tok, nil, &val)
	if res.StatusCode != http.StatusOK || plain(val) != "hunter2" || val.Version != 1 || val.CurrentVersion != 2 {
		t.Fatalf("get v1: %d %+v", res.StatusCode, val)
	}
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD?version=7", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD?version=zero", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "version_invalid")
	res = s.call(http.MethodGet, dev+"/secrets/nope", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	// The same key in another folder is another secret.
	res = s.call(http.MethodGet, dev+"/secrets/DB_PASSWORD", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")

	// History.
	var hist api.SecretVersionsResponse
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD/versions", tok, nil, &hist)
	if res.StatusCode != http.StatusOK || hist.Key != "DB_PASSWORD" || hist.Path != "/jellyfin" || hist.CurrentVersion != 2 ||
		len(hist.Versions) != 2 || hist.Versions[0].Version != 2 || hist.Versions[0].CreatedByName != "Ada Lovelace" {
		t.Fatalf("versions: %d %+v", res.StatusCode, hist)
	}
	res = s.call(http.MethodPut, dev+"/secrets/jellyfin/DB_PASSWORD/versions", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusMethodNotAllowed, "versions_read_only")

	// List by folder, and below it.
	res = s.call(http.MethodGet, dev+"/secrets?path=/jellyfin", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Secrets) != 1 || list.Secrets[0].Key != "DB_PASSWORD" ||
		list.Secrets[0].Path != "/jellyfin" || list.Secrets[0].Version != 2 {
		t.Fatalf("list path: %d %+v", res.StatusCode, list)
	}
	res = s.call(http.MethodGet, dev+"/secrets?path=/new", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Secrets) != 0 {
		t.Fatalf("list an empty folder: %d %+v", res.StatusCode, list)
	}
	res = s.call(http.MethodGet, dev+"/secrets?path=/new&recursive=true", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Secrets) != 1 || list.Secrets[0].Path != "/new/deep" {
		t.Fatalf("list recursive: %d %+v", res.StatusCode, list)
	}
	// A path that names no folder lists nothing rather than failing.
	res = s.call(http.MethodGet, dev+"/secrets?path=/nothing&recursive=true", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Secrets) != 0 {
		t.Fatalf("list an unknown folder: %d %+v", res.StatusCode, list)
	}
	raw = map[string]json.RawMessage{}
	s.call(http.MethodGet, dev+"/secrets?recursive=true", tok, nil, &raw)
	if strings.Contains(string(raw["secrets"]), "hunter") {
		t.Fatal("list leaks values")
	}

	// Export, by folder and below it.
	var exp api.ExportSecretsResponse
	res = s.call(http.MethodPost, dev+"/secrets:export", tok, api.ExportSecretsRequest{Paths: []string{"/jellyfin", "/shared"}}, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 3 || exp.Secrets[0].Value != "hunter3" ||
		exp.Secrets[0].Path != "/jellyfin" || exp.Secrets[1].Key != "TZ" {
		t.Fatalf("export: %d %+v", res.StatusCode, exp)
	}
	res = s.call(http.MethodPost, dev+"/secrets:export", tok, api.ExportSecretsRequest{Paths: []string{"/new"}, Recursive: true}, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 1 || exp.Secrets[0].Path != "/new/deep" {
		t.Fatalf("export recursive: %d %+v", res.StatusCode, exp)
	}
	res = s.call(http.MethodPost, dev+"/secrets:export", tok, nil, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 4 {
		t.Fatalf("export all: %d %+v", res.StatusCode, exp)
	}
	// The path list is bounded before it reaches the database.
	var body httpx.ErrorResponse
	res = s.call(http.MethodPost, dev+"/secrets:export", tok, api.ExportSecretsRequest{Paths: make([]string, MaxExportPaths+1)}, &body)
	errorCode(t, res, &body, http.StatusBadRequest, "too_many_paths")
	res = s.call(http.MethodPost, dev+"/secrets:export", tok, api.ExportSecretsRequest{Paths: []string{"/" + strings.Repeat("a", model.MaxKeyLength+1)}}, &body)
	errorCode(t, res, &body, http.StatusBadRequest, "key_too_long")
	// An empty path is the root folder, not "everything": only no paths at
	// all is everything.
	res = s.call(http.MethodPost, dev+"/secrets:export", tok, api.ExportSecretsRequest{Paths: make([]string, MaxExportPaths)}, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 0 {
		t.Fatalf("export with empty paths: %d %+v", res.StatusCode, exp)
	}

	// Delete, then the key is gone and its history with it.
	if res := s.call(http.MethodDelete, dev+"/secrets/jellyfin/DB_PASSWORD", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	res = s.call(http.MethodDelete, dev+"/secrets/jellyfin/DB_PASSWORD", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD/versions", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodPut, dev+"/secrets/jellyfin/DB_PASSWORD", tok, map[string]string{"value": "fresh"}, &sec)
	if res.StatusCode != http.StatusCreated || sec.Version != 1 {
		t.Fatalf("recreate: %d %+v", res.StatusCode, sec)
	}

	// Unauthenticated.
	res = s.call(http.MethodGet, dev+"/secrets", "", nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
}

// Over HTTP: a, x/b and x/y/c give the tree and
// every value opens again.
func TestWritingBuildsTheTree(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	for _, tc := range []struct{ address, value string }{{"a", "value-a"}, {"x/b", "value-b"}, {"x/y/c", "value-c"}} {
		var put api.PutSecretResponse
		if res := s.call(http.MethodPut, dev+"/secrets/"+tc.address, tok, write(tc.value), &put); res.StatusCode != http.StatusCreated {
			t.Fatalf("put %s: %d", tc.address, res.StatusCode)
		}
	}
	var folders api.FolderListResponse
	s.call(http.MethodGet, homelabFolders+"?recursive=true", tok, nil, &folders)
	got := make([]string, 0, len(folders.Folders))
	for _, folder := range folders.Folders {
		got = append(got, folder.Path)
	}
	if strings.Join(got, ",") != "/x,/x/y" {
		t.Fatalf("tree: %v", got)
	}
	for _, tc := range []struct{ address, value, path, key string }{
		{"a", "value-a", "/", "a"},
		{"x/b", "value-b", "/x", "b"},
		{"x/y/c", "value-c", "/x/y", "c"},
	} {
		var val api.SecretValueResponse
		res := s.call(http.MethodGet, dev+"/secrets/"+tc.address, tok, nil, &val)
		if res.StatusCode != http.StatusOK || plain(val) != tc.value || val.Path != tc.path || val.Key != tc.key {
			t.Fatalf("get %s: %d %+v", tc.address, res.StatusCode, val)
		}
	}
	// Listing /x is b alone; recursive it is b and c.
	var list api.SecretListResponse
	s.call(http.MethodGet, dev+"/secrets?path=/x", tok, nil, &list)
	if len(list.Secrets) != 1 || list.Secrets[0].Key != "b" {
		t.Fatalf("list /x: %+v", list.Secrets)
	}
	s.call(http.MethodGet, dev+"/secrets?path=/x&recursive=true", tok, nil, &list)
	if len(list.Secrets) != 2 || list.Secrets[0].Key != "b" || list.Secrets[1].Key != "c" {
		t.Fatalf("list /x recursive: %+v", list.Secrets)
	}
}

// A secret written in one project is invisible from another, and an unknown
// project or environment in the path is a 404 before anything else happens.
func TestSecretsAreScopedToTheirProject(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	s.project(tok, "billing")
	const other = "/api/v1/projects/billing/environments/dev"
	const prod = "/api/v1/projects/homelab/environments/prod"

	if res := s.call(http.MethodPut, dev+"/secrets/DB_PASSWORD", tok, map[string]string{"value": "homelab"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("put: %d", res.StatusCode)
	}
	var bad httpx.ErrorResponse
	for _, path := range []string{other, prod} {
		var list api.SecretListResponse
		if res := s.call(http.MethodGet, path+"/secrets", tok, nil, &list); res.StatusCode != http.StatusOK || len(list.Secrets) != 0 {
			t.Fatalf("%s list: %d %+v", path, res.StatusCode, list)
		}
		res := s.call(http.MethodGet, path+"/secrets/DB_PASSWORD", tok, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
		res = s.call(http.MethodGet, path+"/secrets/DB_PASSWORD/versions", tok, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
		res = s.call(http.MethodDelete, path+"/secrets/DB_PASSWORD", tok, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
		var exp api.ExportSecretsResponse
		if res := s.call(http.MethodPost, path+"/secrets:export", tok, nil, &exp); res.StatusCode != http.StatusOK || len(exp.Secrets) != 0 {
			t.Fatalf("%s export: %d %+v", path, res.StatusCode, exp)
		}
	}
	// The same address in each is its own secret with its own history.
	if res := s.call(http.MethodPut, other+"/secrets/DB_PASSWORD", tok, map[string]string{"value": "billing"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("put in the other project: %d", res.StatusCode)
	}
	var val api.SecretValueResponse
	if res := s.call(http.MethodGet, dev+"/secrets/DB_PASSWORD", tok, nil, &val); res.StatusCode != http.StatusOK || plain(val) != "homelab" {
		t.Fatalf("first project: %d %+v", res.StatusCode, val)
	}

	// An unknown project or environment is a 404 naming which is missing.
	res := s.call(http.MethodGet, "/api/v1/projects/nope/environments/dev/secrets", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	res = s.call(http.MethodGet, "/api/v1/projects/homelab/environments/nope/secrets", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "environment_not_found")
	res = s.call(http.MethodPut, "/api/v1/projects/homelab/environments/nope/secrets/K", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "environment_not_found")

	// A deleted environment stops answering at once.
	if res := s.call(http.MethodDelete, "/api/v1/projects/homelab/environments/dev?confirm=dev", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete environment: %d", res.StatusCode)
	}
	res = s.call(http.MethodGet, dev+"/secrets/DB_PASSWORD", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "environment_not_found")
	// So does a deleted project.
	if res := s.call(http.MethodDelete, "/api/v1/projects/billing?confirm=billing", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete project: %d", res.StatusCode)
	}
	res = s.call(http.MethodGet, other+"/secrets/DB_PASSWORD", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
}

// secrets:move moves one environment's keys between two folders, all of
// them or none, and creates no folder.
func TestMoveSecrets(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	for _, address := range []string{"jellyfin/DB_PASSWORD", "jellyfin/TZ", "media/TZ"} {
		if res := s.call(http.MethodPut, dev+"/secrets/"+address, tok, map[string]any{"value": "v:" + address, "createFolders": true}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("put %s: %d", address, res.StatusCode)
		}
	}

	var moved api.MoveSecretsResponse
	res := s.call(http.MethodPost, dev+"/secrets:move", tok, api.MoveSecretsRequest{From: "/jellyfin", To: "/media", Keys: []string{"DB_PASSWORD"}}, &moved)
	if res.StatusCode != http.StatusOK || moved.Moved != 1 {
		t.Fatalf("move: %d %+v", res.StatusCode, moved)
	}
	var val api.SecretValueResponse
	res = s.call(http.MethodGet, dev+"/secrets/media/DB_PASSWORD", tok, nil, &val)
	if res.StatusCode != http.StatusOK || plain(val) != "v:jellyfin/DB_PASSWORD" || val.Path != "/media" {
		t.Fatalf("after the move: %d %+v", res.StatusCode, val)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")

	// A name already taken at the destination fails the whole call.
	res = s.call(http.MethodPost, dev+"/secrets:move", tok, api.MoveSecretsRequest{From: "/jellyfin", To: "/media", Keys: []string{"TZ"}}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "secret_exists")
	if bad.Error.Params["key"] != "TZ" || bad.Error.Params["path"] != "/media" {
		t.Fatalf("params: %+v", bad.Error.Params)
	}
	res = s.call(http.MethodPost, dev+"/secrets:move", tok, api.MoveSecretsRequest{From: "/jellyfin", To: "/media", Keys: []string{"GONE"}}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	// It creates no folder: the destination must be there already.
	res = s.call(http.MethodPost, dev+"/secrets:move", tok, api.MoveSecretsRequest{From: "/jellyfin", To: "/new", Keys: []string{"TZ"}}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")
	if bad.Error.Params["path"] != "/new" {
		t.Fatalf("params: %+v", bad.Error.Params)
	}
	var list api.FolderListResponse
	res = s.call(http.MethodGet, homelabFolders+"?recursive=true", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 2 {
		t.Fatalf("a move created a folder: %d %+v", res.StatusCode, list)
	}
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/TZ", tok, nil, &val)
	if res.StatusCode != http.StatusOK || plain(val) != "v:jellyfin/TZ" {
		t.Fatalf("a refused move took it anyway: %d %+v", res.StatusCode, val)
	}
	// The folders are the project's, so prod reaches them too, but a move
	// is one environment's: prod holds no TZ of its own to move, and dev's
	// stays where it is.
	res = s.call(http.MethodPost, "/api/v1/projects/homelab/environments/prod/secrets:move", tok,
		api.MoveSecretsRequest{From: "/jellyfin", To: "/media", Keys: []string{"TZ"}}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/TZ", tok, nil, &val)
	if res.StatusCode != http.StatusOK || plain(val) != "v:jellyfin/TZ" {
		t.Fatalf("a move in prod took dev's key: %d %+v", res.StatusCode, val)
	}
}

// A listing pages with limit and cursor and never repeats or skips a secret.
func TestSecretListPages(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	for _, k := range []string{"A", "B", "C"} {
		if res := s.call(http.MethodPut, dev+"/secrets/"+k, tok, map[string]string{"value": k}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("put %s: %d", k, res.StatusCode)
		}
	}
	var list api.SecretListResponse
	res := s.call(http.MethodGet, dev+"/secrets?limit=2", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Secrets) != 2 || list.Secrets[0].Key != "A" || list.NextCursor == nil {
		t.Fatalf("first page: %d %+v", res.StatusCode, list)
	}
	res = s.call(http.MethodGet, dev+"/secrets?limit=2&cursor="+*list.NextCursor, tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Secrets) != 1 || list.Secrets[0].Key != "C" || list.NextCursor != nil {
		t.Fatalf("second page: %d %+v", res.StatusCode, list)
	}
	var exp api.ExportSecretsResponse
	res = s.call(http.MethodPost, dev+"/secrets:export?limit=2", tok, nil, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 2 || exp.NextCursor == nil {
		t.Fatalf("export page: %d %+v", res.StatusCode, exp)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, dev+"/secrets?limit=0", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "limit_invalid")
	res = s.call(http.MethodGet, dev+"/secrets?cursor=not!base64", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "cursor_invalid")
}

// A percent-encoded slash keeps a secret whose key is "versions" addressable
// as a secret rather than as the history sub-resource, at the root and in a
// folder alike.
func TestSecretKeyNamedVersions(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	for _, tc := range []struct{ address, path string }{
		{"app%2Fversions", "/app"},
		{"%2Fversions", "/"},
	} {
		var sec api.PutSecretResponse
		res := s.call(http.MethodPut, dev+"/secrets/"+tc.address, tok, write("1.2.3"), &sec)
		if res.StatusCode != http.StatusCreated || sec.Key != "versions" || sec.Path != tc.path {
			t.Fatalf("create %s: %d %+v", tc.address, res.StatusCode, sec)
		}
		var val api.SecretValueResponse
		res = s.call(http.MethodGet, dev+"/secrets/"+tc.address, tok, nil, &val)
		if res.StatusCode != http.StatusOK || plain(val) != "1.2.3" || val.Path != tc.path {
			t.Fatalf("get %s: %d %+v", tc.address, res.StatusCode, val)
		}
		var hist api.SecretVersionsResponse
		res = s.call(http.MethodGet, dev+"/secrets/"+tc.address+"/versions", tok, nil, &hist)
		if res.StatusCode != http.StatusOK || hist.Key != "versions" || hist.Path != tc.path || len(hist.Versions) != 1 {
			t.Fatalf("versions %s: %d %+v", tc.address, res.StatusCode, hist)
		}
	}
	// Unencoded, the same path is the history of "app", which does not exist.
	var bad httpx.ErrorResponse
	res := s.call(http.MethodGet, dev+"/secrets/app/versions", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	// And a key that is written as "versions" in a folder is reachable as the
	// secret, not the sub-resource, only with the slash escaped.
	res = s.call(http.MethodGet, dev+"/secrets/app%2Fversions/versions", tok, nil, &bad)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("history of the escaped key: %d", res.StatusCode)
	}
}

// An identity reaches secrets through a membership like anybody else, and a
// token it holds carries nothing of its own: the rules are read on every
// request, so a membership added or removed lands on the next one.
func TestIdentitySecretsAccess(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	for _, address := range []string{"jellyfin/DB_PASSWORD", "homeassistant/TOKEN", "shared/TZ"} {
		if res := s.call(http.MethodPut, dev+"/secrets/"+address, tok, write("v:"+address), nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("put %s: %d", address, res.StatusCode)
		}
	}
	id, itok := s.identity(tok)
	var bad httpx.ErrorResponse

	// Nothing until it is a member, and nothing about what is there.
	res := s.call(http.MethodGet, dev+"/secrets?recursive=true", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	res = s.call(http.MethodPost, dev+"/secrets:export", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")

	s.addMemberOfKind(tok, "homelab", "identity", id, "member")
	var list api.SecretListResponse
	res = s.call(http.MethodGet, dev+"/secrets?recursive=true", itok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Secrets) != 3 {
		t.Fatalf("identity list: %d %+v", res.StatusCode, list)
	}
	var val api.SecretValueResponse
	if res := s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", itok, nil, &val); res.StatusCode != http.StatusOK || plain(val) != "v:jellyfin/DB_PASSWORD" {
		t.Fatalf("identity get: %d %+v", res.StatusCode, val)
	}
	var exp api.ExportSecretsResponse
	if res := s.call(http.MethodPost, dev+"/secrets:export", itok, nil, &exp); res.StatusCode != http.StatusOK || len(exp.Secrets) != 3 {
		t.Fatalf("identity export: %d %+v", res.StatusCode, exp)
	}
	// A Developer writes, moves and reads the folder tree; none of that is a
	// user-only route any more.
	if res := s.call(http.MethodPut, dev+"/secrets/jellyfin/NEW", itok, map[string]string{"value": "x"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("identity write: %d", res.StatusCode)
	}
	if res := s.call(http.MethodGet, homelabFolders, itok, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("identity folders: %d", res.StatusCode)
	}
	if res := s.call(http.MethodPost, dev+"/secrets:move", itok,
		api.MoveSecretsRequest{From: "/jellyfin", To: "/shared", Keys: []string{"NEW"}}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("identity move: %d", res.StatusCode)
	}
	if res := s.call(http.MethodDelete, dev+"/secrets/shared/NEW", itok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("identity delete: %d", res.StatusCode)
	}
	// The instance routes stay a user session's: an identity holds no
	// standing on the instance itself.
	res = s.call(http.MethodPost, "/api/v1/projects", itok, map[string]any{"name": "Theirs"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")
	// Listing projects is any caller's, and an identity sees the ones it
	// belongs to.
	var mine api.ProjectListResponse
	if res := s.call(http.MethodGet, "/api/v1/projects", itok, nil, &mine); res.StatusCode != http.StatusOK || len(mine.Projects) != 1 {
		t.Fatalf("identity project list: %d %+v", res.StatusCode, mine)
	}
	if res := s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", tok, nil, &val); res.StatusCode != http.StatusOK {
		t.Fatalf("still there for the user: %d", res.StatusCode)
	}
}

// A relaxed key policy accepts what the default refuses, reports the
// warn-level checks in the response and the log, and leaves reads alone.
func TestSecretsKeyPolicy(t *testing.T) {
	t.Parallel()
	policy := model.DefaultKeyPolicy()
	policy[model.CheckColon] = model.LevelWarn
	policy[model.CheckNonASCII] = model.LevelOff
	policy[model.CheckUppercase] = model.LevelWarn
	s := newDBServerWith(t, config.Config{KeyPolicy: policy})
	tok := s.setup().Token
	s.project(tok, "homelab")

	// The first attempt is refused with the warnings and writes nothing.
	var bad httpx.ErrorResponse
	res := s.call(http.MethodPut, dev+"/secrets/db:h%C3%B6st", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_acknowledgement_required")
	flagged, _ := bad.Error.Params["warnings"].([]any)
	if len(flagged) != 2 {
		t.Fatalf("warnings in params: %+v", bad.Error.Params)
	}
	first, _ := flagged[0].(map[string]any)
	if first["code"] != "key_colon" || first["params"].(map[string]any)["found"] != ":" || flagged[1].(map[string]any)["code"] != "key_not_uppercase" {
		t.Fatalf("warnings %+v", flagged)
	}
	res = s.call(http.MethodGet, dev+"/secrets/db:h%C3%B6st", tok, nil, nil)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("refused write still created the secret: %d", res.StatusCode)
	}

	// Acknowledged, it is written and the warnings come back with it.
	var put api.PutSecretResponse
	res = s.call(http.MethodPut, dev+"/secrets/db:h%C3%B6st", tok, map[string]any{"value": "x", "acknowledgeWarnings": true}, &put)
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
	res = s.call(http.MethodPut, dev+"/secrets/CLEAN", tok, map[string]string{"value": "x"}, &raw)
	if _, present := raw["warnings"]; res.StatusCode != http.StatusCreated || present {
		t.Fatalf("clean key: %d %v", res.StatusCode, raw)
	}
	// Error-level checks still refuse, naming the check, acknowledged or not.
	res = s.call(http.MethodPut, dev+"/secrets/X%3D1", tok, map[string]any{"value": "x", "acknowledgeWarnings": true}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_shell_chars")
	res = s.call(http.MethodPut, dev+"/secrets/X%3D1", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_shell_chars")
	if bad.Error.Params["found"] != "=" {
		t.Fatalf("key_shell_chars params %+v", bad.Error.Params)
	}
	res = s.call(http.MethodPut, dev+"/secrets/a/%2A", tok, map[string]string{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_wildcard")
	// A folder name follows the same policy, and a relaxed one is accepted
	// silently: there is nothing to acknowledge a folder with.
	res = s.call(http.MethodPut, dev+"/secrets/db%3Ahost/KEY", tok, write("x"), &put)
	if res.StatusCode != http.StatusCreated || put.Path != "/db:host" {
		t.Fatalf("relaxed folder name: %d %+v", res.StatusCode, put)
	}
	res = s.call(http.MethodPut, dev+"/secrets/x%3D1/KEY", tok, write("x"), &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_shell_chars")

	// Reads and deletes apply only the rules no policy can turn off, so the
	// relaxed key stays reachable.
	var val api.SecretValueResponse
	res = s.call(http.MethodGet, dev+"/secrets/db:h%C3%B6st", tok, nil, &val)
	if res.StatusCode != http.StatusOK || plain(val) != "x" {
		t.Fatalf("read relaxed key: %d %+v", res.StatusCode, val)
	}
	res = s.call(http.MethodDelete, dev+"/secrets/db:h%C3%B6st", tok, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete relaxed key: %d", res.StatusCode)
	}
}

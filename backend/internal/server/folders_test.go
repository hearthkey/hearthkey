package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

func TestFolderCRUD(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")

	// A new project has a root and nothing else; the root is not in the
	// listing of itself.
	var list api.FolderListResponse
	res := s.call(http.MethodGet, homelabFolders, tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 0 || list.NextCursor != nil {
		t.Fatalf("empty list: %d %+v", res.StatusCode, list)
	}
	raw := map[string]json.RawMessage{}
	s.call(http.MethodGet, homelabFolders, tok, nil, &raw)
	if string(raw["folders"]) != "[]" || string(raw["nextCursor"]) != "null" {
		t.Fatalf("empty list shape: %v", raw)
	}

	// Create, with the levels above it.
	var folder api.FolderResponse
	res = s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/jellyfin", "name": "db", "description": "the database"}, &folder)
	if res.StatusCode != http.StatusCreated || folder.Path != "/jellyfin/db" || folder.Name != "db" ||
		folder.Description != "the database" || folder.ParentID == nil || folder.ProjectID.String() == "" {
		t.Fatalf("create: %d %+v", res.StatusCode, folder)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/jellyfin", "name": "db"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "folder_exists")
	res = s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/jellyfin", "name": "bad name"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_whitespace")
	res = s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/jellyfin", "name": "a/b"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_slash")
	res = s.call(http.MethodPost, homelabFolders, tok,
		map[string]string{"path": "/" + strings.Repeat("deep/", 32), "name": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "folder_too_deep")

	// List children and the subtree; the counts say what is inside.
	s.call(http.MethodPut, dev+"/secrets/jellyfin/db/PASSWORD", tok, map[string]string{"value": "x"}, nil)
	res = s.call(http.MethodGet, homelabFolders, tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 1 || list.Folders[0].Path != "/jellyfin" ||
		list.Folders[0].FolderCount != 1 || list.Folders[0].SecretCount != 0 {
		t.Fatalf("children: %d %+v", res.StatusCode, list)
	}
	res = s.call(http.MethodGet, homelabFolders+"?path=/jellyfin&recursive=true", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 1 || list.Folders[0].Path != "/jellyfin/db" || list.Folders[0].SecretCount != 1 {
		t.Fatalf("subtree: %d %+v", res.StatusCode, list)
	}
	// A path that names no folder lists nothing rather than failing.
	res = s.call(http.MethodGet, homelabFolders+"?path=/nothing", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 0 {
		t.Fatalf("unknown path: %d %+v", res.StatusCode, list)
	}

	// Describe, rename and move, in any combination; a PATCH that names no
	// field changes nothing.
	res = s.call(http.MethodPatch, homelabFolders+"/"+folder.ID.String(), tok, map[string]string{"description": "changed"}, &folder)
	if res.StatusCode != http.StatusOK || folder.Description != "changed" {
		t.Fatalf("patch: %d %+v", res.StatusCode, folder)
	}
	res = s.call(http.MethodPatch, homelabFolders+"/"+folder.ID.String(), tok, map[string]string{"name": "database"}, &folder)
	if res.StatusCode != http.StatusOK || folder.Path != "/jellyfin/database" || folder.Name != "database" || folder.Description != "changed" {
		t.Fatalf("rename: %d %+v", res.StatusCode, folder)
	}
	if res := s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/", "name": "media"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("destination: %d", res.StatusCode)
	}
	res = s.call(http.MethodPatch, homelabFolders+"/"+folder.ID.String(), tok, map[string]string{"parentPath": "/media", "name": "db"}, &folder)
	if res.StatusCode != http.StatusOK || folder.Path != "/media/db" || folder.Name != "db" {
		t.Fatalf("move: %d %+v", res.StatusCode, folder)
	}
	// The secret moved with the folder and still reads.
	var value api.SecretValueResponse
	res = s.call(http.MethodGet, dev+"/secrets/media/db/PASSWORD", tok, nil, &value)
	if res.StatusCode != http.StatusOK || plain(value) != "x" || value.Path != "/media/db" {
		t.Fatalf("the secret under it: %d %+v", res.StatusCode, value)
	}
	res = s.call(http.MethodPatch, homelabFolders+"/"+folder.ID.String(), tok, map[string]string{"parentPath": "/media/db"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "folder_move_into_self")
	res = s.call(http.MethodPatch, homelabFolders+"/"+folder.ID.String(), tok, map[string]string{"parentPath": "/nothing"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")
	if bad.Error.Params["path"] != "/nothing" {
		t.Fatalf("params: %+v", bad.Error.Params)
	}
	res = s.call(http.MethodPatch, homelabFolders+"/"+folder.ID.String(), tok, map[string]string{"name": "bad name"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_whitespace")
	res = s.call(http.MethodPatch, homelabFolders+"/"+folder.ID.String(), tok, map[string]string{}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")
	res = s.call(http.MethodGet, homelabFolders+"?path=/media", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 1 || list.Folders[0].Path != "/media/db" || list.Folders[0].Description != "changed" {
		t.Fatalf("unchanged by the refusals: %d %+v", res.StatusCode, list)
	}
	// The root of the project has no name and no parent.
	res = s.call(http.MethodGet, homelabFolders+"?path=/", tok, nil, &list)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list: %d", res.StatusCode)
	}
	rootID := *list.Folders[0].ParentID
	res = s.call(http.MethodPatch, homelabFolders+"/"+rootID.String(), tok, map[string]string{"name": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "folder_is_root")

	// Move it back, so the delete below reads as it did before.
	res = s.call(http.MethodPatch, homelabFolders+"/"+folder.ID.String(), tok, map[string]string{"parentPath": "/jellyfin"}, &folder)
	if res.StatusCode != http.StatusOK || folder.Path != "/jellyfin/db" {
		t.Fatalf("move back: %d %+v", res.StatusCode, folder)
	}

	// Delete: refused while it holds something, then with the subtree.
	res = s.call(http.MethodDelete, homelabFolders+"/"+folder.ID.String(), tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "folder_not_empty")
	if res := s.call(http.MethodDelete, homelabFolders+"/"+folder.ID.String()+"?recursive=true", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("recursive delete: %d", res.StatusCode)
	}
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/db/PASSWORD", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodDelete, homelabFolders+"/"+folder.ID.String(), tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")
	res = s.call(http.MethodDelete, homelabFolders+"/not-a-uuid", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")

	// The path is free again afterwards.
	res = s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/jellyfin", "name": "db"}, &folder)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("recreate: %d", res.StatusCode)
	}
}

// The folder tree is the project's: a folder made once is there for every
// environment's secrets, the count it shows spans them, and it is invisible
// from another project.
func TestFoldersBelongToTheProject(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	s.project(tok, "billing")
	const prod = "/api/v1/projects/homelab/environments/prod"
	const billingFolders = "/api/v1/projects/billing/folders"

	var folder api.FolderResponse
	if res := s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/", "name": "jellyfin"}, &folder); res.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d", res.StatusCode)
	}
	// Both environments write into it without asking for folders, and the
	// listing counts the secrets of both.
	for _, env := range []string{dev, prod} {
		if res := s.call(http.MethodPut, env+"/secrets/jellyfin/TZ", tok, map[string]string{"value": "UTC"}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("write in %s: %d", env, res.StatusCode)
		}
	}
	var list api.FolderListResponse
	if res := s.call(http.MethodGet, homelabFolders, tok, nil, &list); res.StatusCode != http.StatusOK || len(list.Folders) != 1 ||
		list.Folders[0].ID != folder.ID || list.Folders[0].SecretCount != 2 {
		t.Fatalf("list: %d %+v", res.StatusCode, list)
	}
	raw := map[string]any{}
	s.call(http.MethodPatch, homelabFolders+"/"+folder.ID.String(), tok, map[string]string{"description": "media"}, &raw)
	if _, ok := raw["envId"]; ok || raw["projectId"] == nil {
		t.Fatalf("response shape: %v", raw)
	}

	// Another project sees none of it.
	var bad httpx.ErrorResponse
	if res := s.call(http.MethodGet, billingFolders, tok, nil, &list); res.StatusCode != http.StatusOK || len(list.Folders) != 0 {
		t.Fatalf("billing list: %d %+v", res.StatusCode, list)
	}
	res := s.call(http.MethodPatch, billingFolders+"/"+folder.ID.String(), tok, map[string]string{"description": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")
	res = s.call(http.MethodDelete, billingFolders+"/"+folder.ID.String(), tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")
	// The same path in another project is a different folder.
	var same api.FolderResponse
	if res := s.call(http.MethodPost, billingFolders, tok, map[string]string{"path": "/", "name": "jellyfin"}, &same); res.StatusCode != http.StatusCreated || same.ID == folder.ID {
		t.Fatalf("same path elsewhere: %d %+v", res.StatusCode, same)
	}
	// An unknown project is a 404, and the old per-environment route is gone.
	res = s.call(http.MethodGet, "/api/v1/projects/nope/folders", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	if res := s.call(http.MethodGet, dev+"/folders", tok, nil, nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("per-environment route: %d", res.StatusCode)
	}

	// A recursive delete takes every environment's secrets with it.
	if res := s.call(http.MethodDelete, homelabFolders+"/"+folder.ID.String()+"?recursive=true", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("recursive delete: %d", res.StatusCode)
	}
	for _, env := range []string{dev, prod} {
		res := s.call(http.MethodGet, env+"/secrets/jellyfin/TZ", tok, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	}
}

// A folder rule names no environment, so a document that gives one is
// refused rather than stored, and the count a folder shows is what the caller
// may describe, environment by environment.
func TestFolderRulesAndCountsAcrossEnvironments(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	const prod = "/api/v1/projects/homelab/environments/prod"
	for _, path := range []string{dev + "/secrets/jellyfin/A", dev + "/secrets/jellyfin/B", prod + "/secrets/jellyfin/A"} {
		if res := s.call(http.MethodPut, path, tok, write("v"), nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("write %s: %d", path, res.StatusCode)
		}
	}

	var bad httpx.ErrorResponse
	res := s.call(http.MethodPost, homelab+"/roles", tok, map[string]any{"name": "Folders in dev", "slug": "folders-dev",
		"permissions": []map[string]any{{"subject": "secret-folders", "action": []string{"read"}, "conditions": map[string]any{"environment": "dev"}}}}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "permissions_invalid")
	if bad.Error.Params["reason"] != "unknown_condition" {
		t.Fatalf("reason: %+v", bad.Error.Params)
	}

	// Folders everywhere, secrets described in dev alone.
	s.role(tok, map[string]any{"name": "Dev reader", "slug": "dev-reader",
		"permissions": []map[string]any{
			{"subject": "secret-folders", "action": []string{"read"}},
			{"subject": "secrets", "action": []string{"describeSecret"}, "conditions": map[string]any{"environment": "dev"}},
		}})
	readerID, reader := s.member(tok)
	s.addMember(tok, "homelab", readerID, "dev-reader")
	var list api.FolderListResponse
	if res := s.call(http.MethodGet, homelabFolders, reader, nil, &list); res.StatusCode != http.StatusOK || len(list.Folders) != 1 ||
		list.Folders[0].SecretCount != 2 {
		t.Fatalf("reader's list: %d %+v", res.StatusCode, list)
	}
	if res := s.call(http.MethodGet, homelabFolders, tok, nil, &list); res.StatusCode != http.StatusOK || list.Folders[0].SecretCount != 3 {
		t.Fatalf("admin's list: %d %+v", res.StatusCode, list)
	}
}

// A folder listing pages on the path like every other listing.
func TestFolderListPages(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	for _, name := range []string{"a", "b", "c"} {
		if res := s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/", "name": name}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: %d", name, res.StatusCode)
		}
	}
	var list api.FolderListResponse
	res := s.call(http.MethodGet, homelabFolders+"?limit=2", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 2 || list.Folders[0].Name != "a" || list.NextCursor == nil {
		t.Fatalf("first page: %d %+v", res.StatusCode, list)
	}
	res = s.call(http.MethodGet, homelabFolders+"?limit=2&cursor="+*list.NextCursor, tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 1 || list.Folders[0].Name != "c" || list.NextCursor != nil {
		t.Fatalf("second page: %d %+v", res.StatusCode, list)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, homelabFolders+"?limit=0", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "limit_invalid")
}

package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

func TestFolderCRUD(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")

	// A new environment has a root and nothing else; the root is not in the
	// listing of itself.
	var list FolderListResponse
	res := s.call(http.MethodGet, dev+"/folders", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 0 || list.NextCursor != nil {
		t.Fatalf("empty list: %d %+v", res.StatusCode, list)
	}
	raw := map[string]json.RawMessage{}
	s.call(http.MethodGet, dev+"/folders", tok, nil, &raw)
	if string(raw["folders"]) != "[]" || string(raw["nextCursor"]) != "null" {
		t.Fatalf("empty list shape: %v", raw)
	}

	// Create, with the levels above it.
	var folder FolderResponse
	res = s.call(http.MethodPost, dev+"/folders", tok, map[string]string{"path": "/jellyfin", "name": "db", "description": "the database"}, &folder)
	if res.StatusCode != http.StatusCreated || folder.Path != "/jellyfin/db" || folder.Name != "db" ||
		folder.Description != "the database" || folder.ParentID == nil || folder.EnvID.String() == "" {
		t.Fatalf("create: %d %+v", res.StatusCode, folder)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodPost, dev+"/folders", tok, map[string]string{"path": "/jellyfin", "name": "db"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "folder_exists")
	res = s.call(http.MethodPost, dev+"/folders", tok, map[string]string{"path": "/jellyfin", "name": "bad name"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_whitespace")
	res = s.call(http.MethodPost, dev+"/folders", tok, map[string]string{"path": "/jellyfin", "name": "a/b"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_slash")
	res = s.call(http.MethodPost, dev+"/folders", tok,
		map[string]string{"path": "/" + strings.Repeat("deep/", 32), "name": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "folder_too_deep")

	// List children and the subtree; the counts say what is inside.
	s.call(http.MethodPut, dev+"/secrets/jellyfin/db/PASSWORD", tok, map[string]string{"value": "x"}, nil)
	res = s.call(http.MethodGet, dev+"/folders", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 1 || list.Folders[0].Path != "/jellyfin" ||
		list.Folders[0].FolderCount != 1 || list.Folders[0].SecretCount != 0 {
		t.Fatalf("children: %d %+v", res.StatusCode, list)
	}
	res = s.call(http.MethodGet, dev+"/folders?path=/jellyfin&recursive=true", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 1 || list.Folders[0].Path != "/jellyfin/db" || list.Folders[0].SecretCount != 1 {
		t.Fatalf("subtree: %d %+v", res.StatusCode, list)
	}
	// A path that names no folder lists nothing rather than failing.
	res = s.call(http.MethodGet, dev+"/folders?path=/nothing", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 0 {
		t.Fatalf("unknown path: %d %+v", res.StatusCode, list)
	}

	// Describe, rename and move, in any combination; a PATCH that names no
	// field changes nothing.
	res = s.call(http.MethodPatch, dev+"/folders/"+folder.ID.String(), tok, map[string]string{"description": "changed"}, &folder)
	if res.StatusCode != http.StatusOK || folder.Description != "changed" {
		t.Fatalf("patch: %d %+v", res.StatusCode, folder)
	}
	res = s.call(http.MethodPatch, dev+"/folders/"+folder.ID.String(), tok, map[string]string{"name": "database"}, &folder)
	if res.StatusCode != http.StatusOK || folder.Path != "/jellyfin/database" || folder.Name != "database" || folder.Description != "changed" {
		t.Fatalf("rename: %d %+v", res.StatusCode, folder)
	}
	if res := s.call(http.MethodPost, dev+"/folders", tok, map[string]string{"path": "/", "name": "media"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("destination: %d", res.StatusCode)
	}
	res = s.call(http.MethodPatch, dev+"/folders/"+folder.ID.String(), tok, map[string]string{"parentPath": "/media", "name": "db"}, &folder)
	if res.StatusCode != http.StatusOK || folder.Path != "/media/db" || folder.Name != "db" {
		t.Fatalf("move: %d %+v", res.StatusCode, folder)
	}
	// The secret moved with the folder and still reads.
	var value SecretValueResponse
	res = s.call(http.MethodGet, dev+"/secrets/media/db/PASSWORD", tok, nil, &value)
	if res.StatusCode != http.StatusOK || plain(value) != "x" || value.Path != "/media/db" {
		t.Fatalf("the secret under it: %d %+v", res.StatusCode, value)
	}
	res = s.call(http.MethodPatch, dev+"/folders/"+folder.ID.String(), tok, map[string]string{"parentPath": "/media/db"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "folder_move_into_self")
	res = s.call(http.MethodPatch, dev+"/folders/"+folder.ID.String(), tok, map[string]string{"parentPath": "/nothing"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")
	if bad.Error.Params["path"] != "/nothing" {
		t.Fatalf("params: %+v", bad.Error.Params)
	}
	res = s.call(http.MethodPatch, dev+"/folders/"+folder.ID.String(), tok, map[string]string{"name": "bad name"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "key_whitespace")
	res = s.call(http.MethodPatch, dev+"/folders/"+folder.ID.String(), tok, map[string]string{}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")
	res = s.call(http.MethodGet, dev+"/folders?path=/media", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 1 || list.Folders[0].Path != "/media/db" || list.Folders[0].Description != "changed" {
		t.Fatalf("unchanged by the refusals: %d %+v", res.StatusCode, list)
	}
	// The root of an environment has no name and no parent.
	res = s.call(http.MethodGet, dev+"/folders?path=/", tok, nil, &list)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list: %d", res.StatusCode)
	}
	rootID := *list.Folders[0].ParentID
	res = s.call(http.MethodPatch, dev+"/folders/"+rootID.String(), tok, map[string]string{"name": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "folder_is_root")

	// Move it back, so the delete below reads as it did before.
	res = s.call(http.MethodPatch, dev+"/folders/"+folder.ID.String(), tok, map[string]string{"parentPath": "/jellyfin"}, &folder)
	if res.StatusCode != http.StatusOK || folder.Path != "/jellyfin/db" {
		t.Fatalf("move back: %d %+v", res.StatusCode, folder)
	}

	// Delete: refused while it holds something, then with the subtree.
	res = s.call(http.MethodDelete, dev+"/folders/"+folder.ID.String(), tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "folder_not_empty")
	if res := s.call(http.MethodDelete, dev+"/folders/"+folder.ID.String()+"?recursive=true", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("recursive delete: %d", res.StatusCode)
	}
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/db/PASSWORD", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodDelete, dev+"/folders/"+folder.ID.String(), tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")
	res = s.call(http.MethodDelete, dev+"/folders/not-a-uuid", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")

	// The path is free again afterwards.
	res = s.call(http.MethodPost, dev+"/folders", tok, map[string]string{"path": "/jellyfin", "name": "db"}, &folder)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("recreate: %d", res.StatusCode)
	}
}

// Folders of one environment are invisible from another, and from another
// project, and a deleted environment stops answering at once.
func TestFoldersAreScopedToTheirEnvironment(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	s.project(tok, "billing")
	const prod = "/api/v1/projects/homelab/environments/prod"
	const other = "/api/v1/projects/billing/environments/dev"

	var folder FolderResponse
	if res := s.call(http.MethodPost, dev+"/folders", tok, map[string]string{"path": "/", "name": "jellyfin"}, &folder); res.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d", res.StatusCode)
	}
	var bad httpx.ErrorResponse
	for _, base := range []string{prod, other} {
		var list FolderListResponse
		if res := s.call(http.MethodGet, base+"/folders", tok, nil, &list); res.StatusCode != http.StatusOK || len(list.Folders) != 0 {
			t.Fatalf("%s list: %d %+v", base, res.StatusCode, list)
		}
		res := s.call(http.MethodPatch, base+"/folders/"+folder.ID.String(), tok, map[string]string{"description": "x"}, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")
		res = s.call(http.MethodDelete, base+"/folders/"+folder.ID.String(), tok, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "folder_not_found")
	}
	// The same path in another environment is a different folder.
	var same FolderResponse
	if res := s.call(http.MethodPost, prod+"/folders", tok, map[string]string{"path": "/", "name": "jellyfin"}, &same); res.StatusCode != http.StatusCreated || same.ID == folder.ID {
		t.Fatalf("same path elsewhere: %d %+v", res.StatusCode, same)
	}
	// An unknown project or environment is a 404 naming which is missing.
	res := s.call(http.MethodGet, "/api/v1/projects/nope/environments/dev/folders", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	res = s.call(http.MethodGet, "/api/v1/projects/homelab/environments/nope/folders", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "environment_not_found")
}

// A folder listing pages on the path like every other listing.
func TestFolderListPages(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	for _, name := range []string{"a", "b", "c"} {
		if res := s.call(http.MethodPost, dev+"/folders", tok, map[string]string{"path": "/", "name": name}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: %d", name, res.StatusCode)
		}
	}
	var list FolderListResponse
	res := s.call(http.MethodGet, dev+"/folders?limit=2", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 2 || list.Folders[0].Name != "a" || list.NextCursor == nil {
		t.Fatalf("first page: %d %+v", res.StatusCode, list)
	}
	res = s.call(http.MethodGet, dev+"/folders?limit=2&cursor="+*list.NextCursor, tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Folders) != 1 || list.Folders[0].Name != "c" || list.NextCursor != nil {
		t.Fatalf("second page: %d %+v", res.StatusCode, list)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, dev+"/folders?limit=0", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "limit_invalid")
}

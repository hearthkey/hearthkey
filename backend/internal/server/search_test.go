package server

import (
	"net/http"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/api"
)

// ?search= narrows the folder and secret listings to rows whose name or key
// contains it, case-insensitively, on top of whatever path and recursive
// already selected; empty or absent is the whole listing.
func TestSearchNarrowsFolderAndSecretListings(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")

	s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/", "name": "jellyfin"}, nil)
	s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/", "name": "media"}, nil)
	s.call(http.MethodPut, dev+"/secrets/DB_PASSWORD", tok, map[string]string{"value": "x"}, nil)
	s.call(http.MethodPut, dev+"/secrets/API_KEY", tok, map[string]string{"value": "x"}, nil)

	var folders api.FolderListResponse
	res := s.call(http.MethodGet, homelabFolders+"?search=jelly", tok, nil, &folders)
	if res.StatusCode != http.StatusOK || len(folders.Folders) != 1 || folders.Folders[0].Name != "jellyfin" {
		t.Fatalf("search=jelly: %d %+v", res.StatusCode, folders)
	}
	// Case-insensitive.
	res = s.call(http.MethodGet, homelabFolders+"?search=JELLY", tok, nil, &folders)
	if res.StatusCode != http.StatusOK || len(folders.Folders) != 1 {
		t.Fatalf("search=JELLY: %d %+v", res.StatusCode, folders)
	}
	// No match.
	res = s.call(http.MethodGet, homelabFolders+"?search=nope", tok, nil, &folders)
	if res.StatusCode != http.StatusOK || len(folders.Folders) != 0 {
		t.Fatalf("search=nope: %d %+v", res.StatusCode, folders)
	}
	// Empty or absent is every row.
	res = s.call(http.MethodGet, homelabFolders, tok, nil, &folders)
	if res.StatusCode != http.StatusOK || len(folders.Folders) != 2 {
		t.Fatalf("no search: %d %+v", res.StatusCode, folders)
	}
	res = s.call(http.MethodGet, homelabFolders+"?search=", tok, nil, &folders)
	if res.StatusCode != http.StatusOK || len(folders.Folders) != 2 {
		t.Fatalf("empty search: %d %+v", res.StatusCode, folders)
	}

	var secrets api.SecretListResponse
	res = s.call(http.MethodGet, dev+"/secrets?search=db", tok, nil, &secrets)
	if res.StatusCode != http.StatusOK || len(secrets.Secrets) != 1 || secrets.Secrets[0].Key != "DB_PASSWORD" {
		t.Fatalf("search=db: %d %+v", res.StatusCode, secrets)
	}
	res = s.call(http.MethodGet, dev+"/secrets?search=key", tok, nil, &secrets)
	if res.StatusCode != http.StatusOK || len(secrets.Secrets) != 1 || secrets.Secrets[0].Key != "API_KEY" {
		t.Fatalf("search=key: %d %+v", res.StatusCode, secrets)
	}
	res = s.call(http.MethodGet, dev+"/secrets", tok, nil, &secrets)
	if res.StatusCode != http.StatusOK || len(secrets.Secrets) != 2 {
		t.Fatalf("no search: %d %+v", res.StatusCode, secrets)
	}
}

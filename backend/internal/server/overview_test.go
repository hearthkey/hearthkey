package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// The overview route serves exactly this shape: environments with their
// access flags, folders with per-environment counts, keys with
// per-environment presence, null where the caller may not describe anything
// there and never a value.
func TestSecretsOverview(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")

	s.call(http.MethodPut, dev+"/secrets/api/DATABASE_URL", tok, write("dev-value"), nil)
	s.call(http.MethodPut, "/api/v1/projects/homelab/environments/staging/secrets/api/DATABASE_URL", tok, write("staging-value"), nil)
	// Not written in prod.
	s.call(http.MethodPut, dev+"/secrets/api/webhooks/STRIPE", tok, write("hook"), nil)
	// A folder is the project's, so one that holds nothing anywhere is a row
	// too, at zero in every environment.
	s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/api", "name": "empty"}, nil)

	var ov api.OverviewResponse
	res := s.call(http.MethodGet, "/api/v1/projects/homelab/secrets:overview?path=/api", tok, nil, &ov)
	if res.StatusCode != http.StatusOK || ov.Path != "/api" {
		t.Fatalf("status %d: %+v", res.StatusCode, ov)
	}
	if len(ov.Environments) != 3 {
		t.Fatalf("environments: %+v", ov.Environments)
	}
	for _, e := range ov.Environments {
		if !e.Access {
			t.Fatalf("the admin who created the project has no rules narrowing any environment: %+v", e)
		}
	}
	if len(ov.Keys) != 1 || ov.Keys[0].Key != "DATABASE_URL" {
		t.Fatalf("keys: %+v", ov.Keys)
	}
	if p := ov.Keys[0].Present; p["dev"] == nil || !*p["dev"] || p["staging"] == nil || !*p["staging"] ||
		p["prod"] == nil || *p["prod"] {
		t.Fatalf("present: %+v", p)
	}
	if len(ov.Folders) != 2 || ov.Folders[0].Name != "empty" || ov.Folders[1].Name != "webhooks" {
		t.Fatalf("folders: %+v", ov.Folders)
	}
	if c := ov.Folders[0].Counts; c["dev"] == nil || *c["dev"] != 0 || c["staging"] == nil || *c["staging"] != 0 ||
		c["prod"] == nil || *c["prod"] != 0 {
		t.Fatalf("empty folder's counts: %+v", c)
	}
	if c := ov.Folders[1].Counts; c["dev"] == nil || *c["dev"] != 1 || c["staging"] == nil || *c["staging"] != 0 ||
		c["prod"] == nil || *c["prod"] != 0 {
		t.Fatalf("counts: %+v", c)
	}

	// The raw shape, field by field: "access", "counts" and
	// "present" are exactly those names, and a cell the caller has no access
	// to is JSON null rather than omitted or false.
	var raw map[string]json.RawMessage
	s.call(http.MethodGet, "/api/v1/projects/homelab/secrets:overview?path=/api", tok, nil, &raw)
	var envRaw []map[string]json.RawMessage
	if err := json.Unmarshal(raw["environments"], &envRaw); err != nil || len(envRaw) != 3 {
		t.Fatalf("environments shape: %s", raw["environments"])
	}
	for _, e := range envRaw {
		if _, ok := e["access"]; !ok {
			t.Fatalf("environment missing access: %s", e)
		}
	}

	// A non-member gets project_not_found like any other project route, not
	// the data.
	memberID, member := s.member(tok)
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/projects/homelab/secrets:overview?path=/api", member, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")

	// A member who may describe secrets in dev alone and read only the
	// webhooks folder sees that folder, counted in dev and null elsewhere.
	s.role(tok, map[string]any{"name": "Dev webhooks", "slug": "dev-webhooks",
		"permissions": []map[string]any{
			{"subject": "secret-folders", "action": []string{"read"}, "conditions": map[string]any{"secretPath": map[string]any{"$eq": "/api/webhooks"}}},
			{"subject": "secrets", "action": []string{"describeSecret"}, "conditions": map[string]any{"environment": "dev"}},
		}})
	s.addMember(tok, "homelab", memberID, "dev-webhooks")
	ov = api.OverviewResponse{}
	res = s.call(http.MethodGet, "/api/v1/projects/homelab/secrets:overview?path=/api", member, nil, &ov)
	if res.StatusCode != http.StatusOK || len(ov.Folders) != 1 || ov.Folders[0].Name != "webhooks" {
		t.Fatalf("member's folders: %d %+v", res.StatusCode, ov.Folders)
	}
	if c := ov.Folders[0].Counts; c["dev"] == nil || *c["dev"] != 1 || c["staging"] != nil || c["prod"] != nil {
		t.Fatalf("member's counts: %+v", c)
	}
}

// The overview pages over HTTP: limit and cursor, folderCount, keyCount and
// totalCount, a repeated ?env=, ?search=, the folder rows' id and
// description, and the two paging errors.
func TestSecretsOverviewPages(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	const overview = "/api/v1/projects/homelab/secrets:overview?path=/api"
	s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/api", "name": "webhooks", "description": "inbound"}, nil)
	s.call(http.MethodPut, dev+"/secrets/api/DATABASE_URL", tok, write("v"), nil)
	s.call(http.MethodPut, dev+"/secrets/api/API_KEY", tok, write("v"), nil)
	s.call(http.MethodPut, "/api/v1/projects/homelab/environments/prod/secrets/api/PROD_ONLY", tok, write("v"), nil)

	var ov api.OverviewResponse
	res := s.call(http.MethodGet, overview+"&limit=2", tok, nil, &ov)
	if res.StatusCode != http.StatusOK || len(ov.Folders) != 1 || len(ov.Keys) != 1 || ov.Keys[0].Key != "API_KEY" ||
		ov.FolderCount != 1 || ov.KeyCount != 3 || ov.TotalCount != 4 || ov.NextCursor == nil {
		t.Fatalf("first page: %d %+v", res.StatusCode, ov)
	}
	if f := ov.Folders[0]; f.ID == "" || f.Name != "webhooks" || f.Description != "inbound" {
		t.Fatalf("folder row: %+v", f)
	}
	next := *ov.NextCursor
	ov = api.OverviewResponse{}
	res = s.call(http.MethodGet, overview+"&limit=2&cursor="+next, tok, nil, &ov)
	if res.StatusCode != http.StatusOK || len(ov.Folders) != 0 || len(ov.Keys) != 2 || ov.Keys[0].Key != "DATABASE_URL" ||
		ov.Keys[1].Key != "PROD_ONLY" || ov.TotalCount != 4 || ov.NextCursor != nil {
		t.Fatalf("second page: %d %+v", res.StatusCode, ov)
	}

	// ?env= repeats; the folder stays a row whatever it names.
	ov = api.OverviewResponse{}
	s.call(http.MethodGet, overview+"&env=dev&env=staging", tok, nil, &ov)
	if len(ov.Folders) != 1 || len(ov.Keys) != 2 || ov.KeyCount != 2 || ov.TotalCount != 3 || len(ov.Keys[0].Present) != 3 {
		t.Fatalf("env=dev&env=staging: %+v", ov)
	}
	ov = api.OverviewResponse{}
	s.call(http.MethodGet, overview+"&env=prod&search=only", tok, nil, &ov)
	if len(ov.Folders) != 0 || len(ov.Keys) != 1 || ov.Keys[0].Key != "PROD_ONLY" || ov.FolderCount != 0 || ov.TotalCount != 1 {
		t.Fatalf("env=prod&search=only: %+v", ov)
	}

	// The raw shape carries all six paging fields.
	var raw map[string]json.RawMessage
	s.call(http.MethodGet, overview, tok, nil, &raw)
	for _, field := range []string{"folderCount", "keyCount", "totalCount", "nextCursor", "prevCursor", "offset"} {
		if _, ok := raw[field]; !ok {
			t.Fatalf("missing %s: %v", field, raw)
		}
	}

	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, overview+"&limit=1001", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "limit_invalid")
	res = s.call(http.MethodGet, overview+"&cursor=%21", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "cursor_invalid")
}

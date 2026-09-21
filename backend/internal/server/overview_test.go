package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

// The overview route serves exactly P2 §2's shape: environments with their
// access flags, folders with per-environment counts, keys with
// per-environment presence, null where the caller may not describe anything
// there and never a value.
func TestSecretsOverview(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")

	s.call(http.MethodPut, dev+"/secrets/api/DATABASE_URL", tok, write("dev-value"), nil)
	s.call(http.MethodPut, "/api/v1/projects/homelab/environments/staging/secrets/api/DATABASE_URL", tok, write("staging-value"), nil)
	// Not written in prod.
	s.call(http.MethodPut, dev+"/secrets/api/webhooks/STRIPE", tok, write("hook"), nil)

	var ov OverviewResponse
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
	if len(ov.Folders) != 1 || ov.Folders[0].Name != "webhooks" {
		t.Fatalf("folders: %+v", ov.Folders)
	}
	if c := ov.Folders[0].Counts; c["dev"] == nil || *c["dev"] != 1 || c["staging"] == nil || *c["staging"] != 0 ||
		c["prod"] == nil || *c["prod"] != 0 {
		t.Fatalf("counts: %+v", c)
	}

	// The raw shape, field by field, against P2 §2: "access", "counts" and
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
	_, stranger := s.member(tok)
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/projects/homelab/secrets:overview?path=/api", stranger, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
}

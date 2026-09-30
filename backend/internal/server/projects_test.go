package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// project creates a project with the three default environments.
func (s *dbServer) project(token, slug string) api.ProjectResponse {
	s.t.Helper()
	var p api.ProjectResponse
	res := s.call(http.MethodPost, "/api/v1/projects", token, map[string]any{"name": slug}, &p)
	if res.StatusCode != http.StatusCreated {
		s.t.Fatalf("create project %s: %d", slug, res.StatusCode)
	}
	return p
}

// addMember gives a principal a membership of a project with one role.
func (s *dbServer) addMember(token, project, subjectID, role string) api.MembershipResponse {
	s.t.Helper()
	return s.addMemberOfKind(token, project, "user", subjectID, role)
}

// addMemberOfKind is addMember for a principal of any kind.
func (s *dbServer) addMemberOfKind(token, project, kind, subjectID, role string) api.MembershipResponse {
	s.t.Helper()
	var m api.MembershipResponse
	res := s.call(http.MethodPost, "/api/v1/projects/"+project+"/memberships", token, map[string]any{
		"subject": map[string]any{"type": kind, "id": subjectID},
		"roles":   []map[string]any{{"role": role}},
	}, &m)
	if res.StatusCode != http.StatusCreated {
		s.t.Fatalf("add %s %s to %s as %s: %d", kind, subjectID, project, role, res.StatusCode)
	}
	return m
}

// A fresh instance has no projects at all: nothing creates one on its behalf.
func TestProjectsStartEmpty(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	var list api.ProjectListResponse
	res := s.call(http.MethodGet, "/api/v1/projects", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Projects) != 0 || list.NextCursor != nil {
		t.Fatalf("empty list: %d %+v", res.StatusCode, list)
	}
	var raw map[string]json.RawMessage
	s.call(http.MethodGet, "/api/v1/projects", tok, nil, &raw)
	if string(raw["projects"]) != "[]" || string(raw["nextCursor"]) != "null" {
		t.Fatalf("empty list shape: %v", raw)
	}
}

func TestProjectLifecycle(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token

	var p api.ProjectResponse
	res := s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Billing service", "description": "invoices"}, &p)
	if res.StatusCode != http.StatusCreated || p.Slug != "billing-service" || p.Name != "Billing service" || p.Description != "invoices" {
		t.Fatalf("create: %d %+v", res.StatusCode, p)
	}
	// The three defaults, in order, when the request names none.
	if len(p.Environments) != 3 || p.Environments[0].Slug != "dev" || p.Environments[1].Slug != "staging" ||
		p.Environments[2].Slug != "prod" || p.Environments[2].Position != 3 {
		t.Fatalf("default environments: %+v", p.Environments)
	}
	if p.IsMember != true || len(p.Roles) == 0 || p.DeletedAt != nil {
		t.Fatalf("membership fields: %+v", p)
	}

	// Addressable by slug and by id alike.
	for _, ref := range []string{"billing-service", p.ID} {
		var got api.ProjectResponse
		if res := s.call(http.MethodGet, "/api/v1/projects/"+ref, tok, nil, &got); res.StatusCode != http.StatusOK || got.ID != p.ID {
			t.Fatalf("get %s: %d %+v", ref, res.StatusCode, got)
		}
	}

	var bad httpx.ErrorResponse
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Again", "slug": "billing-service"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "project_slug_taken")
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Bad", "slug": "Not A Slug"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "slug_invalid")
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": ""}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "name_empty")
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": strings.Repeat("n", 65)}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "name_too_long")
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Long", "description": strings.Repeat("d", 257)}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "description_too_long")
	res = s.call(http.MethodGet, "/api/v1/projects/nope", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")

	// Patch changes what it names and nothing else.
	res = s.call(http.MethodPatch, "/api/v1/projects/billing-service", tok, map[string]any{"slug": "billing"}, &p)
	if res.StatusCode != http.StatusOK || p.Slug != "billing" || p.Name != "Billing service" || p.Description != "invoices" || p.EnforceMFA {
		t.Fatalf("patch: %d %+v", res.StatusCode, p)
	}
	res = s.call(http.MethodPatch, "/api/v1/projects/billing", tok, map[string]any{}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")

	// Delete needs the slug repeated.
	res = s.call(http.MethodDelete, "/api/v1/projects/billing?confirm=wrong", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "confirmation_mismatch")
	res = s.call(http.MethodDelete, "/api/v1/projects/billing", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "confirmation_mismatch")
	if res := s.call(http.MethodDelete, "/api/v1/projects/billing?confirm=billing", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	res = s.call(http.MethodGet, "/api/v1/projects/billing", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")

	// It is gone from the listing, and the slug is free again.
	var list api.ProjectListResponse
	s.call(http.MethodGet, "/api/v1/projects", tok, nil, &list)
	if len(list.Projects) != 0 {
		t.Fatalf("deleted project still listed: %+v", list)
	}
	s.call(http.MethodGet, "/api/v1/projects?all=true", tok, nil, &list)
	if len(list.Projects) != 1 || list.Projects[0].DeletedAt == nil {
		t.Fatalf("?all=true: %+v", list)
	}
	taken := s.project(tok, "billing")

	// Restore needs a free slug; purge needs the slug repeated.
	res = s.call(http.MethodPost, "/api/v1/projects/"+p.ID+":restore", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "project_slug_taken")
	var back api.ProjectResponse
	res = s.call(http.MethodPost, "/api/v1/projects/"+p.ID+":restore", tok, map[string]any{"slug": "billing-old"}, &back)
	if res.StatusCode != http.StatusOK || back.Slug != "billing-old" || back.DeletedAt != nil || len(back.Environments) != 3 {
		t.Fatalf("restore: %d %+v", res.StatusCode, back)
	}
	res = s.call(http.MethodPost, "/api/v1/projects/billing-old:restore", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	res = s.call(http.MethodPost, "/api/v1/projects/"+taken.ID+":purge?confirm=billing", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
	if res := s.call(http.MethodDelete, "/api/v1/projects/billing?confirm=billing", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete again: %d", res.StatusCode)
	}
	res = s.call(http.MethodPost, "/api/v1/projects/"+taken.ID+":purge?confirm=wrong", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "confirmation_mismatch")
	if res := s.call(http.MethodPost, "/api/v1/projects/"+taken.ID+":purge?confirm=billing", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("purge: %d", res.StatusCode)
	}
	s.call(http.MethodGet, "/api/v1/projects?all=true", tok, nil, &list)
	if len(list.Projects) != 1 || list.Projects[0].Slug != "billing-old" {
		t.Fatalf("after purge: %+v", list)
	}
}

// A project's second-step requirement is off until somebody asks for it, and
// it is a change of its own on PATCH.
func TestProjectEnforceMfaSetting(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token

	p := s.project(tok, "homelab")
	if p.EnforceMFA {
		t.Fatalf("a new project enforces two-step verification: %+v", p)
	}
	var bad httpx.ErrorResponse
	res := s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")

	// A session the requirement would refuse may not turn it on, because it
	// would be locked out at once, turning it off included; the project is
	// left as it was. Turning it off, and sending what is already set, are
	// not refused.
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{"enforceMfa": true}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "mfa_required_for_project")
	var seen api.ProjectResponse
	res = s.call(http.MethodGet, "/api/v1/projects/homelab", tok, nil, &seen)
	if res.StatusCode != http.StatusOK || seen.EnforceMFA {
		t.Fatalf("after the refusal: %d %+v", res.StatusCode, seen)
	}
	var patched api.ProjectResponse
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{"enforceMfa": false}, &patched)
	if res.StatusCode != http.StatusOK || patched.EnforceMFA {
		t.Fatalf("enforceMfa false from a password-only session: %d %+v", res.StatusCode, patched)
	}

	// A session that signed in with a second step may turn it on, and the
	// requirement then applies to everybody, that session included.
	secret, _ := s.enrolTOTP(tok)
	stepped := s.signInWithTOTP("password1", secret)
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", stepped, map[string]any{"enforceMfa": true}, &patched)
	if res.StatusCode != http.StatusOK || !patched.EnforceMFA || patched.MFARequired || patched.Slug != "homelab" || patched.Name != "homelab" {
		t.Fatalf("enforceMfa: %d %+v", res.StatusCode, patched)
	}
}

// The two settings about adding a secret: which environments a new one is
// offered in, and what an add of a key that is already there does.
func TestProjectSecretSettings(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token

	p := s.project(tok, "homelab")
	if p.SecretOverwrite != model.OverwriteWarn || p.DefaultEnvironments == nil || len(p.DefaultEnvironments) != 0 {
		t.Fatalf("a new project: %+v", p)
	}
	var patched api.ProjectResponse
	res := s.call(http.MethodPatch, "/api/v1/projects/homelab", tok,
		map[string]any{"secretOverwrite": "error", "defaultEnvironments": []string{"prod", "dev"}}, &patched)
	if res.StatusCode != http.StatusOK || patched.SecretOverwrite != model.OverwriteError ||
		!slices.Equal(patched.DefaultEnvironments, []string{"dev", "prod"}) {
		t.Fatalf("patch: %d %+v", res.StatusCode, patched)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{"secretOverwrite": "sometimes"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "setting_invalid")
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{"defaultEnvironments": []string{"qa"}}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "setting_invalid")

	// An add of a key that is there is refused under "error"; a write that
	// is not an add is the upsert it always was.
	put := func(body map[string]any) (*http.Response, httpx.ErrorResponse) {
		var out httpx.ErrorResponse
		return s.call(http.MethodPut, "/api/v1/projects/homelab/environments/dev/secrets/TZ", tok, body, &out), out
	}
	if res, _ := put(map[string]any{"value": "UTC", "add": true}); res.StatusCode != http.StatusCreated {
		t.Fatalf("first add: %d", res.StatusCode)
	}
	res, bad = put(map[string]any{"value": "CET", "add": true})
	errorCode(t, res, &bad, http.StatusConflict, "secret_exists")
	if res, _ := put(map[string]any{"value": "CET"}); res.StatusCode != http.StatusOK {
		t.Fatalf("upsert: %d", res.StatusCode)
	}
	// Under "warn" it is the acknowledgement a flagged key gets.
	s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{"secretOverwrite": "warn"}, &patched)
	res, bad = put(map[string]any{"value": "EET", "add": true})
	errorCode(t, res, &bad, http.StatusBadRequest, "key_acknowledgement_required")
	if res, _ := put(map[string]any{"value": "EET", "add": true, "acknowledgeWarnings": true}); res.StatusCode != http.StatusOK {
		t.Fatalf("acknowledged add: %d", res.StatusCode)
	}

	// An empty list clears the defaults.
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{"defaultEnvironments": []string{}}, &patched)
	if res.StatusCode != http.StatusOK || len(patched.DefaultEnvironments) != 0 || patched.SecretOverwrite != model.OverwriteWarn {
		t.Fatalf("cleared: %d %+v", res.StatusCode, patched)
	}
}

// A project's colour: chosen at random unless the create names one, changed
// by a patch like any other field, and one of the ten either way.
func TestProjectColor(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token

	p := s.project(tok, "homelab")
	if !slices.Contains(model.ProjectColors, p.Color) {
		t.Fatalf("a chosen colour: %q", p.Color)
	}
	var named api.ProjectResponse
	res := s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Media", "color": "teal"}, &named)
	if res.StatusCode != http.StatusCreated || named.Color != model.ColorTeal {
		t.Fatalf("a named colour: %d %+v", res.StatusCode, named)
	}

	var patched api.ProjectResponse
	res = s.call(http.MethodPatch, "/api/v1/projects/media", tok, map[string]any{"color": "violet"}, &patched)
	if res.StatusCode != http.StatusOK || patched.Color != model.ColorViolet || patched.Name != "Media" ||
		patched.Slug != "media" || patched.SecretOverwrite != model.OverwriteWarn || len(patched.Environments) != 3 {
		t.Fatalf("patch: %d %+v", res.StatusCode, patched)
	}
	res = s.call(http.MethodPatch, "/api/v1/projects/media", tok, map[string]any{"description": "films"}, &patched)
	if res.StatusCode != http.StatusOK || patched.Color != model.ColorViolet {
		t.Fatalf("a later patch changed it: %d %+v", res.StatusCode, patched)
	}
	// The account page draws the same chip.
	var account api.AccountResponse
	s.call(http.MethodGet, "/api/v1/account", tok, nil, &account)
	i := slices.IndexFunc(account.Projects, func(a api.AccountProjectResponse) bool { return a.Slug == "media" })
	if i < 0 || account.Projects[i].Color != model.ColorViolet {
		t.Fatalf("the account's projects: %+v", account.Projects)
	}

	var bad httpx.ErrorResponse
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Nope", "color": "mauve"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "setting_invalid")
	if bad.Error.Params["setting"] != "color" {
		t.Fatalf("create params: %+v", bad)
	}
	bad = httpx.ErrorResponse{}
	res = s.call(http.MethodPatch, "/api/v1/projects/media", tok, map[string]any{"color": "mauve"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "setting_invalid")
	if bad.Error.Params["setting"] != "color" {
		t.Fatalf("patch params: %+v", bad)
	}
}

func TestProjectCreateChoosesEnvironments(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token

	var p api.ProjectResponse
	res := s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{
		"name":         "Homelab",
		"environments": []map[string]string{{"name": "Live", "slug": "live"}, {"name": "Lab", "slug": "lab"}},
	}, &p)
	if res.StatusCode != http.StatusCreated || len(p.Environments) != 2 || p.Environments[0].Slug != "live" || p.Environments[1].Position != 2 {
		t.Fatalf("named environments: %d %+v", res.StatusCode, p)
	}

	var copied api.ProjectResponse
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Homelab two", "environmentsFrom": "homelab"}, &copied)
	if res.StatusCode != http.StatusCreated || len(copied.Environments) != 2 || copied.Environments[0].Slug != "live" || copied.Environments[1].Slug != "lab" {
		t.Fatalf("copied environments: %d %+v", res.StatusCode, copied)
	}

	var bad httpx.ErrorResponse
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Dup",
		"environments": []map[string]string{{"name": "One", "slug": "dev"}, {"name": "Two", "slug": "dev"}}}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "environment_slug_taken")
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Missing", "environmentsFrom": "nope"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")
}

func TestEnvironmentRoutes(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	const envs = "/api/v1/projects/homelab/environments"

	var list api.EnvironmentListResponse
	res := s.call(http.MethodGet, envs, tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Environments) != 3 || list.Environments[0].Slug != "dev" {
		t.Fatalf("list: %d %+v", res.StatusCode, list)
	}

	var env api.EnvironmentResponse
	res = s.call(http.MethodPost, envs, tok, map[string]any{"name": "QA"}, &env)
	if res.StatusCode != http.StatusCreated || env.Slug != "qa" || env.Position != 4 {
		t.Fatalf("create: %d %+v", res.StatusCode, env)
	}
	res = s.call(http.MethodPost, envs, tok, map[string]any{"name": "Canary", "slug": "canary", "position": 2}, &env)
	if res.StatusCode != http.StatusCreated || env.Position != 2 {
		t.Fatalf("create at a position: %d %+v", res.StatusCode, env)
	}
	s.call(http.MethodGet, envs, tok, nil, &list)
	if order := environmentOrder(list); order != "dev canary staging prod qa" {
		t.Fatalf("after insert: %s", order)
	}

	var bad httpx.ErrorResponse
	res = s.call(http.MethodPost, envs, tok, map[string]any{"name": "Again", "slug": "dev"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "environment_slug_taken")
	res = s.call(http.MethodPost, envs, tok, map[string]any{"slug": "noname"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "name_empty")
	res = s.call(http.MethodPost, "/api/v1/projects/nope/environments", tok, map[string]any{"name": "QA"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")

	// Rename, re-slug and reposition, together or apart.
	res = s.call(http.MethodPatch, envs+"/prod", tok, map[string]any{"name": "Production", "slug": "production", "rewriteRules": true}, &env)
	if res.StatusCode != http.StatusOK || env.Name != "Production" || env.Slug != "production" {
		t.Fatalf("rename: %d %+v", res.StatusCode, env)
	}
	res = s.call(http.MethodPatch, envs+"/production", tok, map[string]any{"position": 1}, &env)
	if res.StatusCode != http.StatusOK || env.Position != 1 {
		t.Fatalf("reposition: %d %+v", res.StatusCode, env)
	}
	s.call(http.MethodGet, envs, tok, nil, &list)
	if order := environmentOrder(list); order != "production dev canary staging qa" {
		t.Fatalf("after reposition: %s", order)
	}
	res = s.call(http.MethodPatch, envs+"/production", tok, map[string]any{}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")
	res = s.call(http.MethodPatch, envs+"/nope", tok, map[string]any{"name": "X"}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "environment_not_found")
	res = s.call(http.MethodPatch, envs+"/production", tok, map[string]any{"slug": "dev"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "environment_slug_taken")

	// Delete needs the slug repeated and closes the gap it leaves.
	res = s.call(http.MethodDelete, envs+"/canary?confirm=wrong", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "confirmation_mismatch")
	res = s.call(http.MethodDelete, envs+"/canary", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "confirmation_mismatch")
	if res := s.call(http.MethodDelete, envs+"/canary?confirm=canary", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	s.call(http.MethodGet, envs, tok, nil, &list)
	if order := environmentOrder(list); order != "production dev staging qa" {
		t.Fatalf("after delete: %s", order)
	}
	res = s.call(http.MethodDelete, envs+"/canary?confirm=canary", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "environment_not_found")
}

func environmentOrder(list api.EnvironmentListResponse) string {
	slugs := make([]string, 0, len(list.Environments))
	for _, e := range list.Environments {
		slugs = append(slugs, e.Slug)
	}
	return strings.Join(slugs, " ")
}

// The listing is in slug order and pages with limit and cursor.
func TestProjectListPages(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	for _, slug := range []string{"charlie", "alpha", "bravo"} {
		s.project(tok, slug)
	}
	var list api.ProjectListResponse
	res := s.call(http.MethodGet, "/api/v1/projects?limit=2", tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Projects) != 2 || list.Projects[0].Slug != "alpha" || list.NextCursor == nil {
		t.Fatalf("first page: %d %+v", res.StatusCode, list)
	}
	res = s.call(http.MethodGet, "/api/v1/projects?limit=2&cursor="+*list.NextCursor, tok, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Projects) != 1 || list.Projects[0].Slug != "charlie" || list.NextCursor != nil {
		t.Fatalf("second page: %d %+v", res.StatusCode, list)
	}
	// Every project carries its environments inline.
	if len(list.Projects[0].Environments) != 3 {
		t.Fatalf("environments inline: %+v", list.Projects[0])
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/projects?limit=1001", tok, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "limit_invalid")
}

// admins on GET /projects?all=true names who holds the admin role directly,
// live and non-temporary, and only on that listing: an ordinary GET /projects
// omits the field entirely, and a non-administrator's ?all=true is silently
// their own projects (TB-10c), which never carries it either.
func TestProjectAdminsOnAllTrueListing(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, dana := s.member(admin)
	erikID, _ := s.invited(admin, "erik@example.com", "Erik", "Steinke")
	s.addMember(admin, "homelab", danaID, "admin")
	s.addMember(admin, "homelab", erikID, "viewer")

	var plain api.ProjectListResponse
	res := s.call(http.MethodGet, "/api/v1/projects", admin, nil, &plain)
	if res.StatusCode != http.StatusOK || len(plain.Projects) != 1 || plain.Projects[0].Admins != nil {
		t.Fatalf("plain listing carries admins: %+v", plain.Projects[0])
	}

	var all api.ProjectListResponse
	res = s.call(http.MethodGet, "/api/v1/projects?all=true", admin, nil, &all)
	if res.StatusCode != http.StatusOK || len(all.Projects) != 1 || all.Projects[0].Admins == nil {
		t.Fatalf("?all=true: %d %+v", res.StatusCode, all)
	}
	admins := *all.Projects[0].Admins
	if len(admins) != 2 {
		t.Fatalf("admins: %+v, want the creator and dana, not erik", admins)
	}
	var names []string
	for _, a := range admins {
		names = append(names, a.Name)
	}
	if !strings.Contains(strings.Join(names, ","), "Ada Lovelace") || !strings.Contains(strings.Join(names, ","), "Dana Okafor") {
		t.Fatalf("admins: %+v", admins)
	}

	// A non-administrator's ?all=true is quietly their own projects (TB-10c),
	// which is never the listing that carries admins.
	var danaAll api.ProjectListResponse
	res = s.call(http.MethodGet, "/api/v1/projects?all=true", dana, nil, &danaAll)
	if res.StatusCode != http.StatusOK || len(danaAll.Projects) != 1 || danaAll.Projects[0].Admins != nil {
		t.Fatalf("a non-administrator's ?all=true: %+v", danaAll.Projects[0])
	}
}

// The request log names the project and environment a request resolved to.
func TestRequestLogCarriesProjectAndEnvironment(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	s.logs.Reset()
	if res := s.call(http.MethodPut, dev+"/secrets/K", tok, map[string]string{"value": "v"}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("put: %d", res.StatusCode)
	}
	var line string
	for _, l := range strings.Split(s.logs.String(), "\n") {
		if strings.Contains(l, "msg=request") && strings.Contains(l, "method=PUT ") {
			line = l
		}
	}
	if !strings.Contains(line, "project=homelab") || !strings.Contains(line, "env=dev") || !strings.Contains(line, "key=K") {
		t.Fatalf("request line: %s", line)
	}
	if !strings.Contains(s.logs.String(), "action=secret.created") || !strings.Contains(s.logs.String(), "env=dev") {
		t.Fatalf("audit line missing the environment:\n%s", s.logs.String())
	}
}

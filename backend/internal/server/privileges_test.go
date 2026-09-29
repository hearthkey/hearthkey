package server

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// An additional privilege has no route of its own yet — TB-12 serves them —
// so these tests write one the way those routes will, through the store. What
// is being tested is the resolution, not the writing.
func (s *dbServer) grantPrivilege(membershipID, slug, permissions string, window *model.TemporaryWindow) {
	s.t.Helper()
	id, err := uuid.Parse(membershipID)
	if err != nil {
		s.t.Fatalf("membership id %q: %v", membershipID, err)
	}
	if _, err := store.New(s.pool).CreateAdditionalPrivilege(context.Background(), store.NewAdditionalPrivilege{
		MembershipID: id, Slug: slug, Permissions: []byte(permissions), Temporary: window}); err != nil {
		s.t.Fatalf("grant %s: %v", slug, err)
	}
}

// readProd is a privilege document granting the two read actions on
// everything below one path of prod, which is what milestone 1's allow
// patterns were reaching for and could not say: they knew no environment and
// could not tell describing a key from having its value.
func readProd(path string) string {
	return `[{"subject": "secrets", "action": ["describeSecret", "readValue"],
		"conditions": {"environment": "prod", "secretPath": {"$glob": "` + path + `"}}}]`
}

// Milestone 1's scenario, steps 4 and 6, set up the way this design does it:
// the identity that carried allow patterns is a no-access member of the
// project with two privileges, and what it may reach is exactly what they
// name. Nothing was translated; the membership is the whole of its access.
func TestIdentityWithPrivilegesReachesExactlyWhatTheyName(t *testing.T) {
	const prod = "/api/v1/projects/homelab/environments/prod"
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	addresses := []string{"jellyfin/DB_PASSWORD", "jellyfin/db/HOST", "homeassistant/TOKEN", "shared/TZ"}
	for _, env := range []string{prod, dev} {
		for _, address := range addresses {
			if res := s.call(http.MethodPut, env+"/secrets/"+address, tok, write("v:"+address), nil); res.StatusCode != http.StatusCreated {
				t.Fatalf("put %s %s: %d", env, address, res.StatusCode)
			}
		}
	}
	id, itok := s.identity(tok)
	m := s.addMemberOfKind(tok, "homelab", "identity", id, "no-access")

	// No access is a member who may do nothing: the project is there and
	// holds nothing they can see.
	var exp api.ExportSecretsResponse
	if res := s.call(http.MethodPost, prod+"/secrets:export", itok, nil, &exp); res.StatusCode != http.StatusOK || len(exp.Secrets) != 0 {
		t.Fatalf("no-access export: %d %+v", res.StatusCode, exp)
	}

	s.grantPrivilege(m.ID, "jellyfin", readProd("/jellyfin/**"), nil)
	s.grantPrivilege(m.ID, "shared", readProd("/shared/**"), nil)

	// Step 4: it exports exactly the keys the two privileges name, values and
	// all, and nothing else of the environment.
	if res := s.call(http.MethodPost, prod+"/secrets:export", itok, nil, &exp); res.StatusCode != http.StatusOK {
		t.Fatalf("export: %d", res.StatusCode)
	}
	got := make([]string, 0, len(exp.Secrets))
	for _, sec := range exp.Secrets {
		got = append(got, sec.Path+"/"+sec.Key+"="+sec.Value)
	}
	slices.Sort(got)
	want := []string{
		"/jellyfin/DB_PASSWORD=v:jellyfin/DB_PASSWORD",
		"/jellyfin/db/HOST=v:jellyfin/db/HOST",
		"/shared/TZ=v:shared/TZ",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("exported %v", got)
	}

	// Step 6: the key no privilege names is answered for as one that is not
	// there, so the identity does not learn it exists.
	var bad httpx.ErrorResponse
	res := s.call(http.MethodGet, prod+"/secrets/homeassistant/TOKEN", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	res = s.call(http.MethodGet, prod+"/secrets/homeassistant/NOTHING", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")

	// The environment is part of the rule, so the same keys in dev are
	// outside it too.
	if res := s.call(http.MethodPost, dev+"/secrets:export", itok, nil, &exp); res.StatusCode != http.StatusOK || len(exp.Secrets) != 0 {
		t.Fatalf("dev export: %d %+v", res.StatusCode, exp)
	}
	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")

	// Reading is all they were given: writing where they may read is refused
	// by the permission check alone. Nothing refuses a write for being an
	// identity's any more; the rules are the whole of it.
	res = s.call(http.MethodPut, prod+"/secrets/jellyfin/DB_PASSWORD", itok, map[string]any{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	if res.StatusCode == http.StatusForbidden && bad.Error.Params["action"] != "create" {
		t.Errorf("refusal params %v", bad.Error.Params)
	}
}

// An identity may write wherever a rule allows it: milestone 1 refused every
// write an identity made, and nothing refuses one now but the rules.
func TestAPrivilegeLetsAnIdentityWrite(t *testing.T) {
	const prod = "/api/v1/projects/homelab/environments/prod"
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	if res := s.call(http.MethodPut, prod+"/secrets/jellyfin/DB_PASSWORD", tok, write("hunter2"), nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("seed: %d", res.StatusCode)
	}
	id, itok := s.identity(tok)
	m := s.addMemberOfKind(tok, "homelab", "identity", id, "no-access")
	s.grantPrivilege(m.ID, "jellyfin-read", readProd("/jellyfin/**"), nil)

	// Read only: a write is permission_denied naming the action, not a 404,
	// because the caller may describe the key.
	var bad httpx.ErrorResponse
	res := s.call(http.MethodPut, prod+"/secrets/jellyfin/NEW", itok, map[string]any{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")

	// With create it writes, and the version says the write happened.
	s.grantPrivilege(m.ID, "jellyfin-write", `[{"subject": "secrets", "action": ["create", "edit"],
		"conditions": {"environment": "prod", "secretPath": {"$glob": "/jellyfin/**"}}}]`, nil)
	var put api.PutSecretResponse
	if res := s.call(http.MethodPut, prod+"/secrets/jellyfin/NEW", itok, map[string]any{"value": "x"}, &put); res.StatusCode != http.StatusCreated || put.Version != 1 {
		t.Fatalf("identity write: %d %+v", res.StatusCode, put)
	}
	if res := s.call(http.MethodPut, prod+"/secrets/jellyfin/DB_PASSWORD", itok, map[string]any{"value": "hunter3"}, &put); res.StatusCode != http.StatusOK || put.Version != 2 {
		t.Fatalf("identity edit: %d %+v", res.StatusCode, put)
	}
	// The rule's conditions still bound it: another folder is refused, and
	// deleting was never granted at all. A refused write is permission_denied
	// wherever it is aimed, because the address it names is one it would have
	// created, so the refusal says nothing about what is there.
	res = s.call(http.MethodPut, prod+"/secrets/homeassistant/NEW", itok, map[string]any{"value": "x"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
	res = s.call(http.MethodDelete, prod+"/secrets/jellyfin/DB_PASSWORD", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
}

// An expired privilege grants nothing, without anything having run to make it
// so, and the row is still there: the window is a filter in the query that
// resolves it, and the listing answers "who could do this last Tuesday".
func TestAnExpiredPrivilegeGrantsNothingAndIsStillStored(t *testing.T) {
	const prod = "/api/v1/projects/homelab/environments/prod"
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	if res := s.call(http.MethodPut, prod+"/secrets/jellyfin/DB_PASSWORD", tok, write("hunter2"), nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("seed: %d", res.StatusCode)
	}
	id, itok := s.identity(tok)
	m := s.addMemberOfKind(tok, "homelab", "identity", id, "no-access")

	now := time.Now()
	s.grantPrivilege(m.ID, "lapsed", readProd("/jellyfin/**"), &model.TemporaryWindow{
		Mode: model.TemporaryModeRelative, Range: "4h", Start: now.Add(-5 * time.Hour), End: now.Add(-time.Hour)})

	var bad httpx.ErrorResponse
	res := s.call(http.MethodGet, prod+"/secrets/jellyfin/DB_PASSWORD", itok, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "secret_not_found")
	var exp api.ExportSecretsResponse
	if res := s.call(http.MethodPost, prod+"/secrets:export", itok, nil, &exp); res.StatusCode != http.StatusOK || len(exp.Secrets) != 0 {
		t.Fatalf("export: %d %+v", res.StatusCode, exp)
	}

	// The row is still stored, expired, for whoever comes to look at it.
	stored, err := store.New(s.pool).ListAdditionalPrivileges(context.Background(), uuid.MustParse(m.ID), store.PageQuery{Limit: 100})
	list := stored.Rows
	if err != nil || len(list) != 1 || list[0].Slug != "lapsed" || list[0].Temporary == nil {
		t.Fatalf("stored: %+v %v", list, err)
	}
	// And a privilege whose window is open grants what it names, so it is the
	// window and nothing else that made the difference.
	s.grantPrivilege(m.ID, "current", readProd("/jellyfin/**"), &model.TemporaryWindow{
		Mode: model.TemporaryModeRelative, Range: "4h", Start: now.Add(-time.Hour), End: now.Add(3 * time.Hour)})
	var val api.SecretValueResponse
	if res := s.call(http.MethodGet, prod+"/secrets/jellyfin/DB_PASSWORD", itok, nil, &val); res.StatusCode != http.StatusOK || plain(val) != "hunter2" {
		t.Fatalf("inside the window: %d %+v", res.StatusCode, val)
	}
}

// Writing the same value again is a no-op, which saves a version nobody
// asked for — but only for a caller who may read the value. For one who may
// not, the comparison would answer "is this what is stored?" about whatever
// they sent, and enough guesses are the value itself, so they write a new
// version every time and learn nothing from it.
func TestPutDoesNotTellAWriterWhetherTheyGuessedTheValue(t *testing.T) {
	const prod = "/api/v1/projects/homelab/environments/prod"
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	if res := s.call(http.MethodPut, prod+"/secrets/jellyfin/DB_PASSWORD", tok, write("hunter2"), nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("seed: %d", res.StatusCode)
	}
	id, itok := s.identity(tok)
	m := s.addMemberOfKind(tok, "homelab", "identity", id, "no-access")
	// describeSecret and edit, and deliberately not readValue.
	s.grantPrivilege(m.ID, "blind-writer", `[{"subject": "secrets", "action": ["describeSecret", "edit"],
		"conditions": {"environment": "prod", "secretPath": {"$glob": "/jellyfin/**"}}}]`, nil)

	// It may describe the key and not have its value.
	var val api.SecretValueResponse
	if res := s.call(http.MethodGet, prod+"/secrets/jellyfin/DB_PASSWORD", itok, nil, &val); res.StatusCode != http.StatusOK ||
		val.Value != nil || !val.SecretValueHidden {
		t.Fatalf("hidden value: %d %+v", res.StatusCode, val)
	}

	// A wrong guess and the right one are the same answer: both write.
	var put api.PutSecretResponse
	if res := s.call(http.MethodPut, prod+"/secrets/jellyfin/DB_PASSWORD", itok, map[string]any{"value": "wrong"}, &put); res.StatusCode != http.StatusOK || put.Version != 2 {
		t.Fatalf("a wrong guess: %d %+v", res.StatusCode, put)
	}
	if res := s.call(http.MethodPut, prod+"/secrets/jellyfin/DB_PASSWORD", itok, map[string]any{"value": "wrong"}, &put); res.StatusCode != http.StatusOK || put.Version != 3 {
		t.Fatalf("the same guess again: %d %+v", res.StatusCode, put)
	}
	// The response carries no value either, so nothing in it is the answer.
	if !put.SecretValueHidden {
		t.Errorf("the write answered with the value: %+v", put)
	}

	// Given readValue as well, the no-op comes back: writing what is already
	// there costs no version.
	s.grantPrivilege(m.ID, "reader", readProd("/jellyfin/**"), nil)
	if res := s.call(http.MethodPut, prod+"/secrets/jellyfin/DB_PASSWORD", itok, map[string]any{"value": "wrong"}, &put); res.StatusCode != http.StatusOK || put.Version != 3 {
		t.Fatalf("writing the same value again: %d %+v", res.StatusCode, put)
	}
	if res := s.call(http.MethodPut, prod+"/secrets/jellyfin/DB_PASSWORD", itok, map[string]any{"value": "hunter4"}, &put); res.StatusCode != http.StatusOK || put.Version != 4 {
		t.Fatalf("a real change: %d %+v", res.StatusCode, put)
	}
}

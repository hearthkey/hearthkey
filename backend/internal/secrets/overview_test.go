package secrets

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// threeEnvironments is a second project of the fixture, with dev, staging and
// prod in that order — the order the acceptance scenario is written in — so
// Overview has three columns to work with rather than the fixture's two.
func (f *fixture) threeEnvironments(t *testing.T) []model.Environment {
	t.Helper()
	_, envs, err := f.st.CreateProject(context.Background(), store.NewProject{
		Name: "multi", Slug: "multi", CreatedBy: f.admin.Principal.ID, Color: model.ColorBlue,
		Environments: []store.NewEnvironment{
			{Name: "Development", Slug: "dev"}, {Name: "Staging", Slug: "staging"}, {Name: "Production", Slug: "prod"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return envs
}

// locationOf is the Location of one of threeEnvironments' rows, for f.put.
func locationOf(e model.Environment) Location {
	return Location{ProjectID: e.ProjectID, EnvironmentID: e.ID, Environment: e.Slug}
}

// overviewScope is the scope Overview takes, reduced from a permission
// document the way overviewScope in internal/server builds it from a
// resolution: to secrets:describeSecret, across every environment rather than
// one bound slug.
func overviewScope(t *testing.T, doc string) store.Scope {
	t.Helper()
	var parsed authz.Document
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("document: %v", err)
	}
	return store.RuleScopeAcrossEnvironments("e.slug", authz.Reduce(parsed, authz.SubjectSecrets, authz.ActionDescribeSecret))
}

// fullOverviewScope is every environment's describeSecret, the admin built-in
// role's document reduced the same way.
func fullOverviewScope(t *testing.T) store.Scope {
	t.Helper()
	admin, ok := authz.BuiltInProjectRole(authz.RoleAdmin)
	if !ok {
		t.Fatal("no built-in admin role")
	}
	return store.RuleScopeAcrossEnvironments("e.slug", authz.Reduce(admin.Permissions, authz.SubjectSecrets, authz.ActionDescribeSecret))
}

// folderReadScope is the secret-folders read scope Overview takes to decide
// which child folders are rows, reduced from a document the way the server's
// projectAccess builds it.
func folderReadScope(t *testing.T, doc string) store.Scope {
	t.Helper()
	var parsed authz.Document
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("document: %v", err)
	}
	return store.RuleScopeAcrossEnvironments("e.slug", authz.Reduce(parsed, authz.SubjectSecretFolders, authz.ActionRead))
}

// allFolders reads every folder of the project.
func allFolders(t *testing.T) store.Scope {
	t.Helper()
	return folderReadScope(t, `[{"subject":"secret-folders","action":["read"]}]`)
}

func present(cells map[string]*bool, slug string) any {
	v, ok := cells[slug]
	if !ok || v == nil {
		return nil
	}
	return *v
}

func count(cells map[string]*int, slug string) any {
	v, ok := cells[slug]
	if !ok || v == nil {
		return nil
	}
	return *v
}

// The acceptance of the task: a key present in dev and staging and absent in
// prod reports true, true, false — the caller can describe every
// environment, so the difference is entirely the data's.
func TestOverviewReportsPresenceAcrossEnvironments(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	envs := f.threeEnvironments(t)
	dev, staging := envs[0], envs[1]

	f.put(t, locationOf(dev), at("/api", "DATABASE_URL"), "v-dev")
	f.put(t, locationOf(staging), at("/api", "DATABASE_URL"), "v-staging")
	// Not written in prod at all.

	ov, err := f.svc.Overview(ctx, envs[0].ProjectID, envs, allFolders(t), fullOverviewScope(t), "/api", OverviewFilter{}, httpx.Page{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Environments) != 3 {
		t.Fatalf("environments: %+v", ov.Environments)
	}
	for _, e := range ov.Environments {
		if !e.Access {
			t.Fatalf("environment %s: access %v, want true for every one", e.Slug, e.Access)
		}
	}
	if len(ov.Keys) != 1 || ov.Keys[0].Key != "DATABASE_URL" {
		t.Fatalf("keys: %+v", ov.Keys)
	}
	cells := ov.Keys[0].Present
	if got := present(cells, "dev"); got != true {
		t.Errorf("dev: %v, want true", got)
	}
	if got := present(cells, "staging"); got != true {
		t.Errorf("staging: %v, want true", got)
	}
	if got := present(cells, "prod"); got != false {
		t.Errorf("prod: %v, want false (data says no, access says yes)", got)
	}
}

// With no describeSecret in prod, the prod column is null rather than false,
// however the data reads there — access is judged before presence, one
// column at a time.
func TestOverviewHidesAnEnvironmentWithNoAccess(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	envs := f.threeEnvironments(t)
	prod := envs[2]

	// The key exists in every environment, prod included, so a null there can
	// only be the access check's doing.
	for _, e := range envs {
		f.put(t, locationOf(e), at("/api", "DATABASE_URL"), "v-"+e.Slug)
	}
	if _, err := f.st.CreateFolder(ctx, prod.ProjectID, "/api/webhooks", ""); err != nil {
		t.Fatal(err)
	}
	f.put(t, locationOf(prod), at("/api/webhooks", "STRIPE"), "v-hook")

	scope := overviewScope(t, `[
		{"subject":"secrets","action":["describeSecret"],
		 "conditions":{"environment":{"$in":["dev","staging"]}}}]`)
	ov, err := f.svc.Overview(ctx, prod.ProjectID, envs, allFolders(t), scope, "/api", OverviewFilter{}, httpx.Page{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	access := map[string]bool{}
	for _, e := range ov.Environments {
		access[e.Slug] = e.Access
	}
	if !access["dev"] || !access["staging"] || access["prod"] {
		t.Fatalf("access: %+v", access)
	}

	if len(ov.Keys) != 1 {
		t.Fatalf("keys: %+v", ov.Keys)
	}
	cells := ov.Keys[0].Present
	if got := present(cells, "dev"); got != true {
		t.Errorf("dev: %v, want true", got)
	}
	if got := present(cells, "staging"); got != true {
		t.Errorf("staging: %v, want true", got)
	}
	if got := present(cells, "prod"); got != nil {
		t.Errorf("prod: %v, want null even though the key is there", got)
	}

	// The folder is the project's, so it is a row whatever holds secrets in
	// it: dev and staging count nothing there, and prod's cell is null like
	// its keys', even though prod is where the folder's one secret is.
	if len(ov.Folders) != 1 || ov.Folders[0].Name != "webhooks" {
		t.Fatalf("folders: %+v", ov.Folders)
	}
	counts := ov.Folders[0].Counts
	if count(counts, "dev") != 0 || count(counts, "staging") != 0 || count(counts, "prod") != nil {
		t.Fatalf("folder counts: dev %v, staging %v, prod %v", count(counts, "dev"), count(counts, "staging"), count(counts, "prod"))
	}

	// Which folders are rows is the folder-read scope's answer: one that does
	// not reach /api/webhooks leaves the grid with no folder at all.
	elsewhere := folderReadScope(t, `[{"subject":"secret-folders","action":["read"],"conditions":{"secretPath":"/other"}}]`)
	ov, err = f.svc.Overview(ctx, prod.ProjectID, envs, elsewhere, scope, "/api", OverviewFilter{}, httpx.Page{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Folders) != 0 {
		t.Fatalf("folders outside the folder scope: %+v", ov.Folders)
	}
}

// A caller who may describe nothing anywhere still sees the folders they may
// read, with every cell null: the tree is the project's, and what is in it is
// each environment's.
func TestOverviewListsReadableFoldersWithNoAccessAnywhere(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	envs := f.threeEnvironments(t)
	if _, err := f.st.CreateFolder(ctx, envs[0].ProjectID, "/api/webhooks", ""); err != nil {
		t.Fatal(err)
	}
	f.put(t, locationOf(envs[0]), at("/api/webhooks", "STRIPE"), "v")

	ov, err := f.svc.Overview(ctx, envs[0].ProjectID, envs, allFolders(t), overviewScope(t, `[]`), "/api", OverviewFilter{}, httpx.Page{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ov.Environments {
		if e.Access {
			t.Fatalf("environment %s: access", e.Slug)
		}
	}
	if len(ov.Folders) != 1 || ov.Folders[0].Name != "webhooks" {
		t.Fatalf("folders: %+v", ov.Folders)
	}
	for _, e := range envs {
		if got := count(ov.Folders[0].Counts, e.Slug); got != nil {
			t.Errorf("%s: %v, want null", e.Slug, got)
		}
	}
	if len(ov.Keys) != 0 {
		t.Fatalf("keys: %+v", ov.Keys)
	}
}

// A folder holding secrets in one accessible environment and none in another
// reports its count as zero there, not null, mirroring the key case: access,
// then data.
func TestOverviewFolderCountsAcrossEnvironments(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	envs := f.threeEnvironments(t)
	dev := envs[0]

	if _, err := f.st.CreateFolder(ctx, dev.ProjectID, "/api/webhooks", ""); err != nil {
		t.Fatal(err)
	}
	f.put(t, locationOf(dev), at("/api/webhooks", "STRIPE"), "v1")
	f.put(t, locationOf(dev), at("/api/webhooks", "GITHUB"), "v2")
	// Nothing is written there in staging or in prod.

	ov, err := f.svc.Overview(ctx, envs[0].ProjectID, envs, allFolders(t), fullOverviewScope(t), "/api", OverviewFilter{}, httpx.Page{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Folders) != 1 || ov.Folders[0].Name != "webhooks" {
		t.Fatalf("folders: %+v", ov.Folders)
	}
	cells := ov.Folders[0].Counts
	if got := count(cells, "dev"); got != 2 {
		t.Errorf("dev: %v, want 2", got)
	}
	if got := count(cells, "staging"); got != 0 {
		t.Errorf("staging: %v, want 0 (the folder is there, empty in staging)", got)
	}
	if got := count(cells, "prod"); got != 0 {
		t.Errorf("prod: %v, want 0 (empty in prod, and full access)", got)
	}
}

// overviewRows renders a page of the grid as its folder names then its keys,
// the one sequence the overview pages through.
func overviewRows(ov Overview) []string {
	out := []string{}
	for _, f := range ov.Folders {
		out = append(out, f.Name+"/")
	}
	for _, k := range ov.Keys {
		out = append(out, k.Key)
	}
	return out
}

// overviewAll follows the overview's cursor to the end, limit rows at a
// time, checking that every page answers the same counts.
func overviewAll(t *testing.T, f *fixture, envs []model.Environment, scope store.Scope, q OverviewFilter, limit int) ([]string, []Overview) {
	t.Helper()
	var rows []string
	var pages []Overview
	page := httpx.Page{Limit: limit}
	for {
		ov, err := f.svc.Overview(context.Background(), envs[0].ProjectID, envs, allFolders(t), scope, "/api", q, page)
		if err != nil {
			t.Fatal(err)
		}
		if len(pages) > 0 && (ov.FolderCount != pages[0].FolderCount || ov.KeyCount != pages[0].KeyCount) {
			t.Fatalf("page %d counts %d+%d, first page said %d+%d", len(pages), ov.FolderCount, ov.KeyCount, pages[0].FolderCount, pages[0].KeyCount)
		}
		pages = append(pages, ov)
		rows = append(rows, overviewRows(ov)...)
		if ov.Next == "" {
			break
		}
		if len(pages) > 20 {
			t.Fatal("no end in sight")
		}
		after, err := httpx.ParsePage(httptest.NewRequest("GET", "/?cursor="+ov.Next, nil))
		if err != nil {
			t.Fatal(err)
		}
		page.After = after.After
	}
	if n := pages[0].FolderCount + pages[0].KeyCount; n != len(rows) {
		t.Fatalf("counts say %d rows, the pages held %v", n, rows)
	}
	return rows, pages
}

// The overview pages its rows as one sequence, the folders by name and then
// the keys by key, a page crossing from one to the other; ?search= narrows
// both, and ?env= only which keys are rows, never a row's cells.
func TestOverviewPagesFoldersThenKeys(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	envs := f.threeEnvironments(t)
	dev, staging, prod := envs[0], envs[1], envs[2]
	for _, path := range []string{"/api/webhooks", "/api/assets"} {
		if _, err := f.st.CreateFolder(ctx, dev.ProjectID, path, "about "+path); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"DB_URL", "API_KEY", "WEBHOOK_SECRET"} {
		f.put(t, locationOf(dev), at("/api", key), "v")
	}
	f.put(t, locationOf(staging), at("/api", "DB_URL"), "v")
	f.put(t, locationOf(prod), at("/api", "PROD_ONLY"), "v")

	all, pages := overviewAll(t, f, envs, fullOverviewScope(t), OverviewFilter{}, 3)
	if strings.Join(all, " ") != "assets/ webhooks/ API_KEY DB_URL PROD_ONLY WEBHOOK_SECRET" || len(pages) != 2 {
		t.Fatalf("sequence: %v in %d pages", all, len(pages))
	}
	if pages[0].FolderCount != 2 || pages[0].KeyCount != 4 {
		t.Fatalf("counts: %d folders, %d keys", pages[0].FolderCount, pages[0].KeyCount)
	}
	// The first page crosses the boundary; the folder rows carry their id and
	// description.
	if got := overviewRows(pages[0]); strings.Join(got, " ") != "assets/ webhooks/ API_KEY" {
		t.Fatalf("first page: %v", got)
	}
	if fr := pages[0].Folders[0]; fr.Description != "about /api/assets" || fr.ID == uuid.Nil {
		t.Fatalf("folder row: %+v", fr)
	}
	// A page of one: the cursor points into the folders, then the keys.
	if got, pages := overviewAll(t, f, envs, fullOverviewScope(t), OverviewFilter{}, 1); strings.Join(got, " ") != strings.Join(all, " ") || len(pages) != 6 {
		t.Fatalf("pages of one: %v in %d", got, len(pages))
	}

	// ?search= matches a folder's name or a key.
	if got, _ := overviewAll(t, f, envs, fullOverviewScope(t), OverviewFilter{Search: "hook"}, 2); strings.Join(got, " ") != "webhooks/ WEBHOOK_SECRET" {
		t.Fatalf("search: %v", got)
	}

	// ?env=prod keeps the keys prod holds; the folders stay, and a row's
	// cells still cover every environment.
	got, pages := overviewAll(t, f, envs, fullOverviewScope(t), OverviewFilter{Environments: []string{"prod"}}, 10)
	if strings.Join(got, " ") != "assets/ webhooks/ PROD_ONLY" {
		t.Fatalf("env=prod: %v", got)
	}
	if k := pages[0].Keys[0]; present(k.Present, "dev") != false || present(k.Present, "prod") != true || len(k.Present) != 3 {
		t.Fatalf("env=prod cells: %+v", k.Present)
	}
	if got, _ := overviewAll(t, f, envs, fullOverviewScope(t), OverviewFilter{Environments: []string{"staging", "prod"}}, 10); strings.Join(got, " ") != "assets/ webhooks/ DB_URL PROD_ONLY" {
		t.Fatalf("env=staging&env=prod: %v", got)
	}
	// A slug the project lacks is ignored, as if it had not been sent.
	if got, _ := overviewAll(t, f, envs, fullOverviewScope(t), OverviewFilter{Environments: []string{"qa"}}, 10); strings.Join(got, " ") != strings.Join(all, " ") {
		t.Fatalf("env=qa: %v", got)
	}
	if got, _ := overviewAll(t, f, envs, fullOverviewScope(t), OverviewFilter{Environments: []string{"qa", "staging"}}, 10); strings.Join(got, " ") != "assets/ webhooks/ DB_URL" {
		t.Fatalf("env=qa&env=staging: %v", got)
	}
	// An environment named that the caller may not describe in holds no key
	// for them: the key rows are what they may read.
	devOnly := overviewScope(t, `[{"subject":"secrets","action":["describeSecret"],"conditions":{"environment":"dev"}}]`)
	if got, _ := overviewAll(t, f, envs, devOnly, OverviewFilter{Environments: []string{"prod"}}, 10); strings.Join(got, " ") != "assets/ webhooks/" {
		t.Fatalf("env=prod without access there: %v", got)
	}
	if got, _ := overviewAll(t, f, envs, devOnly, OverviewFilter{}, 10); strings.Join(got, " ") != "assets/ webhooks/ API_KEY DB_URL WEBHOOK_SECRET" {
		t.Fatalf("dev-only access: %v", got)
	}
}

package secrets

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// threeEnvironments is a second project of the fixture, with dev, staging and
// prod in that order — the order the acceptance scenario is written in — so
// Overview has three columns to work with rather than the fixture's two.
func (f *fixture) threeEnvironments(t *testing.T) []model.Environment {
	t.Helper()
	_, envs, err := f.st.CreateProject(context.Background(), store.NewProject{
		Name: "multi", Slug: "multi", CreatedBy: f.admin.Principal.ID,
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

	ov, err := f.svc.Overview(ctx, envs, fullOverviewScope(t), "/api")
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
	if _, err := f.st.CreateFolder(ctx, prod.ID, "/api/webhooks", ""); err != nil {
		t.Fatal(err)
	}
	f.put(t, locationOf(prod), at("/api/webhooks", "STRIPE"), "v-hook")

	scope := overviewScope(t, `[
		{"subject":"secrets","action":["describeSecret"],
		 "conditions":{"environment":{"$in":["dev","staging"]}}}]`)
	ov, err := f.svc.Overview(ctx, envs, scope, "/api")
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

	// The folder that only exists in prod is not among the folders at all,
	// once prod is excluded from the query: the grid has nothing to show for
	// a folder it never asked about, which is different from a folder it
	// asked about and found nothing in (a zero cell). dev and staging hold no
	// such folder, so the grid's folders list is empty rather than one row
	// with every cell nil.
	if len(ov.Folders) != 0 {
		t.Fatalf("folders: %+v", ov.Folders)
	}
}

// A folder present in an accessible environment and not in another reports
// its count as zero there, not null, mirroring the key case: access, then
// data.
func TestOverviewFolderCountsAcrossEnvironments(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	envs := f.threeEnvironments(t)
	dev, staging := envs[0], envs[1]

	for _, e := range []model.Environment{dev, staging} {
		if _, err := f.st.CreateFolder(ctx, e.ID, "/api/webhooks", ""); err != nil {
			t.Fatal(err)
		}
	}
	f.put(t, locationOf(dev), at("/api/webhooks", "STRIPE"), "v1")
	f.put(t, locationOf(dev), at("/api/webhooks", "GITHUB"), "v2")
	// staging's webhooks folder holds nothing; prod has no such folder at all.

	ov, err := f.svc.Overview(ctx, envs, fullOverviewScope(t), "/api")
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
		t.Errorf("staging: %v, want 0 (the folder exists, empty)", got)
	}
	if got := count(cells, "prod"); got != 0 {
		t.Errorf("prod: %v, want 0 (no such folder there, and full access)", got)
	}
}

package store

import (
	"context"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
)

// overviewFixture is a store with one project of three environments, dev,
// staging and prod, the order the acceptance scenario is written in.
func overviewFixture(t *testing.T) (st *Store, by model.Principal, envs []model.Environment) {
	t.Helper()
	st = New(testdb.Open(t))
	ctx := context.Background()
	if _, err := st.InsertKMSKey(ctx, 1, []byte("wrapped"), true); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	_, envs = newProject(t, st, u.ID, "overview")
	return st, model.Principal{Type: model.PrincipalUser, ID: u.ID}, envs
}

// filterOn reduces a permission document to a Filter for secrets:describeSecret.
func filterOn(t *testing.T, doc string) authz.Filter {
	t.Helper()
	var parsed authz.Document
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("document: %v", err)
	}
	return authz.Reduce(parsed, authz.SubjectSecrets, authz.ActionDescribeSecret)
}

// TestOverviewKeysRespectsARuleWrittenAboutOneEnvironment is the mechanism a
// scope built with RuleScopeAcrossEnvironments must have: the query reads
// every environment named in one round trip, but a rule conditioned on the
// environment still hides the rows of the one it does not name from its WHERE
// clause, exactly as a bound-slug query hides them, only now the condition is
// judged against each row's own environment (e.slug) rather than one value
// bound for the whole query. This is what turns into a key's Present being
// false rather than a row at all, and — once the service leaves an
// inaccessible environment out of the ids it passes down, which is its job,
// not this query's — into a nil cell.
func TestOverviewKeysRespectsARuleWrittenAboutOneEnvironment(t *testing.T) {
	st, by, envs := overviewFixture(t)
	ctx := context.Background()
	dev, staging, prod := envs[0], envs[1], envs[2]

	// The same key at the same path in all three, so any difference in what
	// comes back is the scope's doing, not the data's.
	for _, e := range envs {
		put(t, st, e.ID, at("/api", "DB_URL"), by, "c:"+e.Slug)
	}
	ids := []uuid.UUID{dev.ID, staging.ID, prod.ID}

	// Full access: every environment named comes back. OverviewKeys orders by
	// key then environment slug, so alphabetically that is dev, prod, staging.
	keys, err := st.OverviewKeys(ctx, envs[0].ProjectID, ids, Unscoped(), "/api", []string{"DB_URL"})
	if err != nil {
		t.Fatal(err)
	}
	if envsOf(t, keys) != "dev prod staging" {
		t.Fatalf("full access: %v", keys)
	}

	// A rule that only names dev and staging: prod's row is absent, even
	// though prod's id is still among the ones asked for — the exclusion is
	// the compiled predicate's, not the caller's.
	scope := RuleScopeAcrossEnvironments("e.slug", filterOn(t, `[
		{"subject":"secrets","action":["describeSecret"],
		 "conditions":{"environment":{"$in":["dev","staging"]}}}]`))
	keys, err = st.OverviewKeys(ctx, envs[0].ProjectID, ids, scope, "/api", []string{"DB_URL"})
	if err != nil {
		t.Fatal(err)
	}
	if envsOf(t, keys) != "dev staging" {
		t.Fatalf("narrowed access: %v, want only dev and staging", keys)
	}

	// A rule naming only prod is the mirror image: dev and staging vanish.
	onlyProd := RuleScopeAcrossEnvironments("e.slug", filterOn(t, `[
		{"subject":"secrets","action":["describeSecret"],
		 "conditions":{"environment":"prod"}}]`))
	keys, err = st.OverviewKeys(ctx, envs[0].ProjectID, ids, onlyProd, "/api", []string{"DB_URL"})
	if err != nil {
		t.Fatal(err)
	}
	if envsOf(t, keys) != "prod" {
		t.Fatalf("prod-only access: %v", keys)
	}

	// The key is one row of the listing however many environments hold it,
	// and a row only where the scope describes it.
	if page, total, err := rowsOf(st.OverviewKeyPage(ctx, envs[0].ProjectID, ids, Unscoped(), "/api", "", PageQuery{Limit: 10})); err != nil ||
		total != 1 || strings.Join(page, " ") != "DB_URL" {
		t.Fatalf("key page: %v %d %v", page, total, err)
	}
	if page, total, err := rowsOf(st.OverviewKeyPage(ctx, envs[0].ProjectID, []uuid.UUID{dev.ID}, onlyProd, "/api", "", PageQuery{Limit: 10})); err != nil ||
		total != 0 || len(page) != 0 {
		t.Fatalf("key page where it is not described: %v %d %v", page, total, err)
	}
}

// TestOverviewFoldersCountsRespectTheScope is OverviewFolders' half of the
// same guarantee. A child folder's own row is scoped only by the folder-read
// scope: a folder is the project's, so every one the caller may read comes
// back once per environment asked about (which environments to ask about is
// the service's decision, made once with Scope.Allows before either query
// runs), but the secrets a folder's count adds up are exactly the ones the
// secrets scope allows, the same predicate OverviewKeys runs as a WHERE
// clause, run here as the LEFT JOIN's condition instead so a folder that holds
// nothing the caller may describe still comes back, at zero, rather than
// vanishing.
func TestOverviewFoldersCountsRespectTheScope(t *testing.T) {
	st, by, envs := overviewFixture(t)
	ctx := context.Background()
	dev, staging, prod := envs[0], envs[1], envs[2]
	project := dev.ProjectID
	ids := []uuid.UUID{dev.ID}

	for _, path := range []string{"/api/webhooks", "/api/empty"} {
		if _, err := st.CreateFolder(ctx, project, path, ""); err != nil {
			t.Fatal(err)
		}
	}
	put(t, st, dev.ID, at("/api/webhooks", "STRIPE"), by, "c:stripe")
	put(t, st, dev.ID, at("/api/webhooks", "GITHUB"), by, "c:github")
	put(t, st, prod.ID, at("/api/webhooks", "STRIPE"), by, "c:stripe")

	// counts is the page of folder rows the folder scope selects, with their
	// counts in the environments named under the secrets scope.
	counts := func(folders, scope Scope, envIDs []uuid.UUID) string {
		t.Helper()
		rows, total, err := rowsOf(st.OverviewFolderPage(ctx, project, folders, "/api", "", PageQuery{Limit: 10}))
		if err != nil || total != len(rows) {
			t.Fatalf("folder page: %+v %d %v", rows, total, err)
		}
		ids := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		cells, err := st.OverviewFolderCounts(ctx, project, envIDs, ids, scope)
		if err != nil {
			t.Fatal(err)
		}
		// One count for every folder in every environment, zero included.
		if len(cells) != len(rows)*len(envIDs) {
			t.Fatalf("counts: %+v for %d folders and %d environments", cells, len(rows), len(envIDs))
		}
		return countsOf(rows, cells)
	}

	if got := counts(Unscoped(), Unscoped(), ids); got != "empty webhooks dev=2" {
		t.Fatalf("full access: %s", got)
	}
	// Every environment named gets a count for every folder, zero where it
	// holds nothing: the folder is there in all of them.
	if got := counts(Unscoped(), Unscoped(), []uuid.UUID{dev.ID, staging.ID, prod.ID}); got != "empty webhooks dev=2 prod=1" {
		t.Fatalf("every environment: %s", got)
	}
	// With no environment named, each folder the caller may read is still a
	// row, with nothing counted.
	if got := counts(Unscoped(), Unscoped(), nil); got != "empty webhooks" {
		t.Fatalf("no environment: %s", got)
	}

	// The folder-read scope decides which folders are rows at all.
	var folderDoc authz.Document
	if err := json.Unmarshal([]byte(`[{"subject":"secret-folders","action":["read"],
		"conditions":{"secretPath":{"$glob":"/api/web*"}}}]`), &folderDoc); err != nil {
		t.Fatal(err)
	}
	webOnly := RuleScopeAcrossEnvironments("e.slug", authz.Reduce(folderDoc, authz.SubjectSecretFolders, authz.ActionRead))
	if got := counts(webOnly, Unscoped(), ids); got != "webhooks dev=2" {
		t.Fatalf("folder scope: %s", got)
	}
	if got := counts(Scope{}, Unscoped(), ids); got != "" {
		t.Fatalf("no folder may be read: %s", got)
	}

	// A rule that describes STRIPE alone: the folder is still there, its
	// count is one rather than two.
	narrow := RuleScopeAcrossEnvironments("e.slug", filterOn(t, `[
		{"subject":"secrets","action":["describeSecret"],
		 "conditions":{"environment":"dev","secretName":"STRIPE"}}]`))
	if got := counts(Unscoped(), narrow, ids); got != "empty webhooks dev=1" {
		t.Fatalf("narrowed to one key: %s", got)
	}

	// A rule that describes nothing at all: the folder is still listed, at
	// zero — the environment as a whole is what Scope.Allows and the service
	// use to decide access, not any one folder's count.
	none := RuleScopeAcrossEnvironments("e.slug", filterOn(t, `[
		{"subject":"secrets","action":["describeSecret"],
		 "conditions":{"environment":"dev","secretName":"NOPE"}}]`))
	if got := counts(Unscoped(), none, ids); got != "empty webhooks" {
		t.Fatalf("narrowed to nothing: %s", got)
	}

	// The page is a page: in name order, after the cursor, with the count of
	// every matching row; ?search= narrows both.
	page, total, err := rowsOf(st.OverviewFolderPage(ctx, project, Unscoped(), "/api", "", PageQuery{After: "empty", Limit: 10}))
	if err != nil || total != 2 || len(page) != 1 || page[0].Name != "webhooks" {
		t.Fatalf("after the cursor: %+v %d %v", page, total, err)
	}
	page, total, err = rowsOf(st.OverviewFolderPage(ctx, project, Unscoped(), "/api", "HOOK", PageQuery{Limit: 10}))
	if err != nil || total != 1 || len(page) != 1 || page[0].Name != "webhooks" {
		t.Fatalf("search: %+v %d %v", page, total, err)
	}
}

// countsOf renders a page of folder rows by name, then the non-zero counts
// by environment slug, summed across the folders.
func countsOf(rows []model.OverviewFolder, cells []OverviewFolderCount) string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Name)
	}
	sum := map[string]int{}
	for _, c := range cells {
		sum[c.Environment] += c.Count
	}
	for _, env := range sortedKeys(sum) {
		if sum[env] != 0 {
			out = append(out, env+"="+strconv.Itoa(sum[env]))
		}
	}
	return strings.Join(out, " ")
}

func envsOf(t *testing.T, keys []OverviewKey) string {
	t.Helper()
	var out []string
	for _, k := range keys {
		out = append(out, k.Environment)
	}
	return strings.Join(out, " ")
}

// The overview grid never opens a value: OverviewFolderCount and OverviewKey
// carry no ciphertext or value field at all, and both are decoded with
// pgx.RowToStructByName, which requires the struct's fields and the query's
// columns to match one for one. Neither query could select a value column
// without breaking every other test in this file with a decode error, so this
// is the query's own guarantee, checked here by reflection rather than by
// parsing SQL text.
func TestOverviewSelectsNoValueColumn(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeOf(model.OverviewFolder{}), reflect.TypeOf(OverviewFolderCount{}), reflect.TypeOf(OverviewKey{})} {
		for i := 0; i < typ.NumField(); i++ {
			name := strings.ToLower(typ.Field(i).Name)
			if strings.Contains(name, "cipher") || strings.Contains(name, "value") {
				t.Fatalf("%s carries a %s field, which pgx.RowToStructByName would require the query to select", typ, typ.Field(i).Name)
			}
		}
	}
}

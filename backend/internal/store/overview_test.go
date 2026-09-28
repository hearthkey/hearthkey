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
	keys, err := st.OverviewKeys(ctx, envs[0].ProjectID, ids, Unscoped(), "/api")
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
	keys, err = st.OverviewKeys(ctx, envs[0].ProjectID, ids, scope, "/api")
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
	keys, err = st.OverviewKeys(ctx, envs[0].ProjectID, ids, onlyProd, "/api")
	if err != nil {
		t.Fatal(err)
	}
	if envsOf(t, keys) != "prod" {
		t.Fatalf("prod-only access: %v", keys)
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

	all, err := st.OverviewFolders(ctx, project, ids, Unscoped(), Unscoped(), "/api")
	if err != nil {
		t.Fatal(err)
	}
	if countsOf(all) != "empty:dev=0 webhooks:dev=2" {
		t.Fatalf("full access: %+v", all)
	}

	// Every environment named gets a row for every folder, zero where it
	// holds nothing: the folder is there in all of them.
	every, err := st.OverviewFolders(ctx, project, []uuid.UUID{dev.ID, staging.ID, prod.ID}, Unscoped(), Unscoped(), "/api")
	if err != nil {
		t.Fatal(err)
	}
	if got := countsOf(every); got != "empty:dev=0 empty:prod=0 empty:staging=0 webhooks:dev=2 webhooks:prod=1 webhooks:staging=0" {
		t.Fatalf("every environment: %s", got)
	}

	// With no environment named, each folder the caller may read still comes
	// back, once and with no environment.
	bare, err := st.OverviewFolders(ctx, project, nil, Unscoped(), Unscoped(), "/api")
	if err != nil {
		t.Fatal(err)
	}
	if got := countsOf(bare); got != "empty:=0 webhooks:=0" {
		t.Fatalf("no environment: %s", got)
	}

	// The folder-read scope decides which folders are rows at all.
	var folderDoc authz.Document
	if err := json.Unmarshal([]byte(`[{"subject":"secret-folders","action":["read"],
		"conditions":{"secretPath":{"$glob":"/api/web*"}}}]`), &folderDoc); err != nil {
		t.Fatal(err)
	}
	webOnly := RuleScopeAcrossEnvironments("e.slug", authz.Reduce(folderDoc, authz.SubjectSecretFolders, authz.ActionRead))
	some, err := st.OverviewFolders(ctx, project, ids, webOnly, Unscoped(), "/api")
	if err != nil {
		t.Fatal(err)
	}
	if got := countsOf(some); got != "webhooks:dev=2" {
		t.Fatalf("folder scope: %s", got)
	}
	if none, err := st.OverviewFolders(ctx, project, ids, Scope{}, Unscoped(), "/api"); err != nil || len(none) != 0 {
		t.Fatalf("no folder may be read: %+v %v", none, err)
	}

	// A rule that describes STRIPE alone: the folder is still there, its
	// count is one rather than two.
	narrow := RuleScopeAcrossEnvironments("e.slug", filterOn(t, `[
		{"subject":"secrets","action":["describeSecret"],
		 "conditions":{"environment":"dev","secretName":"STRIPE"}}]`))
	one, err := st.OverviewFolders(ctx, project, ids, Unscoped(), narrow, "/api")
	if err != nil {
		t.Fatal(err)
	}
	if got := countsOf(one); got != "empty:dev=0 webhooks:dev=1" {
		t.Fatalf("narrowed to one key: %s", got)
	}

	// A rule that describes nothing at all: the folder is still listed, at
	// zero — the environment as a whole is what Scope.Allows and the service
	// use to decide access, not any one folder's count.
	none := RuleScopeAcrossEnvironments("e.slug", filterOn(t, `[
		{"subject":"secrets","action":["describeSecret"],
		 "conditions":{"environment":"dev","secretName":"NOPE"}}]`))
	zero, err := st.OverviewFolders(ctx, project, ids, Unscoped(), none, "/api")
	if err != nil {
		t.Fatal(err)
	}
	if got := countsOf(zero); got != "empty:dev=0 webhooks:dev=0" {
		t.Fatalf("narrowed to nothing: %s", got)
	}
}

// countsOf renders OverviewFolders rows as name:environment=count, in the
// order the query returned them.
func countsOf(rows []OverviewFolderCount) string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Name+":"+r.Environment+"="+strconv.Itoa(r.Count))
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
	for _, typ := range []reflect.Type{reflect.TypeOf(OverviewFolderCount{}), reflect.TypeOf(OverviewKey{})} {
		for i := 0; i < typ.NumField(); i++ {
			name := strings.ToLower(typ.Field(i).Name)
			if strings.Contains(name, "cipher") || strings.Contains(name, "value") {
				t.Fatalf("%s carries a %s field, which pgx.RowToStructByName would require the query to select", typ, typ.Field(i).Name)
			}
		}
	}
}

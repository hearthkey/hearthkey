package store

import (
	"context"
	"encoding/json"
	"reflect"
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
	keys, err := st.OverviewKeys(ctx, ids, Unscoped(), "/api")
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
	keys, err = st.OverviewKeys(ctx, ids, scope, "/api")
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
	keys, err = st.OverviewKeys(ctx, ids, onlyProd, "/api")
	if err != nil {
		t.Fatal(err)
	}
	if envsOf(t, keys) != "prod" {
		t.Fatalf("prod-only access: %v", keys)
	}
}

// TestOverviewFoldersCountsRespectTheScope is OverviewFolders' half of the
// same guarantee. A child folder's own row is not itself scoped — every live
// child of an environment the caller was asked about is a candidate row,
// because which environments to ask about is the service's decision, made
// once with Scope.Allows before either query runs (see the package comment)
// — but the secrets a folder's count adds up are exactly the ones the scope
// allows, the same predicate OverviewKeys runs as a WHERE clause, run here as
// the LEFT JOIN's condition instead so a folder that holds nothing the caller
// may describe still comes back, at zero, rather than vanishing.
func TestOverviewFoldersCountsRespectTheScope(t *testing.T) {
	st, by, envs := overviewFixture(t)
	ctx := context.Background()
	dev := envs[0]
	ids := []uuid.UUID{dev.ID}

	if _, err := st.CreateFolder(ctx, dev.ID, "/api/webhooks", ""); err != nil {
		t.Fatal(err)
	}
	put(t, st, dev.ID, at("/api/webhooks", "STRIPE"), by, "c:stripe")
	put(t, st, dev.ID, at("/api/webhooks", "GITHUB"), by, "c:github")

	all, err := st.OverviewFolders(ctx, ids, Unscoped(), "/api")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Name != "webhooks" || all[0].Count != 2 {
		t.Fatalf("full access: %+v", all)
	}

	// A rule that describes STRIPE alone: the folder is still there, its
	// count is one rather than two.
	narrow := RuleScopeAcrossEnvironments("e.slug", filterOn(t, `[
		{"subject":"secrets","action":["describeSecret"],
		 "conditions":{"environment":"dev","secretName":"STRIPE"}}]`))
	one, err := st.OverviewFolders(ctx, ids, narrow, "/api")
	if err != nil {
		t.Fatal(err)
	}
	if len(one) != 1 || one[0].Name != "webhooks" || one[0].Count != 1 {
		t.Fatalf("narrowed to one key: %+v", one)
	}

	// A rule that describes nothing at all: the folder is still listed, at
	// zero — the environment as a whole is what Scope.Allows and the service
	// use to decide access, not any one folder's count.
	none := RuleScopeAcrossEnvironments("e.slug", filterOn(t, `[
		{"subject":"secrets","action":["describeSecret"],
		 "conditions":{"environment":"dev","secretName":"NOPE"}}]`))
	zero, err := st.OverviewFolders(ctx, ids, none, "/api")
	if err != nil {
		t.Fatal(err)
	}
	if len(zero) != 1 || zero[0].Count != 0 {
		t.Fatalf("narrowed to nothing: %+v", zero)
	}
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

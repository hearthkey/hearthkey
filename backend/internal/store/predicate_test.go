package store

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

func TestKeyMatchesAnyBuildsSQL(t *testing.T) {
	var args []any
	if got := keyMatchesAny("key", nil, &args); got != "FALSE" || len(args) != 0 {
		t.Errorf("empty: %q %v", got, args)
	}
	args = []any{"already"}
	got := keyMatchesAny("s.key", model.AllowPatterns{"jellyfin/*", "shared/TZ"}, &args)
	want := `(s.key LIKE $2 ESCAPE '\' OR s.key LIKE $3 ESCAPE '\')`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if len(args) != 3 || args[1] != "jellyfin/%" || args[2] != "shared/TZ" {
		t.Errorf("args %v", args)
	}
	args = nil
	if got := keyMatchesAny("key", model.AllowPatterns{"*"}, &args); got != `key LIKE $1 ESCAPE '\'` {
		t.Errorf("single: %q", got)
	}
}

func TestPathPredicatesBuildSQL(t *testing.T) {
	var args []any
	if got := pathIs("f.path", "/a", &args); got != "f.path = $1" || args[0] != "/a" {
		t.Errorf("pathIs: %q %v", got, args)
	}
	args = nil
	if got := pathUnder("f.path", model.RootPath, &args); got != "TRUE" || len(args) != 0 {
		t.Errorf("pathUnder(root): %q %v", got, args)
	}
	args = nil
	got := pathUnder("f.path", "/a_1", &args)
	if got != `(f.path = $1 OR f.path LIKE $2 ESCAPE '\')` || args[0] != "/a_1" || args[1] != `/a\_1/%` {
		t.Errorf("pathUnder: %q %v", got, args)
	}
	args = nil
	if got := pathBelow("f.path", model.RootPath, &args); got != `(f.path LIKE $1 ESCAPE '\' AND f.path <> $2)` || args[0] != "/%" {
		t.Errorf("pathBelow(root): %q %v", got, args)
	}
}

// The path predicates and the Go matchers in internal/model are two
// implementations of one rule. This runs a table of paths through both
// against real Postgres.
func TestPathPredicatesAgreeWithGoMatchers(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	_, envs := newProject(t, st, by, "homelab", "dev")
	env := envs[0].ID

	paths := []string{
		"/a", "/a/b", "/a/b/c", "/ab", "/ab/c", "/a-1", "/a_1", "/a_1/b",
		"/b", "/b/a", "/jellyfin", "/jellyfin/db", "/jellyfin2", "/shared",
	}
	for _, path := range paths {
		if _, err := st.CreateFolder(ctx, env, path, ""); err != nil {
			t.Fatalf("create %s: %v", path, err)
		}
	}
	// A soft-deleted folder is never in a listing, whatever the predicate.
	if _, err := st.CreateFolder(ctx, env, "/gone", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, "UPDATE folders SET deleted_at = now() WHERE environment_id = $1 AND path = '/gone'", env); err != nil {
		t.Fatal(err)
	}
	live := append([]string{model.RootPath}, paths...)

	for _, of := range []string{model.RootPath, "/a", "/a/b", "/ab", "/a_1", "/nothing"} {
		for _, tc := range []struct {
			name      string
			predicate func(string, string, *[]any) string
			want      func(string) bool
		}{
			{"under", pathUnder, func(p string) bool { return model.PathUnder(p, of) }},
			{"below", pathBelow, func(p string) bool { return model.PathUnder(p, of) && p != of }},
			{"child", pathChildOf, func(p string) bool { return model.PathChildOf(p, of) }},
			{"is", pathIs, func(p string) bool { return p == of }},
		} {
			args := []any{env}
			q := "SELECT f.path FROM folders f WHERE f.environment_id = $1 AND f.deleted_at IS NULL AND " +
				tc.predicate("f.path", of, &args) + " ORDER BY f.path"
			got, err := pgx.CollectRows(mustQuery(t, st.pool, q, args...), pgx.RowTo[string])
			if err != nil {
				t.Fatalf("%s %s: %v", tc.name, of, err)
			}
			var want []string
			for _, p := range live {
				if tc.want(p) {
					want = append(want, p)
				}
			}
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("%s of %q\n sql %v\n  go %v", tc.name, of, got, want)
			}
		}
	}
}

// The SQL address expression and model.Address.Name are two spellings of one
// string, and the allow patterns are matched against it in both.
func TestAddressPredicateAgreesWithGoMatcher(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	_, envs := newProject(t, st, by, "homelab", "dev")
	env := envs[0].ID
	principal := model.Principal{Type: model.PrincipalUser, ID: by}
	if _, err := st.InsertKMSKey(ctx, 1, []byte("wrapped"), true); err != nil {
		t.Fatal(err)
	}

	addresses := []model.Address{
		{Path: "/", Key: "TZ"},
		{Path: "/shared", Key: "TZ"},
		{Path: "/shared", Key: "TZ2"},
		{Path: "/shared", Key: "tz"},
		{Path: "/shared", Key: "DB_PASSWORD"},
		{Path: "/jellyfin", Key: "DB_PASSWORD"},
		{Path: "/jellyfin", Key: "API_KEY"},
		{Path: "/jellyfin/nested", Key: "deeper"},
		{Path: "/jellyfin2", Key: "DB_PASSWORD"},
		{Path: "/homeassistant", Key: "TOKEN"},
		{Path: "/a/b", Key: "TZ"},
		{Path: "/", Key: "abc"},
		{Path: "/", Key: "aXXbYYc"},
		{Path: "/", Key: "under_score"},
		{Path: "/dot.dash-key", Key: "x.y-z"},
	}
	for _, addr := range addresses {
		if _, _, _, _, err := st.PutSecret(ctx, env, addr, true, nil, principal, sealing("c", 1)); err != nil {
			t.Fatalf("put %s: %v", addr, err)
		}
	}
	// A soft-deleted duplicate must never be returned.
	if err := st.DeleteSecret(ctx, env, model.Address{Path: "/jellyfin2", Key: "DB_PASSWORD"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	var live []model.Address
	for _, addr := range addresses {
		if addr.Path != "/jellyfin2" {
			live = append(live, addr)
		}
	}

	lists := []model.AllowPatterns{
		nil,
		{"*"},
		{"shared/TZ"},
		{"jellyfin/*"},
		{"jellyfin/*", "shared/TZ"},
		{"*/TZ"},
		{"jellyfin/DB_*"},
		{"a*b*c"},
		{"under_score"},
		{"under*"},
		{"**"},
		{"TZ"},
		{"nomatch/*", "also/none"},
	}
	for _, patterns := range lists {
		args := []any{env}
		q := "SELECT " + addressExpr("f.path", "s.key") + " FROM secrets s JOIN folders f ON f.id = s.folder_id" +
			" WHERE f.environment_id = $1 AND s.deleted_at IS NULL AND " + keyMatchesAny(addressExpr("f.path", "s.key"), patterns, &args) +
			" ORDER BY 1"
		got, err := pgx.CollectRows(mustQuery(t, st.pool, q, args...), pgx.RowTo[string])
		if err != nil {
			t.Fatalf("%v: %v", patterns, err)
		}
		var want []string
		for _, addr := range live {
			if patterns.Allows(addr.Name()) {
				want = append(want, addr.Name())
			}
		}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("patterns %v\n sql %v\n  go %v", patterns, got, want)
		}
	}
}

// The C collation on folders.path is what lets a subtree predicate use the
// unique index on (environment_id, path), which is the whole reason the path
// is materialised. With sequential scans disabled, it shows up in the plan.
func TestSubtreePredicateUsesIndex(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	_, envs := newProject(t, st, by, "homelab", "dev")
	args := []any{envs[0].ID}
	q := "EXPLAIN SELECT f.path FROM folders f WHERE f.deleted_at IS NULL AND f.environment_id = $1 AND " +
		pathUnder("f.path", "/jellyfin", &args)
	tx, err := st.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SET LOCAL enable_seqscan = off"); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		t.Fatal(err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(lines, "\n")
	if !strings.Contains(plan, "folders_path_live_idx") {
		t.Fatalf("plan does not use folders_path_live_idx:\n%s", plan)
	}
}

func TestAddressCursor(t *testing.T) {
	var args []any
	if got := addressAfter("", &args); got != "TRUE" || len(args) != 0 {
		t.Errorf("empty cursor: %q %v", got, args)
	}
	args = nil
	got := addressAfter(AddressCursorKey("/a", "K"), &args)
	if got != "(f.path, s.key) > ($1, $2)" || args[0] != "/a" || args[1] != "K" {
		t.Errorf("cursor: %q %v", got, args)
	}
	// A cursor a client made up resumes somewhere rather than failing.
	args = nil
	if got := addressAfter("nonsense", &args); got != "(f.path, s.key) > ($1, $2)" || args[0] != "nonsense" || args[1] != "" {
		t.Errorf("made-up cursor: %q %v", got, args)
	}
}

func mustQuery(t *testing.T, pool interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, q string, args ...any) pgx.Rows {
	t.Helper()
	rows, err := pool.Query(context.Background(), q, args...)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return rows
}

package store

import (
	"context"
	"slices"
	"strings"
	"testing"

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

func TestKeyHasPrefix(t *testing.T) {
	var args []any
	if got := keyHasPrefix("key", "", &args); got != "TRUE" {
		t.Errorf("empty prefix: %q", got)
	}
	got := keyHasPrefix("key", "app_1/", &args)
	if got != `key LIKE $1 ESCAPE '\'` || args[0] != `app\_1/%` {
		t.Errorf("got %q %v", got, args)
	}
}

// The SQL predicate and the Go matcher are two implementations of one rule.
// This runs a table of keys and patterns through both against real Postgres.
func TestKeyMatchesAnyAgreesWithGoMatcher(t *testing.T) {
	st, by := projectsFixture(t)
	pool := st.pool
	ctx := context.Background()
	_, envs := newProject(t, st, by, "homelab", "dev")
	env := envs[0].ID

	keys := []string{
		"TZ", "shared/TZ", "shared/TZ2", "shared/tz", "shared/DB_PASSWORD",
		"jellyfin", "jellyfin/DB_PASSWORD", "jellyfin/API_KEY", "jellyfin/nested/deeper",
		"jellyfin2/DB_PASSWORD", "homeassistant/TOKEN", "a/b/TZ", "abc", "aXXbYYc",
		"under_score", "underXscore", "dot.dash-key/x.y-z",
	}
	rows := make([][]any, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, []any{env, k})
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"secrets"}, []string{"environment_id", "key"}, pgx.CopyFromRows(rows)); err != nil {
		t.Fatal(err)
	}
	// A soft-deleted duplicate key must never be returned.
	if _, err := pool.Exec(ctx, "INSERT INTO secrets (environment_id, key, deleted_at) VALUES ($1, 'jellyfin/DB_PASSWORD', now())", env); err != nil {
		t.Fatal(err)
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
		{"nomatch/*", "also/none"},
	}
	for _, patterns := range lists {
		var args []any
		q := "SELECT key FROM secrets WHERE deleted_at IS NULL AND " + keyMatchesAny("key", patterns, &args) + " ORDER BY key"
		got, err := pgx.CollectRows(mustQuery(t, pool, q, args...), pgx.RowTo[string])
		if err != nil {
			t.Fatalf("%v: %v", patterns, err)
		}
		var want []string
		for _, k := range keys {
			if patterns.Allows(k) {
				want = append(want, k)
			}
		}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("patterns %v\n sql %v\n  go %v", patterns, got, want)
		}
	}
}

// The C collation on secrets.key is what lets a prefix pattern use the unique
// index, which now leads with the environment. With sequential scans
// disabled, a usable index shows up in the plan.
func TestPrefixPatternUsesIndex(t *testing.T) {
	st, by := projectsFixture(t)
	pool := st.pool
	ctx := context.Background()
	_, envs := newProject(t, st, by, "homelab", "dev")
	args := []any{envs[0].ID}
	q := "EXPLAIN SELECT key FROM secrets s WHERE s.deleted_at IS NULL AND s.environment_id = $1 AND " +
		keyMatchesAny("s.key", model.AllowPatterns{"jellyfin/*", "shared/TZ"}, &args)
	tx, err := pool.Begin(ctx)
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
	if !strings.Contains(plan, "secrets_env_key_live_idx") {
		t.Fatalf("plan does not use secrets_env_key_live_idx:\n%s", plan)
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

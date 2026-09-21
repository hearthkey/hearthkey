package store

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/model/globtest"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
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

// The glob in a permission rule has two implementations: model.MatchGlob in
// Go and the predicate compiled here. The table in internal/model/globtest is
// the specification of both, so it is run through the regular expression the
// compiler builds as well.
func TestGlobRegexMatchesTheGoMatcher(t *testing.T) {
	for _, c := range globtest.Cases {
		re, err := regexp.Compile(globRegex(c.Pattern))
		if err != nil {
			t.Fatalf("glob %q: %v", c.Pattern, err)
		}
		if got := re.MatchString(c.Value); got != c.Match {
			t.Errorf("regex %s of glob %q on %q = %v, want %v", re, c.Pattern, c.Value, got, c.Match)
		}
		if got := model.MatchGlob(c.Pattern, c.Value); got != c.Match {
			t.Errorf("MatchGlob(%q, %q) = %v, want %v", c.Pattern, c.Value, got, c.Match)
		}
	}
}

// The table is a specification, not a proof. This runs the two
// implementations against each other over a large sample of patterns and
// values drawn from an alphabet of separators, wildcards, letters to line up
// on and regular-expression metacharacters. The regular expression is run in
// Go here; a sample of the same cases goes to Postgres in the test below.
func TestGlobRegexAgreesWithTheGoMatcherOnRandomGlobs(t *testing.T) {
	r := newGlobRand(1)
	for i := 0; i < 20000; i++ {
		pattern, value := r.pattern(), r.value()
		checkGlobRegex(t, pattern, value)
	}
}

// FuzzGlobRegex is the same property with the fuzzer choosing. Inputs are
// mapped onto the alphabet, so every input is a glob worth comparing rather
// than a string of bytes that matches nothing.
func FuzzGlobRegex(f *testing.F) {
	for _, c := range globtest.Cases {
		f.Add(c.Pattern, c.Value)
	}
	f.Fuzz(func(t *testing.T, pattern, value string) {
		checkGlobRegex(t, mapOnto(pattern, globPatternAlphabet), mapOnto(value, globValueAlphabet))
	})
}

// checkGlobRegex fails when the compiled regular expression and model.MatchGlob
// disagree about one pattern and value.
func checkGlobRegex(t *testing.T, pattern, value string) {
	t.Helper()
	re, err := regexp.Compile(globRegex(pattern))
	if err != nil {
		t.Fatalf("glob %q: %v", pattern, err)
	}
	if got, want := re.MatchString(value), model.MatchGlob(pattern, value); got != want {
		t.Fatalf("glob %q on %q: regex %s says %v, MatchGlob says %v", pattern, value, re, got, want)
	}
}

// The alphabets the random and fuzzed globs are drawn from: two letters to
// line up on, the separator, the wildcard (a run of which makes **), and
// three regular-expression metacharacters, which must be matched literally.
const (
	globPatternAlphabet = "ab*/.+("
	globValueAlphabet   = "ab/.+("
)

// mapOnto folds an arbitrary string onto an alphabet, one character per byte,
// so a fuzzer's bytes become a glob.
func mapOnto(s, alphabet string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		out = append(out, alphabet[int(s[i])%len(alphabet)])
	}
	return string(out)
}

// globRand draws patterns and values. It is an xorshift rather than
// math/rand so that a failure always reproduces from the seed in the test.
type globRand uint64

func newGlobRand(seed uint64) *globRand {
	r := globRand(seed*2685821657736338717 + 1)
	return &r
}

func (r *globRand) next() uint64 {
	x := uint64(*r)
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	*r = globRand(x)
	return x
}

func (r *globRand) draw(alphabet string) string {
	n := int(r.next() % 9)
	out := make([]byte, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, alphabet[r.next()%uint64(len(alphabet))])
	}
	return string(out)
}

func (r *globRand) pattern() string { return r.draw(globPatternAlphabet) }
func (r *globRand) value() string   { return r.draw(globValueAlphabet) }

// The compiled predicate is the third implementation of a glob, and the one
// that decides what a caller sees, so the same table and a sample of the same
// random globs run inside Postgres, through the LIKE form of a subtree glob
// as well as the regular expression.
func TestGlobPredicateAgreesWithTheGoMatcherInPostgres(t *testing.T) {
	st := New(testdb.Open(t))
	cases := slices.Clone(globtest.Cases)
	r := newGlobRand(2)
	for i := 0; i < 400; i++ {
		pattern, value := r.pattern(), r.value()
		cases = append(cases, globtest.Case{Pattern: pattern, Value: value, Match: model.MatchGlob(pattern, value)})
	}

	ctx := context.Background()
	const batch = 100
	for start := 0; start < len(cases); start += batch {
		chunk := cases[start:min(start+batch, len(cases))]
		var args []any
		exprs := make([]string, 0, len(chunk))
		for _, c := range chunk {
			// The value is a bound parameter, as an environment slug is, so a
			// glob that refers to nothing leaves nothing bound behind it.
			col := boundValue(c.Value)
			pred := globPredicate(col, c.Pattern, &args)
			if col.expr == "" {
				// A glob that matches everything never refers to the value, so
				// there is nothing for Postgres to compare; ask it anyway.
				pred = "(" + pred + " AND " + col.reference(&args) + " IS NOT NULL)"
			}
			exprs = append(exprs, pred)
		}
		got := make([]bool, len(chunk))
		into := make([]any, len(chunk))
		for i := range got {
			into[i] = &got[i]
		}
		q := "SELECT " + join(exprs, ", ")
		if err := st.pool.QueryRow(ctx, q, args...).Scan(into...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		for i, c := range chunk {
			if got[i] != c.Match {
				t.Errorf("glob %q on %q: sql says %v, go says %v", c.Pattern, c.Value, got[i], c.Match)
			}
		}
	}
}

func TestGlobPredicateBuildsSQL(t *testing.T) {
	var args []any
	// Everything: nothing bound, and the property is not even referred to.
	if got := globPredicate(queryColumn("s.key"), "**", &args); got != "TRUE" || len(args) != 0 {
		t.Errorf("**: %q %v", got, args)
	}
	// A literal prefix and /**: the folder itself or anything below it, so the
	// path index is used. The LIKE pattern is escaped.
	args = nil
	got := globPredicate(queryColumn("f.path"), "/a_1/**", &args)
	if got != `(f.path = $1 OR f.path LIKE $2 ESCAPE '\')` || args[0] != "/a_1" || args[1] != `/a\_1/%` {
		t.Errorf("subtree: %q %v", got, args)
	}
	// Anything else is an anchored regular expression, bound, never written
	// into the statement.
	args = nil
	if got := globPredicate(queryColumn("s.key"), "*_ROOT_*", &args); got != "s.key ~ $1" || args[0] != `^[^/]*_ROOT_[^/]*$` {
		t.Errorf("regex: %q %v", got, args)
	}
	// A wildcard in the prefix is not a prefix range.
	args = nil
	if got := globPredicate(queryColumn("f.path"), "/a*/**", &args); got != "f.path ~ $1" {
		t.Errorf("wildcard prefix: %q %v", got, args)
	}
}

// A property carried as a value is bound the first time the predicate refers
// to it and not before, because an argument the statement never refers to is
// a protocol error.
func TestBoundColumnIsBoundOnceAndOnlyWhenUsed(t *testing.T) {
	col := boundValue("dev")
	var args []any
	if got := globPredicate(col, "**", &args); got != "TRUE" || len(args) != 0 {
		t.Errorf("unused: %q %v", got, args)
	}
	if got := inPredicate(col, nil, &args); got != "FALSE" || len(args) != 0 {
		t.Errorf("empty $in: %q %v", got, args)
	}
	if got := compileCondition(col, authz.Condition{Eq: ptr("dev"), Neq: ptr("prod")}, &args); got != "($1::text = $2 AND $1::text <> $3)" {
		t.Errorf("used: %q", got)
	}
	if len(args) != 3 || args[0] != "dev" || args[1] != "dev" || args[2] != "prod" {
		t.Errorf("args %v", args)
	}
}

func TestCompileFilterBuildsSQL(t *testing.T) {
	cols := func() scopeColumns {
		return scopeColumns{authz.CondEnvironment: boundValue("dev"), authz.CondSecretPath: queryColumn("f.path"), authz.CondSecretName: queryColumn("s.key")}
	}
	// No allow rule selects nothing, as an empty pattern list does.
	var args []any
	if got := compileFilter(authz.Filter{}, cols(), &args); got != "FALSE" || len(args) != 0 {
		t.Errorf("empty: %q %v", got, args)
	}
	// A forbid rule with no conditions refuses every row, whatever allows.
	args = nil
	f := authz.Filter{Allow: []authz.Conditions{{}}, Forbid: []authz.Conditions{{}}}
	if got := compileFilter(f, cols(), &args); got != "FALSE" || len(args) != 0 {
		t.Errorf("forbid all: %q %v", got, args)
	}
	// An allow rule with no conditions holds for every row, so nothing else on
	// that side is compiled or bound.
	args = nil
	f = authz.Filter{Allow: []authz.Conditions{{}, {authz.CondSecretPath: {Eq: ptr("/jellyfin")}}}}
	if got := compileFilter(f, cols(), &args); got != "TRUE" || len(args) != 0 {
		t.Errorf("allow all: %q %v", got, args)
	}
	// The design's document: environment and path on one side, a forbidden key
	// on the other. Conditions come out in Keys order whatever the map order,
	// so one rule always compiles to the same predicate.
	args = nil
	f = authz.Filter{
		Allow: []authz.Conditions{
			{authz.CondEnvironment: {In: []string{"dev", "staging"}}, authz.CondSecretPath: {Glob: ptr("/jellyfin/**")}},
			{authz.CondEnvironment: {Eq: ptr("dev")}},
		},
		Forbid: []authz.Conditions{{authz.CondSecretName: {Glob: ptr("*_ROOT_*")}}},
	}
	want := `((($1::text IN ($2, $3) AND (f.path = $4 OR f.path LIKE $5 ESCAPE '\')) OR $1::text = $6) AND NOT (s.key ~ $7))`
	if got := compileFilter(f, cols(), &args); got != want {
		t.Errorf("document:\n got %s\nwant %s", got, want)
	}
	if len(args) != 7 || args[0] != "dev" || args[1] != "dev" || args[2] != "staging" || args[3] != "/jellyfin" ||
		args[4] != "/jellyfin/%" || args[5] != "dev" || args[6] != `^[^/]*_ROOT_[^/]*$` {
		t.Errorf("args %v", args)
	}
	// An empty $in holds for nothing; every operator present must hold.
	args = nil
	f = authz.Filter{Allow: []authz.Conditions{{authz.CondSecretName: {In: []string{}, Neq: ptr("TZ")}}}}
	if got := compileFilter(f, cols(), &args); got != "((s.key <> $1 AND FALSE))" {
		t.Errorf("empty $in: %q", got)
	}
	// A condition on a property these rows do not carry never holds, and
	// nothing is bound for the rule it is in.
	args = nil
	f = authz.Filter{Allow: []authz.Conditions{{authz.CondSecretPath: {Eq: ptr("/a")}, authz.CondSecretName: {Eq: ptr("K")}}}}
	if got := compileFilter(f, scopeColumns{authz.CondSecretPath: queryColumn("f.path")}, &args); got != "(FALSE)" || len(args) != 0 {
		t.Errorf("missing column: %q %v", got, args)
	}
}

// Nothing a rule carries may reach the statement text: a rule is written by
// whoever may edit a role, and a glob is the closest thing to free text in it.
func TestCompiledRulesAreOnlyBindParameters(t *testing.T) {
	nasty := `'; DROP TABLE secrets; --`
	f := authz.Filter{
		Allow:  []authz.Conditions{{authz.CondSecretPath: {Eq: ptr(nasty), Glob: ptr(nasty + "/**")}}},
		Forbid: []authz.Conditions{{authz.CondSecretName: {Glob: ptr(nasty), In: []string{nasty}, Neq: ptr(nasty)}}},
	}
	var args []any
	sql := compileFilter(f, scopeColumns{authz.CondSecretPath: queryColumn("f.path"), authz.CondSecretName: queryColumn("s.key")}, &args)
	if strings.Contains(sql, "DROP") || strings.Contains(sql, "'") && !strings.Contains(sql, `ESCAPE '\'`) {
		t.Fatalf("rule text in the statement: %s", sql)
	}
	for _, a := range args {
		s, ok := a.(string)
		if !ok || !strings.Contains(s, "DROP") {
			t.Errorf("argument %v does not carry the rule text", a)
		}
	}
}

func ptr[T any](v T) *T { return &v }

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

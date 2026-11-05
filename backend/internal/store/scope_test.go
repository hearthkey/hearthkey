package store

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

// scopeRow is one secret of the fixture, as the two implementations name it.
type scopeRow struct {
	Environment string
	Path        string
	Key         string
}

func (r scopeRow) String() string { return r.Environment + ":" + r.Path + ":" + r.Key }

// resource is the row as the evaluator sees it.
func (r scopeRow) resource() authz.Resource {
	return authz.SecretResource(r.Environment, r.Path, r.Key)
}

// scopeAddresses is the tree every environment of the fixture holds. It has
// two folders whose names share a prefix, a nested folder, keys that differ
// only in case, keys carrying regular-expression metacharacters, and one
// non-ASCII folder and key.
var scopeAddresses = []model.Address{
	{Path: "/", Key: "TZ"},
	{Path: "/", Key: "DB_ROOT_PASSWORD"},
	{Path: "/jellyfin", Key: "DB_PASSWORD"},
	{Path: "/jellyfin", Key: "DB_ROOT_PASSWORD"},
	{Path: "/jellyfin", Key: "API_KEY"},
	{Path: "/jellyfin/db", Key: "PORT"},
	{Path: "/jellyfin2", Key: "DB_PASSWORD"},
	{Path: "/shared", Key: "TZ"},
	{Path: "/shared", Key: "tz"},
	{Path: "/shared", Key: "A.B"},
	{Path: "/shared", Key: "AxB"},
	{Path: "/shared", Key: "A+B"},
	{Path: "/shared", Key: "C(D)"},
	{Path: "/café", Key: "CAFÉ_TOKEN"},
}

// scopeFixture fills three environments of one project with the same tree, so
// that a rule about one environment can be told from a rule about all of them.
func scopeFixture(t *testing.T) (*Store, []model.Environment, []scopeRow) {
	t.Helper()
	st := New(testdb.Open(t))
	ctx := context.Background()
	if _, err := st.InsertKMSKey(ctx, 1, []byte("wrapped"), true); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	by := model.Principal{Type: model.PrincipalUser, ID: u.ID}
	_, envs := newProject(t, st, u.ID, "homelab", "dev", "staging", "prod")

	var rows []scopeRow
	for _, env := range envs {
		for _, addr := range scopeAddresses {
			if _, _, _, _, err := st.PutSecret(ctx, env.ProjectID, env.ID, addr, true, nil, by, sealing("c", 1)); err != nil {
				t.Fatalf("put %s in %s: %v", addr, env.Slug, err)
			}
			rows = append(rows, scopeRow{Environment: env.Slug, Path: addr.Path, Key: addr.Key})
		}
	}
	return st, envs, rows
}

// scopeCases are permission documents in the shape a role stores them, with
// the action asked of each. Both implementations are run over every one.
var scopeCases = []struct {
	name   string
	action authz.Action
	doc    string
}{
	{"everything", authz.ActionDescribeSecret,
		`[{"subject":"secrets","action":["describeSecret","readValue"]}]`},

	// The example document, asked both ways: the forbid
	// rule speaks only to readValue, so describeSecret sees the keys it hides.
	{"example document, reading values", authz.ActionReadValue, exampleDocument},
	{"example document, describing", authz.ActionDescribeSecret, exampleDocument},

	{"one environment", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"environment":"dev"}}]`},
	{"every environment but one", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"environment":{"$neq":"prod"}}}]`},
	{"environments by glob", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"environment":{"$glob":"*d*"}}}]`},
	{"one folder", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"secretPath":"/jellyfin"}}]`},
	{"one folder and everything under it", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"secretPath":{"$glob":"/jellyfin/**"}}}]`},
	{"a folder name anywhere", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"secretPath":{"$glob":"/**/db"}}}]`},
	{"two rules, either may allow", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"environment":"dev","secretPath":"/shared"}},
		  {"subject":"secrets","action":"readValue","conditions":{"environment":"prod","secretPath":{"$glob":"/jellyfin/**"}}}]`},
	{"named keys", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"secretName":{"$in":["TZ","PORT"]}}}]`},

	// A glob is matched literally outside its wildcards: A.B is the key A.B,
	// not AxB, and + and ( are characters like any other.
	{"a key with a dot", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"secretName":{"$glob":"A.B"}}}]`},
	{"a key with a plus", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"secretName":{"$glob":"A+*"}}}]`},
	{"a key with a bracket", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"secretName":{"$glob":"C(*"}}}]`},
	{"a folder outside ASCII", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"secretPath":{"$glob":"/caf*"}}}]`},

	{"forbidding wins over allowing", authz.ActionReadValue,
		`[{"subject":"secrets","action":["readValue"]},
		  {"subject":"secrets","inverted":true,"action":["readValue"],"conditions":{"environment":"prod"}},
		  {"subject":"secrets","action":["readValue"],"conditions":{"environment":"prod","secretPath":"/shared"}}]`},
	{"forbidding everything", authz.ActionReadValue,
		`[{"subject":"secrets","action":["readValue"]},
		  {"subject":"secrets","inverted":true,"action":["readValue"]}]`},
	{"two forbid rules", authz.ActionReadValue,
		`[{"subject":"secrets","action":["readValue"],"conditions":{"secretPath":{"$glob":"/jellyfin/**"}}},
		  {"subject":"secrets","inverted":true,"action":["readValue"],"conditions":{"secretName":{"$glob":"*_ROOT_*"}}},
		  {"subject":"secrets","inverted":true,"action":["readValue"],"conditions":{"secretPath":"/jellyfin/db"}}]`},

	{"a key list that is empty", authz.ActionReadValue,
		`[{"subject":"secrets","action":"readValue","conditions":{"secretName":{"$in":[]}}}]`},
	{"another action", authz.ActionReadValue,
		`[{"subject":"secrets","action":["describeSecret"]}]`},
	{"another subject", authz.ActionReadValue,
		`[{"subject":"secret-folders","action":["read"]}]`},
	{"a subject this server does not know", authz.ActionReadValue,
		`[{"subject":"workspace","action":["read"],"conditions":{"anything":"at all"}},
		  {"subject":"secrets","action":["readValue"],"conditions":{"secretPath":{"$glob":"/jellyfin/**"}}}]`},
	{"no rules at all", authz.ActionReadValue, `[]`},
}

// exampleDocument is the permission engine's example: dev and staging read
// below /jellyfin, dev written everywhere, *_ROOT_* values forbidden, and a
// folder rule the secrets predicate must ignore.
const exampleDocument = `[
	{"subject":"secrets","action":["describeSecret","readValue"],
	 "conditions":{"environment":{"$in":["dev","staging"]},"secretPath":{"$glob":"/jellyfin/**"}}},
	{"subject":"secrets","action":["describeSecret","readValue","create","edit"],
	 "conditions":{"environment":"dev"}},
	{"subject":"secrets","inverted":true,"action":["readValue"],
	 "conditions":{"secretName":{"$glob":"*_ROOT_*"}}},
	{"subject":"secret-folders","action":["read","create"]}
]`

// The permission engine and the compiled predicate are two implementations of
// one rule list, so every document above is run through both: the evaluator
// row by row in Go, and the query the store builds from the same rules. They
// must select the same rows.
func TestScopePredicateAgreesWithTheEvaluator(t *testing.T) {
	t.Parallel()
	st, envs, rows := scopeFixture(t)
	ctx := context.Background()

	for _, tc := range scopeCases {
		t.Run(tc.name, func(t *testing.T) {
			var doc authz.Document
			if err := json.Unmarshal([]byte(tc.doc), &doc); err != nil {
				t.Fatalf("document: %v", err)
			}
			filter := authz.Reduce(doc, authz.SubjectSecrets, tc.action)

			var got []string
			for _, env := range envs {
				list, _, err := rowsOf(st.ListSecrets(ctx, env.ID, RuleScope(env.Slug, filter), model.RootPath, true, "", PageQuery{Limit: 1000}))
				if err != nil {
					t.Fatalf("list %s: %v", env.Slug, err)
				}
				for _, s := range list {
					got = append(got, scopeRow{Environment: env.Slug, Path: s.Path, Key: s.Key}.String())
				}
			}

			var want []string
			for _, r := range rows {
				if authz.Allowed(doc, authz.SubjectSecrets, tc.action, r.resource()) {
					want = append(want, r.String())
				}
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("sql and evaluator disagree\n sql %v\n  go %v", got, want)
			}
		})
	}
}

// A table that agreed on nothing, or on everything, would pass without saying
// anything, so the example document is pinned by hand.
func TestTheExampleDocumentSelectsTheExpectedRows(t *testing.T) {
	t.Parallel()
	st, envs, rows := scopeFixture(t)
	ctx := context.Background()
	var doc authz.Document
	if err := json.Unmarshal([]byte(exampleDocument), &doc); err != nil {
		t.Fatal(err)
	}
	filter := authz.Reduce(doc, authz.SubjectSecrets, authz.ActionReadValue)

	var got []string
	for _, env := range envs {
		list, _, err := rowsOf(st.ListSecrets(ctx, env.ID, RuleScope(env.Slug, filter), model.RootPath, true, "", PageQuery{Limit: 1000}))
		if err != nil {
			t.Fatalf("list %s: %v", env.Slug, err)
		}
		for _, s := range list {
			got = append(got, scopeRow{Environment: env.Slug, Path: s.Path, Key: s.Key}.String())
		}
	}
	slices.Sort(got)
	want := []string{
		// dev: everything in the environment, minus the forbidden keys.
		"dev:/:TZ",
		"dev:/café:CAFÉ_TOKEN",
		"dev:/jellyfin:API_KEY",
		"dev:/jellyfin:DB_PASSWORD",
		"dev:/jellyfin/db:PORT",
		"dev:/jellyfin2:DB_PASSWORD",
		"dev:/shared:A+B",
		"dev:/shared:A.B",
		"dev:/shared:AxB",
		"dev:/shared:C(D)",
		"dev:/shared:TZ",
		"dev:/shared:tz",
		// staging: only /jellyfin and below, and /jellyfin2 is not below it.
		"staging:/jellyfin:API_KEY",
		"staging:/jellyfin:DB_PASSWORD",
		"staging:/jellyfin/db:PORT",
		// prod: nothing at all.
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("selected\n got %v\nwant %v", got, want)
	}
	if len(got) == 0 || len(got) == len(rows) {
		t.Errorf("selected %d of %d rows, which proves nothing", len(got), len(rows))
	}
}

// A scope built from rules is the same predicate wherever it is used, so the
// single-row reads answer like the listing: a row outside the rules is a row
// that does not exist.
func TestRuleScopeAppliesToEveryRead(t *testing.T) {
	t.Parallel()
	st, envs, _ := scopeFixture(t)
	ctx := context.Background()
	dev := envs[0]
	var doc authz.Document
	if err := json.Unmarshal([]byte(`[{"subject":"secrets","action":["describeSecret","readValue"],
		"conditions":{"environment":"dev","secretPath":{"$glob":"/jellyfin/**"}}}]`), &doc); err != nil {
		t.Fatal(err)
	}
	scope := RuleScope(dev.Slug, authz.Reduce(doc, authz.SubjectSecrets, authz.ActionReadValue))

	if _, err := st.GetSecret(ctx, dev.ID, scope, at("/jellyfin", "API_KEY")); err != nil {
		t.Errorf("in scope: %v", err)
	}
	if _, err := st.GetSecretValue(ctx, dev.ID, scope, at("/jellyfin/db", "PORT"), 0); err != nil {
		t.Errorf("in scope: %v", err)
	}
	for _, addr := range []model.Address{at("/shared", "TZ"), at("/jellyfin2", "DB_PASSWORD"), root("TZ")} {
		if _, err := st.GetSecret(ctx, dev.ID, scope, addr); err == nil {
			t.Errorf("%s is out of scope and was returned", addr)
		}
	}
	// The same rules in another environment select nothing, because the rules
	// name the environment and the scope carries the one the query is pinned
	// to.
	other := RuleScope(envs[2].Slug, authz.Reduce(doc, authz.SubjectSecrets, authz.ActionReadValue))
	list, _, err := rowsOf(st.ListSecrets(ctx, envs[2].ID, other, model.RootPath, true, "", PageQuery{Limit: 100}))
	if err != nil || len(list) != 0 {
		t.Errorf("other environment: %v %v", list, err)
	}
	// /jellyfin holds three keys and /jellyfin/db one; /jellyfin2 is not below
	// /jellyfin and the rest of the environment is outside the rule.
	exported, _, err := rowsOf(st.ExportSecrets(ctx, dev.ID, scope, nil, true, PageQuery{Limit: 100}))
	if err != nil || len(exported) != 4 {
		t.Errorf("export: %d rows, %v", len(exported), err)
	}
}

// ruleScope is the caller's rules for one action on secrets, in the
// environment named, and folderScope the same for folders, which are in no
// environment.
func ruleScope(t *testing.T, environment, doc string, action authz.Action) Scope {
	t.Helper()
	return subjectScope(t, environment, doc, authz.SubjectSecrets, action)
}

func folderScope(t *testing.T, doc string, action authz.Action) Scope {
	t.Helper()
	return subjectScope(t, "", doc, authz.SubjectSecretFolders, action)
}

func subjectScope(t *testing.T, environment, doc string, subject authz.Subject, action authz.Action) Scope {
	t.Helper()
	var parsed authz.Document
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("document: %v", err)
	}
	return RuleScope(environment, authz.Reduce(parsed, subject, action))
}

// A folder query carries the same rules as a secret query, read from the
// folder's own path. A folder has no key, so a rule narrowed by secretName
// holds for no folder at all, and it is in no environment, so its rules have
// no environment to name.
func TestFolderQueriesCarryTheCallersRules(t *testing.T) {
	t.Parallel()
	st, envs, _ := scopeFixture(t)
	ctx := context.Background()
	dev := envs[0]

	paths := func(list []FolderInfo) string {
		out := make([]string, 0, len(list))
		for _, f := range list {
			out = append(out, f.Path)
		}
		slices.Sort(out)
		return join(out, " ")
	}
	all, _, err := rowsOf(st.ListFolders(ctx, dev.ProjectID, Unscoped(), Unscoped(), model.RootPath, true, "", PageQuery{Limit: 100}))
	if err != nil || paths(all) != "/café /jellyfin /jellyfin/db /jellyfin2 /shared" {
		t.Fatalf("every folder: %q %v", paths(all), err)
	}
	for _, tc := range []struct {
		name string
		doc  string
		want string
	}{
		{"one subtree", `[{"subject":"secret-folders","action":["read"],
			"conditions":{"secretPath":{"$glob":"/jellyfin/**"}}}]`, "/jellyfin /jellyfin/db"},
		{"one folder", `[{"subject":"secret-folders","action":["read"],
			"conditions":{"secretPath":"/shared"}}]`, "/shared"},
		{"a key that folders do not have", `[{"subject":"secret-folders","action":["read"]},
			{"subject":"secrets","action":["describeSecret"],"conditions":{"secretName":"TZ"}}]`,
			"/café /jellyfin /jellyfin/db /jellyfin2 /shared"},
		{"forbidding a subtree", `[{"subject":"secret-folders","action":["read"]},
			{"subject":"secret-folders","inverted":true,"action":["read"],
			 "conditions":{"secretPath":{"$glob":"/jellyfin/**"}}}]`, "/café /jellyfin2 /shared"},
		{"nothing at all", `[]`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := folderScope(t, tc.doc, authz.ActionRead)
			list, _, err := rowsOf(st.ListFolders(ctx, dev.ProjectID, scope, Unscoped(), model.RootPath, true, "", PageQuery{Limit: 100}))
			if err != nil || paths(list) != tc.want {
				t.Errorf("listed %q, want %q (%v)", paths(list), tc.want, err)
			}
			// A folder outside the rules is a folder that is not there.
			jellyfin, err := st.GetFolder(ctx, dev.ProjectID, "/jellyfin")
			if err != nil {
				t.Fatal(err)
			}
			_, err = st.GetFolderByID(ctx, dev.ProjectID, jellyfin.ID, scope, Unscoped())
			if want := strings.Contains(tc.want, "/jellyfin "); (err == nil) != want {
				t.Errorf("reading /jellyfin by id: %v, want found = %v", err, want)
			}
		})
	}
}

// A change to a whole subtree asks whether the caller may act on every row in
// it, where they are and, for a move, where they are going. The folder is the
// project's, so the secrets under it are every environment's, and each is
// judged in its own.
func TestCountingWhatASubtreeMoveWouldTouch(t *testing.T) {
	t.Parallel()
	st, envs, _ := scopeFixture(t)
	ctx := context.Background()
	project := envs[0].ProjectID
	across := func(doc authz.Document, subject authz.Subject, action authz.Action) Scope {
		return RuleScopeAcrossEnvironments("e.slug", authz.Reduce(doc, subject, action))
	}

	// The caller may do anything in /jellyfin and nothing outside it.
	const inJellyfin = `[{"subject":"secrets","action":["describeSecret","readValue","create","edit","delete"],
		"conditions":{"secretPath":{"$glob":"/jellyfin/**"}}},
		{"subject":"secret-folders","action":["read","create","edit","delete"],
		 "conditions":{"secretPath":{"$glob":"/jellyfin/**"}}}]`
	var doc authz.Document
	if err := json.Unmarshal([]byte(inJellyfin), &doc); err != nil {
		t.Fatal(err)
	}
	secrets := across(doc, authz.SubjectSecrets, authz.ActionDelete)
	folders := across(doc, authz.SubjectSecretFolders, authz.ActionDelete)

	// Inside the subtree they hold, nothing is out of reach.
	if n, err := st.CountSecretsOutsideScope(ctx, project, "/jellyfin", secrets, nil); err != nil || n != 0 {
		t.Errorf("secrets of /jellyfin: %d %v", n, err)
	}
	if n, err := st.CountFoldersOutsideScope(ctx, project, "/jellyfin", folders, nil); err != nil || n != 0 {
		t.Errorf("folders of /jellyfin: %d %v", n, err)
	}
	// Outside it, everything is: /shared holds six keys in each of three
	// environments, and is one folder.
	if n, err := st.CountSecretsOutsideScope(ctx, project, "/shared", secrets, nil); err != nil || n != 18 {
		t.Errorf("secrets of /shared: %d %v", n, err)
	}
	if n, err := st.CountFoldersOutsideScope(ctx, project, "/shared", folders, nil); err != nil || n != 1 {
		t.Errorf("folders of /shared: %d %v", n, err)
	}

	// A move is judged at the destination: taking /jellyfin/db out of the
	// subtree puts every row in it somewhere the caller may not create, one
	// secret in each environment.
	creates := across(doc, authz.SubjectSecrets, authz.ActionCreate)
	createsFolders := across(doc, authz.SubjectSecretFolders, authz.ActionCreate)
	out := &PathRewrite{From: "/jellyfin/db", To: "/shared/db"}
	if n, err := st.CountSecretsOutsideScope(ctx, project, "/jellyfin/db", creates, out); err != nil || n != 3 {
		t.Errorf("moving a secret out: %d %v", n, err)
	}
	if n, err := st.CountFoldersOutsideScope(ctx, project, "/jellyfin/db", createsFolders, out); err != nil || n != 1 {
		t.Errorf("moving a folder out: %d %v", n, err)
	}
	// And a move inside it is allowed at both ends.
	within := &PathRewrite{From: "/jellyfin/db", To: "/jellyfin/database"}
	if n, err := st.CountSecretsOutsideScope(ctx, project, "/jellyfin/db", creates, within); err != nil || n != 0 {
		t.Errorf("moving inside the subtree: %d %v", n, err)
	}
	if n, err := st.CountFoldersOutsideScope(ctx, project, "/jellyfin/db", createsFolders, within); err != nil || n != 0 {
		t.Errorf("moving a folder inside the subtree: %d %v", n, err)
	}

	// A rule that holds in dev alone leaves staging's and prod's secrets
	// under the folder out of reach: four keys in each of them.
	var devOnly authz.Document
	if err := json.Unmarshal([]byte(`[{"subject":"secrets","action":["delete"],
		"conditions":{"environment":"dev"}}]`), &devOnly); err != nil {
		t.Fatal(err)
	}
	if n, err := st.CountSecretsOutsideScope(ctx, project, "/jellyfin", across(devOnly, authz.SubjectSecrets, authz.ActionDelete), nil); err != nil || n != 8 {
		t.Errorf("secrets of /jellyfin outside dev: %d %v", n, err)
	}
}

// The levels a write would create are the ones that are missing, which is
// what the caller needs permission for.
func TestMissingFolderLevels(t *testing.T) {
	t.Parallel()
	st, envs, _ := scopeFixture(t)
	ctx := context.Background()
	dev := envs[0]

	missing, err := st.MissingFolderLevels(ctx, dev.ProjectID, "/jellyfin/db/host/eu")
	if err != nil || !slices.Equal(missing, []string{"/jellyfin/db/host", "/jellyfin/db/host/eu"}) {
		t.Fatalf("missing levels: %v %v", missing, err)
	}
	if missing, err := st.MissingFolderLevels(ctx, dev.ProjectID, "/jellyfin/db"); err != nil || len(missing) != 0 {
		t.Fatalf("a path that is all there: %v %v", missing, err)
	}
	if missing, err := st.MissingFolderLevels(ctx, dev.ProjectID, model.RootPath); err != nil || len(missing) != 0 {
		t.Fatalf("the root: %v %v", missing, err)
	}
}

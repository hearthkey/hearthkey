package store

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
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
			if _, _, _, _, err := st.PutSecret(ctx, env.ID, addr, true, nil, by, sealing("c", 1)); err != nil {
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

	// The document the design is written around, asked both ways: the forbid
	// rule speaks only to readValue, so describeSecret sees the keys it hides.
	{"design document, reading values", authz.ActionReadValue, designDocument},
	{"design document, describing", authz.ActionDescribeSecret, designDocument},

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

// designDocument is the document in section 9 of the design, which is also
// the one in the README.
const designDocument = `[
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
				list, err := st.ListSecrets(ctx, env.ID, RuleScope(env.Slug, filter), model.RootPath, true, "", 1000)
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
// anything, so the document the design is written around is pinned by hand.
func TestTheDesignDocumentSelectsWhatTheDesignSays(t *testing.T) {
	st, envs, rows := scopeFixture(t)
	ctx := context.Background()
	var doc authz.Document
	if err := json.Unmarshal([]byte(designDocument), &doc); err != nil {
		t.Fatal(err)
	}
	filter := authz.Reduce(doc, authz.SubjectSecrets, authz.ActionReadValue)

	var got []string
	for _, env := range envs {
		list, err := st.ListSecrets(ctx, env.ID, RuleScope(env.Slug, filter), model.RootPath, true, "", 1000)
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
	list, err := st.ListSecrets(ctx, envs[2].ID, other, model.RootPath, true, "", 100)
	if err != nil || len(list) != 0 {
		t.Errorf("other environment: %v %v", list, err)
	}
	// /jellyfin holds three keys and /jellyfin/db one; /jellyfin2 is not below
	// /jellyfin and the rest of the environment is outside the rule.
	exported, err := st.ExportSecrets(ctx, dev.ID, scope, nil, true, "", 100)
	if err != nil || len(exported) != 4 {
		t.Errorf("export: %d rows, %v", len(exported), err)
	}
}

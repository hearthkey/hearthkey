package authz

import (
	"slices"
	"testing"
)

// question is one thing to ask of a rule list.
type question struct {
	name     string
	subject  Subject
	action   Action
	resource Resource
	want     bool
}

// The design's example document, read as prose. The last two are the point of
// forbid-wins: the forbid in rule 3 overrides the allow in rules 1 and 2, and
// only for the action it names.
var exampleQuestions = []question{
	{"dev is readable through rule 2", SubjectSecrets, ActionReadValue, SecretResource("dev", "/other", "TZ"), true},
	{"dev is writable through rule 2", SubjectSecrets, ActionCreate, SecretResource("dev", "/other", "TZ"), true},
	{"nothing grants delete", SubjectSecrets, ActionDelete, SecretResource("dev", "/other", "TZ"), false},
	{"jellyfin in dev is readable twice over", SubjectSecrets, ActionReadValue, SecretResource("dev", "/jellyfin", "TZ"), true},
	{"staging jellyfin is readable through rule 1", SubjectSecrets, ActionReadValue, SecretResource("staging", "/jellyfin/db", "TZ"), true},
	{"a folder below it too", SubjectSecrets, ActionDescribeSecret, SecretResource("staging", "/jellyfin/db/replicas", "TZ"), true},
	{"staging is not writable", SubjectSecrets, ActionCreate, SecretResource("staging", "/jellyfin", "TZ"), false},
	{"staging outside jellyfin is nothing", SubjectSecrets, ActionDescribeSecret, SecretResource("staging", "/other", "TZ"), false},
	{"prod is nothing at all", SubjectSecrets, ActionDescribeSecret, SecretResource("prod", "/jellyfin", "TZ"), false},
	{"a root secret's value is forbidden", SubjectSecrets, ActionReadValue, SecretResource("dev", "/jellyfin", "DB_ROOT_PASSWORD"), false},
	{"forbidden wherever it is", SubjectSecrets, ActionReadValue, SecretResource("dev", "/other", "MY_ROOT_KEY"), false},
	{"but it can still be seen", SubjectSecrets, ActionDescribeSecret, SecretResource("dev", "/jellyfin", "DB_ROOT_PASSWORD"), true},
	{"and still edited", SubjectSecrets, ActionEdit, SecretResource("dev", "/jellyfin", "DB_ROOT_PASSWORD"), true},
	{"the glob is not a substring search", SubjectSecrets, ActionReadValue, SecretResource("dev", "/jellyfin", "ROOT"), true},
	{"staging jellyfin has something to describe", SubjectSecrets, ActionDescribeSecret, SecretsAtResource("staging", "/jellyfin"), true},
	{"prod jellyfin has nothing to describe", SubjectSecrets, ActionDescribeSecret, SecretsAtResource("prod", "/jellyfin"), false},
	{"folders are readable anywhere", SubjectSecretFolders, ActionRead, FolderResource("/anything"), true},
	{"folders can be created", SubjectSecretFolders, ActionCreate, FolderResource("/anything"), true},
	{"folders cannot be deleted", SubjectSecretFolders, ActionDelete, FolderResource("/anything"), false},
	{"environments are not mentioned", SubjectEnvironments, ActionRead, nil, false},
	{"nor is granting", SubjectMember, ActionGrantPrivileges, nil, false},
}

func TestTheExampleDocumentEvaluatesAsTheProseSays(t *testing.T) {
	d := parse(t, exampleDocument)
	for _, q := range exampleQuestions {
		if got := Allowed(d, q.subject, q.action, q.resource); got != q.want {
			t.Errorf("%s: Allowed = %v, want %v", q.name, got, q.want)
		}
	}
}

// Rule order is not part of the meaning of a document: every one of the 24
// orderings of the example answers every question the same way.
func TestOrderNeverChangesAVerdict(t *testing.T) {
	d := parse(t, exampleDocument)
	orders := permutations(d)
	if len(orders) != 24 {
		t.Fatalf("got %d orderings", len(orders))
	}
	for _, order := range orders {
		for _, q := range exampleQuestions {
			if got := Allowed(order, q.subject, q.action, q.resource); got != q.want {
				t.Fatalf("%s in order %v: Allowed = %v, want %v", q.name, subjectsOf(order), got, q.want)
			}
			if got := Decide(order, q.subject, q.action, q.resource); got.Allowed != q.want {
				t.Fatalf("%s in order %v: Decide = %+v", q.name, subjectsOf(order), got)
			}
			if got := Reduce(order, q.subject, q.action).Matches(q.resource); got != q.want {
				t.Fatalf("%s in order %v: Reduce = %v, want %v", q.name, subjectsOf(order), got, q.want)
			}
		}
	}
}

// Reduce is the same rules seen from the query's side, so it must agree with
// the evaluator rule for rule.
func TestReduceAgreesWithAllowed(t *testing.T) {
	d := parse(t, exampleDocument)
	for _, subject := range Subjects() {
		for _, action := range Actions(subject) {
			f := Reduce(d, subject, action)
			for _, env := range []string{"dev", "staging", "prod"} {
				for _, path := range []string{"/", "/jellyfin", "/jellyfin/db", "/other"} {
					for _, name := range []string{"TZ", "DB_ROOT_PASSWORD"} {
						r := SecretResource(env, path, name)
						if f.Matches(r) != Allowed(d, subject, action, r) {
							t.Errorf("%s %s on %v: filter %v, evaluator %v",
								subject, action, r, f.Matches(r), Allowed(d, subject, action, r))
						}
					}
				}
			}
		}
	}
}

func TestDecideNamesTheRulesThatMattered(t *testing.T) {
	d := parse(t, exampleDocument)

	got := Decide(d, SubjectSecrets, ActionReadValue, SecretResource("dev", "/jellyfin", "DB_ROOT_PASSWORD"))
	if got.Allowed || got.Reason != ReasonForbidden {
		t.Errorf("forbidden: %+v", got)
	}
	if len(got.Matched) != 3 {
		t.Fatalf("matched %d rules, want 3", len(got.Matched))
	}
	for i, want := range []struct {
		index  int
		effect Effect
	}{{0, EffectAllow}, {1, EffectAllow}, {2, EffectForbid}} {
		if got.Matched[i].Index != want.index || got.Matched[i].Effect != want.effect {
			t.Errorf("match %d: %+v", i, got.Matched[i])
		}
	}
	if got.Matched[2].Rule.Subject != SubjectSecrets {
		t.Errorf("the rule itself is not carried: %+v", got.Matched[2].Rule)
	}

	allowed := Decide(d, SubjectSecrets, ActionEdit, SecretResource("dev", "/other", "TZ"))
	if !allowed.Allowed || allowed.Reason != ReasonAllowed || len(allowed.Matched) != 1 || allowed.Matched[0].Index != 1 {
		t.Errorf("allowed: %+v", allowed)
	}

	none := Decide(d, SubjectEnvironments, ActionCreate, nil)
	if none.Allowed || none.Reason != ReasonNoRule || none.Matched != nil {
		t.Errorf("no rule: %+v", none)
	}
	if empty := Decide(nil, SubjectSecrets, ActionReadValue, SecretResource("dev", "/", "TZ")); empty.Allowed || empty.Reason != ReasonNoRule {
		t.Errorf("empty document: %+v", empty)
	}
}

// A condition key the caller did not supply never holds, so a rule that needs
// it neither grants nor forbids.
func TestAConditionOnAPropertyTheResourceLacksNeverHolds(t *testing.T) {
	d := parse(t, `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":"dev"}}]`)
	if Allowed(d, SubjectSecrets, ActionReadValue, Resource{CondSecretName: "TZ"}) {
		t.Error("a missing property held")
	}
}

func TestOperators(t *testing.T) {
	d := parse(t, `[{"subject":"secrets","action":["readValue"],
		"conditions":{"environment":{"$neq":"prod"},"secretPath":{"$in":["/a","/b"]},"secretName":{"$glob":"DB_*"}}}]`)
	tests := []struct {
		env, path, name string
		want            bool
	}{
		{"dev", "/a", "DB_HOST", true},
		{"staging", "/b", "DB_", true},
		{"prod", "/a", "DB_HOST", false},
		{"dev", "/c", "DB_HOST", false},
		{"dev", "/a", "API_KEY", false},
		{"dev", "/a/deeper", "DB_HOST", false},
	}
	for _, tc := range tests {
		if got := Allowed(d, SubjectSecrets, ActionReadValue, SecretResource(tc.env, tc.path, tc.name)); got != tc.want {
			t.Errorf("%s %s %s: %v, want %v", tc.env, tc.path, tc.name, got, tc.want)
		}
	}
}

// An unconditional forbid answers the whole query without running it.
func TestAllowsNothing(t *testing.T) {
	everything := parse(t, `[{"subject":"secrets","action":["readValue"]}]`)
	if Reduce(everything, SubjectSecrets, ActionReadValue).AllowsNothing() {
		t.Error("an unconditional allow allows something")
	}
	if !Reduce(everything, SubjectSecrets, ActionCreate).AllowsNothing() {
		t.Error("an action with no rule allows nothing")
	}
	blanket := parse(t, `[{"subject":"secrets","action":["readValue"]},
		{"subject":"secrets","action":["readValue"],"inverted":true}]`)
	f := Reduce(blanket, SubjectSecrets, ActionReadValue)
	if !f.AllowsNothing() {
		t.Error("an unconditional forbid allows nothing")
	}
	if f.Matches(SecretResource("dev", "/", "TZ")) {
		t.Error("an unconditional forbid matched")
	}
}

// permutations returns every ordering of a document.
func permutations(d Document) []Document {
	if len(d) <= 1 {
		return []Document{slices.Clone(d)}
	}
	var out []Document
	for i := range d {
		rest := slices.Clone(d)
		rest = slices.Delete(rest, i, i+1)
		for _, p := range permutations(rest) {
			out = append(out, append(Document{d[i]}, p...))
		}
	}
	return out
}

// subjectsOf labels an ordering in a failure message.
func subjectsOf(d Document) []string {
	out := make([]string, 0, len(d))
	for _, r := range d {
		effect := "allow"
		if r.Inverted {
			effect = "forbid"
		}
		out = append(out, effect+" "+string(r.Subject))
	}
	return out
}

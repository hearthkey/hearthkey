package authz

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

// exampleDocument is a hand-written document exercising $in, $glob, a bare
// equality, a forbid and a rule with no conditions, free whitespace included.
const exampleDocument = `[
  { "subject": "secrets",
    "action": ["describeSecret", "readValue"],
    "conditions": { "environment": { "$in": ["dev", "staging"] },
                    "secretPath":  { "$glob": "/jellyfin/**" } } },

  { "subject": "secrets",
    "action": ["describeSecret", "readValue", "create", "edit"],
    "conditions": { "environment": "dev" } },

  { "subject": "secrets", "inverted": true,
    "action": ["readValue"],
    "conditions": { "secretName": { "$glob": "*_ROOT_*" } } },

  { "subject": "secret-folders", "action": ["read", "create"] }
]`

func parse(t *testing.T, s string) Document {
	t.Helper()
	var d Document
	if err := json.Unmarshal([]byte(s), &d); err != nil {
		t.Fatalf("parse %s: %v", s, err)
	}
	return d
}

func TestParseTheExampleDocument(t *testing.T) {
	d := parse(t, exampleDocument)
	if len(d) != 4 {
		t.Fatalf("got %d rules", len(d))
	}
	if d[0].Subject != SubjectSecrets || !reflect.DeepEqual(d[0].Action, []Action{ActionDescribeSecret, ActionReadValue}) {
		t.Errorf("rule 0: %+v", d[0])
	}
	if in := d[0].Conditions[CondEnvironment].In; !reflect.DeepEqual(in, []string{"dev", "staging"}) {
		t.Errorf("rule 0 $in: %v", in)
	}
	if glob := d[0].Conditions[CondSecretPath].Glob; glob == nil || *glob != "/jellyfin/**" {
		t.Errorf("rule 0 $glob: %v", glob)
	}
	// A bare string is $eq.
	if eq := d[1].Conditions[CondEnvironment].Eq; eq == nil || *eq != "dev" {
		t.Errorf("rule 1 bare string: %v", eq)
	}
	if !d[2].Inverted || d[0].Inverted {
		t.Errorf("inverted: %v %v", d[2].Inverted, d[0].Inverted)
	}
	if d[3].Conditions != nil {
		t.Errorf("rule 3 should have no conditions: %v", d[3].Conditions)
	}
	if err := d.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
}

// Writing a parsed document back gives the same document, with the bare
// forms it arrived in kept.
func TestRoundTrip(t *testing.T) {
	for _, in := range []string{
		exampleDocument,
		`[{"subject":"secrets","action":"readValue"}]`,
		`[{"subject":"secrets","action":["readValue"],"conditions":{"environment":{"$in":[]}}}]`,
		`[{"subject":"secrets","action":["readValue"],"conditions":{"environment":{"$eq":"dev","$neq":"prod"}}}]`,
		`[{"subject":"secrets","action":["readValue"],"conditions":{}}]`,
		`[]`,
	} {
		d := parse(t, in)
		out, err := json.Marshal(d)
		if err != nil {
			t.Fatalf("marshal %s: %v", in, err)
		}
		again := parse(t, string(out))
		if !reflect.DeepEqual(d, again) {
			t.Errorf("%s\n round-tripped to %s", in, out)
		}
	}
	// The bare forms survive the trip.
	out, err := json.Marshal(parse(t, `[{"subject":"secrets","action":"readValue","conditions":{"environment":"dev"}}]`))
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"subject":"secrets","action":"readValue","inverted":false,"conditions":{"environment":"dev"}}]`
	if string(out) != want {
		t.Errorf("got %s, want %s", out, want)
	}
}

// A subject this server does not have is kept whole, conditions and all, and
// grants nothing.
func TestUnknownSubjectRoundTripsAndGrantsNothing(t *testing.T) {
	const in = `[{"subject":"certificates","action":["read","issue"],"conditions":{"commonName":{"$regex":"^ops-"}}}]`
	d := parse(t, in)
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	const want = `[{"subject":"certificates","action":["read","issue"],"inverted":false,"conditions":{"commonName":{"$regex":"^ops-"}}}]`
	if string(out) != want {
		t.Errorf("got %s, want %s", out, want)
	}
	if err := d.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
	// Nothing it names is a question this server can be asked.
	for _, action := range []Action{"read", "issue", ActionRead, ActionReadValue} {
		if Allowed(d, "certificates", action, nil) {
			t.Errorf("unknown subject granted %q", action)
		}
	}
	if f := Reduce(d, "certificates", ActionRead); len(f.Allow) != 0 || !f.AllowsNothing() {
		t.Errorf("unknown subject reduced to %+v", f)
	}
}

// An action this server does not have is kept beside the ones it does.
func TestUnknownActionIsKeptAndInert(t *testing.T) {
	d := parse(t, `[{"subject":"secrets","action":["readValue","rotate"]}]`)
	r := SecretResource("dev", "/", "TZ")
	if !Allowed(d, SubjectSecrets, ActionReadValue, r) {
		t.Error("the known action should still be allowed")
	}
	if Allowed(d, SubjectSecrets, "rotate", r) {
		t.Error("an unknown action granted something")
	}
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if want := `[{"subject":"secrets","action":["readValue","rotate"],"inverted":false}]`; string(out) != want {
		t.Errorf("got %s, want %s", out, want)
	}
}

// Everything that widens a rule silently is refused instead, naming the rule.
func TestRejections(t *testing.T) {
	tests := []struct {
		name   string
		doc    string
		index  int
		reason InvalidReason
	}{
		{"unknown operator", `[{"subject":"secrets","action":["readValue"]},
			{"subject":"secrets","action":["readValue"],"conditions":{"environment":{"$regex":"dev"}}}]`, 1, InvalidUnknownOperator},
		{"$ne is not $neq", `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":{"$ne":"prod"}}}]`, 0, InvalidUnknownOperator},
		{"unknown condition key", `[{"subject":"secrets","action":["readValue"],"conditions":{"tag":"x"}}]`, 0, InvalidUnknownCondition},
		{"secretTags is reserved, not accepted", `[{"subject":"secrets","action":["readValue"],"conditions":{"secretTags":["db"]}}]`, 0, InvalidUnknownCondition},
		{"condition this subject does not take", `[{"subject":"environments","action":["read"],"conditions":{"environment":"dev"}}]`, 0, InvalidUnknownCondition},
		{"a folder is in no environment", `[{"subject":"secret-folders","action":["read"],"conditions":{"environment":"dev"}}]`, 0, InvalidUnknownCondition},
		{"path is not a secrets-only key", `[{"subject":"member","action":["read"],"conditions":{"secretPath":"/"}}]`, 0, InvalidUnknownCondition},
		{"condition value neither string nor object", `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":3}}]`, 0, InvalidCondition},
		{"operand not a string", `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":{"$eq":3}}}]`, 0, InvalidValueNotString},
		{"$in of numbers", `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":{"$in":[1,2]}}}]`, 0, InvalidValueNotString},
		{"unknown field on a rule", `[{"subject":"secrets","action":["readValue"],"fields":["value"]}]`, 0, InvalidUnknownField},
		{"no subject", `[{"action":["readValue"]}]`, 0, InvalidSubject},
		{"empty subject", `[{"subject":"","action":["readValue"]}]`, 0, InvalidSubject},
		{"subject not a string", `[{"subject":["secrets"],"action":["readValue"]}]`, 0, InvalidSubject},
		{"no action", `[{"subject":"secrets"}]`, 0, InvalidAction},
		{"empty action list", `[{"subject":"secrets","action":[]}]`, 0, InvalidAction},
		{"empty action string", `[{"subject":"secrets","action":""}]`, 0, InvalidAction},
		{"inverted is not a boolean", `[{"subject":"secrets","action":["readValue"],"inverted":"yes"}]`, 0, InvalidInverted},
		{"conditions is not an object", `[{"subject":"secrets","action":["readValue"],"conditions":[]}]`, 0, InvalidConditions},
		{"rule is not an object", `[{"subject":"secrets","action":["readValue"]},5]`, 1, InvalidNotAnObject},
		{"rule is null", `[null]`, 0, InvalidNotAnObject},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var d Document
			err := json.Unmarshal([]byte(tc.doc), &d)
			if !errors.Is(err, ErrPermissionsInvalid) {
				t.Fatalf("got %v, want permissions_invalid", err)
			}
			params := paramsOf(t, err)
			if params["index"] != tc.index {
				t.Errorf("index %v, want %d", params["index"], tc.index)
			}
			if params["reason"] != string(tc.reason) {
				t.Errorf("reason %v, want %s", params["reason"], tc.reason)
			}
		})
	}
}

func TestDocumentMustBeAnArray(t *testing.T) {
	var d Document
	err := json.Unmarshal([]byte(`{"subject":"secrets"}`), &d)
	if !errors.Is(err, ErrPermissionsInvalid) {
		t.Fatalf("got %v", err)
	}
	if params := paramsOf(t, err); params["reason"] != string(InvalidNotAnArray) {
		t.Errorf("reason %v", params["reason"])
	}
}

// Validate is the same check for a document built in Go.
func TestValidate(t *testing.T) {
	ok := Document{
		{Subject: SubjectSecrets, Action: []Action{ActionReadValue}},
		{Subject: "certificates", Action: []Action{"read"}},
	}
	if err := ok.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
	for _, d := range []Document{
		{{Action: []Action{ActionRead}}},
		{{Subject: SubjectSecrets}},
		{{Subject: SubjectSecrets, Action: []Action{""}}},
		{{Subject: SubjectEnvironments, Action: []Action{ActionRead}, Conditions: Conditions{CondEnvironment: {}}}},
	} {
		if err := d.Validate(); !errors.Is(err, ErrPermissionsInvalid) {
			t.Errorf("%+v validated: %v", d, err)
		}
	}
}

// An empty $in holds for nothing, and must not become "no condition" when the
// document is written back.
func TestEmptyInHoldsForNothing(t *testing.T) {
	d := parse(t, `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":{"$in":[]}}}]`)
	if Allowed(d, SubjectSecrets, ActionReadValue, SecretResource("dev", "/", "TZ")) {
		t.Error("an empty $in allowed something")
	}
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if want := `[{"subject":"secrets","action":["readValue"],"inverted":false,"conditions":{"environment":{"$in":[]}}}]`; string(out) != want {
		t.Errorf("got %s, want %s", out, want)
	}
}

// The conditions of a rule are read out in a fixed order, so that a
// predicate built from them does not change shape between calls.
func TestConditionKeysAreOrdered(t *testing.T) {
	d := parse(t, `[{"subject":"secrets","action":["readValue"],
		"conditions":{"secretName":"TZ","environment":"dev","secretPath":"/"}}]`)
	want := []ConditionKey{CondEnvironment, CondSecretPath, CondSecretName}
	if got := d[0].Conditions.Keys(); !reflect.DeepEqual(got, want) {
		t.Errorf("Keys() = %v, want %v", got, want)
	}
	if got := (Conditions{CondSecretName: {}, "zzz": {}, "aaa": {}}).Keys(); !reflect.DeepEqual(got, []ConditionKey{CondSecretName, "aaa", "zzz"}) {
		t.Errorf("unknown keys: %v", got)
	}
	if got := Conditions(nil).Keys(); len(got) != 0 {
		t.Errorf("nil conditions: %v", got)
	}
}

// paramsOf digs the params out of a coded error.
func paramsOf(t *testing.T, err error) map[string]any {
	t.Helper()
	var coded *apierr.Error
	if !errors.As(err, &coded) {
		t.Fatalf("not a coded error: %v", err)
	}
	return coded.Params
}

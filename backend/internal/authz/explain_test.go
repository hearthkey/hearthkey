package authz

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// A custom role is a document beside the built-in ones, and the resolution
// says which of them a matched rule came from and how it was held. It is what
// the access explainer answers with.
func TestResolveExplainsWhereEachRuleCameFrom(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	operator := parse(t, `[{"subject":"secrets","action":["describeSecret","readValue"],
		"conditions":{"environment":"prod"}},
		{"subject":"secrets","inverted":true,"action":["readValue"],
		 "conditions":{"secretName":{"$glob":"*_ROOT_*"}}}]`)
	shared := parse(t, `[{"subject":"secrets","action":["readValue"],
		"conditions":{"environment":"prod","secretPath":"/shared"}}]`)
	g := standings(project, caller, Standing{
		Member: true,
		Roles:  []RoleSlug{RoleViewer, "jellyfin-operator"},
		RoleGrants: []Grant{
			{Slug: RoleViewer, Group: "platform"},
			{Slug: "jellyfin-operator", Permissions: operator},
		},
		Privileges: []Grant{{Slug: "shared-tz", Group: "platform", Permissions: shared}},
	})

	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil {
		t.Fatal(err)
	}
	viewer, _ := BuiltInProjectRole(RoleViewer)
	if len(res.Rules) != len(viewer.Permissions)+len(operator)+len(shared) {
		t.Fatalf("rules: %d", len(res.Rules))
	}
	// D09's own example: a forbid on *_ROOT_* wins over the allow another role
	// carries, and the decision names the rule that did it.
	d := Decide(res.Rules, SubjectSecrets, ActionReadValue, SecretResource("prod", "/jellyfin", "DB_ROOT_PASSWORD"))
	if d.Allowed || d.Reason != ReasonForbidden {
		t.Fatalf("decision: %+v", d)
	}
	var forbids int
	for _, m := range d.Matched {
		origin, index, ok := res.Explain(m.Index)
		if !ok {
			t.Fatalf("rule %d came from nowhere", m.Index)
		}
		if m.Effect != EffectForbid {
			continue
		}
		forbids++
		if origin.Source != SourceRole || origin.Slug != "jellyfin-operator" || origin.Via != ViaDirect || index != 1 {
			t.Errorf("the forbid came from %+v rule %d", origin, index)
		}
	}
	if forbids != 1 {
		t.Errorf("%d forbid rules matched", forbids)
	}
	// A role held through a group says so, and so does a privilege.
	for _, m := range Decide(res.Rules, SubjectSecrets, ActionReadValue, SecretResource("prod", "/shared", "TZ")).Matched {
		origin, _, _ := res.Explain(m.Index)
		switch origin.Slug {
		case string(RoleViewer):
			if origin.Via != ViaGroupPrefix+"platform" || origin.Source != SourceRole {
				t.Errorf("viewer: %+v", origin)
			}
		case "shared-tz":
			if origin.Via != ViaGroupPrefix+"platform" || origin.Source != SourcePrivilege {
				t.Errorf("privilege: %+v", origin)
			}
		case "jellyfin-operator":
		default:
			t.Errorf("unexpected origin %+v", origin)
		}
	}
}

// A role held directly and through a group is one stretch of rules, reported
// as the one held directly: both carry the same rules, and a reader asking
// "why" is owed the shortest true answer.
func TestARoleHeldTwiceIsReadOnce(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	g := standings(project, caller, Standing{
		Member: true, Roles: []RoleSlug{RoleViewer},
		RoleGrants: []Grant{{Slug: RoleViewer, Group: "platform"}, {Slug: RoleViewer}},
	})
	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil {
		t.Fatal(err)
	}
	viewer, _ := BuiltInProjectRole(RoleViewer)
	if len(res.Rules) != len(viewer.Permissions) || len(res.Origins) != 1 {
		t.Fatalf("rules %d origins %+v", len(res.Rules), res.Origins)
	}
	if res.Origins[0].Via != ViaDirect {
		t.Errorf("via %q", res.Origins[0].Via)
	}
}

// A custom role that has gone from under an assignment grants nothing, rather
// than granting what the marker alone would.
func TestACustomRoleWithNoDocumentGrantsNothing(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	g := standings(project, caller, Standing{Member: true, Roles: []RoleSlug{"jellyfin-operator"}})
	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil || !res.Member || len(res.Rules) != 0 || len(res.Origins) != 0 {
		t.Fatalf("resolution: %+v %v", res, err)
	}
}

// The environment-slug scan a rename runs: which documents name the old slug,
// and what they look like once it has been renamed.
func TestNamingAndRewritingAnEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name  string
		doc   string
		names bool
		after string
	}{
		{"bare equality", `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":"prod"}}]`, true,
			`[{"subject":"secrets","action":["readValue"],"inverted":false,"conditions":{"environment":"live"}}]`},
		{"explicit equality", `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":{"$eq":"prod"}}}]`, true,
			`[{"subject":"secrets","action":["readValue"],"inverted":false,"conditions":{"environment":{"$eq":"live"}}}]`},
		{"inequality", `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":{"$neq":"prod"}}}]`, true,
			`[{"subject":"secrets","action":["readValue"],"inverted":false,"conditions":{"environment":{"$neq":"live"}}}]`},
		{"one of a list", `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":{"$in":["dev","prod"]}}}]`, true,
			`[{"subject":"secrets","action":["readValue"],"inverted":false,"conditions":{"environment":{"$in":["dev","live"]}}}]`},
		{"a glob that is the slug", `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":{"$glob":"prod"}}}]`, true,
			`[{"subject":"secrets","action":["readValue"],"inverted":false,"conditions":{"environment":{"$glob":"live"}}}]`},
		{"another environment", `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":"dev"}}]`, false, ""},
		{"a path that reads like one", `[{"subject":"secrets","action":["readValue"],"conditions":{"secretPath":"prod"}}]`, false, ""},
		{"no conditions at all", `[{"subject":"secrets","action":["readValue"]}]`, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := parse(t, tc.doc)
			if NamesEnvironment(d, "prod") != tc.names {
				t.Fatalf("NamesEnvironment: %v", !tc.names)
			}
			out, changed := RewriteEnvironment(d, "prod", "live")
			if changed != tc.names {
				t.Fatalf("rewritten: %v", changed)
			}
			if !changed {
				return
			}
			raw, err := json.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != tc.after {
				t.Fatalf("after:\n%s\nwant:\n%s", raw, tc.after)
			}
			// The rewrite leaves the document it was given alone, because a
			// stored document may be shared with the copy being served.
			if NamesEnvironment(d, "live") {
				t.Error("the original was rewritten in place")
			}
		})
	}
}

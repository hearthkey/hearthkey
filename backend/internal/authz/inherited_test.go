package authz

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// A project's custom role and its organization's can share a slug, so a
// custom role is read by id: both contribute their rules, and the explainer
// says how each is held — directly, through a group, through the organization,
// or through a group holding the organization's membership.
func TestResolveReadsCustomRolesByIDAndNamesEveryWayTheyAreHeld(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	own, org := uuid.New(), uuid.New()
	ownDoc := mustDocument(t, `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":"dev"}}]`)
	orgDoc := mustDocument(t, `[{"subject":"secrets","action":["readValue"],"conditions":{"environment":"prod"}}]`)
	g := standings(project, caller, Standing{Member: true, Roles: []RoleSlug{"reader", RoleViewer}, RoleGrants: []Grant{
		{Slug: "reader", CustomRoleID: &own, Permissions: ownDoc},
		{Slug: "reader", CustomRoleID: &org, Permissions: orgDoc, Organization: "acme", Group: "platform"},
		{Slug: "reader", CustomRoleID: &org, Permissions: orgDoc, Organization: "acme"},
		{Slug: RoleViewer, Organization: "acme", Group: "platform"},
	}, Privileges: []Grant{
		{Slug: "tz", Organization: "acme", Permissions: mustDocument(t, `[{"subject":"secrets","action":["describeSecret"]}]`)},
	}})
	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range []string{"dev", "prod"} {
		if !res.Allowed(SubjectSecrets, ActionReadValue, SecretResource(env, "/", "TZ")) {
			t.Errorf("%s not readable: both readers count", env)
		}
	}
	var vias []string
	for _, o := range res.Origins {
		vias = append(vias, o.Source+" "+o.Slug+" "+o.Via)
	}
	want := []string{
		"role reader direct", "role reader organization:acme", "role viewer organization:acme group:platform",
		"privilege tz organization:acme",
	}
	if !slices.Equal(vias, want) {
		t.Fatalf("origins %v, want %v", vias, want)
	}
}

// Storage's guardrails for the caller's principal type are appended to the
// flat list last, and a forbid among them wins over every role and privilege.
func TestGuardrailsAreAppendedAndForbid(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()}
	g := standings(project, caller, Standing{Member: true, Roles: []RoleSlug{RoleAdmin}, Guardrails: []Grant{{
		Slug: "prod-human-only", Organization: "acme",
		Permissions: mustDocument(t, `[{"subject":"secrets","inverted":true,"action":["readValue"],"conditions":{"environment":"prod"}}]`),
	}}})
	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil {
		t.Fatal(err)
	}
	if res.Allowed(SubjectSecrets, ActionReadValue, SecretResource("prod", "/", "TZ")) ||
		!res.Allowed(SubjectSecrets, ActionReadValue, SecretResource("dev", "/", "TZ")) {
		t.Fatal("the guardrail did not forbid prod alone")
	}
	d := Decide(res.Rules, SubjectSecrets, ActionReadValue, SecretResource("prod", "/", "TZ"))
	var forbid *Match
	for i := range d.Matched {
		if d.Matched[i].Effect == EffectForbid {
			forbid = &d.Matched[i]
		}
	}
	if forbid == nil {
		t.Fatalf("no forbid matched: %+v", d)
	}
	if o, _, ok := res.Explain(forbid.Index); !ok || o.Source != SourceGuardrail || o.Via != "guardrail:acme/prod-human-only" {
		t.Fatalf("explained as %+v", o)
	}
}

// Organization privileges join the organization roles' rules, and the
// project roles are named beside them without deciding anything there.
func TestOrganizationPrivilegesAndProjectRoles(t *testing.T) {
	grant := Grant{Slug: "make-projects", Group: "platform", Permissions: mustDocument(t, `[{"subject":"project","action":["create"]}]`)}
	res := OrganizationResolutionOf(Standing{
		Member: true, Roles: []RoleSlug{OrgRoleNoAccess}, ProjectRoles: []RoleSlug{RoleViewer, "deployer", RoleViewer},
		Privileges: []Grant{grant},
	})
	if !res.Allowed(SubjectProject, ActionCreate) || res.Allowed(SubjectIdentity, ActionCreate) || res.Allowed(SubjectMember, ActionRead) {
		t.Fatalf("rules: %+v", res.Rules)
	}
	if !slices.Equal(res.ProjectRoles, []RoleSlug{"deployer", RoleViewer}) || len(res.Privileges) != 1 {
		t.Fatalf("resolution: %+v", res)
	}
	d := res.Decide(SubjectProject, ActionCreate)
	if !d.Allowed || len(d.Matched) != 1 {
		t.Fatalf("decision: %+v", d)
	}
	if o, i, ok := res.Explain(d.Matched[0].Index); !ok || o.Source != SourcePrivilege || o.Via != "group:platform" || i != 0 {
		t.Fatalf("explained as %+v %d", o, i)
	}
	// A project subject the organization table does not have decides nothing.
	if d := res.Decide(SubjectSecrets, ActionReadValue); d.Allowed || d.Reason != ReasonNoRule {
		t.Fatalf("a project question: %+v", d)
	}
}

// An organization privilege is one grantable organization permission.
func TestValidateOrganizationDocument(t *testing.T) {
	for _, ok := range []string{
		`[{"subject":"project","action":["create"]}]`,
		`[{"subject":"identity","action":"create"}]`,
	} {
		if err := ValidateOrganizationDocument(mustDocument(t, ok)); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`[]`,
		`[{"subject":"organization","action":["create"]}]`,
		`[{"subject":"secrets","action":["readValue"]}]`,
		`[{"subject":"project","action":["create"],"inverted":true}]`,
		`[{"subject":"project","action":["create"]},{"subject":"identity","action":["create"]}]`,
		`[{"subject":"member","action":["read"]}]`,
	} {
		if err := ValidateOrganizationDocument(mustDocument(t, bad)); !errors.Is(err, ErrPermissionsInvalid) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

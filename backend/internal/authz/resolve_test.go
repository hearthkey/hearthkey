package authz

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// fakeGrants is storage as this package sees it: a standing per project and
// principal, and a count of how often it was asked.
type fakeGrants struct {
	standing map[string]Standing
	err      error
	asked    int
}

func (f *fakeGrants) ProjectStanding(_ context.Context, project uuid.UUID, p model.Principal) (Standing, error) {
	f.asked++
	if f.err != nil {
		return Standing{}, f.err
	}
	return f.standing[project.String()+"/"+p.ID.String()], nil
}

// standings is one principal's standing in one project. A test that does not
// care where a role came from gives the slugs alone and gets a direct
// assignment for each, which is what storage reports for a membership of the
// caller's own.
func standings(project uuid.UUID, p model.Principal, s Standing) *fakeGrants {
	if s.RoleGrants == nil {
		for _, slug := range s.Roles {
			s.RoleGrants = append(s.RoleGrants, Grant{Slug: slug})
		}
	}
	return &fakeGrants{standing: map[string]Standing{project.String() + "/" + p.ID.String(): s}}
}

// A role slug becomes the rules it stands for, and the roles are answered
// beside them, because that is what a client shows.
func TestResolveExpandsBuiltInRoles(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	g := standings(project, caller, Standing{Member: true, Roles: []RoleSlug{RoleViewer}})

	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil || !res.Member {
		t.Fatalf("resolve: %+v %v", res, err)
	}
	if !slices.Equal(res.Roles, []RoleSlug{RoleViewer}) {
		t.Fatalf("roles: %v", res.Roles)
	}
	viewer, _ := BuiltInProjectRole(RoleViewer)
	if len(res.Rules) != len(viewer.Permissions) {
		t.Fatalf("rules: %d, want the viewer's %d", len(res.Rules), len(viewer.Permissions))
	}
	if !res.Allowed(SubjectSecrets, ActionReadValue, SecretResource("prod", "/jellyfin", "TZ")) {
		t.Error("a viewer may not read a value")
	}
	if res.Allowed(SubjectSecrets, ActionEdit, SecretResource("prod", "/jellyfin", "TZ")) {
		t.Error("a viewer may write")
	}
	if g.asked != 1 {
		t.Errorf("storage was asked %d times for one request", g.asked)
	}
}

// Two roles are one rule list, and the order they were read in never changes
// a verdict.
func TestResolveConcatenatesEveryRole(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()}
	g := standings(project, caller, Standing{Member: true, Roles: []RoleSlug{RoleNoAccess, RoleMember}})

	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Roles, []RoleSlug{RoleMember, RoleNoAccess}) {
		t.Fatalf("roles: %v", res.Roles)
	}
	if !res.HasRole(RoleMember) || res.HasRole(RoleAdmin) {
		t.Errorf("held roles: %v", res.Roles)
	}
	// The Developer half allows writing; the No access half takes nothing away,
	// because granting nothing is not forbidding anything.
	if err := res.Require(SubjectSecrets, ActionCreate, SecretResource("dev", "/", "TZ")); err != nil {
		t.Errorf("create: %v", err)
	}
	// Developer cannot change who has access, whatever else it carries.
	if err := res.Require(SubjectMember, ActionGrantPrivileges, nil); !errors.Is(err, ErrPermissionDenied) {
		t.Errorf("granting: %v", err)
	}
}

// An additional privilege is rules on the membership itself: it widens what
// the roles grant without a role of its own, and a forbid rule in one still
// wins over an allow in the other, whichever way round they were read.
func TestResolveAddsAdditionalPrivileges(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()}
	jellyfin := parse(t, `[{"subject":"secrets","action":["describeSecret","readValue"],
		"conditions":{"environment":"prod","secretPath":{"$glob":"/jellyfin/**"}}}]`)
	noRoots := parse(t, `[{"subject":"secrets","inverted":true,"action":["readValue"],
		"conditions":{"secretName":{"$glob":"*_ROOT_*"}}}]`)
	g := standings(project, caller, Standing{Member: true, Roles: []RoleSlug{RoleNoAccess},
		Privileges: []Grant{{Slug: "jellyfin", Permissions: jellyfin}, {Slug: "no-roots", Permissions: noRoots}}})

	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil || !res.Member {
		t.Fatalf("resolve: %+v %v", res, err)
	}
	// The roles answered are still only the roles: a privilege is not one.
	if !slices.Equal(res.Roles, []RoleSlug{RoleNoAccess}) {
		t.Fatalf("roles: %v", res.Roles)
	}
	if !res.Allowed(SubjectSecrets, ActionReadValue, SecretResource("prod", "/jellyfin/db", "TZ")) {
		t.Error("the privilege granted nothing")
	}
	// Its conditions still hold: another environment and another folder are
	// outside it, and the forbid rule beside it wins.
	for _, r := range []Resource{
		SecretResource("dev", "/jellyfin/db", "TZ"),
		SecretResource("prod", "/homeassistant", "TOKEN"),
		SecretResource("prod", "/jellyfin/db", "DB_ROOT_PASSWORD"),
	} {
		if res.Allowed(SubjectSecrets, ActionReadValue, r) {
			t.Errorf("allowed %v", r)
		}
	}
	// A privilege grants only what it names: no-access and a read privilege
	// are still no writing.
	if err := res.Require(SubjectSecrets, ActionCreate, SecretResource("prod", "/jellyfin", "TZ")); !errors.Is(err, ErrPermissionDenied) {
		t.Errorf("create: %v", err)
	}
}

// A membership that carries nothing is a member who may do nothing. The two
// are different answers: a stranger is told the project does not exist.
func TestAMembershipWithNoRoleIsStillAMembership(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	g := standings(project, caller, Standing{Member: true})

	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil || !res.Member || len(res.Rules) != 0 || len(res.Roles) != 0 {
		t.Fatalf("no-role member: %+v %v", res, err)
	}
	if res.Allowed(SubjectSecrets, ActionDescribeSecret, SecretResource("dev", "/", "TZ")) {
		t.Error("a membership with no role allowed something")
	}
	if !res.Filter(SubjectSecrets, ActionDescribeSecret).AllowsNothing() {
		t.Error("a membership with no role selects rows")
	}
}

// Someone who holds no membership is not a member and holds no rules.
func TestAStrangerResolvesToNothing(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	res, err := Resolve(context.Background(), &fakeGrants{}, project, caller)
	if err != nil || res.Member || len(res.Rules) != 0 {
		t.Fatalf("stranger: %+v %v", res, err)
	}
}

// A slug this server has no role for grants nothing rather than everything,
// which is what a custom role assigned before this server knew it looks like.
func TestAnUnknownRoleSlugGrantsNothing(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	g := standings(project, caller, Standing{Member: true, Roles: []RoleSlug{"jellyfin-operator"}})

	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil || !res.Member || len(res.Rules) != 0 {
		t.Fatalf("unknown slug: %+v %v", res, err)
	}
	if !slices.Equal(res.Roles, []RoleSlug{"jellyfin-operator"}) {
		t.Errorf("the slug itself is still answered: %v", res.Roles)
	}
}

// A refusal names what was refused, so a client can word it.
func TestRequireNamesTheSubjectAndAction(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	g := standings(project, caller, Standing{Member: true, Roles: []RoleSlug{RoleViewer}})
	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil {
		t.Fatal(err)
	}
	err = res.Require(SubjectProject, ActionDelete, nil)
	if !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("refusal: %v", err)
	}
	if p := paramsOf(t, err); p["subject"] != "project" || p["action"] != "delete" {
		t.Errorf("params %v", p)
	}
}

// An administrator may do everything, including granting.
func TestAdminMayDoEverything(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	g := standings(project, caller, Standing{Member: true, Roles: []RoleSlug{RoleAdmin}})
	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil {
		t.Fatal(err)
	}
	for _, subject := range Subjects() {
		for _, action := range Actions(subject) {
			resource := Resource(nil)
			switch subject {
			case SubjectSecrets:
				resource = SecretResource("prod", "/jellyfin", "DB_ROOT_PASSWORD")
			case SubjectSecretFolders:
				resource = FolderResource("prod", "/jellyfin")
			}
			if err := res.Require(subject, action, resource); err != nil {
				t.Errorf("admin refused %s %s: %v", subject, action, err)
			}
		}
	}
}

// A storage failure is a failure, not a refusal: answering "no" would turn a
// database blip into a quiet loss of access.
func TestResolvePassesStorageErrorsUp(t *testing.T) {
	boom := errors.New("boom")
	_, err := Resolve(context.Background(), &fakeGrants{err: boom}, uuid.New(),
		model.Principal{Type: model.PrincipalUser, ID: uuid.New()})
	if !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
}

// A caller in a project directly and through two groups holds one rule list,
// the union of all three, and the resolution says which roles came through a
// group so that a client can answer "why does this person have access".
func TestResolveUnitesDirectAndGroupMemberships(t *testing.T) {
	project, caller := uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	g := standings(project, caller, Standing{
		Member: true,
		Roles:  []RoleSlug{RoleNoAccess, RoleViewer, RoleMember},
		Groups: []GroupRoles{
			{Slug: "oncall", Roles: []RoleSlug{RoleMember}},
			{Slug: "platform", Roles: []RoleSlug{RoleViewer}},
		},
	})

	res, err := Resolve(context.Background(), g, project, caller)
	if err != nil || !res.Member {
		t.Fatalf("resolve: %+v %v", res, err)
	}
	// The Developer role one group brings is what lets them write; the
	// no-access role they hold themselves takes nothing away, because a role
	// that grants nothing is not a forbid.
	if !res.Allowed(SubjectSecrets, ActionEdit, SecretResource("prod", "/jellyfin", "TZ")) {
		t.Error("the union does not carry what a group brings")
	}
	if len(res.ViaGroups) != 2 || res.ViaGroups[0].Slug != "oncall" {
		t.Fatalf("viaGroups: %+v", res.ViaGroups)
	}
	if !slices.Equal(res.Standing().Roles, res.Roles) {
		t.Errorf("the standing read back: %+v", res.Standing())
	}
}

// Whatever a rule came through, the resolution is one flat list where a
// forbid wins: rules from a group are not weaker or stronger than a caller's
// own. A forbid can only be written in a custom role or an additional
// privilege, which TB-12 loads beside the built-ins; this pins the reading
// those will get.
func TestAForbidWinsWhateverItCameThrough(t *testing.T) {
	member, _ := BuiltInProjectRole(RoleMember)
	forbidden := SecretResource("prod", "/jellyfin", "DB_ROOT_PASSWORD")

	res := Resolution{Member: true, Roles: []RoleSlug{RoleMember}, Rules: member.Permissions}
	if !res.Allowed(SubjectSecrets, ActionReadValue, forbidden) {
		t.Fatal("a Developer may not read a value")
	}
	// The same list with one forbid rule appended, as a group's role would
	// add it, refuses the same question.
	path := "/jellyfin"
	res.Rules = append(slices.Clone(res.Rules), Rule{
		Subject: SubjectSecrets, Action: []Action{ActionReadValue}, Inverted: true,
		Conditions: Conditions{CondSecretPath: Condition{Eq: &path}},
	})
	if res.Allowed(SubjectSecrets, ActionReadValue, forbidden) {
		t.Error("a forbid rule did not win")
	}
	// And leaves everything it does not name alone.
	if !res.Allowed(SubjectSecrets, ActionReadValue, SecretResource("prod", "/shared", "TZ")) {
		t.Error("the forbid reached further than it says")
	}
}

package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// inheritance is an organization with a project, a person outside both and a
// group of theirs, all instance-level, for the tests below.
type inheritance struct {
	st      *Store
	by      uuid.UUID
	org     model.Organization
	project model.Project
	dana    model.User
	group   model.Group
}

func newInheritance(t *testing.T) inheritance {
	t.Helper()
	st, by := projectsFixture(t)
	ctx := context.Background()
	org := newOrganization(t, st, by, "acme")
	p, _, err := st.CreateProject(ctx, NewProject{Name: "web", Slug: "web", CreatedBy: by, Color: model.ColorBlue,
		OrganizationID: &org.ID, Environments: []NewEnvironment{{Name: "dev", Slug: "dev"}, {Name: "prod", Slug: "prod"}}})
	if err != nil {
		t.Fatal(err)
	}
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	g, err := st.CreateGroup(ctx, NewGroup{Name: "Platform", Slug: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddGroupMember(ctx, g.ID, user(dana.ID)); err != nil {
		t.Fatal(err)
	}
	return inheritance{st: st, by: by, org: org, project: p, dana: dana, group: g}
}

func projectRole(role string) NewRole { return NewRole{Target: model.TargetProjects, Role: role} }

// An organization's membership reaches its projects with its project roles
// and project privileges alone; its organization role makes nobody a member
// of a project, and an expired project role stops reaching it in the query.
func TestOrganizationMembershipsReachItsProjects(t *testing.T) {
	t.Parallel()
	w := newInheritance(t)
	ctx := context.Background()
	now := time.Now()

	m, err := w.st.CreateOrganizationMembership(ctx, w.org.ID, userSubject(w.dana.ID), []NewRole{{Role: "member"}})
	if err != nil {
		t.Fatal(err)
	}
	if s, err := w.st.ProjectStanding(ctx, w.project.ID, user(w.dana.ID), now); err != nil || s.Member {
		t.Fatalf("an organization role alone: %+v %v", s, err)
	}
	if list, err := w.st.ListProjects(ctx, ProjectFilter{MemberOf: ptrTo(user(w.dana.ID)), At: now}, PageQuery{Limit: 10}); err != nil || len(list.Rows) != 0 {
		t.Fatalf("listed with an organization role alone: %+v %v", list.Rows, err)
	}

	if _, err := w.st.ReplaceOrganizationMembershipRoles(ctx, w.org.ID, m.ID, map[string][]NewRole{model.TargetProjects: {projectRole("viewer")}}); err != nil {
		t.Fatal(err)
	}
	s, err := w.st.ProjectStanding(ctx, w.project.ID, user(w.dana.ID), now)
	if err != nil || !s.Member || !slices.Equal(s.Roles, []authz.RoleSlug{"viewer"}) || len(s.RoleGrants) != 1 ||
		s.RoleGrants[0].Organization != "acme" || s.RoleGrants[0].Group != "" {
		t.Fatalf("a project role: %+v %v", s, err)
	}
	// The organization role is still there, and still not a project role.
	if org, err := w.st.OrganizationStanding(ctx, w.org.ID, user(w.dana.ID), now); err != nil ||
		!slices.Equal(org.Roles, []authz.RoleSlug{"member"}) || !slices.Equal(org.ProjectRoles, []authz.RoleSlug{"viewer"}) {
		t.Fatalf("organization standing: %+v %v", org, err)
	}
	if list, err := w.st.ListProjects(ctx, ProjectFilter{MemberOf: ptrTo(user(w.dana.ID)), At: now}, PageQuery{Limit: 10}); err != nil || len(list.Rows) != 1 {
		t.Fatalf("listed: %+v %v", list.Rows, err)
	}
	roles, err := w.st.ProjectRolesOf(ctx, user(w.dana.ID), []uuid.UUID{w.project.ID}, now)
	if err != nil || !slices.Equal(roles[w.project.ID].Roles, []authz.RoleSlug{"viewer"}) {
		t.Fatalf("roles of: %+v %v", roles, err)
	}

	// Held through a group, it is the group's and the organization's.
	if _, err := w.st.ReplaceOrganizationMembershipRoles(ctx, w.org.ID, m.ID, map[string][]NewRole{model.TargetProjects: {}}); err != nil {
		t.Fatal(err)
	}
	window := &model.TemporaryWindow{Mode: model.TemporaryModeRelative, Range: "1h", Start: now, End: now.Add(time.Hour)}
	if _, err := w.st.CreateOrganizationMembership(ctx, w.org.ID, model.GroupSubject(w.group.ID),
		[]NewRole{{Role: "no-access"}, {Target: model.TargetProjects, Role: "member", Temporary: window}}); err != nil {
		t.Fatal(err)
	}
	s, err = w.st.ProjectStanding(ctx, w.project.ID, user(w.dana.ID), now)
	if err != nil || !s.Member || !slices.Equal(s.Roles, []authz.RoleSlug{"member"}) ||
		len(s.Groups) != 1 || s.Groups[0].Slug != "platform" || s.Groups[0].Organization != "acme" {
		t.Fatalf("through a group: %+v %v", s, err)
	}
	res, err := authz.Resolve(ctx, grantsAt{w.st, now}, w.project.ID, user(w.dana.ID))
	if err != nil || len(res.Origins) != 1 || res.Origins[0].Via != "organization:acme group:platform" {
		t.Fatalf("origins: %+v %v", res.Origins, err)
	}
	via, err := w.st.ViaGroups(ctx, w.project.ID, []uuid.UUID{w.dana.ID}, nil, now)
	if err != nil || len(via[w.dana.ID]) != 1 || via[w.dana.ID][0].Organization != "acme" {
		t.Fatalf("via groups: %+v %v", via, err)
	}
	// Once the window closes the group's membership reaches nothing.
	if s, err := w.st.ProjectStanding(ctx, w.project.ID, user(w.dana.ID), now.Add(2*time.Hour)); err != nil || s.Member {
		t.Fatalf("after the window: %+v %v", s, err)
	}

	// A project privilege alone reaches the project too.
	if _, err := w.st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
		MembershipID: m.ID, Target: model.TargetProjects, Slug: "tz",
		Permissions: []byte(`[{"subject":"secrets","action":["readValue"]}]`),
	}); err != nil {
		t.Fatal(err)
	}
	s, err = w.st.ProjectStanding(ctx, w.project.ID, user(w.dana.ID), now.Add(2*time.Hour))
	if err != nil || !s.Member || len(s.Privileges) != 1 || s.Privileges[0].Organization != "acme" {
		t.Fatalf("a project privilege: %+v %v", s, err)
	}
	// An organization privilege stays at the organization.
	if _, err := w.st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
		MembershipID: m.ID, Slug: "make-projects", Permissions: []byte(`[{"subject":"project","action":["create"]}]`),
	}); err != nil {
		t.Fatal(err)
	}
	s, _ = w.st.ProjectStanding(ctx, w.project.ID, user(w.dana.ID), now.Add(2*time.Hour))
	org, _ := w.st.OrganizationStanding(ctx, w.org.ID, user(w.dana.ID), now)
	if len(s.Privileges) != 1 || len(org.Privileges) != 1 || org.Privileges[0].Slug != "make-projects" {
		t.Fatalf("privileges by target: project %+v organization %+v", s.Privileges, org.Privileges)
	}

	// A project that leaves the organization leaves what it inherited.
	if _, err := w.st.SetProjectOrganization(ctx, w.project.ID, nil); err != nil {
		t.Fatal(err)
	}
	if s, err := w.st.ProjectStanding(ctx, w.project.ID, user(w.dana.ID), now); err != nil || s.Member {
		t.Fatalf("after moving out: %+v %v", s, err)
	}
}

// grantsAt answers authz.Grants from the store at one moment.
type grantsAt struct {
	st *Store
	at time.Time
}

func (g grantsAt) ProjectStanding(ctx context.Context, project uuid.UUID, p model.Principal) (authz.Standing, error) {
	return g.st.ProjectStanding(ctx, project, p, g.at)
}

func ptrTo[T any](v T) *T { return &v }

// The store holds every assignment to where it may be used, whatever the
// service above decided.
func TestRoleAssignmentsStayWhereTheyBelong(t *testing.T) {
	t.Parallel()
	w := newInheritance(t)
	ctx := context.Background()
	other := newOrganization(t, w.st, w.by, "globex")
	mine, err := w.st.CreateProjectRole(ctx, NewProjectRole{OrganizationID: &w.org.ID, Name: "Deployer", Slug: "deployer", Permissions: []byte(`[]`)})
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := w.st.CreateProjectRole(ctx, NewProjectRole{OrganizationID: &other.ID, Name: "Deployer", Slug: "deployer", Permissions: []byte(`[]`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.CreateProjectRole(ctx, NewProjectRole{OrganizationID: &w.org.ID, Name: "Again", Slug: "deployer", Permissions: []byte(`[]`)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("a slug twice in one organization: %v", err)
	}
	homelab, _ := newProject(t, w.st, w.by, "homelab")
	custom := func(id uuid.UUID, target string) []NewRole {
		return []NewRole{{Target: target, Role: "custom", CustomRoleID: &id}}
	}

	// The organization's role on a direct membership of its project.
	if _, err := w.st.CreateProjectMembership(ctx, w.project.ID, userSubject(w.dana.ID), custom(mine.ID, "")); err != nil {
		t.Fatalf("its organization's role in its project: %v", err)
	}
	// Not in a project it does not own, and never another organization's.
	if _, err := w.st.CreateProjectMembership(ctx, homelab.ID, userSubject(w.dana.ID), custom(mine.ID, "")); !errors.Is(err, ErrRoleOutOfScope) {
		t.Fatalf("an organization's role elsewhere: %v", err)
	}
	if _, err := w.st.CreateOrganizationMembership(ctx, w.org.ID, model.GroupSubject(w.group.ID),
		append([]NewRole{{Role: "member"}}, custom(theirs.ID, model.TargetProjects)...)); !errors.Is(err, ErrRoleOutOfScope) {
		t.Fatalf("another organization's role: %v", err)
	}
	// An organization role is never a custom one.
	if _, err := w.st.CreateOrganizationMembership(ctx, w.org.ID, model.GroupSubject(w.group.ID), custom(mine.ID, model.TargetScope)); !errors.Is(err, ErrRoleOutOfScope) {
		t.Fatalf("a custom organization role: %v", err)
	}
	// Project roles for an organization's projects on a project's membership.
	if _, err := w.st.CreateProjectMembership(ctx, homelab.ID, userSubject(w.dana.ID), []NewRole{projectRole("viewer")}); !errors.Is(err, ErrTargetInvalid) {
		t.Fatalf("a projects target on a project: %v", err)
	}
	m, err := w.st.CreateOrganizationMembership(ctx, w.org.ID, model.GroupSubject(w.group.ID),
		append([]NewRole{{Role: "member"}}, custom(mine.ID, model.TargetProjects)...))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Roles) != 2 {
		t.Fatalf("roles: %+v", m.Roles)
	}
	// The same slug at both targets is two assignments.
	if _, err := w.st.ReplaceOrganizationMembershipRoles(ctx, w.org.ID, m.ID, map[string][]NewRole{
		model.TargetScope: {{Role: "admin"}}, model.TargetProjects: {projectRole("admin")},
	}); err != nil {
		t.Fatalf("admin twice: %v", err)
	}
	if _, err := w.st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
		MembershipID: m.ID, Target: "elsewhere", Slug: "x", Permissions: []byte(`[]`),
	}); !errors.Is(err, ErrTargetInvalid) {
		t.Fatalf("an unknown target: %v", err)
	}
	projects, _ := w.st.FindProjectMembership(ctx, w.project.ID, user(w.dana.ID))
	if _, err := w.st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
		MembershipID: projects.ID, Target: model.TargetProjects, Slug: "x", Permissions: []byte(`[]`),
	}); !errors.Is(err, ErrTargetInvalid) {
		t.Fatalf("a projects target on a project's membership: %v", err)
	}

	// The organization's last administrator is counted by its organization
	// roles alone.
	if n, err := w.st.CountOrganizationRoleHolders(ctx, w.org.ID, "admin", m.ID); err != nil || n != 1 {
		t.Fatalf("administrators besides the group: %d %v", n, err)
	}
	// Purging takes its roles with it, and the assignments they had.
	if err := w.st.SoftDeleteOrganization(ctx, other.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.PurgeOrganization(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.GetRoleByID(ctx, OrganizationRoles(other.ID), theirs.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a purged organization's role: %v", err)
	}
}

// A project lists its own memberships first and then what it inherits, each
// oldest first, as one paged sequence.
func TestAProjectListsWhatItInherits(t *testing.T) {
	t.Parallel()
	w := newInheritance(t)
	ctx := context.Background()
	now := time.Now()
	direct, err := w.st.CreateProjectMembership(ctx, w.project.ID, userSubject(w.dana.ID), []NewRole{{Role: "viewer"}})
	if err != nil {
		t.Fatal(err)
	}
	// An organization membership with nothing for its projects is not listed.
	if _, err := w.st.CreateOrganizationMembership(ctx, w.org.ID, userSubject(w.dana.ID), []NewRole{{Role: "member"}}); err != nil {
		t.Fatal(err)
	}
	inherited, err := w.st.CreateOrganizationMembership(ctx, w.org.ID, model.GroupSubject(w.group.ID),
		[]NewRole{{Role: "member"}, projectRole("viewer")})
	if err != nil {
		t.Fatal(err)
	}
	all := MembershipFilter{Users: true, Identities: true, Groups: true, At: now}
	list, err := w.st.ListProjectMemberships(ctx, w.project.ID, all, PageQuery{Limit: 10})
	if err != nil || len(list.Rows) != 2 || list.Total != 2 || list.Rows[0].ID != direct.ID || list.Rows[1].ID != inherited.ID {
		t.Fatalf("listing: %+v %v", list, err)
	}
	page, err := w.st.ListProjectMemberships(ctx, w.project.ID, all, PageQuery{After: MembershipCursorKey(list.Rows[0]), Limit: 10})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].ID != inherited.ID || page.Offset != 1 {
		t.Fatalf("after the direct row: %+v %v", page, err)
	}
	all.Role = "viewer"
	if list, err := w.st.ListProjectMemberships(ctx, w.project.ID, all, PageQuery{Limit: 10}); err != nil || len(list.Rows) != 2 {
		t.Fatalf("by role: %+v %v", list, err)
	}
	if got, err := w.st.GetInheritedMembership(ctx, w.project.ID, inherited.ID); err != nil || got.ID != inherited.ID {
		t.Fatalf("one inherited: %+v %v", got, err)
	}
	if _, err := w.st.GetProjectMembership(ctx, w.project.ID, inherited.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an inherited one is not the project's: %v", err)
	}
}

// The evaluator and the compiled predicate are two implementations of one rule
// list, and stay one when the list is widened: a project's own custom role,
// its organization's custom role held directly and through a group's
// organization membership, a project privilege that membership applies, and a
// temporary project role, expanded into one flat list from the store. Every
// secret of the project is run through both, and they must select the same
// rows.
func TestInheritedRulesAgreeInGoAndSQL(t *testing.T) {
	t.Parallel()
	w := newInheritance(t)
	ctx := context.Background()
	now := time.Now()
	envs, err := w.st.ListEnvironments(ctx, w.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.InsertKMSKey(ctx, 1, []byte("wrapped"), true); err != nil {
		t.Fatal(err)
	}
	by := user(w.by)
	var rows []scopeRow
	for _, env := range envs {
		for _, addr := range scopeAddresses {
			if _, _, _, _, err := w.st.PutSecret(ctx, env.ProjectID, env.ID, addr, true, nil, by, sealing("c", 1)); err != nil {
				t.Fatalf("put %s in %s: %v", addr, env.Slug, err)
			}
			rows = append(rows, scopeRow{Environment: env.Slug, Path: addr.Path, Key: addr.Key})
		}
	}
	role := func(owner RoleOwner, slug, doc string) model.ProjectRole {
		t.Helper()
		in := NewProjectRole{Name: slug, Slug: slug, Permissions: []byte(doc)}
		if owner.Organization != nil {
			in.OrganizationID = owner.Organization
		} else {
			in.ProjectID = *owner.Project
		}
		r, err := w.st.CreateProjectRole(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	custom := func(r model.ProjectRole, target string) NewRole {
		return NewRole{Target: target, Role: "custom", CustomRoleID: &r.ID}
	}
	// Two roles share a slug, one the project's and one the organization's,
	// so they must be read by id: each contributes its own rules.
	ownReader := role(ProjectRoles(w.project.ID), "reader",
		`[{"subject":"secrets","action":["readValue"],"conditions":{"secretPath":{"$glob":"/jellyfin/**"}}}]`)
	orgReader := role(OrganizationRoles(w.org.ID), "reader",
		`[{"subject":"secrets","action":["readValue"],"conditions":{"environment":"dev","secretPath":"/shared"}}]`)
	orgGuard := role(OrganizationRoles(w.org.ID), "no-root",
		`[{"subject":"secrets","inverted":true,"action":["readValue"],"conditions":{"secretName":{"$glob":"*_ROOT_*"}}}]`)

	window := &model.TemporaryWindow{Mode: model.TemporaryModeRelative, Range: "1h", Start: now, End: now.Add(time.Hour)}
	expired := &model.TemporaryWindow{Mode: model.TemporaryModeRelative, Range: "1h", Start: now.Add(-2 * time.Hour), End: now.Add(-time.Hour)}
	if _, err := w.st.CreateProjectMembership(ctx, w.project.ID, userSubject(w.dana.ID),
		[]NewRole{custom(ownReader, ""), custom(orgReader, "")}); err != nil {
		t.Fatal(err)
	}
	m, err := w.st.CreateOrganizationMembership(ctx, w.org.ID, model.GroupSubject(w.group.ID), []NewRole{
		{Role: "no-access"}, custom(orgGuard, model.TargetProjects),
		{Target: model.TargetProjects, Role: "viewer", Temporary: expired},
		{Target: model.TargetProjects, Role: "custom", CustomRoleID: &orgReader.ID, Temporary: window},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
		MembershipID: m.ID, Target: model.TargetProjects, Slug: "prod-tz",
		Permissions: []byte(`[{"subject":"secrets","action":["readValue"],"conditions":{"environment":"prod","secretName":{"$in":["TZ","DB_ROOT_PASSWORD"]}}}]`),
	}); err != nil {
		t.Fatal(err)
	}

	// agree resolves Dana from the store, runs every secret through the
	// evaluator and through the compiled query, and answers what both select.
	agree := func(origins int) (authz.Resolution, []string) {
		t.Helper()
		res, err := authz.Resolve(ctx, grantsAt{w.st, now}, w.project.ID, user(w.dana.ID))
		if err != nil || !res.Member {
			t.Fatalf("resolve: %+v %v", res, err)
		}
		if len(res.Origins) != origins {
			t.Fatalf("origins: %+v", res.Origins)
		}
		filter := res.Filter(authz.SubjectSecrets, authz.ActionReadValue)
		var got, want []string
		for _, env := range envs {
			list, _, err := rowsOf(w.st.ListSecrets(ctx, env.ID, RuleScope(env.Slug, filter), model.RootPath, true, "", PageQuery{Limit: 1000}))
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range list {
				got = append(got, scopeRow{Environment: env.Slug, Path: s.Path, Key: s.Key}.String())
			}
		}
		for _, r := range rows {
			if res.Allowed(authz.SubjectSecrets, authz.ActionReadValue, r.resource()) {
				want = append(want, r.String())
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("sql and evaluator disagree\n sql %v\n  go %v", got, want)
		}
		return res, want
	}
	// Both readers, the guard and the privilege, but not the expired viewer.
	res, want := agree(4)
	// Pinned by hand, so a table that agreed on nothing would not pass: the
	// project's reader below /jellyfin minus the root key, the
	// organization's reader in dev /shared, and the privilege's prod TZ in any
	// folder, its root key forbidden by the organization's guard.
	expect := []string{
		"dev:/jellyfin/db:PORT", "dev:/jellyfin:API_KEY", "dev:/jellyfin:DB_PASSWORD",
		"dev:/shared:A+B", "dev:/shared:A.B", "dev:/shared:AxB", "dev:/shared:C(D)", "dev:/shared:TZ", "dev:/shared:tz",
		"prod:/:TZ", "prod:/shared:TZ", "prod:/jellyfin/db:PORT", "prod:/jellyfin:API_KEY", "prod:/jellyfin:DB_PASSWORD",
	}
	slices.Sort(expect)
	if !slices.Equal(want, expect) {
		t.Fatalf("selected %v, want %v", want, expect)
	}
	if encoded, _ := json.Marshal(res.Rules); len(encoded) == 0 {
		t.Fatal("no rules")
	}

	// The organization's guardrails join the same flat list, last, and the
	// compiled query reads them as the evaluator does: one for people that
	// forbids the shared folder everywhere, one for people that forbids
	// prod's API keys by glob, and one for machine identities alone, which
	// Dana's list never carries.
	for _, g := range []NewGuardrail{
		{Slug: "no-shared", AppliesTo: model.GuardrailUsers,
			Permissions: []byte(`[{"subject":"secrets","inverted":true,"action":["readValue"],"conditions":{"secretPath":"/shared"}}]`)},
		{Slug: "prod-keys", AppliesTo: model.GuardrailAll,
			Permissions: []byte(`[{"subject":"secrets","inverted":true,"action":["readValue"],"conditions":{"environment":{"$neq":"dev"},"secretName":{"$glob":"API_*"}}}]`)},
		{Slug: "machines-off-prod", AppliesTo: model.GuardrailIdentities,
			Permissions: []byte(`[{"subject":"secrets","inverted":true,"action":["readValue"],"conditions":{"environment":"prod"}}]`)},
	} {
		g.OrganizationID, g.Name = w.org.ID, g.Slug
		if _, err := w.st.CreateGuardrail(ctx, g); err != nil {
			t.Fatal(err)
		}
	}
	res, want = agree(6)
	if last := res.Origins[len(res.Origins)-1]; last.Source != authz.SourceGuardrail || last.Via != "guardrail:acme/prod-keys" {
		t.Fatalf("the guardrails are not last: %+v", res.Origins)
	}
	expect = []string{
		"dev:/jellyfin/db:PORT", "dev:/jellyfin:API_KEY", "dev:/jellyfin:DB_PASSWORD",
		"prod:/:TZ", "prod:/jellyfin/db:PORT", "prod:/jellyfin:DB_PASSWORD",
	}
	slices.Sort(expect)
	if !slices.Equal(want, expect) {
		t.Fatalf("with guardrails selected %v, want %v", want, expect)
	}
}

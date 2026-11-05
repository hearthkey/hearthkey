package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

// slugs names a list of projects, for the assertions below.
func slugs(list []model.Project) string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		out = append(out, p.Slug)
	}
	return fmt.Sprint(out)
}

// user is a principal of the user kind; identity of the other.
func user(id uuid.UUID) model.Principal {
	return model.Principal{Type: model.PrincipalUser, ID: id}
}

func userSubject(id uuid.UUID) model.Subject { return model.PrincipalSubject(user(id)) }

func identitySubject(id uuid.UUID) model.Subject { return model.PrincipalSubject(identity(id)) }

func identity(id uuid.UUID) model.Principal {
	return model.Principal{Type: model.PrincipalIdentity, ID: id}
}

// A project's first administrator is written with the project: nothing can
// create one that nobody administers.
func TestCreatingAProjectMakesTheCreatorAMember(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()

	p, _, err := st.CreateProject(ctx, NewProject{Name: "Homelab", Slug: "homelab", CreatedBy: by, Color: model.ColorBlue,
		Environments: []NewEnvironment{{Name: "Development", Slug: "dev"}}, CreatorRole: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	standing, err := st.ProjectStanding(ctx, p.ID, user(by), time.Now())
	if err != nil || !standing.Member || !slices.Equal(standing.Roles, []authz.RoleSlug{"admin"}) {
		t.Fatalf("standing: %+v %v", standing, err)
	}
	// The instance membership is a different row and is not confused with it.
	if role, err := st.InstanceRole(ctx, by, time.Now()); err != nil || role != "admin" {
		t.Fatalf("instance role: %q %v", role, err)
	}
}

// Standing separates two answers a route treats differently: a stranger, who
// is told the project does not exist, and a member with nothing granted, who
// is told they may not.
func TestProjectStandingTellsAStrangerFromAMemberWithNoRole(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab")

	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	if standing, err := st.ProjectStanding(ctx, p.ID, user(dana.ID), time.Now()); err != nil || standing.Member || len(standing.Roles) != 0 {
		t.Fatalf("a stranger: %+v %v", standing, err)
	}
	if _, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana.ID), nil); err != nil {
		t.Fatal(err)
	}
	standing, err := st.ProjectStanding(ctx, p.ID, user(dana.ID), time.Now())
	if err != nil || !standing.Member || len(standing.Roles) != 0 {
		t.Fatalf("a member with no role: %+v %v", standing, err)
	}
	// One membership per principal and scope; a second is the index's answer.
	if _, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana.ID), nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("second membership: %v", err)
	}
}

// An expired assignment stops resolving without anything having run, and the
// moment it is judged against is the one the caller passes in.
func TestATemporaryProjectRoleExpiresInTheQuery(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab")
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	window := &model.TemporaryWindow{Mode: model.TemporaryModeRelative, Range: "4h", Start: now, End: now.Add(4 * time.Hour)}
	m, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana.ID), []NewRole{{Role: "viewer", Temporary: window}})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Roles) != 1 || m.Roles[0].Temporary == nil || m.Roles[0].Temporary.End.IsZero() {
		t.Fatalf("stored assignment: %+v", m.Roles)
	}
	if in, _ := st.ProjectStanding(ctx, p.ID, user(dana.ID), now.Add(time.Hour)); !slices.Equal(in.Roles, []authz.RoleSlug{"viewer"}) {
		t.Errorf("inside the window: %+v", in)
	}
	// Outside it the membership is still there and grants nothing.
	standing, err := st.ProjectStanding(ctx, p.ID, user(dana.ID), now.Add(5*time.Hour))
	if err != nil || !standing.Member || len(standing.Roles) != 0 {
		t.Errorf("after the window: %+v %v", standing, err)
	}
	if before, _ := st.ProjectStanding(ctx, p.ID, user(dana.ID), now.Add(-time.Hour)); len(before.Roles) != 0 {
		t.Errorf("before the window: %+v", before)
	}
}

// Identities hold memberships like people, in the other column, and a
// listing says which kind it wants.
func TestListingMembershipsByKind(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab")

	jellyfin, err := st.CreateIdentity(ctx, "jellyfin", "$h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, p.ID, userSubject(by), []NewRole{{Role: "admin"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, p.ID, identitySubject(jellyfin.ID), []NewRole{{Role: "viewer"}}); err != nil {
		t.Fatal(err)
	}

	both, _, err := rowsOf(st.ListProjectMemberships(ctx, p.ID, MembershipFilter{Users: true, Identities: true}, PageQuery{Limit: 100}))
	if err != nil || len(both) != 2 {
		t.Fatalf("both kinds: %d %v", len(both), err)
	}
	people, _, err := rowsOf(st.ListProjectMemberships(ctx, p.ID, MembershipFilter{Users: true}, PageQuery{Limit: 100}))
	if err != nil || len(people) != 1 || people[0].Principal() != user(by) {
		t.Fatalf("users: %+v %v", people, err)
	}
	machines, _, err := rowsOf(st.ListProjectMemberships(ctx, p.ID, MembershipFilter{Identities: true}, PageQuery{Limit: 100}))
	if err != nil || len(machines) != 1 || machines[0].Principal() != identity(jellyfin.ID) {
		t.Fatalf("identities: %+v %v", machines, err)
	}
	if len(machines[0].Roles) != 1 || machines[0].Roles[0].Role != "viewer" {
		t.Fatalf("roles of an identity: %+v", machines[0].Roles)
	}
	// Neither kind is an empty page rather than every row.
	if none, _, err := rowsOf(st.ListProjectMemberships(ctx, p.ID, MembershipFilter{}, PageQuery{Limit: 100})); err != nil || len(none) != 0 {
		t.Fatalf("no kind: %d %v", len(none), err)
	}
	// The page resumes where the cursor says, and the cursor is the row's own.
	page, _, err := rowsOf(st.ListProjectMemberships(ctx, p.ID, MembershipFilter{Users: true, Identities: true}, PageQuery{After: MembershipCursorKey(both[0]), Limit: 100}))
	if err != nil || len(page) != 1 || page[0].ID != both[1].ID {
		t.Fatalf("second page: %+v %v", page, err)
	}
}

// A PATCH sends the set of roles rather than a change to it, and a removed
// membership stops resolving at once.
func TestReplacingAndRemovingMemberships(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab")
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	m, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana.ID), []NewRole{{Role: "viewer"}})
	if err != nil {
		t.Fatal(err)
	}

	updated, err := st.ReplaceMembershipRoles(ctx, p.ID, m.ID, []NewRole{{Role: "member"}})
	if err != nil || len(updated.Roles) != 1 || updated.Roles[0].Role != "member" {
		t.Fatalf("replace: %+v %v", updated.Roles, err)
	}
	// A membership of another project is not this project's to change.
	other, _ := newProject(t, st, by, "billing")
	if _, err := st.ReplaceMembershipRoles(ctx, other.ID, m.ID, []NewRole{{Role: "admin"}}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("across projects: %v", err)
	}
	if _, err := st.GetProjectMembership(ctx, other.ID, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("read across projects: %v", err)
	}

	found, err := st.FindProjectMembership(ctx, p.ID, user(dana.ID))
	if err != nil || found.ID != m.ID {
		t.Fatalf("find: %+v %v", found, err)
	}
	removed, err := st.DeleteProjectMembership(ctx, p.ID, m.ID)
	if err != nil || removed.ID != m.ID || len(removed.Roles) != 1 {
		t.Fatalf("delete: %+v %v", removed, err)
	}
	if standing, _ := st.ProjectStanding(ctx, p.ID, user(dana.ID), time.Now()); standing.Member {
		t.Error("the removed membership still resolves")
	}
	if _, err := st.DeleteProjectMembership(ctx, p.ID, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
}

// The guard counts the administrators a project would be left with: not a
// temporary grant, not an identity, not an account that cannot sign in.
func TestCountingTheAdministratorsAProjectKeeps(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab")
	mine, err := st.CreateProjectMembership(ctx, p.ID, userSubject(by), []NewRole{{Role: "admin"}})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := st.CountProjectRoleHolders(ctx, p.ID, "admin", uuid.Nil); err != nil || n != 1 {
		t.Fatalf("admins: %d %v", n, err)
	}
	if n, _ := st.CountProjectRoleHolders(ctx, p.ID, "admin", mine.ID); n != 0 {
		t.Fatalf("the last admin must not be counted past themselves: %d", n)
	}

	// An invited person is not somebody the project can be left to.
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana.ID), []NewRole{{Role: "admin"}}); err != nil {
		t.Fatal(err)
	}
	if n, _ := st.CountProjectRoleHolders(ctx, p.ID, "admin", mine.ID); n != 0 {
		t.Fatalf("an invited admin was counted: %d", n)
	}
	if _, err := st.ActivateUser(ctx, dana.ID, "Dana", "Okafor", "$d", time.Now()); err != nil {
		t.Fatal(err)
	}
	if n, _ := st.CountProjectRoleHolders(ctx, p.ID, "admin", mine.ID); n != 1 {
		t.Fatalf("a second admin: %d", n)
	}

	// Neither is an identity, however much it is granted.
	jellyfin, err := st.CreateIdentity(ctx, "jellyfin", "$h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, p.ID, identitySubject(jellyfin.ID), []NewRole{{Role: "admin"}}); err != nil {
		t.Fatal(err)
	}
	// Nor a temporary grant, however long it has left to run.
	erik, err := st.CreateInvitedUser(ctx, "erik@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ActivateUser(ctx, erik.ID, "Erik", "Steinke", "$e", time.Now()); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, err := st.CreateProjectMembership(ctx, p.ID, userSubject(erik.ID), []NewRole{{Role: "admin",
		Temporary: &model.TemporaryWindow{Mode: model.TemporaryModeRelative, Range: "7d", Start: now, End: now.Add(7 * 24 * time.Hour)}}}); err != nil {
		t.Fatal(err)
	}
	danas, err := st.FindProjectMembership(ctx, p.ID, user(dana.ID))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := st.CountProjectRoleHolders(ctx, p.ID, "admin", danas.ID); n != 1 {
		t.Fatalf("only the permanent administrators of a person count: %d", n)
	}
}

// A listing of projects is a listing of what the caller belongs to, as a
// predicate in the query, and the roles of the page are read in one go.
func TestListingTheProjectsAPrincipalBelongsTo(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	homelab, _ := newProject(t, st, by, "homelab")
	billing, _ := newProject(t, st, by, "billing")
	newProject(t, st, by, "unreachable")

	jellyfin, err := st.CreateIdentity(ctx, "jellyfin", "$h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, homelab.ID, userSubject(by), []NewRole{{Role: "admin"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, billing.ID, userSubject(by), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, homelab.ID, identitySubject(jellyfin.ID), []NewRole{{Role: "viewer"}}); err != nil {
		t.Fatal(err)
	}

	me := user(by)
	mine, _, err := rowsOf(st.ListProjects(ctx, ProjectFilter{MemberOf: &me}, PageQuery{Limit: 100}))
	if err != nil || slugs(mine) != "[billing homelab]" {
		t.Fatalf("mine: %s %v", slugs(mine), err)
	}
	machine := identity(jellyfin.ID)
	theirs, _, err := rowsOf(st.ListProjects(ctx, ProjectFilter{MemberOf: &machine}, PageQuery{Limit: 100}))
	if err != nil || slugs(theirs) != "[homelab]" {
		t.Fatalf("the identity's: %s %v", slugs(theirs), err)
	}
	all, _, err := rowsOf(st.ListProjects(ctx, ProjectFilter{}, PageQuery{Limit: 100}))
	if err != nil || len(all) != 3 {
		t.Fatalf("every project: %d %v", len(all), err)
	}

	roles, err := st.ProjectRolesOf(ctx, me, []uuid.UUID{homelab.ID, billing.ID, all[2].ID}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(roles[homelab.ID].Roles, []authz.RoleSlug{"admin"}) || !slices.Equal(roles[billing.ID].Roles, []authz.RoleSlug{}) {
		t.Fatalf("roles by project: %v", roles)
	}
	if _, ok := roles[all[2].ID]; ok {
		t.Fatalf("a project they do not belong to is in the map: %v", roles)
	}

	// What a caller holds in some project answers the questions that are not
	// about one project, and a deleted project stops carrying anything.
	if !holds(t, st, me, authz.SubjectMember, authz.ActionCreate, time.Now()) {
		t.Fatal("admin of homelab holds member: create nowhere")
	}
	if err := st.SoftDeleteProject(ctx, homelab.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if holds(t, st, me, authz.SubjectMember, authz.ActionCreate, time.Now()) {
		t.Fatal("after the delete: still holds member: create")
	}
}

// Deleting a person or an identity takes their memberships with it, which is
// why the row carries three nullable keys rather than an untyped id.
func TestDeletingAPrincipalRemovesItsMemberships(t *testing.T) {
	t.Parallel()
	st := New(testdb.Open(t))
	ctx := context.Background()
	admin, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := newProject(t, st, admin.ID, "homelab")
	jellyfin, err := st.CreateIdentity(ctx, "jellyfin", "$h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, p.ID, identitySubject(jellyfin.ID), []NewRole{{Role: "viewer"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.DeleteIdentity(ctx, jellyfin.ID, IdentityFilter{}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if standing, _ := st.ProjectStanding(ctx, p.ID, identity(jellyfin.ID), time.Now()); standing.Member {
		t.Error("a deleted identity still holds its membership")
	}
}

// The "admins" of GET /projects?all=true are the active people who hold the
// role, their own membership's or a group's, and nobody else: a temporary
// grant, an identity, a disabled account and a group that reaches neither are
// all people a project cannot be left in the hands of.
func TestProjectRoleHoldersReachThroughAGroup(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	// The creator's own admin membership is written with the project, which is
	// the direct half of the answer.
	p, _, err := st.CreateProject(ctx, NewProject{Name: "Homelab", Slug: "homelab", CreatedBy: by, Color: model.ColorBlue,
		Environments: []NewEnvironment{{Name: "Development", Slug: "dev"}}, CreatorRole: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()

	active := func(email, first string) uuid.UUID {
		t.Helper()
		u, err := st.CreateInvitedUser(ctx, email, "member", by)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.ActivateUser(ctx, u.ID, first, "Okafor", "$h", now); err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
	dana, erik, sam, mo := active("dana@example.com", "Dana"), active("erik@example.com", "Erik"),
		active("sam@example.com", "Sam"), active("mo@example.com", "Mo")

	platform, err := st.CreateGroup(ctx, NewGroup{Name: "Platform", Slug: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	jellyfin, err := st.CreateIdentity(ctx, "jellyfin", "$h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Dana is in the group and holds the role herself, so she is one person
	// and not two; Erik reaches it only through the group; the identity in it
	// is nobody to leave the project to; Mo is in it and cannot sign in.
	for _, member := range []model.Principal{user(dana), user(erik), user(mo), identity(jellyfin.ID)} {
		if _, err := st.AddGroupMember(ctx, platform.ID, member); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.DisableUser(ctx, mo, now); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, p.ID, model.GroupSubject(platform.ID), []NewRole{{Role: "admin"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana), []NewRole{{Role: "admin"}}); err != nil {
		t.Fatal(err)
	}
	// A temporary grant is not somebody the project is administered by.
	if _, err := st.CreateProjectMembership(ctx, p.ID, userSubject(sam), []NewRole{{Role: "admin",
		Temporary: &model.TemporaryWindow{Mode: model.TemporaryModeRelative, Range: "4h",
			Start: now.Add(-time.Hour), End: now.Add(3 * time.Hour)}}}); err != nil {
		t.Fatal(err)
	}

	holders, err := st.ProjectRoleHoldersOf(ctx, []uuid.UUID{p.ID}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	names := func(ids []uuid.UUID) string {
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			out = append(out, id.String())
		}
		slices.Sort(out)
		return fmt.Sprint(out)
	}
	if got, want := names(holders[p.ID]), names([]uuid.UUID{by, dana, erik}); got != want {
		t.Fatalf("admins: %s, want the creator, dana once and erik through the group (%s)", got, want)
	}
	// Taking Erik out of the group takes the role away with it.
	members, _, err := rowsOf(st.ListGroupMembers(ctx, platform.ID, "", PageQuery{Limit: 100}))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.UserID != nil && *m.UserID == erik {
			if _, err := st.DeleteGroupMember(ctx, platform.ID, m.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	holders, err = st.ProjectRoleHoldersOf(ctx, []uuid.UUID{p.ID}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(holders[p.ID], erik) || len(holders[p.ID]) != 2 {
		t.Fatalf("after leaving the group: %v", holders[p.ID])
	}
}

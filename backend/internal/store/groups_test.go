package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// groupSlugs names a list of groups, for the assertions below.
func groupSlugs(list []model.Group) []string {
	out := make([]string, 0, len(list))
	for _, g := range list {
		out = append(out, g.Slug)
	}
	return out
}

// A group is a row with a unique slug, holding users and identities alike.
// Deleting it takes its membership rows with it by cascade.
func TestGroupsHoldUsersAndIdentities(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	jellyfin, err := st.CreateIdentity(ctx, "jellyfin", "$h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	platform, err := st.CreateGroup(ctx, NewGroup{Name: "Platform", Slug: "platform", Description: "the team"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateGroup(ctx, NewGroup{Name: "Other", Slug: "platform"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("a taken slug: %v", err)
	}
	if platform.Source != model.GroupLocal || platform.ExternalID != nil {
		t.Fatalf("a new group is not local: %+v", platform)
	}

	person, err := st.AddGroupMember(ctx, platform.ID, user(by))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddGroupMember(ctx, platform.ID, user(by)); !errors.Is(err, ErrConflict) {
		t.Fatalf("the same person twice: %v", err)
	}
	if _, err := st.AddGroupMember(ctx, platform.ID, identity(jellyfin.ID)); err != nil {
		t.Fatal(err)
	}
	// A group is never a member of a group: there is no column for one, so
	// the only two kinds a subject can be are the two above.
	if _, err := st.AddGroupMember(ctx, platform.ID, model.Principal{Type: "group", ID: platform.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a group inside a group: %v", err)
	}

	members, _, err := rowsOf(st.ListGroupMembers(ctx, platform.ID, "", PageQuery{Limit: 10}))
	if err != nil || len(members) != 2 {
		t.Fatalf("members: %+v %v", members, err)
	}
	if counts, err := st.CountGroupMembers(ctx, []uuid.UUID{platform.ID}); err != nil || counts[platform.ID] != 2 {
		t.Fatalf("count: %v %v", counts, err)
	}
	if mine, err := st.GroupsOf(ctx, user(by)); err != nil || !slices.Equal(groupSlugs(mine), []string{"platform"}) {
		t.Fatalf("groups of a person: %v %v", groupSlugs(mine), err)
	}
	if theirs, err := st.GroupsOf(ctx, identity(jellyfin.ID)); err != nil || len(theirs) != 1 {
		t.Fatalf("groups of an identity: %+v %v", theirs, err)
	}

	// Removing one takes only that row, and an id from no group is nothing.
	if _, err := st.DeleteGroupMember(ctx, platform.ID, person.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DeleteGroupMember(ctx, platform.ID, person.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removing twice: %v", err)
	}
	if counts, _ := st.CountGroupMembers(ctx, []uuid.UUID{platform.ID}); counts[platform.ID] != 1 {
		t.Fatalf("after the removal: %v", counts)
	}
	// Deleting the identity takes its member row by cascade, as it takes a
	// membership.
	if _, _, err := st.DeleteIdentity(ctx, jellyfin.ID, IdentityFilter{}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if counts, _ := st.CountGroupMembers(ctx, []uuid.UUID{platform.ID}); counts[platform.ID] != 0 {
		t.Fatalf("after the identity went: %v", counts)
	}
}

// A caller's standing in a project is the union of the membership they hold
// themselves and the ones the groups they are in hold, and a group joined or
// left changes it with nothing else having run.
func TestProjectStandingIsTheUnionOfDirectAndGroupMemberships(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab")
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	platform, err := st.CreateGroup(ctx, NewGroup{Name: "Platform", Slug: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	oncall, err := st.CreateGroup(ctx, NewGroup{Name: "On call", Slug: "oncall"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, p.ID, model.GroupSubject(platform.ID), []NewRole{{Role: "viewer"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectMembership(ctx, p.ID, model.GroupSubject(oncall.ID), []NewRole{{Role: "member"}}); err != nil {
		t.Fatal(err)
	}

	// In neither group she is a stranger, whatever the groups reach.
	if standing, err := st.ProjectStanding(ctx, p.ID, user(dana.ID), time.Now()); err != nil || standing.Member {
		t.Fatalf("before joining: %+v %v", standing, err)
	}
	for _, g := range []uuid.UUID{platform.ID, oncall.ID} {
		if _, err := st.AddGroupMember(ctx, g, user(dana.ID)); err != nil {
			t.Fatal(err)
		}
	}
	// Her own membership as well, so all three sources are in play.
	if _, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana.ID), []NewRole{{Role: "no-access"}}); err != nil {
		t.Fatal(err)
	}

	standing, err := st.ProjectStanding(ctx, p.ID, user(dana.ID), time.Now())
	if err != nil || !standing.Member {
		t.Fatalf("standing: %+v %v", standing, err)
	}
	roles := slices.Clone(standing.Roles)
	slices.Sort(roles)
	if !slices.Equal(roles, []authz.RoleSlug{"member", "no-access", "viewer"}) {
		t.Fatalf("the union: %v", roles)
	}
	if len(standing.Groups) != 2 || standing.Groups[0].Slug != "oncall" || standing.Groups[1].Slug != "platform" {
		t.Fatalf("via groups: %+v", standing.Groups)
	}
	if !slices.Equal(standing.Groups[1].Roles, []authz.RoleSlug{"viewer"}) {
		t.Fatalf("what platform brings: %+v", standing.Groups[1])
	}

	// A listing of several projects reads the same union in one query, and so
	// does the question that is about no project in particular.
	byProject, err := st.ProjectRolesOf(ctx, user(dana.ID), []uuid.UUID{p.ID}, time.Now())
	if err != nil || len(byProject[p.ID].Roles) != 3 || len(byProject[p.ID].Groups) != 2 {
		t.Fatalf("roles by project: %+v %v", byProject, err)
	}
	if !holds(t, st, user(dana.ID), authz.SubjectSecrets, authz.ActionDelete, time.Now()) ||
		holds(t, st, user(dana.ID), authz.SubjectMember, authz.ActionCreate, time.Now()) {
		t.Fatal("anywhere: the union of member, no-access and viewer")
	}

	// What she also holds through a group is what a membership listing shows
	// beside her own roles.
	via, err := st.ViaGroups(ctx, p.ID, []uuid.UUID{dana.ID}, nil, time.Now())
	if err != nil || len(via[dana.ID]) != 2 {
		t.Fatalf("viaGroups: %+v %v", via, err)
	}

	// Leaving one takes its roles away on the next read, with nothing having
	// run in between.
	members, _, err := rowsOf(st.ListGroupMembers(ctx, platform.ID, "", PageQuery{Limit: 10}))
	if err != nil || len(members) != 1 {
		t.Fatalf("platform members: %+v %v", members, err)
	}
	if _, err := st.DeleteGroupMember(ctx, platform.ID, members[0].ID); err != nil {
		t.Fatal(err)
	}
	after, err := st.ProjectStanding(ctx, p.ID, user(dana.ID), time.Now())
	if err != nil || slices.Contains(after.Roles, "viewer") {
		t.Fatalf("after leaving platform: %+v %v", after, err)
	}
	// Deleting the group takes its membership of the project with it.
	if err := st.DeleteGroup(ctx, oncall.ID); err != nil {
		t.Fatal(err)
	}
	gone, err := st.ProjectStanding(ctx, p.ID, user(dana.ID), time.Now())
	if err != nil || !slices.Equal(gone.Roles, []authz.RoleSlug{"no-access"}) || len(gone.Groups) != 0 {
		t.Fatalf("after the group went: %+v %v", gone, err)
	}
}

// A group's instance role and its grants apply to its people, and the
// administrator the instance is kept by is somebody who holds the role in
// their own right.
func TestAGroupsInstanceStandingReachesItsPeople(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	ops, err := st.CreateGroup(ctx, NewGroup{Name: "Ops", Slug: "ops"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddGroupMember(ctx, ops.ID, user(dana.ID)); err != nil {
		t.Fatal(err)
	}
	if err := st.SetGroupInstanceRole(ctx, ops.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	// Setting it twice replaces the one role the group carries rather than
	// adding a second membership.
	if err := st.SetGroupInstanceRole(ctx, ops.ID, "admin"); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	if role, err := st.InstanceRole(ctx, dana.ID, now); err != nil || role != "admin" {
		t.Fatalf("role through the group: %q %v", role, err)
	}
	// What she holds herself is unchanged, which is what the last-admin guard
	// counts: a role a group hands out can be taken away by changing it.
	if role, err := st.OwnInstanceRole(ctx, dana.ID, now); err != nil || role != "member" {
		t.Fatalf("own role: %q %v", role, err)
	}
	if n, err := st.CountActiveUsersWithInstanceRole(ctx, "admin", by, now); err != nil || n != 0 {
		t.Fatalf("administrators besides the first: %d %v", n, err)
	}

	// A grant the group holds is in force for its people, and the group's own
	// standing is what canCreateProjects on a group is resolved from.
	createProjects := []byte(`[{"subject":"project","action":["create"]}]`)
	if _, err := st.CreateInstancePrivilege(ctx, NewInstancePrivilege{
		Holder: model.GroupSubject(ops.ID), Permissions: createProjects, CreatedBy: by,
	}); err != nil {
		t.Fatal(err)
	}
	if _, docs, err := st.InstanceStanding(ctx, dana.ID, now); err != nil || len(docs) != 1 {
		t.Fatalf("standing through the group: %d %v", len(docs), err)
	}
	page, err := st.LiveInstancePermissions(ctx, []uuid.UUID{dana.ID}, now)
	if err != nil || len(page[dana.ID]) != 1 {
		t.Fatalf("live permissions for a page: %+v %v", page, err)
	}
	standings, err := st.GroupStandings(ctx, []uuid.UUID{ops.ID}, now)
	if err != nil || standings[ops.ID].Role != "admin" || len(standings[ops.ID].Permissions) != 1 {
		t.Fatalf("group standing: %+v %v", standings, err)
	}
	if list, _, err := rowsOf(st.ListInstancePrivileges(ctx, InstancePrivilegeFilter{GroupsOnly: true}, PageQuery{Limit: 10})); err != nil || len(list) != 1 {
		t.Fatalf("group grants: %+v %v", list, err)
	}
	if list, _, err := rowsOf(st.ListInstancePrivileges(ctx, InstancePrivilegeFilter{UsersOnly: true}, PageQuery{Limit: 10})); err != nil || len(list) != 0 {
		t.Fatalf("user grants: %+v %v", list, err)
	}

	// Clearing the role takes the membership row with it, and deleting the
	// group takes the grant by cascade.
	if err := st.ClearGroupInstanceRole(ctx, ops.ID); err != nil {
		t.Fatal(err)
	}
	if role, err := st.InstanceRole(ctx, dana.ID, now); err != nil || role != "member" {
		t.Fatalf("after clearing: %q %v", role, err)
	}
	if err := st.DeleteGroup(ctx, ops.ID); err != nil {
		t.Fatal(err)
	}
	if list, _, err := rowsOf(st.ListInstancePrivileges(ctx, InstancePrivilegeFilter{}, PageQuery{Limit: 10})); err != nil || len(list) != 0 {
		t.Fatalf("grants after the group went: %+v %v", list, err)
	}
}

// A group keeps a project administered only while somebody who can sign in is
// in it: an empty group, or one of machine identities, is nobody to leave a
// project to.
func TestAGroupCountsAsAnAdministratorOnlyWithAnActiveUser(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab")
	admins, err := st.CreateGroup(ctx, NewGroup{Name: "Admins", Slug: "admins"})
	if err != nil {
		t.Fatal(err)
	}
	m, err := st.CreateProjectMembership(ctx, p.ID, model.GroupSubject(admins.ID), []NewRole{{Role: "admin"}})
	if err != nil {
		t.Fatal(err)
	}

	// Empty, it counts for nothing.
	if live, err := st.GroupHasActiveUser(ctx, admins.ID); err != nil || live {
		t.Fatalf("an empty group: %v %v", live, err)
	}
	if n, err := st.CountProjectRoleHolders(ctx, p.ID, "admin", uuid.Nil); err != nil || n != 0 {
		t.Fatalf("holders with an empty group: %d %v", n, err)
	}
	jellyfin, err := st.CreateIdentity(ctx, "jellyfin", "$h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddGroupMember(ctx, admins.ID, identity(jellyfin.ID)); err != nil {
		t.Fatal(err)
	}
	if live, _ := st.GroupHasActiveUser(ctx, admins.ID); live {
		t.Error("a group of machine identities counts as an administrator")
	}
	if n, _ := st.CountProjectRoleHolders(ctx, p.ID, "admin", uuid.Nil); n != 0 {
		t.Errorf("holders with a group of machine identities: %d", n)
	}

	// With an active person in it, it is an administrator the project can be
	// left to; an invited account that has not accepted is not.
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddGroupMember(ctx, admins.ID, user(dana.ID)); err != nil {
		t.Fatal(err)
	}
	if live, _ := st.GroupHasActiveUser(ctx, admins.ID); live {
		t.Error("an invited account counts as an administrator")
	}
	if n, _ := st.CountProjectRoleHolders(ctx, p.ID, "admin", uuid.Nil); n != 0 {
		t.Errorf("holders with an invited account in the group: %d", n)
	}
	if _, err := st.ActivateUser(ctx, dana.ID, "Dana", "Okafor", "$h", time.Now()); err != nil {
		t.Fatal(err)
	}
	if live, err := st.GroupHasActiveUser(ctx, admins.ID); err != nil || !live {
		t.Fatalf("with an active person: %v %v", live, err)
	}
	if n, err := st.CountProjectRoleHolders(ctx, p.ID, "admin", uuid.Nil); err != nil || n != 1 {
		t.Fatalf("holders once somebody can sign in: %d %v", n, err)
	}
	// Counted excluding the membership being changed, which is how the guard
	// asks whether anybody else is left.
	if n, err := st.CountProjectRoleHolders(ctx, p.ID, "admin", m.ID); err != nil || n != 0 {
		t.Fatalf("others than the group: %d %v", n, err)
	}
}

// Deleting a person leaves their row behind, so nothing cascades: their group
// membership is removed by hand with the rest of their access.
func TestAnonymisingAPersonTakesThemOutOfEveryGroup(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	platform, err := st.CreateGroup(ctx, NewGroup{Name: "Platform", Slug: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddGroupMember(ctx, platform.ID, user(dana.ID)); err != nil {
		t.Fatal(err)
	}
	if err := st.AnonymiseUser(ctx, dana.ID, "deleted-"+dana.ID.String()+"@invalid", time.Now()); err != nil {
		t.Fatal(err)
	}
	if counts, err := st.CountGroupMembers(ctx, []uuid.UUID{platform.ID}); err != nil || counts[platform.ID] != 0 {
		t.Fatalf("still in the group: %v %v", counts, err)
	}
}

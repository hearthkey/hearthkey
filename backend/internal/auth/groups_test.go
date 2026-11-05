package auth

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// page is the page size these tests read with.
func page() httpx.Page { return httpx.Page{Limit: 50} }

// The whole path a group takes: made, named, filled, renamed, emptied, gone.
func TestGroupLifecycle(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()

	// The slug is derived from the name when none is given, as a project's is.
	platform, err := f.users.CreateGroup(ctx, f.admin, GroupInput{Name: "Platform team"})
	if err != nil {
		t.Fatal(err)
	}
	if platform.Slug != "platform-team" || platform.Source != model.GroupLocal {
		t.Fatalf("created: %+v", platform)
	}
	if platform.InstanceRole != "" || platform.CanCreateProjects || platform.MemberCount != 0 {
		t.Fatalf("a new group holds something: %+v", platform)
	}
	if _, err := f.users.CreateGroup(ctx, f.admin, GroupInput{Name: "Other", Slug: "platform-team"}); !errors.Is(err, ErrGroupSlugTaken) {
		t.Fatalf("a taken slug: %v", err)
	}
	if _, err := f.users.CreateGroup(ctx, f.admin, GroupInput{Name: "Ops", InstanceRole: "superuser"}); !errors.Is(err, authz.ErrRoleNotFound) {
		t.Fatalf("an unknown instance role: %v", err)
	}

	// Members: a person and a machine identity, never another group.
	dana, _, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "dana@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	member, err := f.users.AddGroupMember(ctx, f.admin, platform.ID, "user", dana.ID.String())
	if err != nil || member.User == nil || member.Subject.ID != dana.ID {
		t.Fatalf("add a person: %+v %v", member, err)
	}
	if _, err := f.users.AddGroupMember(ctx, f.admin, platform.ID, "user", dana.ID.String()); !errors.Is(err, ErrGroupMemberExists) {
		t.Fatalf("the same person twice: %v", err)
	}
	if _, err := f.users.AddGroupMember(ctx, f.admin, platform.ID, "group", platform.ID.String()); !errors.Is(err, ErrFieldNotSupported) {
		t.Fatalf("a group inside a group: %v", err)
	}
	if _, err := f.users.AddGroupMember(ctx, f.admin, platform.ID, "user", uuid.New().String()); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("nobody: %v", err)
	}
	if _, err := f.users.AddGroupMember(ctx, f.admin, uuid.New(), "user", dana.ID.String()); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("a group that is not there: %v", err)
	}

	members, _, err := unpage(f.users.GroupMembers(ctx, platform.ID, "", page()))
	if err != nil || len(members) != 1 {
		t.Fatalf("members: %+v %v", members, err)
	}
	if named, err := f.users.Group(ctx, platform.ID); err != nil || named.MemberCount != 1 {
		t.Fatalf("member count: %+v %v", named, err)
	}
	// The groups a person is in are on their record.
	if person, err := f.users.Get(ctx, dana.ID); err != nil || len(person.Groups) != 1 || person.Groups[0].Slug != "platform-team" {
		t.Fatalf("their groups: %+v %v", person.Groups, err)
	}

	// Renaming, re-slugging and describing are one patch; a patch naming
	// nothing is the handler's business, not this one's.
	name, slug := "Platform", "platform"
	updated, err := f.users.UpdateGroup(ctx, f.admin, platform.ID, GroupPatch{Name: &name, Slug: &slug})
	if err != nil || updated.Name != "Platform" || updated.Slug != "platform" {
		t.Fatalf("patched: %+v %v", updated, err)
	}
	if list, _, err := unpage(f.users.Groups(ctx, store.GroupFilter{}, page())); err != nil || len(list) != 1 || list[0].Slug != "platform" {
		t.Fatalf("listing: %+v %v", list, err)
	}

	if err := f.users.RemoveGroupMember(ctx, f.admin, platform.ID, member.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.users.RemoveGroupMember(ctx, f.admin, platform.ID, member.ID); !errors.Is(err, ErrGroupMemberNotFound) {
		t.Fatalf("removing twice: %v", err)
	}
	if err := f.users.DeleteGroup(ctx, f.admin, platform.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.users.Group(ctx, platform.ID); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("after the delete: %v", err)
	}

	// Every step is recorded, naming the group and, on the member events, the
	// person whose access changed.
	want := []string{
		audit.GroupCreated, audit.GroupMemberAdded, audit.GroupUpdated,
		audit.GroupMemberRemoved, audit.GroupDeleted,
	}
	var got []string
	for _, e := range f.sink.Events {
		if slices.Contains(want, e.Action) {
			got = append(got, e.Action)
			if e.GroupID != platform.ID {
				t.Errorf("%s names group %v", e.Action, e.GroupID)
			}
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("audit: %v, want %v", got, want)
	}
}

// A group a directory owns is refused every write here, so that a change
// somebody makes is not silently undone by the next sync. Nothing writes a
// non-local source yet; the check goes in with the column.
func TestADirectoryGroupIsReadOnly(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	synced, err := f.users.CreateGroup(ctx, f.admin, GroupInput{Name: "Synced"})
	if err != nil {
		t.Fatal(err)
	}
	dana, _, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "dana@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, "UPDATE groups SET source = 'oidc' WHERE id = $1", synced.ID); err != nil {
		t.Fatal(err)
	}

	name := "Renamed"
	if _, err := f.users.UpdateGroup(ctx, f.admin, synced.ID, GroupPatch{Name: &name}); !errors.Is(err, ErrGroupReadOnly) {
		t.Errorf("patch: %v", err)
	}
	if err := f.users.DeleteGroup(ctx, f.admin, synced.ID); !errors.Is(err, ErrGroupReadOnly) {
		t.Errorf("delete: %v", err)
	}
	if _, err := f.users.AddGroupMember(ctx, f.admin, synced.ID, "user", dana.ID.String()); !errors.Is(err, ErrGroupReadOnly) {
		t.Errorf("add a member: %v", err)
	}
	if err := f.users.RemoveGroupMember(ctx, f.admin, synced.ID, uuid.New()); !errors.Is(err, ErrGroupReadOnly) {
		t.Errorf("remove a member: %v", err)
	}
	if _, _, err := f.users.Invite(ctx, f.admin, InviteInput{
		Email: "erik@example.com", Groups: []string{synced.ID.String()},
	}); !errors.Is(err, ErrGroupReadOnly) {
		t.Errorf("an invitation into it: %v", err)
	}
	// Reading one is fine: it is the writes a directory owns.
	if _, err := f.users.Group(ctx, synced.ID); err != nil {
		t.Errorf("read: %v", err)
	}
}

// An instance role on a group applies to its people, and so does a grant the
// group holds; the administrator the instance is kept by is somebody who
// holds the role themselves.
func TestAGroupsInstanceRoleAndGrantReachItsPeople(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	dana, _, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "dana@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	ops, err := f.users.CreateGroup(ctx, f.admin, GroupInput{Name: "Ops", InstanceRole: "admin"})
	if err != nil || ops.InstanceRole != authz.InstanceAdmin || !ops.CanCreateProjects {
		t.Fatalf("created with a role: %+v %v", ops, err)
	}
	if _, err := f.users.AddGroupMember(ctx, f.admin, ops.ID, "user", dana.ID.String()); err != nil {
		t.Fatal(err)
	}

	caller := model.Principal{Type: model.PrincipalUser, ID: dana.ID}
	if role, err := f.users.InstanceRole(ctx, dana.ID); err != nil || role != authz.InstanceAdmin {
		t.Fatalf("role through the group: %q %v", role, err)
	}
	if may, err := f.users.CanCreateProjects(ctx, caller); err != nil || !may {
		t.Fatalf("may create projects: %v %v", may, err)
	}
	// Her own record still says member, because that is what she holds, and
	// the instance's last administrator is still the one who set it up.
	if person, err := f.users.Get(ctx, dana.ID); err != nil || authz.InstanceRole(person.InstanceRole) != authz.InstanceAdmin {
		t.Fatalf("her resolved role: %+v %v", person, err)
	}
	if _, err := f.users.Patch(ctx, f.admin, f.admin.User.ID, UserPatch{Status: strptr("disabled")}); !errors.Is(err, ErrCannotModifySelf) {
		t.Fatalf("disabling oneself: %v", err)
	}

	// Taking the role off the group takes it off her at once.
	none := ""
	if _, err := f.users.UpdateGroup(ctx, f.admin, ops.ID, GroupPatch{InstanceRole: &none}); err != nil {
		t.Fatal(err)
	}
	if may, err := f.users.CanCreateProjects(ctx, caller); err != nil || may {
		t.Fatalf("after the role went: %v %v", may, err)
	}

	// A grant the group holds does the same, and an identity in the group
	// never may: creating a project is a user-session route.
	grant, err := f.users.GrantInstancePrivilege(ctx, f.admin, InstancePrivilegeInput{
		SubjectType: "group", SubjectID: ops.ID.String(),
		Permissions: []byte(`[{"subject":"project","action":["create"]}]`),
	})
	if err != nil || grant.Group == nil || grant.Group.ID != ops.ID || grant.GroupMembers != 1 {
		t.Fatalf("grant to a group: %+v %v", grant, err)
	}
	if may, err := f.users.CanCreateProjects(ctx, caller); err != nil || !may {
		t.Fatalf("through the grant: %v %v", may, err)
	}
	if named, err := f.users.Group(ctx, ops.ID); err != nil || !named.CanCreateProjects {
		t.Fatalf("the group's own answer: %+v %v", named, err)
	}
	identity, _, err := f.auth.CreateIdentity(ctx, f.admin, "jellyfin", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.users.AddGroupMember(ctx, f.admin, ops.ID, "identity", identity.ID.String()); err != nil {
		t.Fatal(err)
	}
	machine := model.Principal{Type: model.PrincipalIdentity, ID: identity.ID}
	if may, err := f.users.CanCreateProjects(ctx, machine); err != nil || may {
		t.Fatalf("an identity in the group: %v %v", may, err)
	}

	// Leaving the group takes it away, and so would revoking the grant.
	members, _, err := unpage(f.users.GroupMembers(ctx, ops.ID, "", page()))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.User != nil {
			if err := f.users.RemoveGroupMember(ctx, f.admin, ops.ID, m.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if may, err := f.users.CanCreateProjects(ctx, caller); err != nil || may {
		t.Fatalf("after leaving: %v %v", may, err)
	}
	// The grant is listed as a group's, and revoking it names the group.
	list, _, err := unpage(f.users.InstancePrivileges(ctx, InstancePrivilegeFilter{Type: "group"}, page()))
	if err != nil || len(list) != 1 || list[0].Group == nil {
		t.Fatalf("group grants: %+v %v", list, err)
	}
	if err := f.users.RevokeInstancePrivilege(ctx, f.admin, grant.ID); err != nil {
		t.Fatal(err)
	}
	for _, e := range f.sink.Events {
		if e.Action == audit.InstancePrivilegeRevoked && e.GroupID != ops.ID {
			t.Errorf("the revocation does not name the group: %+v", e)
		}
	}
}

// An invitation can put somebody in a group before they have ever signed in,
// which is the point of the row existing before the person does.
func TestInviteIntoGroups(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	platform, err := f.users.CreateGroup(ctx, f.admin, GroupInput{Name: "Platform"})
	if err != nil {
		t.Fatal(err)
	}
	ops, err := f.users.CreateGroup(ctx, f.admin, GroupInput{Name: "Ops", InstanceRole: "admin"})
	if err != nil {
		t.Fatal(err)
	}

	// The same group twice is the state asked for, not a conflict.
	dana, _, err := f.users.Invite(ctx, f.admin, InviteInput{
		Email: "dana@example.com",
		Groups: []string{
			platform.ID.String(), ops.ID.String(), platform.ID.String(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(dana.Groups) != 2 {
		t.Fatalf("their groups: %+v", dana.Groups)
	}
	// The role the group carries is already theirs, resolved, in the answer.
	if authz.InstanceRole(dana.InstanceRole) != authz.InstanceAdmin || !dana.CanCreateProjects {
		t.Fatalf("resolved standing: %+v", dana)
	}
	if dana.InviteExpiresAt == nil {
		t.Fatal("the invitation does not say when it runs out")
	}
	if mine, err := f.users.GroupsOf(ctx, model.Principal{Type: model.PrincipalUser, ID: dana.ID}); err != nil || len(mine) != 2 {
		t.Fatalf("groups of: %+v %v", mine, err)
	}

	// Deleting them anonymises the row and takes them out of every group.
	if err := f.users.Delete(ctx, f.admin, dana.ID, "dana@example.com"); err != nil {
		t.Fatal(err)
	}
	if named, err := f.users.Group(ctx, platform.ID); err != nil || named.MemberCount != 0 {
		t.Fatalf("still in the group: %+v %v", named, err)
	}
}

// strptr is a pointer to a string literal, for the patch inputs above.
func strptr(s string) *string { return &s }

// A group id that is not a UUID is a group that is not there, everywhere one
// is taken from a request.
func TestAGroupIDThatIsNotOneIsNotFound(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	if _, _, err := f.users.Invite(ctx, f.admin, InviteInput{
		Email: "dana@example.com", Groups: []string{"platform"},
	}); !errors.Is(err, ErrGroupNotFound) {
		t.Errorf("an invitation: %v", err)
	}
	if _, err := f.users.GrantInstancePrivilege(ctx, f.admin, InstancePrivilegeInput{
		SubjectType: model.SubjectGroup, SubjectID: "platform",
		Permissions: []byte(`[{"subject":"project","action":["create"]}]`),
	}); !errors.Is(err, ErrGroupNotFound) {
		t.Errorf("a grant: %v", err)
	}
}

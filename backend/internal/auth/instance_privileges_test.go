package auth

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// createProjects is the one document a grant may carry.
const createProjects = `[{"subject": "project", "action": ["create"]}]`

// principal is how a caller is named to the permission check.
func principal(id uuid.UUID) model.Principal {
	return model.Principal{Type: model.PrincipalUser, ID: id}
}

// A grant, what it lets someone do, and taking it away again.
func TestGrantAndRevokeInstancePrivilege(t *testing.T) {
	f := newTestUsers(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)

	// An administrator may create projects; a member may not.
	if ok, err := f.users.CanCreateProjects(ctx, f.admin.Principal); err != nil || !ok {
		t.Fatalf("administrator: %v %v", ok, err)
	}
	if ok, err := f.users.CanCreateProjects(ctx, principal(dana.ID)); err != nil || ok {
		t.Fatalf("member: %v %v", ok, err)
	}

	granted, err := f.users.GrantInstancePrivilege(ctx, f.admin, GrantInput{
		SubjectType: "user", SubjectID: dana.ID.String(), Permissions: json.RawMessage(createProjects),
	})
	if err != nil {
		t.Fatal(err)
	}
	if granted.ID == uuid.Nil || granted.Holder == nil || granted.Holder.ID != dana.ID || granted.Expired ||
		granted.IsTemporary || granted.CreatedBy == nil || granted.CreatedBy.ID != f.admin.User.ID {
		t.Fatalf("granted %+v", granted)
	}
	if len(granted.Permissions) != 1 || granted.Permissions[0].Subject != authz.SubjectProject {
		t.Fatalf("permissions %+v", granted.Permissions)
	}
	if ok, err := f.users.CanCreateProjects(ctx, principal(dana.ID)); err != nil || !ok {
		t.Fatalf("after the grant: %v %v", ok, err)
	}
	// The administrative view of the person says so too, without a client
	// reading the document.
	details, err := f.users.Get(ctx, dana.ID)
	if err != nil || !details.CanCreateProjects || details.InstanceRole != authz.InstanceMember {
		t.Fatalf("details %+v %v", details, err)
	}

	// The grant is listed, with its holder and whoever made it.
	list, next, err := unpage(f.users.InstancePrivileges(ctx, PrivilegeQuery{}, httpx.Page{Limit: 10}))
	if err != nil || len(list) != 1 || next != "" || list[0].ID != granted.ID {
		t.Fatalf("listing %+v %q %v", list, next, err)
	}
	if list[0].Holder == nil || list[0].Holder.Name() != "Dana Okafor" || list[0].CreatedBy == nil {
		t.Fatalf("holder %+v", list[0])
	}

	if err := f.users.RevokeInstancePrivilege(ctx, f.admin, granted.ID); err != nil {
		t.Fatal(err)
	}
	if ok, err := f.users.CanCreateProjects(ctx, principal(dana.ID)); err != nil || ok {
		t.Fatalf("after the revocation: %v %v", ok, err)
	}
	if err := f.users.RevokeInstancePrivilege(ctx, f.admin, granted.ID); !errors.Is(err, ErrInstancePrivilegeNotFound) {
		t.Fatalf("revoking twice: %v", err)
	}
	if err := f.users.RevokeInstancePrivilege(ctx, f.admin, uuid.New()); !errors.Is(err, ErrInstancePrivilegeNotFound) {
		t.Fatalf("revoking a stranger: %v", err)
	}

	// Both changes are recorded against the person and the grant, by id.
	actions := f.actions()
	if !slices.Contains(actions, audit.InstancePrivilegeGranted) || !slices.Contains(actions, audit.InstancePrivilegeRevoked) {
		t.Fatalf("actions %v", actions)
	}
	for _, e := range f.sink.Events {
		if e.Action != audit.InstancePrivilegeGranted && e.Action != audit.InstancePrivilegeRevoked {
			continue
		}
		if e.Target == nil || e.Target.ID != dana.ID || e.PrivilegeID != granted.ID {
			t.Fatalf("event %+v", e)
		}
	}
}

// A grant with a window stops working when the window closes, with nothing
// restarted and no job run, and its row is still listed, marked expired.
func TestTemporaryInstancePrivilegeExpires(t *testing.T) {
	f := newTestUsers(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)

	now := time.Now()
	f.users.now = func() time.Time { return now }
	granted, err := f.users.GrantInstancePrivilege(ctx, f.admin, GrantInput{
		SubjectType: "user", SubjectID: dana.ID.String(),
		Permissions: json.RawMessage(createProjects), TemporaryRange: "1m",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !granted.IsTemporary || granted.TemporaryMode != model.TemporaryModeRelative || granted.TemporaryRange != "1m" ||
		granted.TemporaryAccessStartTime == nil || granted.TemporaryAccessEndTime == nil || granted.Expired {
		t.Fatalf("granted %+v", granted)
	}
	// The window is the range long, and starts when the grant was made. The
	// times come back from the database rounded to microseconds, so the length
	// is what is compared.
	if granted.TemporaryAccessEndTime.Sub(*granted.TemporaryAccessStartTime) != time.Minute ||
		granted.TemporaryAccessStartTime.Sub(now).Abs() > time.Millisecond {
		t.Fatalf("window %s to %s", granted.TemporaryAccessStartTime, granted.TemporaryAccessEndTime)
	}
	if ok, err := f.users.CanCreateProjects(ctx, principal(dana.ID)); err != nil || !ok {
		t.Fatalf("inside the window: %v %v", ok, err)
	}

	// A minute later, with the same server and the same rows.
	now = now.Add(61 * time.Second)
	if ok, err := f.users.CanCreateProjects(ctx, principal(dana.ID)); err != nil || ok {
		t.Fatalf("after the window: %v %v", ok, err)
	}
	if details, err := f.users.Get(ctx, dana.ID); err != nil || details.CanCreateProjects {
		t.Fatalf("details %+v %v", details, err)
	}
	list, _, err := unpage(f.users.InstancePrivileges(ctx, PrivilegeQuery{}, httpx.Page{Limit: 10}))
	if err != nil || len(list) != 1 || list[0].ID != granted.ID || !list[0].Expired {
		t.Fatalf("listing %+v %v", list, err)
	}
}

// What a grant may say, and who it may be for.
func TestGrantInstancePrivilegeValidation(t *testing.T) {
	f := newTestUsers(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)

	for _, tc := range []struct {
		name string
		in   GrantInput
		want error
	}{
		{"another permission", GrantInput{SubjectID: dana.ID.String(),
			Permissions: json.RawMessage(`[{"subject": "member", "action": ["create"]}]`)}, authz.ErrPermissionsInvalid},
		{"another action", GrantInput{SubjectID: dana.ID.String(),
			Permissions: json.RawMessage(`[{"subject": "project", "action": ["delete"]}]`)}, authz.ErrPermissionsInvalid},
		{"a forbid rule", GrantInput{SubjectID: dana.ID.String(),
			Permissions: json.RawMessage(`[{"subject": "project", "action": ["create"], "inverted": true}]`)}, authz.ErrPermissionsInvalid},
		{"a condition", GrantInput{SubjectID: dana.ID.String(),
			Permissions: json.RawMessage(`[{"subject": "project", "action": ["create"], "conditions": {"environment": "dev"}}]`)}, authz.ErrPermissionsInvalid},
		{"nothing at all", GrantInput{SubjectID: dana.ID.String()}, authz.ErrPermissionsInvalid},
		{"not a document", GrantInput{SubjectID: dana.ID.String(), Permissions: json.RawMessage(`{}`)}, authz.ErrPermissionsInvalid},
		{"a range that is not one", GrantInput{SubjectID: dana.ID.String(),
			Permissions: json.RawMessage(createProjects), TemporaryRange: "soon"}, model.ErrTemporaryRangeInvalid},
		{"nobody", GrantInput{SubjectID: uuid.New().String(),
			Permissions: json.RawMessage(createProjects)}, ErrUserNotFound},
		{"an id that is not one", GrantInput{SubjectID: "dana",
			Permissions: json.RawMessage(createProjects)}, ErrUserNotFound},
		{"a group that is not there", GrantInput{SubjectType: "group", SubjectID: uuid.New().String(),
			Permissions: json.RawMessage(createProjects)}, ErrGroupNotFound},
		{"a group id that is not one", GrantInput{SubjectType: "group", SubjectID: "platform",
			Permissions: json.RawMessage(createProjects)}, ErrGroupNotFound},
		{"an identity", GrantInput{SubjectType: "identity", SubjectID: uuid.New().String(),
			Permissions: json.RawMessage(createProjects)}, ErrFieldNotSupported},
	} {
		if _, err := f.users.GrantInstancePrivilege(ctx, f.admin, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	// Nothing was written by any of that.
	if list, _, err := unpage(f.users.InstancePrivileges(ctx, PrivilegeQuery{}, httpx.Page{Limit: 10})); err != nil || len(list) != 0 {
		t.Fatalf("listing %+v %v", list, err)
	}
	// A listing asked about groups, none of which holds one, is empty, and one
	// asked about something that is not a holder at all is refused.
	if list, _, err := unpage(f.users.InstancePrivileges(ctx, PrivilegeQuery{Type: "group"}, httpx.Page{Limit: 10})); err != nil || len(list) != 0 {
		t.Fatalf("groups %+v %v", list, err)
	}
	if _, _, err := unpage(f.users.InstancePrivileges(ctx, PrivilegeQuery{Type: "identity"}, httpx.Page{Limit: 10})); !errors.Is(err, ErrFieldNotSupported) {
		t.Fatalf("identities: %v", err)
	}
}

// Deleting a person takes what they were granted. A disabled one keeps the
// grant, because enabling puts them back exactly as they were.
func TestInstancePrivilegesFollowTheAccount(t *testing.T) {
	f := newTestUsers(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)
	disabled := "disabled"

	if _, err := f.users.GrantInstancePrivilege(ctx, f.admin, GrantInput{
		SubjectID: dana.ID.String(), Permissions: json.RawMessage(createProjects),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.users.Patch(ctx, f.admin, dana.ID, PatchInput{Status: &disabled}); err != nil {
		t.Fatal(err)
	}
	// They cannot sign in, so the grant does nothing, and it is still theirs.
	if _, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin); !errors.Is(err, ErrAccountDisabled) {
		t.Fatalf("login: %v", err)
	}
	if list, _, err := unpage(f.users.InstancePrivileges(ctx, PrivilegeQuery{}, httpx.Page{Limit: 10})); err != nil || len(list) != 1 {
		t.Fatalf("while disabled %+v %v", list, err)
	}

	if err := f.users.Delete(ctx, f.admin, dana.ID, "dana@example.com"); err != nil {
		t.Fatal(err)
	}
	if list, _, err := unpage(f.users.InstancePrivileges(ctx, PrivilegeQuery{}, httpx.Page{Limit: 10})); err != nil || len(list) != 0 {
		t.Fatalf("after the delete %+v %v", list, err)
	}
	if ok, err := f.users.CanCreateProjects(ctx, principal(dana.ID)); err != nil || ok {
		t.Fatalf("a deleted person: %v %v", ok, err)
	}
	// And nothing can be granted to them again: the row is kept for the
	// history that points at it, not to be given access.
	if _, err := f.users.GrantInstancePrivilege(ctx, f.admin, GrantInput{
		SubjectID: dana.ID.String(), Permissions: json.RawMessage(createProjects),
	}); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("granting to a deleted person: %v", err)
	}
}

// Granting to an administrator is allowed and changes nothing until they stop
// being one.
func TestGrantToAnAdministrator(t *testing.T) {
	f := newTestUsers(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)
	admin := string(authz.InstanceAdmin)
	member := string(authz.InstanceMember)

	if _, err := f.users.Patch(ctx, f.admin, dana.ID, PatchInput{InstanceRole: &admin}); err != nil {
		t.Fatal(err)
	}
	granted, err := f.users.GrantInstancePrivilege(ctx, f.admin, GrantInput{
		SubjectID: dana.ID.String(), Permissions: json.RawMessage(createProjects),
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := f.users.CanCreateProjects(ctx, principal(dana.ID)); err != nil || !ok {
		t.Fatalf("an administrator: %v %v", ok, err)
	}
	// Demoted, they keep what the grant gives them and nothing else.
	if _, err := f.users.Patch(ctx, f.admin, dana.ID, PatchInput{InstanceRole: &member}); err != nil {
		t.Fatal(err)
	}
	if ok, err := f.users.CanCreateProjects(ctx, principal(dana.ID)); err != nil || !ok {
		t.Fatalf("after the demotion: %v %v", ok, err)
	}
	if err := f.users.RevokeInstancePrivilege(ctx, f.admin, granted.ID); err != nil {
		t.Fatal(err)
	}
	if ok, err := f.users.CanCreateProjects(ctx, principal(dana.ID)); err != nil || ok {
		t.Fatalf("with neither: %v %v", ok, err)
	}
}

// unpage takes a listing apart into the rows, the cursor and the error, which
// is the shape these tests were written against.
func unpage[T any](l httpx.Listing[T], err error) ([]T, string, error) { return l.Rows, l.Next, err }

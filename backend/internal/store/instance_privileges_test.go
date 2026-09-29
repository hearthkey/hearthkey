package store

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
)

// createProjects is the one document an instance privilege carries today.
var createProjects = []byte(`[{"subject": "project", "action": ["create"]}]`)

// sameJSON reports whether two documents say the same thing.
func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatalf("%s: %v", a, err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatalf("%s: %v", b, err)
	}
	return reflect.DeepEqual(x, y)
}

func TestInstancePrivileges(t *testing.T) {
	st := New(testdb.Open(t))
	ctx := context.Background()

	admin, err := st.CreateFirstUser(ctx, "admin@example.com", "$hash", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", admin.ID)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	granted, err := st.CreateInstancePrivilege(ctx, NewInstancePrivilege{
		Holder: userSubject(dana.ID), Permissions: createProjects, CreatedBy: admin.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if granted.ID == uuid.Nil || granted.UserID == nil || *granted.UserID != dana.ID ||
		granted.IsTemporary || granted.TemporaryMode != nil || granted.CreatedAt.IsZero() {
		t.Fatalf("granted %+v", granted)
	}
	if string(granted.Permissions) == "" || granted.CreatedBy == nil || *granted.CreatedBy != admin.ID {
		t.Fatalf("granted %+v", granted)
	}

	// A grant that does not expire is in force whenever it is asked about.
	role, docs, err := st.InstanceStanding(ctx, dana.ID, now)
	if err != nil || role != "member" || len(docs) != 1 {
		t.Fatalf("standing %q %d %v", role, len(docs), err)
	}
	// jsonb normalises what it was given — the keys come back sorted — so the
	// document is compared as JSON rather than as bytes; internal/authz reads
	// it and writes it back in the API's shape.
	if !sameJSON(t, docs[0], createProjects) {
		t.Fatalf("document %s", docs[0])
	}
	// Someone with no grant at all still has their role, and someone who is
	// not there at all is neither an error nor a role.
	if role, docs, err := st.InstanceStanding(ctx, admin.ID, now); err != nil || role != "admin" || len(docs) != 0 {
		t.Fatalf("administrator %q %d %v", role, len(docs), err)
	}
	if role, docs, err := st.InstanceStanding(ctx, uuid.New(), now); err != nil || role != "" || len(docs) != 0 {
		t.Fatalf("stranger %q %d %v", role, len(docs), err)
	}

	// A temporary grant is in force inside its window and not outside it, and
	// the comparison is the moment the caller passed, not the database's.
	window := model.TemporaryWindow{Mode: "relative", Range: "1m", Start: now, End: now.Add(time.Minute)}
	temporary, err := st.CreateInstancePrivilege(ctx, NewInstancePrivilege{
		Holder: userSubject(dana.ID), Permissions: createProjects, Temporary: &window, CreatedBy: admin.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !temporary.IsTemporary || temporary.TemporaryRange == nil || *temporary.TemporaryRange != "1m" ||
		temporary.TemporaryAccessEndTime == nil {
		t.Fatalf("temporary %+v", temporary)
	}
	for _, tc := range []struct {
		name string
		at   time.Time
		docs int
	}{
		{"inside the window", now.Add(30 * time.Second), 2},
		{"before it starts", now.Add(-time.Second), 1},
		{"the instant it ends", now.Add(time.Minute), 1},
		{"a minute later", now.Add(61 * time.Second), 1},
	} {
		_, docs, err := st.InstanceStanding(ctx, dana.ID, tc.at)
		if err != nil || len(docs) != tc.docs {
			t.Errorf("%s: %d documents %v, want %d", tc.name, len(docs), err, tc.docs)
		}
	}

	// The bulk lookup a listing does answers the same thing for a page of
	// people in one query.
	live, err := st.LiveInstancePermissions(ctx, []uuid.UUID{admin.ID, dana.ID}, now.Add(30*time.Second))
	if err != nil || len(live) != 1 || len(live[dana.ID]) != 2 {
		t.Fatalf("live %+v %v", live, err)
	}
	if live, err := st.LiveInstancePermissions(ctx, []uuid.UUID{dana.ID}, now.Add(2*time.Minute)); err != nil || len(live[dana.ID]) != 1 {
		t.Fatalf("after the window %+v %v", live, err)
	}
	if live, err := st.LiveInstancePermissions(ctx, nil, now); err != nil || len(live) != 0 {
		t.Fatalf("nobody %+v %v", live, err)
	}

	// The listing shows expired grants too, oldest first, and pages.
	all, _, err := rowsOf(st.ListInstancePrivileges(ctx, InstancePrivilegeFilter{UsersOnly: true}, PageQuery{Limit: 10}))
	if err != nil || len(all) != 2 || all[0].ID != granted.ID || all[1].ID != temporary.ID {
		t.Fatalf("listing %+v %v", all, err)
	}
	page, _, err := rowsOf(st.ListInstancePrivileges(ctx, InstancePrivilegeFilter{}, PageQuery{After: InstancePrivilegeCursorKey(all[0]), Limit: 10}))
	if err != nil || len(page) != 1 || page[0].ID != temporary.ID {
		t.Fatalf("second page %+v %v", page, err)
	}
	// A cursor nobody issued resumes at the start rather than failing.
	if page, _, err := rowsOf(st.ListInstancePrivileges(ctx, InstancePrivilegeFilter{}, PageQuery{After: "nonsense", Limit: 10})); err != nil || len(page) != 2 {
		t.Fatalf("made-up cursor %+v %v", page, err)
	}
	if page, _, err := rowsOf(st.ListInstancePrivileges(ctx, InstancePrivilegeFilter{HolderID: admin.ID}, PageQuery{Limit: 10})); err != nil || len(page) != 0 {
		t.Fatalf("another holder %+v %v", page, err)
	}
	if page, _, err := rowsOf(st.ListInstancePrivileges(ctx, InstancePrivilegeFilter{HolderID: dana.ID}, PageQuery{Limit: 1})); err != nil || len(page) != 1 {
		t.Fatalf("limit %+v %v", page, err)
	}

	// Revoking one hands back what it removed, and cannot be repeated.
	gone, err := st.DeleteInstancePrivilege(ctx, temporary.ID)
	if err != nil || gone.ID != temporary.ID || gone.UserID == nil || *gone.UserID != dana.ID {
		t.Fatalf("delete %+v %v", gone, err)
	}
	if _, err := st.DeleteInstancePrivilege(ctx, temporary.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete again: %v", err)
	}
	if _, docs, err := st.InstanceStanding(ctx, dana.ID, now); err != nil || len(docs) != 1 {
		t.Fatalf("after revoking %d %v", len(docs), err)
	}

	// Deleting the person takes their grants with them. The row stays, so the
	// cascade never fires and the delete does it by hand.
	if err := st.AnonymiseUser(ctx, dana.ID, "deleted-"+dana.ID.String()+"@users.invalid", now); err != nil {
		t.Fatal(err)
	}
	if page, _, err := rowsOf(st.ListInstancePrivileges(ctx, InstancePrivilegeFilter{}, PageQuery{Limit: 10})); err != nil || len(page) != 0 {
		t.Fatalf("grants of a deleted person %+v %v", page, err)
	}
	if role, docs, err := st.InstanceStanding(ctx, dana.ID, now); err != nil || role != "" || len(docs) != 0 {
		t.Fatalf("standing of a deleted person %q %d %v", role, len(docs), err)
	}
}

// The people a listing points at are named in one query.
func TestGetUsersByID(t *testing.T) {
	st := New(testdb.Open(t))
	ctx := context.Background()

	admin, err := st.CreateFirstUser(ctx, "admin@example.com", "$hash", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	list, err := st.GetUsersByID(ctx, []uuid.UUID{dana.ID, uuid.New(), admin.ID})
	if err != nil || len(list) != 2 || list[0].ID != admin.ID || list[1].ID != dana.ID {
		t.Fatalf("by id %+v %v", list, err)
	}
	if list, err := st.GetUsersByID(ctx, nil); err != nil || len(list) != 0 {
		t.Fatalf("nobody %+v %v", list, err)
	}
}

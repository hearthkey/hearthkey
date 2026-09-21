package store

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
)

// A privilege is written against a membership, carries its document whole,
// and is listed however its window stands: an expired one is a row like any
// other, because expiry is a filter in the query that resolves access.
func TestAdditionalPrivilegeCRUD(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab", "dev")
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	m, err := st.CreateProjectMembership(ctx, p.ID, user(dana.ID), []NewRole{{Role: "no-access"}})
	if err != nil {
		t.Fatal(err)
	}

	const doc = `[{"subject": "secrets", "action": ["describeSecret", "readValue"]}]`
	granted, err := st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
		MembershipID: m.ID, Slug: "shared-tz", Permissions: []byte(doc)})
	if err != nil {
		t.Fatal(err)
	}
	if granted.Slug != "shared-tz" || granted.MembershipID != m.ID || granted.IsTemporary ||
		granted.TemporaryAccessEndTime != nil {
		t.Fatalf("granted %+v", granted)
	}
	// The document comes back whole: jsonb keeps what was written, so the
	// rules the engine reads are the rules the route stored.
	var wrote, read []map[string]any
	if err := json.Unmarshal([]byte(doc), &wrote); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(granted.Permissions, &read); err != nil {
		t.Fatalf("stored document: %v", err)
	}
	if !reflect.DeepEqual(wrote, read) {
		t.Fatalf("document round trip: %s", granted.Permissions)
	}
	// One slug per membership.
	if _, err := st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
		MembershipID: m.ID, Slug: "shared-tz", Permissions: []byte(`[]`)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate slug: %v", err)
	}
	// A membership that is not there takes nothing with it.
	if _, err := st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
		MembershipID: uuid.New(), Slug: "orphan", Permissions: []byte(`[]`)}); err == nil {
		t.Fatal("a privilege was written against no membership")
	}

	now := time.Now().Truncate(time.Millisecond)
	window := &TemporaryWindow{Mode: "relative", Range: "1h", Start: now.Add(-2 * time.Hour), End: now.Add(-time.Hour)}
	lapsed, err := st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
		MembershipID: m.ID, Slug: "lapsed", Permissions: []byte(`[]`), Temporary: window})
	if err != nil {
		t.Fatal(err)
	}
	if !lapsed.IsTemporary || lapsed.TemporaryRange == nil || *lapsed.TemporaryRange != "1h" ||
		lapsed.TemporaryAccessEndTime == nil || !lapsed.TemporaryAccessEndTime.Equal(window.End) {
		t.Fatalf("temporary %+v", lapsed)
	}

	// The listing shows both, expired included, oldest first.
	list, err := st.ListAdditionalPrivileges(ctx, m.ID)
	if err != nil || len(list) != 2 || list[0].Slug != "shared-tz" || list[1].Slug != "lapsed" {
		t.Fatalf("list: %+v %v", list, err)
	}

	// Removing the membership removes what it carried.
	if _, err := st.DeleteProjectMembership(ctx, p.ID, m.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := st.ListAdditionalPrivileges(ctx, m.ID); err != nil || len(list) != 0 {
		t.Fatalf("after the membership went: %+v %v", list, err)
	}
}

package store

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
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
	m, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana.ID), []NewRole{{Role: "no-access"}})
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
	window := &model.TemporaryWindow{Mode: "relative", Range: "1h", Start: now.Add(-2 * time.Hour), End: now.Add(-time.Hour)}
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
	list, _, err := rowsOf(st.ListAdditionalPrivileges(ctx, m.ID, PageQuery{Limit: 100}))
	if err != nil || len(list) != 2 || list[0].Slug != "shared-tz" || list[1].Slug != "lapsed" {
		t.Fatalf("list: %+v %v", list, err)
	}

	// Removing the membership removes what it carried.
	if _, err := st.DeleteProjectMembership(ctx, p.ID, m.ID); err != nil {
		t.Fatal(err)
	}
	if list, _, err := rowsOf(st.ListAdditionalPrivileges(ctx, m.ID, PageQuery{Limit: 100})); err != nil || len(list) != 0 {
		t.Fatalf("after the membership went: %+v %v", list, err)
	}
}

// Resolution reads a membership's privileges beside its roles, in the one
// query, and judges a temporary one against the moment it is handed: an
// expired privilege is simply not returned, and the row it did not return is
// still there.
func TestProjectStandingCarriesLivePrivileges(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab", "prod")
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	m, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana.ID), []NewRole{{Role: "no-access"}})
	if err != nil {
		t.Fatal(err)
	}

	const jellyfin = `[{"subject":"secrets","action":["describeSecret","readValue"],` +
		`"conditions":{"secretPath":{"$glob":"/jellyfin/**"}}}]`
	const shared = `[{"subject":"secrets","action":["describeSecret","readValue"],` +
		`"conditions":{"secretPath":{"$glob":"/shared/**"}}}]`
	now := time.Now()
	for _, g := range []struct {
		slug, doc string
		window    *model.TemporaryWindow
	}{
		{"jellyfin", jellyfin, nil},
		{"shared", shared, &model.TemporaryWindow{Mode: model.TemporaryModeRelative, Range: "4h",
			Start: now.Add(-time.Hour), End: now.Add(3 * time.Hour)}},
		{"lapsed", `[{"subject":"secrets","action":["delete"]}]`, &model.TemporaryWindow{
			Mode: model.TemporaryModeRelative, Range: "1h", Start: now.Add(-2 * time.Hour), End: now.Add(-time.Hour)}},
	} {
		if _, err := st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
			MembershipID: m.ID, Slug: g.slug, Permissions: []byte(g.doc), Temporary: g.window}); err != nil {
			t.Fatalf("%s: %v", g.slug, err)
		}
	}

	standing, err := st.ProjectStanding(ctx, p.ID, user(dana.ID), now)
	if err != nil || !standing.Member || !slices.Equal(standing.Roles, []authz.RoleSlug{"no-access"}) {
		t.Fatalf("standing: %+v %v", standing, err)
	}
	docs := standing.Privileges
	// The two in force, whole; the lapsed one grants nothing.
	if len(docs) != 2 {
		t.Fatalf("documents: %d %+v", len(docs), docs)
	}
	got := make([]string, 0, len(docs))
	for _, d := range docs {
		got = append(got, documentText(d.Permissions))
		if d.Slug == "" {
			t.Errorf("a privilege resolved without its slug: %+v", d)
		}
		if strings.Contains(documentText(d.Permissions), "delete") {
			t.Errorf("an expired privilege resolved: %+v", d.Permissions)
		}
	}
	slices.Sort(got)
	for i, want := range []string{"jellyfin", "shared"} {
		if !strings.Contains(got[i], want) {
			t.Errorf("document %d: %s", i, got[i])
		}
	}
	// It is judged against the moment passed in, never the database's clock:
	// an hour and a half ago the lapsed one was in force and the shared one
	// had not started yet.
	earlier, err := st.ProjectStanding(ctx, p.ID, user(dana.ID), now.Add(-90*time.Minute))
	then := earlier.Privileges
	if err != nil || len(then) != 2 {
		t.Fatalf("earlier: %d %v", len(then), err)
	}
	if !slices.ContainsFunc(then, func(d authz.Grant) bool { return strings.Contains(documentText(d.Permissions), "delete") }) {
		t.Errorf("the window that was open then did not resolve: %+v", then)
	}
	// Once every window has closed the permanent one is all that is left.
	if later, err := st.ProjectStanding(ctx, p.ID, user(dana.ID), now.Add(4*time.Hour)); err != nil || len(later.Privileges) != 1 {
		t.Fatalf("later: %d %v", len(later.Privileges), err)
	}
	// And the row it stopped returning is still stored, for the listing.
	if list, _, err := rowsOf(st.ListAdditionalPrivileges(ctx, m.ID, PageQuery{Limit: 100})); err != nil || len(list) != 3 {
		t.Fatalf("stored: %d %v", len(list), err)
	}
	// A stranger's standing carries nothing at all: the privileges are read
	// through the membership, so no membership is no document.
	if stranger, err := st.ProjectStanding(ctx, p.ID, user(by), now); err != nil || stranger.Member || len(stranger.Privileges) != 0 {
		t.Fatalf("a stranger: %v %d %v", stranger.Member, len(stranger.Privileges), err)
	}
}

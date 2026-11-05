package store

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// The confinement rule itself, every combination of owner and place.
func TestConfine(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	for _, tc := range []struct {
		owner, place *uuid.UUID
		instance     bool
		want         model.Placement
	}{
		{nil, nil, true, model.PlacementInside},
		{nil, nil, false, model.PlacementInside},
		{nil, &a, false, model.PlacementExternal},
		{&a, nil, true, model.PlacementOutOfScope},
		{&a, nil, false, model.PlacementOutOfScope},
		{&a, &a, false, model.PlacementInside},
		{&a, &b, false, model.PlacementOutOfScope},
	} {
		if got := model.Confine(tc.owner, tc.place, tc.instance); got != tc.want {
			t.Errorf("Confine(%v, %v, %v) = %v, want %v", tc.owner, tc.place, tc.instance, got, tc.want)
		}
	}
}

// confinementWorld is a small instance with two organizations — one that takes
// external members and one that does not — a project and a principal of each
// kind at every level, which the property test writes at random.
type confinementWorld struct {
	st       *Store
	orgs     []uuid.UUID
	projects []uuid.UUID
	users    []uuid.UUID
	ids      []uuid.UUID
	groups   []uuid.UUID
}

func newConfinementWorld(t *testing.T) *confinementWorld {
	t.Helper()
	st, by := projectsFixture(t)
	ctx := context.Background()
	w := &confinementWorld{st: st, users: []uuid.UUID{by}}
	open := newOrganization(t, st, by, "open")
	closed := newOrganization(t, st, by, "closed")
	off := false
	if _, err := st.UpdateOrganizationPolicy(ctx, closed.ID, PolicyUpdate{AllowExternalMembers: &off}); err != nil {
		t.Fatal(err)
	}
	w.orgs = []uuid.UUID{open.ID, closed.ID}
	owners := []*uuid.UUID{nil, &open.ID, &closed.ID}
	for i, owner := range owners {
		p, _ := newProject(t, st, by, fmt.Sprintf("p%d", i))
		if owner != nil {
			if _, err := st.SetProjectOrganization(ctx, p.ID, owner); err != nil {
				t.Fatal(err)
			}
		}
		w.projects = append(w.projects, p.ID)
		for j := range 2 {
			email := fmt.Sprintf("u%d-%d@example.com", i, j)
			var u model.User
			var err error
			if owner == nil {
				u, err = st.CreateInvitedUser(ctx, email, "member", by)
			} else {
				u, err = st.CreateOwnedUser(ctx, email, *owner, "member", by)
			}
			if err != nil {
				t.Fatal(err)
			}
			w.users = append(w.users, u.ID)
			i, err := st.CreateIdentity(ctx, fmt.Sprintf("bot-%d-%d", i, j), "$h", &by, owner)
			if err != nil {
				t.Fatal(err)
			}
			w.ids = append(w.ids, i.ID)
		}
		g, err := st.CreateGroup(ctx, NewGroup{Name: fmt.Sprintf("g%d", i), Slug: fmt.Sprintf("g%d", i), OrganizationID: owner})
		if err != nil {
			t.Fatal(err)
		}
		w.groups = append(w.groups, g.ID)
	}
	return w
}

func (w *confinementWorld) principal(r *rand.Rand) model.Subject {
	switch r.IntN(3) {
	case 0:
		return model.PrincipalSubject(user(w.users[r.IntN(len(w.users))]))
	case 1:
		return model.PrincipalSubject(identity(w.ids[r.IntN(len(w.ids))]))
	}
	return model.GroupSubject(w.groups[r.IntN(len(w.groups))])
}

func (w *confinementWorld) member(r *rand.Rand) model.Principal {
	if r.IntN(2) == 0 {
		return user(w.users[r.IntN(len(w.users))])
	}
	return identity(w.ids[r.IntN(len(w.ids))])
}

func (w *confinementWorld) target(r *rand.Rand) *uuid.UUID {
	if n := r.IntN(len(w.orgs) + 1); n < len(w.orgs) {
		return &w.orgs[n]
	}
	return nil
}

// write performs one random write and answers what it did and its error. A
// refusal is an answer like any other; the property is about the database
// afterwards, not about which writes succeed.
func (w *confinementWorld) write(ctx context.Context, r *rand.Rand) (string, error) {
	st := w.st
	switch r.IntN(10) {
	case 0, 1:
		p, s := w.projects[r.IntN(len(w.projects))], w.principal(r)
		_, err := st.CreateProjectMembership(ctx, p, s, []NewRole{{Role: "viewer"}})
		return fmt.Sprintf("project membership %s %s", p, s.ID), err
	case 2:
		o, s := w.orgs[r.IntN(len(w.orgs))], w.principal(r)
		_, err := st.GrantOrganizationRole(ctx, o, s, "member")
		return fmt.Sprintf("organization role %s %s", o, s.ID), err
	case 3, 4:
		g, p := w.groups[r.IntN(len(w.groups))], w.member(r)
		_, err := st.AddGroupMember(ctx, g, p)
		return fmt.Sprintf("group member %s %s", g, p.ID), err
	case 5:
		if r.IntN(2) == 0 {
			u := w.users[r.IntN(len(w.users))]
			return "instance role " + u.String(), st.SetInstanceRole(ctx, u, "member")
		}
		g := w.groups[r.IntN(len(w.groups))]
		return "group instance role " + g.String(), st.SetGroupInstanceRole(ctx, g, "member")
	case 6:
		holder := model.GroupSubject(w.groups[r.IntN(len(w.groups))])
		if r.IntN(2) == 0 {
			holder = model.PrincipalSubject(user(w.users[r.IntN(len(w.users))]))
		}
		_, err := st.CreateInstancePrivilege(ctx, NewInstancePrivilege{
			Holder: holder, Permissions: []byte(`[{"subject":"project","action":["create"]}]`), CreatedBy: w.users[0],
		})
		return "instance privilege " + holder.ID.String(), err
	case 7:
		s, to := w.principal(r), w.target(r)
		err := st.TransferPrincipal(ctx, Transfer{Subject: s, To: to, MemberRole: "member", InstanceRole: "member", AdminRole: "admin"})
		return fmt.Sprintf("transfer %s to %v", s.ID, to), err
	case 8:
		p, to := w.projects[r.IntN(len(w.projects))], w.target(r)
		_, err := st.SetProjectOrganization(ctx, p, to)
		return fmt.Sprintf("move %s to %v", p, to), err
	default:
		o := w.orgs[r.IntN(len(w.orgs))]
		allow := r.IntN(2) == 0
		_, err := st.UpdateOrganizationPolicy(ctx, o, PolicyUpdate{AllowExternalMembers: &allow})
		return fmt.Sprintf("external members %s %v", o, allow), err
	}
}

// expectedRefusal reports whether err is one of the answers a random write may
// get: a refusal of confinement, a duplicate, or a transfer to where it is.
func expectedRefusal(err error) bool {
	return err == nil || errors.Is(err, model.ErrPrincipalOutOfScope) || errors.Is(err, model.ErrExternalMembersNotAllowed) ||
		errors.Is(err, model.ErrPrincipalHasOutsideAccess) || errors.Is(err, ErrConflict) || errors.Is(err, ErrUnchanged)
}

// Confinement holds in the database after any sequence of writes: random
// memberships at every level, organization roles, group seats, instance roles
// and privileges, transfers in every direction, project moves and policy
// changes, one after another and then many at once. The writes go through the
// store, which is where the rule is asked, and the invariant is checked by one
// SQL statement that knows nothing of how the writes were made.
func TestConfinementHoldsAfterRandomWrites(t *testing.T) {
	t.Parallel()
	w := newConfinementWorld(t)
	ctx := context.Background()
	r := rand.New(rand.NewPCG(20261002, 22)) //nolint:gosec // a fixed seed, so a failure can be replayed

	refused := 0
	for i := range 600 {
		what, err := w.write(ctx, r)
		if !expectedRefusal(err) {
			t.Fatalf("write %d (%s): %v", i, what, err)
		}
		if err != nil {
			refused++
		}
		n, err := w.st.ConfinementViolations(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("after write %d (%s): %d rows break confinement", i, what, n)
		}
	}
	if refused == 0 {
		t.Fatal("no write was refused: the test is not exercising confinement")
	}

	// The same writes eight at a time. Each one locks the principal's row and
	// the place's owner, so a transfer or a move beside it waits rather than
	// slipping a violation between its check and its write. A deadlock the
	// database breaks is an error like a refusal; a violation is not.
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(seed uint64) {
			defer wg.Done()
			r := rand.New(rand.NewPCG(seed, 7)) //nolint:gosec // a fixed seed, so a failure can be replayed
			for range 60 {
				_, _ = w.write(ctx, r)
			}
		}(uint64(g))
	}
	wg.Wait()
	if n, err := w.st.ConfinementViolations(ctx); err != nil || n != 0 {
		t.Fatalf("after concurrent writes: %d rows break confinement (%v)", n, err)
	}
}

// Each kind of write that would break confinement is refused with the code
// that says why, and an organization that keeps external members out refuses
// an instance-level principal without removing anyone it already has.
func TestConfinementRefusals(t *testing.T) {
	t.Parallel()
	w := newConfinementWorld(t)
	st := w.st
	ctx := context.Background()
	instanceUser, openUser := w.users[1], w.users[3]
	instanceGroup, openGroup, closedGroup := w.groups[0], w.groups[1], w.groups[2]
	instanceProject, openProject, closedProject := w.projects[0], w.projects[1], w.projects[2]
	open, closed := w.orgs[0], w.orgs[1]

	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"owned user on an instance-level project", func() error {
			_, err := st.CreateProjectMembership(ctx, instanceProject, userSubject(openUser), []NewRole{{Role: "viewer"}})
			return err
		}(), model.ErrPrincipalOutOfScope},
		{"owned user on another organization's project", func() error {
			_, err := st.CreateProjectMembership(ctx, closedProject, userSubject(openUser), []NewRole{{Role: "viewer"}})
			return err
		}(), model.ErrPrincipalOutOfScope},
		{"owned user in another organization", func() error {
			_, err := st.GrantOrganizationRole(ctx, closed, userSubject(openUser), "member")
			return err
		}(), model.ErrPrincipalOutOfScope},
		{"owned user in an instance-level group", func() error {
			_, err := st.AddGroupMember(ctx, instanceGroup, user(openUser))
			return err
		}(), model.ErrPrincipalOutOfScope},
		{"owned user given an instance role", st.SetInstanceRole(ctx, openUser, "member"), model.ErrPrincipalOutOfScope},
		{"owned group given an instance role", st.SetGroupInstanceRole(ctx, openGroup, "member"), model.ErrPrincipalOutOfScope},
		{"owned user given an instance privilege", func() error {
			_, err := st.CreateInstancePrivilege(ctx, NewInstancePrivilege{
				Holder: userSubject(openUser), Permissions: []byte(`[{"subject":"project","action":["create"]}]`), CreatedBy: w.users[0],
			})
			return err
		}(), model.ErrPrincipalOutOfScope},
		{"instance-level user where external members are kept out", func() error {
			_, err := st.CreateProjectMembership(ctx, closedProject, userSubject(instanceUser), []NewRole{{Role: "viewer"}})
			return err
		}(), model.ErrExternalMembersNotAllowed},
		{"instance-level user in a group that keeps them out", func() error {
			_, err := st.AddGroupMember(ctx, closedGroup, user(instanceUser))
			return err
		}(), model.ErrExternalMembersNotAllowed},
	} {
		if !errors.Is(tc.err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, tc.err, tc.want)
		}
	}

	// Allowed: the organization's own, and an external member where they are
	// let in.
	if _, err := st.CreateProjectMembership(ctx, openProject, userSubject(openUser), []NewRole{{Role: "viewer"}}); err != nil {
		t.Fatalf("own project: %v", err)
	}
	if _, err := st.CreateProjectMembership(ctx, openProject, userSubject(instanceUser), []NewRole{{Role: "viewer"}}); err != nil {
		t.Fatalf("external member: %v", err)
	}
	if got, err := st.Placement(ctx, ProjectPlace(openProject), userSubject(instanceUser)); err != nil || got != model.PlacementExternal {
		t.Fatalf("placement of an external member: %v %v", got, err)
	}
	// Turning external members off removes nobody.
	off := false
	if _, err := st.UpdateOrganizationPolicy(ctx, open, PolicyUpdate{AllowExternalMembers: &off}); err != nil {
		t.Fatal(err)
	}
	// The two are Dana's and the instance administrator's, who made it.
	if n, err := st.CountExternalMemberships(ctx, open); err != nil || n != 2 {
		t.Fatalf("external memberships after turning them off: %d %v", n, err)
	}
	// A project moving out while the organization's own are members strands
	// them, so it is refused with the counts; with only externals left it may go.
	_, err := st.SetProjectOrganization(ctx, openProject, nil)
	if !errors.Is(err, model.ErrPrincipalOutOfScope) {
		t.Fatalf("move out with owned members: %v", err)
	}
	if n, err := st.CountOwnedMembers(ctx, openProject); err != nil || n != (OwnedMembers{Users: 1}) {
		t.Fatalf("owned members: %+v %v", n, err)
	}
}

// A transfer in is refused while the principal reaches anything outside the
// organization and replaces a person's instance membership with one of the
// organization; a transfer out keeps what it has there as an external member's
// and gives a person the instance role; one organization to another is two.
func TestTransferPrincipal(t *testing.T) {
	t.Parallel()
	w := newConfinementWorld(t)
	st := w.st
	ctx := context.Background()
	admin, dana := w.users[0], w.users[1]
	open, closed := w.orgs[0], w.orgs[1]
	tr := func(s model.Subject, to *uuid.UUID) error {
		return st.TransferPrincipal(ctx, Transfer{Subject: s, To: to, MemberRole: "member", InstanceRole: "member", AdminRole: "admin"})
	}
	// The instance administrator stays instance-level.
	err := tr(userSubject(admin), &open)
	if !errors.Is(err, model.ErrPrincipalHasOutsideAccess) {
		t.Fatalf("admin in: %v", err)
	}
	// Dana is in an instance-level project and group: both in the way.
	if _, err := st.CreateProjectMembership(ctx, w.projects[0], userSubject(dana), []NewRole{{Role: "viewer"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddGroupMember(ctx, w.groups[0], user(dana)); err != nil {
		t.Fatal(err)
	}
	err = tr(userSubject(dana), &open)
	if !errors.Is(err, model.ErrPrincipalHasOutsideAccess) {
		t.Fatalf("in with outside access: %v", err)
	}
	if p := paramsOf(err); p["memberships"] != 1 || p["groups"] != 1 || p["privileges"] != 0 || p["instanceAdmin"] != false {
		t.Fatalf("outside access params: %v", p)
	}
	if _, err := st.DeleteGroupMember(ctx, w.groups[0], groupMemberID(t, st, w.groups[0], dana)); err != nil {
		t.Fatal(err)
	}
	m, err := st.FindProjectMembership(ctx, w.projects[0], user(dana))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DeleteProjectMembership(ctx, w.projects[0], m.ID); err != nil {
		t.Fatal(err)
	}
	// An external membership of the organization itself stays put.
	if _, err := st.CreateProjectMembership(ctx, w.projects[1], userSubject(dana), []NewRole{{Role: "viewer"}}); err != nil {
		t.Fatal(err)
	}
	if err := tr(userSubject(dana), &open); err != nil {
		t.Fatalf("in: %v", err)
	}
	u, err := st.GetUser(ctx, dana)
	if err != nil || u.OrganizationID == nil || *u.OrganizationID != open {
		t.Fatalf("owner after in: %+v %v", u, err)
	}
	if role, err := st.OwnInstanceRole(ctx, dana, time.Now()); err != nil || role != "" {
		t.Fatalf("instance role after in: %q %v", role, err)
	}
	if _, err := st.FindOrganizationMembership(ctx, open, user(dana)); err != nil {
		t.Fatalf("home membership after in: %v", err)
	}
	if err := tr(userSubject(dana), &open); !errors.Is(err, ErrUnchanged) {
		t.Fatalf("same scope: %v", err)
	}
	if err := tr(userSubject(dana), &closed); !errors.Is(err, model.ErrPrincipalOutOfScope) {
		t.Fatalf("organization to organization: %v", err)
	}

	// Out, while the organization keeps external members out: refused, naming it.
	off := false
	if _, err := st.UpdateOrganizationPolicy(ctx, open, PolicyUpdate{AllowExternalMembers: &off}); err != nil {
		t.Fatal(err)
	}
	if err := tr(userSubject(dana), nil); !errors.Is(err, model.ErrExternalMembersNotAllowed) || paramsOf(err)["organizationSlug"] != "open" {
		t.Fatalf("out while externals are kept out: %v", err)
	}
	on := true
	if _, err := st.UpdateOrganizationPolicy(ctx, open, PolicyUpdate{AllowExternalMembers: &on}); err != nil {
		t.Fatal(err)
	}
	if err := tr(userSubject(dana), nil); err != nil {
		t.Fatalf("out: %v", err)
	}
	if role, err := st.OwnInstanceRole(ctx, dana, time.Now()); err != nil || role != "member" {
		t.Fatalf("instance role after out: %q %v", role, err)
	}
	if _, err := st.FindProjectMembership(ctx, w.projects[1], user(dana)); err != nil {
		t.Fatalf("membership kept as an external member's: %v", err)
	}

	// A group holding the organization's own people cannot leave it.
	openGroup, openUser := w.groups[1], w.users[3]
	if _, err := st.AddGroupMember(ctx, openGroup, user(openUser)); err != nil {
		t.Fatal(err)
	}
	if err := tr(model.GroupSubject(openGroup), nil); !errors.Is(err, model.ErrPrincipalOutOfScope) || paramsOf(err)["members"] != 1 {
		t.Fatalf("group out with owned members: %v", err)
	}
	if n, err := st.ConfinementViolations(ctx); err != nil || n != 0 {
		t.Fatalf("violations: %d %v", n, err)
	}
}

// paramsOf is the params of a coded refusal, nil for anything else.
func paramsOf(err error) map[string]any {
	var coded *apierr.Error
	if errors.As(err, &coded) {
		return coded.Params
	}
	return nil
}

func groupMemberID(t *testing.T, st *Store, group, userID uuid.UUID) uuid.UUID {
	t.Helper()
	list, _, err := rowsOf(st.ListGroupMembers(context.Background(), group, "", PageQuery{Limit: 100}))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if m.UserID != nil && *m.UserID == userID {
			return m.ID
		}
	}
	t.Fatalf("%s is not in %s", userID, group)
	return uuid.Nil
}

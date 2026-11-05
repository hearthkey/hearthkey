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

func newOrganization(t *testing.T, st *Store, by uuid.UUID, slug string) model.Organization {
	t.Helper()
	o, err := st.CreateOrganization(context.Background(), NewOrganization{
		Name: slug, Slug: slug, CreatedBy: &by, FirstAdmin: model.PrincipalSubject(user(by)), AdminRole: "admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestOrganizationLifecycle(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()

	acme := newOrganization(t, st, by, "acme")
	if acme.RequireMFA != model.MFAOff || !acme.AllowExternalMembers || len(acme.HiddenRoles) != 0 ||
		acme.SessionIdleTimeout != nil || acme.CreatedBy == nil || *acme.CreatedBy != by || acme.DeletedAt != nil {
		t.Fatalf("defaults: %+v", acme)
	}
	if _, err := st.CreateOrganization(ctx, NewOrganization{Name: "Acme", Slug: "acme", FirstAdmin: model.PrincipalSubject(user(by)), AdminRole: "admin"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("taken slug: %v", err)
	}
	for _, ref := range []string{"acme", acme.ID.String()} {
		if got, err := st.GetOrganization(ctx, ref, false); err != nil || got.ID != acme.ID {
			t.Fatalf("get %s: %+v %v", ref, got, err)
		}
	}

	name, slug := "Acme Corp", "acme-corp"
	got, err := st.UpdateOrganization(ctx, acme.ID, OrganizationUpdate{Name: &name, Slug: &slug})
	if err != nil || got.Name != name || got.Slug != slug {
		t.Fatalf("update: %+v %v", got, err)
	}

	// The policy durations are whole seconds both ways, a set NULL puts back
	// the instance's own, and an unset field is left alone.
	eight := 8 * time.Hour
	level := model.MFAEveryone
	off := false
	hidden := []string{"viewer"}
	got, err = st.UpdateOrganizationPolicy(ctx, acme.ID, PolicyUpdate{
		RequireMFA: &level, SessionMaxLifetime: DurationSetting{Set: true, Value: &eight},
		AllowExternalMembers: &off, HiddenRoles: &hidden,
	})
	if err != nil || got.RequireMFA != model.MFAEveryone || got.SessionMaxLifetime == nil || *got.SessionMaxLifetime != eight ||
		got.AllowExternalMembers || !slices.Equal(got.HiddenRoles, hidden) || got.SessionIdleTimeout != nil {
		t.Fatalf("policy: %+v %v", got, err)
	}
	got, err = st.UpdateOrganizationPolicy(ctx, acme.ID, PolicyUpdate{SessionMaxLifetime: DurationSetting{Set: true}})
	if err != nil || got.SessionMaxLifetime != nil || got.RequireMFA != model.MFAEveryone {
		t.Fatalf("reset a duration: %+v %v", got, err)
	}
	// The constraints are the backstop for a duration past the instance's.
	long := 13 * time.Hour
	if _, err := st.UpdateOrganizationPolicy(ctx, acme.ID, PolicyUpdate{SessionIdleTimeout: DurationSetting{Set: true, Value: &long}}); err == nil {
		t.Fatal("an idle timeout past the instance's was stored")
	}
	bad := []string{"admin"}
	if _, err := st.UpdateOrganizationPolicy(ctx, acme.ID, PolicyUpdate{HiddenRoles: &bad}); err == nil {
		t.Fatal("admin was stored as hidden")
	}

	// A soft delete frees the slug; restore takes a new one when it is taken.
	if err := st.SoftDeleteOrganization(ctx, acme.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetOrganization(ctx, "acme-corp", false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted is visible: %v", err)
	}
	if n, err := st.CountOrganizations(ctx); err != nil || n != 0 {
		t.Fatalf("count after delete: %d %v", n, err)
	}
	other := newOrganization(t, st, by, "acme-corp")
	if _, err := st.RestoreOrganization(ctx, acme.ID, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("restore onto a taken slug: %v", err)
	}
	again := "acme"
	if got, err := st.RestoreOrganization(ctx, acme.ID, &again); err != nil || got.Slug != "acme" || got.DeletedAt != nil {
		t.Fatalf("restore: %+v %v", got, err)
	}

	// A purge lets go of the deleted projects the organization still owns and
	// takes its memberships; a live one is not purged.
	p, _ := newProject(t, st, by, "homelab")
	if _, err := st.SetProjectOrganization(ctx, p.ID, &other.ID); err != nil {
		t.Fatal(err)
	}
	if counts, err := st.CountOwned(ctx, []uuid.UUID{other.ID, acme.ID}); err != nil || counts[other.ID] != (model.OrganizationCounts{Projects: 1}) || !counts[acme.ID].Empty() {
		t.Fatalf("counts: %v %v", counts, err)
	}
	if _, err := st.PurgeOrganization(ctx, other.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("purging a live one: %v", err)
	}
	if err := st.SoftDeleteProject(ctx, p.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.SoftDeleteOrganization(ctx, other.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n, err := st.PurgeOrganization(ctx, other.ID); err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if owner, err := st.ProjectOrganization(ctx, p.ID); err != nil || owner != nil {
		t.Fatalf("the deleted project kept a purged owner: %v %v", owner, err)
	}
	var memberships int
	if err := st.pool.QueryRow(ctx, "SELECT count(*) FROM memberships WHERE organization_id = $1", other.ID).Scan(&memberships); err != nil || memberships != 0 {
		t.Fatalf("memberships left behind: %d %v", memberships, err)
	}
}

// An organization membership has a NULL project, like the instance's own, and
// must never be read as one: an organization admin is not an instance admin.
func TestOrganizationMembershipIsNotAnInstanceRole(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	now := time.Now()
	invited, err := st.CreateInvitedUser(ctx, "grace@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ActivateUser(ctx, invited.ID, "Grace", "Hopper", "$h", now); err != nil {
		t.Fatal(err)
	}
	acme := newOrganization(t, st, by, "acme")
	if _, err := st.GrantOrganizationRole(ctx, acme.ID, model.PrincipalSubject(user(invited.ID)), "admin"); err != nil {
		t.Fatal(err)
	}
	if role, err := st.InstanceRole(ctx, invited.ID, now); err != nil || role != "member" {
		t.Fatalf("instance role: %q %v", role, err)
	}
	if role, err := st.OwnInstanceRole(ctx, invited.ID, now); err != nil || role != "member" {
		t.Fatalf("own instance role: %q %v", role, err)
	}
	if n, err := st.CountActiveUsersWithInstanceRole(ctx, "admin", uuid.Nil, now); err != nil || n != 1 {
		t.Fatalf("instance admins: %d %v", n, err)
	}
	role, docs, err := st.InstanceStanding(ctx, invited.ID, now)
	if err != nil || role != "member" || len(docs) != 0 {
		t.Fatalf("instance standing: %q %v %v", role, docs, err)
	}
	withRole, err := st.GetUserWithRole(ctx, invited.ID, now)
	if err != nil || withRole.InstanceRole != "member" {
		t.Fatalf("user with role: %+v %v", withRole, err)
	}
	// Setting the instance role touches the instance membership and leaves
	// the organization's alone.
	if err := st.SetInstanceRole(ctx, invited.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	if standing, err := st.OrganizationStanding(ctx, acme.ID, user(invited.ID), now); err != nil || !slices.Equal(standing.Roles, []authz.RoleSlug{"admin"}) {
		t.Fatalf("organization standing after an instance change: %+v %v", standing, err)
	}
}

func TestOrganizationStandingAndPolicies(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	now := time.Now()
	acme := newOrganization(t, st, by, "acme")
	other := newOrganization(t, st, by, "other")
	invited, err := st.CreateInvitedUser(ctx, "grace@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	grace := user(invited.ID)

	// Nothing held: not in the map, no organizations listed.
	if standing, err := st.OrganizationStanding(ctx, acme.ID, grace, now); err != nil || standing.Member {
		t.Fatalf("stranger: %+v %v", standing, err)
	}
	list, err := st.ListOrganizations(ctx, OrganizationFilter{MemberOf: &grace}, PageAt("", 10))
	if err != nil || list.Total != 0 {
		t.Fatalf("stranger's listing: %+v %v", list, err)
	}

	// Through a group: a member, with the group named.
	platform, err := st.CreateGroup(ctx, NewGroup{Name: "Platform", Slug: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddGroupMember(ctx, platform.ID, grace); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GrantOrganizationRole(ctx, acme.ID, model.GroupSubject(platform.ID), "member"); err != nil {
		t.Fatal(err)
	}
	standing, err := st.OrganizationStanding(ctx, acme.ID, grace, now)
	if err != nil || !standing.Member || !slices.Equal(standing.Roles, []authz.RoleSlug{"member"}) ||
		len(standing.Groups) != 1 || standing.Groups[0].Slug != "platform" {
		t.Fatalf("through a group: %+v %v", standing, err)
	}
	list, err = st.ListOrganizations(ctx, OrganizationFilter{MemberOf: &grace}, PageAt("", 10))
	if err != nil || list.Total != 1 || list.Rows[0].ID != acme.ID {
		t.Fatalf("member's listing: %+v %v", list, err)
	}
	all, err := st.ListOrganizations(ctx, OrganizationFilter{Search: "OTH"}, PageAt("", 10))
	if err != nil || all.Total != 1 || all.Rows[0].ID != other.ID {
		t.Fatalf("search: %+v %v", all, err)
	}

	// Policies: the organizations named, with the roles held there, whether or
	// not the principal belongs.
	policies, err := st.OrganizationPolicies(ctx, grace, []uuid.UUID{acme.ID, other.ID}, now)
	if err != nil || len(policies) != 2 || policies[0].Organization.Slug != "acme" ||
		!slices.Equal(policies[0].Roles, []authz.RoleSlug{"member"}) || len(policies[1].Roles) != 0 {
		t.Fatalf("policies: %+v %v", policies, err)
	}
	// At sign-in: only the live ones they belong to.
	mine, err := st.MemberOrganizationPolicies(ctx, invited.ID, now)
	if err != nil || len(mine) != 1 || mine[0].Organization.ID != acme.ID || mine[0].RequireMFA != model.MFAOff {
		t.Fatalf("sign-in policies: %+v %v", mine, err)
	}
	if err := st.SoftDeleteOrganization(ctx, acme.ID, now); err != nil {
		t.Fatal(err)
	}
	if mine, err := st.MemberOrganizationPolicies(ctx, invited.ID, now); err != nil || len(mine) != 0 {
		t.Fatalf("a deleted organization asks at sign-in: %+v %v", mine, err)
	}
}

// The last-administrator guard counts permanent admins who are active people,
// directly or through a group with somebody active in it.
func TestOrganizationRoleHolders(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	acme := newOrganization(t, st, by, "acme")
	own, err := st.FindOrganizationMembership(ctx, acme.ID, user(by))
	if err != nil || len(own.Roles) != 1 || own.Roles[0].Role != "admin" || own.OrganizationID == nil || *own.OrganizationID != acme.ID {
		t.Fatalf("first admin: %+v %v", own, err)
	}
	if n, err := st.CountOrganizationRoleHolders(ctx, acme.ID, "admin", own.ID); err != nil || n != 0 {
		t.Fatalf("excluding the only one: %d %v", n, err)
	}
	if n, err := st.CountOrganizationRoleHolders(ctx, acme.ID, "admin", uuid.Nil); err != nil || n != 1 {
		t.Fatalf("all: %d %v", n, err)
	}
	holders, err := st.OrganizationRoleHoldersOf(ctx, []uuid.UUID{acme.ID}, "admin")
	if err != nil || !slices.Equal(holders[acme.ID], []uuid.UUID{by}) {
		t.Fatalf("holders: %v %v", holders, err)
	}
	if err := st.DeleteOrganizationMembership(ctx, acme.ID, own.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteOrganizationMembership(ctx, acme.ID, own.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("again: %v", err)
	}
}

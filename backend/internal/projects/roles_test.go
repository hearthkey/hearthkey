package projects

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
)

// rolesFixture is the projects fixture with a project and a second person to
// give access to. It keeps the pool, because the instance's hidden-role list is
// a setting the instance routes write and these tests only read.
type rolesFixture struct {
	svc   *Service
	sink  *audit.Memory
	pool  *pgxpool.Pool
	admin auth.Caller
	p     Project
	dana  model.User
}

func newRolesFixture(t *testing.T) rolesFixture {
	t.Helper()
	ctx := context.Background()
	pool := testdb.Open(t)
	st := store.New(pool)
	u, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	sink := &audit.Memory{}
	svc := NewService(st, sink)
	admin := auth.Caller{Principal: model.Principal{Type: model.PrincipalUser, ID: u.ID}, User: &u}
	p, err := svc.Create(ctx, admin, CreateInput{Name: "Homelab", Slug: "homelab",
		Environments: []store.NewEnvironment{{Name: "Development", Slug: "dev"}, {Name: "Production", Slug: "prod"}}})
	if err != nil {
		t.Fatal(err)
	}
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", u.ID)
	if err != nil {
		t.Fatal(err)
	}
	sink.Events = nil
	return rolesFixture{svc: svc, sink: sink, pool: pool, admin: admin, p: p, dana: dana}
}

func danaPrincipal(u model.User) model.Principal {
	return model.Principal{Type: model.PrincipalUser, ID: u.ID}
}

const readProd = `[{"subject": "secrets", "action": ["describeSecret", "readValue"],
	"conditions": {"environment": "prod"}}]`

// A custom role is written, read back and assigned by its own slug or by the
// marker and its id, which is the shape the CLI and the web UI send. One that
// is assigned cannot be deleted, and the count says how often.
func TestCustomRoleLifecycle(t *testing.T) {
	f := newRolesFixture(t)
	svc, sink, admin, p, dana := f.svc, f.sink, f.admin, f.p, f.dana
	ctx := context.Background()

	role, err := svc.CreateRole(ctx, admin, p.ID, RoleInputCreate{
		Name: "Jellyfin operator", Slug: "jellyfin-operator", Permissions: json.RawMessage(readProd)})
	if err != nil {
		t.Fatal(err)
	}
	if role.ID == nil || role.BuiltIn || len(role.Permissions) != 1 || role.AssignedCount != 0 || role.Hidden {
		t.Fatalf("created %+v", role)
	}
	// The listing has the built-in roles first, marked, and the custom one
	// after them.
	list, next, err := unpage(svc.Roles(ctx, p.ID, "", httpx.Page{Limit: 100}))
	if err != nil || next != "" || len(list) != len(authz.BuiltInProjectRoles())+1 {
		t.Fatalf("listing %d %q %v", len(list), next, err)
	}
	if !list[0].BuiltIn || list[0].Slug != string(authz.RoleAdmin) || list[len(list)-1].Slug != "jellyfin-operator" {
		t.Fatalf("order: %+v", list)
	}

	// The five reserved slugs are refused, and so is a document outside the
	// grammar, naming the rule and the reason.
	for _, slug := range authz.ReservedRoleSlugs() {
		if _, err := svc.CreateRole(ctx, admin, p.ID, RoleInputCreate{Name: "X", Slug: string(slug),
			Permissions: json.RawMessage(`[]`)}); !errors.Is(err, ErrRoleSlugReserved) {
			t.Errorf("slug %q: %v", slug, err)
		}
	}
	if _, err := svc.CreateRole(ctx, admin, p.ID, RoleInputCreate{Name: "Again", Slug: "jellyfin-operator",
		Permissions: json.RawMessage(`[]`)}); !errors.Is(err, ErrRoleSlugTaken) {
		t.Errorf("taken slug: %v", err)
	}
	_, err = svc.CreateRole(ctx, admin, p.ID, RoleInputCreate{Name: "Broken", Slug: "broken",
		Permissions: json.RawMessage(`[{"subject": "secrets", "action": ["readValue"], "conditions": {"environment": {"$like": "prod"}}}]`)})
	if !errors.Is(err, authz.ErrPermissionsInvalid) {
		t.Fatalf("an unknown operator: %v", err)
	}

	// Assigned by the marker and the id, which is what a client sends.
	m, err := svc.AddMembership(ctx, admin, p.ID, MembershipInput{
		SubjectType: "user", SubjectID: dana.ID.String(),
		Roles: []RoleInput{{Role: string(authz.RoleCustom), CustomRoleID: role.ID.String()}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Roles) != 1 || m.Roles[0].CustomRoleID == nil || *m.Roles[0].CustomRoleID != *role.ID ||
		m.Roles[0].CustomRoleSlug == nil || *m.Roles[0].CustomRoleSlug != "jellyfin-operator" {
		t.Fatalf("assignment %+v", m.Roles)
	}
	// The audit event names the role by its own slug, not by the marker.
	if e := sink.Events[len(sink.Events)-1]; e.Action != audit.MembershipRolesUpdated && e.Role != "jellyfin-operator" {
		t.Errorf("event %+v", e)
	}
	// And the rules it carries are the caller's.
	rules, err := svc.Rules(ctx, p.ID, danaPrincipal(dana))
	if err != nil || !slices.Equal(rules.Roles, []authz.RoleSlug{"jellyfin-operator"}) {
		t.Fatalf("resolved %+v %v", rules, err)
	}
	if !rules.Allowed(authz.SubjectSecrets, authz.ActionReadValue, authz.SecretResource("prod", "/", "TZ")) {
		t.Error("the custom role granted nothing")
	}

	// A role something names cannot be deleted, and the refusal says how many.
	err = svc.DeleteRole(ctx, admin, p.ID, "jellyfin-operator")
	if !errors.Is(err, ErrRoleInUse) {
		t.Fatalf("delete while assigned: %v", err)
	}
	if count := params(t, err)["count"]; count != 1 {
		t.Errorf("count %v", count)
	}
	// Assigned by its own slug rather than by the id: the same row.
	if _, err := svc.SetMembershipRoles(ctx, admin, p.ID, m.ID, []RoleInput{{Role: "jellyfin-operator"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetMembershipRoles(ctx, admin, p.ID, m.ID, []RoleInput{{Role: "viewer"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteRole(ctx, admin, p.ID, "jellyfin-operator"); err != nil {
		t.Fatalf("delete once nothing names it: %v", err)
	}
	if _, err := svc.Role(ctx, p.ID, "jellyfin-operator"); !errors.Is(err, authz.ErrRoleNotFound) {
		t.Fatalf("after the delete: %v", err)
	}
	// Every change to a role was recorded with a hash of the document and
	// never the document itself.
	for _, e := range sink.Events {
		if e.Action != audit.RoleCreated && e.Action != audit.RoleUpdated && e.Action != audit.RoleDeleted {
			continue
		}
		if e.Role == "" || e.DocumentBefore+e.DocumentAfter == "" {
			t.Errorf("role event %+v", e)
		}
	}
}

// A grant that runs for a minute stops granting a minute later, with nothing
// restarted and no job run, and its row is still listed, marked expired.
func TestATemporaryRoleAssignmentExpires(t *testing.T) {
	f := newRolesFixture(t)
	svc, admin, p, dana := f.svc, f.admin, f.p, f.dana
	ctx := context.Background()
	now := time.Now()
	svc.now = func() time.Time { return now }

	m, err := svc.AddMembership(ctx, admin, p.ID, MembershipInput{
		SubjectType: "user", SubjectID: dana.ID.String(),
		Roles: []RoleInput{{Role: string(authz.RoleViewer), IsTemporary: true, TemporaryRange: "1m"}}})
	if err != nil {
		t.Fatal(err)
	}
	a := m.Roles[0]
	if !a.IsTemporary || a.TemporaryMode != model.TemporaryModeRelative || a.TemporaryRange != "1m" ||
		a.TemporaryAccessStartTime == nil || a.TemporaryAccessEndTime == nil || a.Expired {
		t.Fatalf("granted %+v", a)
	}
	if a.TemporaryAccessEndTime.Sub(*a.TemporaryAccessStartTime) != time.Minute {
		t.Fatalf("window %s to %s", a.TemporaryAccessStartTime, a.TemporaryAccessEndTime)
	}
	rules, err := svc.Rules(ctx, p.ID, danaPrincipal(dana))
	if err != nil || !rules.Member || !rules.Allowed(authz.SubjectSecrets, authz.ActionReadValue, authz.SecretResource("prod", "/", "TZ")) {
		t.Fatalf("inside the window: %+v %v", rules, err)
	}

	// A minute later, with the same server and the same rows.
	now = now.Add(61 * time.Second)
	rules, err = svc.Rules(ctx, p.ID, danaPrincipal(dana))
	if err != nil || !rules.Member || len(rules.Rules) != 0 || len(rules.Roles) != 0 {
		t.Fatalf("after the window: %+v %v", rules, err)
	}
	// The membership is still there and the assignment is still listed, marked,
	// because "who had prod access last Tuesday" is what it answers.
	after, err := svc.Membership(ctx, p.ID, m.ID)
	if err != nil || len(after.Roles) != 1 || !after.Roles[0].Expired {
		t.Fatalf("listed after expiry: %+v %v", after.Roles, err)
	}
}

// An assignment that is unchanged keeps the window it is already running: a
// PATCH that replaces the set sends every role the page kept, and restarting
// the clock there would silently extend a running grant whenever an unrelated
// role was edited.
func TestAnUnchangedTemporaryAssignmentKeepsItsWindow(t *testing.T) {
	f := newRolesFixture(t)
	svc, admin, p, dana := f.svc, f.admin, f.p, f.dana
	ctx := context.Background()
	now := time.Now()
	svc.now = func() time.Time { return now }

	m, err := svc.AddMembership(ctx, admin, p.ID, MembershipInput{
		SubjectType: "user", SubjectID: dana.ID.String(),
		Roles: []RoleInput{{Role: string(authz.RoleViewer), IsTemporary: true, TemporaryRange: "4h"}}})
	if err != nil {
		t.Fatal(err)
	}
	ends := *m.Roles[0].TemporaryAccessEndTime

	// Three hours later the page adds another role and resends the live one,
	// exactly as it was.
	now = now.Add(3 * time.Hour)
	updated, err := svc.SetMembershipRoles(ctx, admin, p.ID, m.ID, []RoleInput{
		{Role: string(authz.RoleViewer), IsTemporary: true, TemporaryRange: "4h"},
		{Role: string(authz.RoleMember)},
	})
	if err != nil {
		t.Fatal(err)
	}
	var kept *RoleAssignment
	for i, a := range updated.Roles {
		if a.Role == string(authz.RoleViewer) {
			kept = &updated.Roles[i]
		}
	}
	if kept == nil || kept.TemporaryAccessEndTime == nil {
		t.Fatalf("the temporary role was dropped: %+v", updated.Roles)
	}
	if !kept.TemporaryAccessEndTime.Equal(ends) {
		t.Fatalf("the window restarted: ends at %s, was %s", kept.TemporaryAccessEndTime, ends)
	}
	// An hour after that it runs out, as it would have without the edit.
	now = now.Add(2 * time.Hour)
	rules, err := svc.Rules(ctx, p.ID, danaPrincipal(dana))
	if err != nil || slices.Contains(rules.Roles, authz.RoleViewer) {
		t.Fatalf("the grant outlived its window: %+v %v", rules.Roles, err)
	}
	// Asking for a different length does start a new window.
	now = now.Add(time.Hour)
	again, err := svc.SetMembershipRoles(ctx, admin, p.ID, m.ID, []RoleInput{
		{Role: string(authz.RoleViewer), IsTemporary: true, TemporaryRange: "8h"}})
	if err != nil {
		t.Fatal(err)
	}
	// The times come back from the database rounded to microseconds, so the
	// window is compared by its length and its distance from now.
	if again.Roles[0].TemporaryAccessEndTime.Equal(ends) ||
		again.Roles[0].TemporaryAccessStartTime.Sub(now).Abs() > time.Millisecond ||
		again.Roles[0].TemporaryAccessEndTime.Sub(*again.Roles[0].TemporaryAccessStartTime) != 8*time.Hour {
		t.Fatalf("a changed range kept the old window: %+v", again.Roles[0])
	}
}

// Hiding a built-in role takes it out of the pickers and stops it being newly
// assigned. It never changes what it means: whoever holds it keeps reading,
// and the resolution query does not know the list exists.
func TestHidingABuiltInRole(t *testing.T) {
	f := newRolesFixture(t)
	svc, sink, admin, p, dana := f.svc, f.sink, f.admin, f.p, f.dana
	ctx := context.Background()

	m, err := svc.AddMembership(ctx, admin, p.ID, MembershipInput{
		SubjectType: "user", SubjectID: dana.ID.String(), Roles: []RoleInput{{Role: string(authz.RoleViewer)}}})
	if err != nil {
		t.Fatal(err)
	}
	role, err := svc.SetRoleHidden(ctx, admin, p.ID, string(authz.RoleViewer), true)
	if err != nil || !role.Hidden || role.HiddenBy != HiddenByProject {
		t.Fatalf("hidden %+v %v", role, err)
	}
	if !slices.Contains(actions(sink), audit.RoleHidden) {
		t.Errorf("hiding was not recorded: %v", actions(sink))
	}
	// The holder still reads: hiding removes a choice, never access.
	rules, err := svc.Rules(ctx, p.ID, danaPrincipal(dana))
	if err != nil || !rules.HasRole(authz.RoleViewer) ||
		!rules.Allowed(authz.SubjectSecrets, authz.ActionReadValue, authz.SecretResource("prod", "/", "TZ")) {
		t.Fatalf("the holder lost access: %+v %v", rules, err)
	}
	// And the role is still listed, so it can be shown again.
	list, _, err := unpage(svc.Roles(ctx, p.ID, "", httpx.Page{Limit: 100}))
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, r := range list {
		if r.Slug == string(authz.RoleViewer) {
			found = r.Hidden && r.HiddenBy == HiddenByProject
		}
	}
	if !found {
		t.Fatalf("the hidden role is not listed as hidden: %+v", list)
	}

	// It cannot be newly assigned, to this membership or to anybody else.
	erik, err := svc.st.CreateInvitedUser(ctx, "erik@example.com", "member", admin.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.AddMembership(ctx, admin, p.ID, MembershipInput{
		SubjectType: "user", SubjectID: erik.ID.String(), Roles: []RoleInput{{Role: string(authz.RoleViewer)}}})
	if !errors.Is(err, ErrRoleHidden) || params(t, err)["role"] != string(authz.RoleViewer) {
		t.Fatalf("assigning a hidden role: %v", err)
	}
	// A membership that already holds it may keep it while another role is
	// edited, which is what a PATCH that replaces the set sends.
	if _, err := svc.SetMembershipRoles(ctx, admin, p.ID, m.ID, []RoleInput{
		{Role: string(authz.RoleViewer)}, {Role: string(authz.RoleMember)}}); err != nil {
		t.Fatalf("keeping a hidden role: %v", err)
	}

	// Admin can be hidden at neither level.
	if _, err := svc.SetRoleHidden(ctx, admin, p.ID, string(authz.RoleAdmin), true); !errors.Is(err, authz.ErrRoleCannotBeHidden) {
		t.Fatalf("hiding admin: %v", err)
	}
	// Showing it again puts the choice back.
	if role, err := svc.SetRoleHidden(ctx, admin, p.ID, string(authz.RoleViewer), false); err != nil || role.Hidden {
		t.Fatalf("shown %+v %v", role, err)
	}
	if _, err := svc.AddMembership(ctx, admin, p.ID, MembershipInput{
		SubjectType: "user", SubjectID: erik.ID.String(), Roles: []RoleInput{{Role: string(authz.RoleViewer)}}}); err != nil {
		t.Fatalf("assigning it once shown: %v", err)
	}
}

// The instance list is a ceiling: a role it hides is hidden in every project,
// and a project cannot show it again.
func TestTheInstanceHiddenListIsACeiling(t *testing.T) {
	f := newRolesFixture(t)
	svc, admin, p, dana := f.svc, f.admin, f.p, f.dana
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx,
		"INSERT INTO instance_settings (key, value) VALUES ($1, '[\"viewer\"]'::jsonb) "+
			"ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value", store.HiddenBuiltInRolesSetting); err != nil {
		t.Fatal(err)
	}

	role, err := svc.Role(ctx, p.ID, string(authz.RoleViewer))
	if err != nil || !role.Hidden || role.HiddenBy != HiddenByInstance {
		t.Fatalf("role %+v %v", role, err)
	}
	if _, err := svc.AddMembership(ctx, admin, p.ID, MembershipInput{
		SubjectType: "user", SubjectID: dana.ID.String(),
		Roles: []RoleInput{{Role: string(authz.RoleViewer)}}}); !errors.Is(err, ErrRoleHidden) {
		t.Fatalf("assigning what the instance hides: %v", err)
	}
	// The project may hide more and cannot show what the instance hides.
	if _, err := svc.SetRoleHidden(ctx, admin, p.ID, string(authz.RoleViewer), false); !errors.Is(err, ErrRoleHidden) {
		t.Fatalf("un-hiding: %v", err)
	}
	if _, err := svc.SetRoleHidden(ctx, admin, p.ID, string(authz.RoleMember), true); err != nil {
		t.Fatalf("hiding another: %v", err)
	}

	// The same holds in every project, because the list belongs to the
	// instance and no project's own list is consulted for it.
	billing, err := svc.Create(ctx, admin, CreateInput{Name: "Billing", Slug: "billing"})
	if err != nil {
		t.Fatal(err)
	}
	elsewhere, err := svc.Role(ctx, billing.ID, string(authz.RoleViewer))
	if err != nil || !elsewhere.Hidden || elsewhere.HiddenBy != HiddenByInstance {
		t.Fatalf("in another project: %+v %v", elsewhere, err)
	}
	// And a list naming admin hides nothing: the one role that cannot be
	// hidden is not hidden by a setting either, whatever it says.
	if _, err := f.pool.Exec(ctx,
		"UPDATE instance_settings SET value = '[\"admin\"]'::jsonb WHERE key = $1", store.HiddenBuiltInRolesSetting); err != nil {
		t.Fatal(err)
	}
	admins, err := svc.Role(ctx, p.ID, string(authz.RoleAdmin))
	if err != nil || admins.Hidden {
		t.Fatalf("admin hidden by a setting: %+v %v", admins, err)
	}
	if _, err := svc.AddMembership(ctx, admin, p.ID, MembershipInput{
		SubjectType: "user", SubjectID: dana.ID.String(),
		Roles: []RoleInput{{Role: string(authz.RoleAdmin)}}}); err != nil {
		t.Fatalf("assigning admin: %v", err)
	}
}

// Renaming an environment slug changes what every rule that names it matches,
// so the rename asks first and rewrites only when it is told to.
func TestRenamingAnEnvironmentSlugChecksTheRules(t *testing.T) {
	f := newRolesFixture(t)
	svc, admin, p, dana := f.svc, f.admin, f.p, f.dana
	ctx := context.Background()
	if _, err := svc.CreateRole(ctx, admin, p.ID, RoleInputCreate{
		Name: "Prod reader", Slug: "prod-reader", Permissions: json.RawMessage(readProd)}); err != nil {
		t.Fatal(err)
	}
	m, err := svc.AddMembership(ctx, admin, p.ID, MembershipInput{
		SubjectType: "user", SubjectID: dana.ID.String(), Roles: []RoleInput{{Role: "no-access"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GrantPrivilege(ctx, admin, p.ID, m, PrivilegeInput{
		Slug: "prod-tz", Permissions: json.RawMessage(readProd)}); err != nil {
		t.Fatal(err)
	}

	live := "live"
	_, err = svc.PatchEnvironment(ctx, admin, "homelab", "prod", EnvironmentInput{Slug: &live})
	if !errors.Is(err, ErrEnvironmentSlugInUse) {
		t.Fatalf("rename without rewriteRules: %v", err)
	}
	if p := params(t, err); p["roles"] != 1 || p["privileges"] != 1 {
		t.Fatalf("counts %v", p)
	}
	// Renaming to a slug nothing names is not stopped.
	dev := "development"
	if _, err := svc.PatchEnvironment(ctx, admin, "homelab", "dev", EnvironmentInput{Slug: &dev}); err != nil {
		t.Fatalf("a slug no rule names: %v", err)
	}

	// With the flag, the rename and the rewrite are one transaction.
	if _, err := svc.PatchEnvironment(ctx, admin, "homelab", "prod",
		EnvironmentInput{Slug: &live, RewriteRules: true}); err != nil {
		t.Fatalf("rename with rewriteRules: %v", err)
	}
	role, err := svc.Role(ctx, p.ID, "prod-reader")
	if err != nil {
		t.Fatal(err)
	}
	if !authz.NamesEnvironment(role.Permissions, "live") || authz.NamesEnvironment(role.Permissions, "prod") {
		raw, _ := json.Marshal(role.Permissions)
		t.Fatalf("the role still names the old slug: %s", raw)
	}
	privileges, _, err := unpage(svc.Privileges(ctx, m.ID, httpx.Page{Limit: 10}))
	if err != nil || len(privileges) != 1 || !authz.NamesEnvironment(privileges[0].Permissions, "live") {
		t.Fatalf("the privilege was not rewritten: %+v %v", privileges, err)
	}
	// And what the holder may read follows the rename rather than being lost.
	if _, err := svc.SetMembershipRoles(ctx, admin, p.ID, m.ID, []RoleInput{{Role: "prod-reader"}}); err != nil {
		t.Fatal(err)
	}
	rules, err := svc.Rules(ctx, p.ID, danaPrincipal(dana))
	if err != nil {
		t.Fatal(err)
	}
	if !rules.Allowed(authz.SubjectSecrets, authz.ActionReadValue, authz.SecretResource("live", "/", "TZ")) {
		t.Error("the rewritten rule does not match the renamed environment")
	}
}

// A privilege is a rule list on one membership: it widens what the roles
// grant, runs out on its own, and is listed until somebody removes it.
func TestPrivilegeLifecycle(t *testing.T) {
	f := newRolesFixture(t)
	svc, sink, admin, p, dana := f.svc, f.sink, f.admin, f.p, f.dana
	ctx := context.Background()
	now := time.Now()
	svc.now = func() time.Time { return now }

	m, err := svc.AddMembership(ctx, admin, p.ID, MembershipInput{
		SubjectType: "user", SubjectID: dana.ID.String(), Roles: []RoleInput{{Role: "no-access"}}})
	if err != nil {
		t.Fatal(err)
	}
	granted, err := svc.GrantPrivilege(ctx, admin, p.ID, m, PrivilegeInput{
		Slug: "prod-tz", Permissions: json.RawMessage(readProd), IsTemporary: true, TemporaryRange: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	if !granted.IsTemporary || granted.TemporaryRange != "1h" || granted.Expired {
		t.Fatalf("granted %+v", granted)
	}
	if !slices.Contains(actions(sink), audit.PrivilegeGranted) {
		t.Errorf("the grant was not recorded: %v", actions(sink))
	}
	rules, err := svc.Rules(ctx, p.ID, danaPrincipal(dana))
	if err != nil || !rules.Allowed(authz.SubjectSecrets, authz.ActionReadValue, authz.SecretResource("prod", "/", "TZ")) {
		t.Fatalf("the privilege granted nothing: %+v %v", rules, err)
	}
	// One slug per membership.
	if _, err := svc.GrantPrivilege(ctx, admin, p.ID, m, PrivilegeInput{
		Slug: "prod-tz", Permissions: json.RawMessage(`[]`)}); !errors.Is(err, ErrPrivilegeExists) {
		t.Fatalf("a second privilege with that slug: %v", err)
	}

	// An unchanged range keeps the window; the membership shows the count.
	now = now.Add(30 * time.Minute)
	same, err := svc.PatchPrivilege(ctx, admin, p.ID, m, "prod-tz", PrivilegePatchInput{
		TemporaryRange: ptr("1h"), IsTemporary: ptr(true)})
	if err != nil || !same.TemporaryAccessEndTime.Equal(*granted.TemporaryAccessEndTime) {
		t.Fatalf("the window restarted: %+v %v", same, err)
	}
	listed, err := svc.Membership(ctx, p.ID, m.ID)
	if err != nil || listed.Privileges != 1 {
		t.Fatalf("privilege count %+v %v", listed, err)
	}

	// An hour in it stops granting, and stays listed, marked.
	now = now.Add(31 * time.Minute)
	rules, err = svc.Rules(ctx, p.ID, danaPrincipal(dana))
	if err != nil || len(rules.Rules) != 0 {
		t.Fatalf("after the window: %+v %v", rules, err)
	}
	list, _, err := unpage(svc.Privileges(ctx, m.ID, httpx.Page{Limit: 10}))
	if err != nil || len(list) != 1 || !list[0].Expired {
		t.Fatalf("listing %+v %v", list, err)
	}
	// Clearing the range makes it permanent again.
	permanent, err := svc.PatchPrivilege(ctx, admin, p.ID, m, "prod-tz", PrivilegePatchInput{TemporaryRange: ptr("")})
	if err != nil || permanent.IsTemporary || permanent.Expired || permanent.TemporaryAccessEndTime != nil {
		t.Fatalf("made permanent: %+v %v", permanent, err)
	}
	if err := svc.RevokePrivilege(ctx, admin, p.ID, m, "prod-tz"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Privilege(ctx, m.ID, "prod-tz"); !errors.Is(err, ErrPrivilegeNotFound) {
		t.Fatalf("after the revocation: %v", err)
	}
	if !slices.Contains(actions(sink), audit.PrivilegeRevoked) {
		t.Errorf("the revocation was not recorded: %v", actions(sink))
	}
}

// A forbid rule in one role wins over an allow in another, whichever way round
// they are held: it is one flat list, and order never changes a verdict.
func TestAForbidInOneRoleHidesWhatAnotherAllows(t *testing.T) {
	f := newRolesFixture(t)
	svc, admin, p, dana := f.svc, f.admin, f.p, f.dana
	ctx := context.Background()
	const noRoots = `[{"subject": "secrets", "inverted": true, "action": ["readValue"],
		"conditions": {"secretName": {"$glob": "*_ROOT_*"}}}]`
	if _, err := svc.CreateRole(ctx, admin, p.ID, RoleInputCreate{
		Name: "No roots", Slug: "no-roots", Permissions: json.RawMessage(noRoots)}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMembership(ctx, admin, p.ID, MembershipInput{
		SubjectType: "user", SubjectID: dana.ID.String(),
		Roles: []RoleInput{{Role: string(authz.RoleMember)}, {Role: "no-roots"}}}); err != nil {
		t.Fatal(err)
	}
	rules, err := svc.Rules(ctx, p.ID, danaPrincipal(dana))
	if err != nil {
		t.Fatal(err)
	}
	// The Developer role allows reading every value; the forbid takes the root
	// passwords back and leaves everything else alone.
	if rules.Allowed(authz.SubjectSecrets, authz.ActionReadValue, authz.SecretResource("prod", "/jellyfin", "DB_ROOT_PASSWORD")) {
		t.Error("a forbid rule did not win")
	}
	if !rules.Allowed(authz.SubjectSecrets, authz.ActionReadValue, authz.SecretResource("prod", "/jellyfin", "DB_PASSWORD")) {
		t.Error("the forbid reached further than it says")
	}
	if !rules.Allowed(authz.SubjectSecrets, authz.ActionDescribeSecret, authz.SecretResource("prod", "/jellyfin", "DB_ROOT_PASSWORD")) {
		t.Error("the forbid took describing away as well as reading")
	}
}

// params reads the params of a coded error, for the refusals that carry
// counts and slugs.
func params(t *testing.T, err error) map[string]any {
	t.Helper()
	var coded *apierr.Error
	if !errors.As(err, &coded) {
		t.Fatalf("not a coded error: %v", err)
	}
	return coded.Params
}

func ptr[T any](v T) *T { return &v }

// unpage takes a listing apart into the rows, the cursor and the error, which
// is the shape these tests were written against.
func unpage[T any](l httpx.Listing[T], err error) ([]T, string, error) { return l.Rows, l.Next, err }

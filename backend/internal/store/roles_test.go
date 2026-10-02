package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// grantSlugs names the roles a list of grants carries, which is what the
// tests that do not care about the documents compare.
func grantSlugs(grants []authz.Grant) []string {
	out := make([]string, 0, len(grants))
	for _, g := range grants {
		out = append(out, string(g.Slug))
	}
	return out
}

// documentText is a grant's document written back as JSON, for the tests
// that look for one word in it.
func documentText(d authz.Document) string {
	b, err := json.Marshal(d)
	if err != nil {
		return err.Error()
	}
	return string(b)
}

const operatorDocument = `[{"subject": "secrets", "action": ["describeSecret", "readValue"], "conditions": {"environment": "prod"}}]`

// A custom role is a row of its project: its slug is unique there and free in
// another, and what it carries comes back whole.
func TestProjectRoleCRUD(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab", "dev", "prod")
	other, _ := newProject(t, st, by, "billing", "dev")

	role, err := st.CreateProjectRole(ctx, NewProjectRole{
		ProjectID: p.ID, Name: "Jellyfin operator", Slug: "jellyfin-operator",
		Description: "reads prod", Permissions: []byte(operatorDocument)})
	if err != nil {
		t.Fatal(err)
	}
	if role.Slug != "jellyfin-operator" || role.ProjectID == nil || *role.ProjectID != p.ID || string(role.Permissions) == "" {
		t.Fatalf("created %+v", role)
	}
	if _, err := st.CreateProjectRole(ctx, NewProjectRole{
		ProjectID: p.ID, Name: "Again", Slug: "jellyfin-operator", Permissions: []byte(`[]`)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate slug: %v", err)
	}
	// The same slug in another project is another role.
	if _, err := st.CreateProjectRole(ctx, NewProjectRole{
		ProjectID: other.ID, Name: "Elsewhere", Slug: "jellyfin-operator", Permissions: []byte(`[]`)}); err != nil {
		t.Fatal(err)
	}

	// Read by slug and by id, inside the project and never across it.
	if got, err := st.GetProjectRole(ctx, p.ID, "jellyfin-operator"); err != nil || got.ID != role.ID {
		t.Fatalf("by slug: %+v %v", got, err)
	}
	if got, err := st.GetRoleByID(ctx, ProjectRoles(p.ID), role.ID); err != nil || got.Slug != role.Slug {
		t.Fatalf("by id: %+v %v", got, err)
	}
	if _, err := st.GetRoleByID(ctx, ProjectRoles(other.ID), role.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a role of another project: %v", err)
	}

	name, slug := "Jellyfin", "jellyfin"
	updated, err := st.UpdateProjectRole(ctx, p.ID, "jellyfin-operator", RolePatch{
		Name: &name, Slug: &slug, Permissions: []byte(`[]`)})
	if err != nil || updated.Name != "Jellyfin" || updated.Slug != "jellyfin" || string(updated.Permissions) != "[]" {
		t.Fatalf("updated %+v %v", updated, err)
	}
	if !updated.UpdatedAt.After(role.UpdatedAt) {
		t.Error("updated_at was not bumped by the trigger")
	}
	if _, err := st.UpdateProjectRole(ctx, p.ID, "nope", RolePatch{Name: &name}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a role that is not there: %v", err)
	}

	list, _, err := rowsOf(st.ListProjectRoles(ctx, p.ID, "", PageQuery{Limit: 10}))
	if err != nil || len(list) != 1 || list[0].Slug != "jellyfin" {
		t.Fatalf("listing %+v %v", list, err)
	}
	if _, err := st.DeleteProjectRole(ctx, p.ID, "jellyfin"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetProjectRole(ctx, p.ID, "jellyfin"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after the delete: %v", err)
	}
}

// A membership may name a custom role, and several of them, which is what the
// widened unique key allows; a role something names cannot be deleted, and a
// resolution reads the role by its own slug with its document beside it.
func TestMembershipsNameCustomRoles(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab", "dev", "prod")
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	operator, err := st.CreateProjectRole(ctx, NewProjectRole{
		ProjectID: p.ID, Name: "Operator", Slug: "operator", Permissions: []byte(operatorDocument)})
	if err != nil {
		t.Fatal(err)
	}
	deployer, err := st.CreateProjectRole(ctx, NewProjectRole{
		ProjectID: p.ID, Name: "Deployer", Slug: "deployer", Permissions: []byte(`[]`)})
	if err != nil {
		t.Fatal(err)
	}

	m, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana.ID), []NewRole{
		{Role: "no-access"},
		{Role: "custom", CustomRoleID: &operator.ID},
		{Role: "custom", CustomRoleID: &deployer.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Roles) != 3 {
		t.Fatalf("assignments %+v", m.Roles)
	}
	for _, r := range m.Roles {
		if r.Role != "custom" {
			continue
		}
		if r.CustomRoleID == nil || r.CustomRoleSlug == nil {
			t.Fatalf("a custom assignment with no role behind it: %+v", r)
		}
	}
	// A role an assignment names cannot be deleted: the foreign key is
	// RESTRICT, because deleting it would take access away quietly.
	if _, err := st.DeleteProjectRole(ctx, p.ID, "operator"); !errors.Is(err, ErrConflict) {
		t.Fatalf("deleting an assigned role: %v", err)
	}
	if counts, err := st.CountCustomRoleAssignments(ctx, []uuid.UUID{operator.ID, deployer.ID}); err != nil ||
		counts[operator.ID] != 1 || counts[deployer.ID] != 1 {
		t.Fatalf("counts %+v %v", counts, err)
	}

	// Resolution names a custom role by its own slug and carries its document,
	// which is what makes its rules part of the caller's list.
	standing, err := st.ProjectStanding(ctx, p.ID, user(dana.ID), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	roles := slices.Clone(standing.Roles)
	slices.Sort(roles)
	if !slices.Equal(roles, []authz.RoleSlug{"deployer", "no-access", "operator"}) {
		t.Fatalf("resolved roles: %v", roles)
	}
	var documents int
	for _, g := range standing.RoleGrants {
		if g.Slug == "operator" && len(g.Permissions) > 0 {
			documents++
		}
		if g.Group != "" {
			t.Errorf("a direct assignment came back through a group: %+v", g)
		}
	}
	if documents != 1 {
		t.Fatalf("grants %+v", standing.RoleGrants)
	}
	// A listing of the projects somebody belongs to names it the same way.
	byProject, err := st.ProjectRolesOf(ctx, user(dana.ID), []uuid.UUID{p.ID}, time.Now())
	if err != nil || !slices.Contains(byProject[p.ID].Roles, "operator") {
		t.Fatalf("by project: %+v %v", byProject, err)
	}
	anywhere, _, err := st.ProjectGrantsOfPrincipal(ctx, user(dana.ID), time.Now())
	if err != nil || !slices.Contains(grantSlugs(anywhere), "operator") {
		t.Fatalf("anywhere: %+v %v", anywhere, err)
	}
}

// The hidden lists: one per project, one for the instance. Neither is read by
// any resolution query — hiding removes a choice, never access.
func TestHiddenRoleLists(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab", "dev")

	hidden, inherited, err := st.ProjectHiddenRoles(ctx, p.ID)
	if err != nil || len(hidden) != 0 || len(inherited) != 0 {
		t.Fatalf("a new project hides nothing: %v %v %v", hidden, inherited, err)
	}
	if err := st.SetProjectHiddenRoles(ctx, p.ID, []string{"viewer"}); err != nil {
		t.Fatal(err)
	}
	if hidden, _, err = st.ProjectHiddenRoles(ctx, p.ID); err != nil || !slices.Equal(hidden, []string{"viewer"}) {
		t.Fatalf("hidden %v %v", hidden, err)
	}
	// An organization's list reaches the projects it owns, beside their own.
	org := newOrganization(t, st, by, "acme")
	member := "member"
	if _, err := st.UpdateOrganizationPolicy(ctx, org.ID, PolicyUpdate{HiddenRoles: &[]string{member}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetProjectOrganization(ctx, p.ID, &org.ID); err != nil {
		t.Fatal(err)
	}
	if hidden, inherited, err = st.ProjectHiddenRoles(ctx, p.ID); err != nil || !slices.Equal(hidden, []string{"viewer"}) ||
		!slices.Equal(inherited, []string{member}) {
		t.Fatalf("in an organization: %v %v %v", hidden, inherited, err)
	}
	if list, err := st.OrganizationHiddenRoles(ctx, org.ID); err != nil || !slices.Equal(list, []string{member}) {
		t.Fatalf("the organization's: %v %v", list, err)
	}
	if err := st.SetProjectHiddenRoles(ctx, uuid.New(), []string{"viewer"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a project that is not there: %v", err)
	}

	// The instance list is a key of instance_settings that the settings route
	// writes. Absent, unreadable or not a list of strings all mean none.
	if list, err := st.InstanceHiddenRoles(ctx); err != nil || len(list) != 0 {
		t.Fatalf("absent: %v %v", list, err)
	}
	for _, tc := range []struct {
		value string
		want  []string
	}{
		{`["viewer"]`, []string{"viewer"}},
		{`null`, nil},
		{`"viewer"`, nil},
		{`["member", "viewer"]`, []string{"member", "viewer"}},
	} {
		if _, err := st.pool.Exec(ctx,
			"INSERT INTO instance_settings (key, value) VALUES ($1, $2::jsonb) "+
				"ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value",
			HiddenBuiltInRolesSetting, tc.value); err != nil {
			t.Fatal(err)
		}
		list, err := st.InstanceHiddenRoles(ctx)
		if err != nil || !slices.Equal(list, tc.want) {
			t.Fatalf("%s: %v %v", tc.value, list, err)
		}
	}
}

// The scan an environment rename runs reads every document of one project:
// its roles and the privileges on its memberships, and nothing of another
// project's.
func TestProjectRuleDocuments(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab", "dev", "prod")
	other, _ := newProject(t, st, by, "billing", "dev")
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", by)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectRole(ctx, NewProjectRole{
		ProjectID: p.ID, Name: "Operator", Slug: "operator", Permissions: []byte(operatorDocument)}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateProjectRole(ctx, NewProjectRole{
		ProjectID: other.ID, Name: "Elsewhere", Slug: "elsewhere", Permissions: []byte(operatorDocument)}); err != nil {
		t.Fatal(err)
	}
	m, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana.ID), []NewRole{{Role: "no-access"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
		MembershipID: m.ID, Slug: "shared-tz", Permissions: []byte(`[]`)}); err != nil {
		t.Fatal(err)
	}

	docs, err := st.ProjectRuleDocuments(ctx, p.ID)
	if err != nil || len(docs) != 2 {
		t.Fatalf("documents %+v %v", docs, err)
	}
	kinds := make([]string, 0, len(docs))
	for _, d := range docs {
		kinds = append(kinds, d.Kind)
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []string{RuleDocumentPrivilege, RuleDocumentRole}) {
		t.Fatalf("kinds %v", kinds)
	}
}

// A role listing's cursor is the key ProjectRoleCursorKey made: part and
// slug. A bare slug is nobody's key, and resumes where any made-up cursor
// does rather than being read as one of the project's own.
func TestRoleCursorIsTheKeyAlone(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab", "dev")
	var rows []model.ProjectRole
	for _, slug := range []string{"alpha", "bravo", "charlie"} {
		r, err := st.CreateProjectRole(ctx, NewProjectRole{ProjectID: p.ID, Name: slug, Slug: slug, Permissions: []byte(`[]`)})
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, r)
	}
	after, err := st.ListProjectRoles(ctx, p.ID, "", PageQuery{After: ProjectRoleCursorKey(rows[1]), Limit: 10})
	if err != nil || len(after.Rows) != 1 || after.Rows[0].Slug != "charlie" {
		t.Fatalf("after bravo's key: %+v %v", after.Rows, err)
	}
	bare, err := st.ListProjectRoles(ctx, p.ID, "", PageQuery{After: "bravo", Limit: 10})
	if err != nil || len(bare.Rows) != 3 {
		t.Fatalf("after a bare slug: %+v %v", bare.Rows, err)
	}
}

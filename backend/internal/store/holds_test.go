package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// builtInDocuments is what the projects service hands HoldsInSomeProject.
func builtInDocuments() map[authz.RoleSlug]authz.Document {
	out := map[authz.RoleSlug]authz.Document{}
	for _, r := range authz.BuiltInProjectRoles() {
		out[r.Slug] = r.Permissions
	}
	return out
}

// holds asks HoldsInSomeProject one question at at.
func holds(t *testing.T, st *Store, p model.Principal, subject authz.Subject, action authz.Action, at time.Time) bool {
	t.Helper()
	ok, err := st.HoldsInSomeProject(context.Background(), p, builtInDocuments(), subject, action, at)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// The question HoldsInSomeProject answers in SQL is the evaluator's for a
// question naming no resource, asked of one project's whole rule list. Each
// case is a person alone in a project of their own, holding the case's
// custom roles, built-in roles and privilege there; the evaluator resolves
// them from the store and decides, the query decides, and both must say what
// the case expects.
func TestHoldsInSomeProjectAgreesInGoAndSQL(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	now := time.Now()
	memberCreate := [2]string{string(authz.SubjectMember), string(authz.ActionCreate)}
	readValue := [2]string{string(authz.SubjectSecrets), string(authz.ActionReadValue)}
	cases := []struct {
		name      string
		ask       [2]string
		roles     []string // custom role documents, one role each
		builtIn   []string
		privilege string
		want      bool
	}{
		{"allow", memberCreate, []string{`[{"subject":"member","action":["create"]}]`}, nil, "", true},
		{"bare action", memberCreate, []string{`[{"subject":"member","action":"create"}]`}, nil, "", true},
		{"among others", memberCreate, []string{`[{"subject":"member","action":["read","create"]}]`}, nil, "", true},
		{"another action", memberCreate, []string{`[{"subject":"member","action":["read"]}]`}, nil, "", false},
		{"another subject", memberCreate, []string{`[{"subject":"groups","action":["create"]}]`}, nil, "", false},
		{"unknown subject", memberCreate, []string{`[{"subject":"members","action":["create"]}]`}, nil, "", false},
		{"case matters", memberCreate, []string{`[{"subject":"member","action":["CREATE"]}]`}, nil, "", false},
		{"empty conditions", memberCreate, []string{`[{"subject":"member","action":["create"],"conditions":{}}]`}, nil, "", true},
		{"null conditions", memberCreate, []string{`[{"subject":"member","action":["create"],"conditions":null}]`}, nil, "", true},
		{"inverted false", memberCreate, []string{`[{"subject":"member","action":["create"],"inverted":false}]`}, nil, "", true},
		{"inverted null", memberCreate, []string{`[{"subject":"member","action":["create"],"inverted":null}]`}, nil, "", true},
		{"forbid alone", memberCreate, []string{`[{"subject":"member","action":["create"],"inverted":true}]`}, nil, "", false},
		{"allow and forbid in one", memberCreate, []string{
			`[{"subject":"member","action":["create"]},{"subject":"member","action":["create"],"inverted":true}]`}, nil, "", false},
		{"a forbid in another role", memberCreate, []string{`[{"subject":"member","action":["create","read"],"inverted":true}]`},
			[]string{"admin"}, "", false},
		{"a forbid on another action", memberCreate, []string{`[{"subject":"member","action":["delete"],"inverted":true}]`},
			[]string{"admin"}, "", true},
		{"a forbid in a privilege", memberCreate, nil, []string{"admin"},
			`[{"subject":"member","action":"create","inverted":true}]`, false},
		{"a privilege alone", memberCreate, nil, []string{"no-access"}, `[{"subject":"member","action":["create"]}]`, true},
		{"empty document", memberCreate, []string{`[]`}, nil, "", false},
		{"nothing at all", memberCreate, nil, []string{"no-access"}, "", false},
		{"admin", memberCreate, nil, []string{"admin"}, "", true},
		{"member", memberCreate, nil, []string{"member"}, "", false},
		{"viewer", memberCreate, nil, []string{"viewer"}, "", false},
		{"member reads values", readValue, nil, []string{"member"}, "", true},
		{"a condition holds for nothing named", readValue,
			[]string{`[{"subject":"secrets","action":["readValue"],"conditions":{"environment":"prod"}}]`}, nil, "", false},
		{"a conditioned forbid does not close it", readValue, []string{`[{"subject":"secrets","action":"readValue"},` +
			`{"subject":"secrets","action":["readValue"],"inverted":true,"conditions":{"secretPath":{"$glob":"/prod/**"}}}]`}, nil, "", true},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, _ := newProject(t, st, by, fmt.Sprintf("case-%d", i))
			u, err := st.CreateInvitedUser(ctx, fmt.Sprintf("case-%d@example.com", i), "member", by)
			if err != nil {
				t.Fatal(err)
			}
			var roles []NewRole
			for j, doc := range c.roles {
				r, err := st.CreateProjectRole(ctx, NewProjectRole{ProjectID: p.ID, Name: fmt.Sprintf("r%d", j),
					Slug: fmt.Sprintf("r%d", j), Permissions: []byte(doc)})
				if err != nil {
					t.Fatal(err)
				}
				roles = append(roles, NewRole{Role: "custom", CustomRoleID: &r.ID})
			}
			for _, slug := range c.builtIn {
				roles = append(roles, NewRole{Role: slug})
			}
			m, err := st.CreateProjectMembership(ctx, p.ID, userSubject(u.ID), roles)
			if err != nil {
				t.Fatal(err)
			}
			if c.privilege != "" {
				if _, err := st.CreateAdditionalPrivilege(ctx, NewAdditionalPrivilege{
					MembershipID: m.ID, Slug: "extra", Permissions: []byte(c.privilege)}); err != nil {
					t.Fatal(err)
				}
			}
			subject, action := authz.Subject(c.ask[0]), authz.Action(c.ask[1])
			res, err := authz.Resolve(ctx, grantsAt{st, now}, p.ID, user(u.ID))
			if err != nil || !res.Member {
				t.Fatalf("resolve: %+v %v", res, err)
			}
			inGo := res.Allowed(subject, action, nil)
			inSQL := holds(t, st, user(u.ID), subject, action, now)
			if inGo != inSQL || inGo != c.want {
				t.Fatalf("evaluator %v, query %v, want %v", inGo, inSQL, c.want)
			}
		})
	}
}

// The directory's question is answered project by project: an organization's
// guardrail that forbids member: create closes every project of that
// organization to somebody whose only member: create is there, however they
// hold it, and closes nothing else.
func TestAGuardrailClosesOnlyItsOrganizationsProjects(t *testing.T) {
	t.Parallel()
	w := newInheritance(t)
	ctx := context.Background()
	now := time.Now()
	dana := user(w.dana.ID)
	other, _, err := w.st.CreateProject(ctx, NewProject{Name: "api", Slug: "api", CreatedBy: w.by, Color: model.ColorBlue,
		OrganizationID: &w.org.ID, Environments: []NewEnvironment{{Name: "dev", Slug: "dev"}}})
	if err != nil {
		t.Fatal(err)
	}
	agree := func(want bool, projects ...uuid.UUID) {
		t.Helper()
		inGo := false
		for _, id := range projects {
			res, err := authz.Resolve(ctx, grantsAt{w.st, now}, id, dana)
			if err != nil {
				t.Fatal(err)
			}
			inGo = inGo || res.Allowed(authz.SubjectMember, authz.ActionCreate, nil)
		}
		inSQL := holds(t, w.st, dana, authz.SubjectMember, authz.ActionCreate, now)
		if inGo != inSQL || inSQL != want {
			t.Fatalf("evaluator %v, query %v, want %v", inGo, inSQL, want)
		}
	}

	// A stranger everywhere holds nothing.
	agree(false, w.project.ID, other.ID)
	// Admin of one project directly, and of every Acme project through her
	// group's organization membership.
	if _, err := w.st.CreateProjectMembership(ctx, w.project.ID, userSubject(w.dana.ID), []NewRole{{Role: "admin"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.CreateOrganizationMembership(ctx, w.org.ID, model.GroupSubject(w.group.ID),
		[]NewRole{{Role: "no-access"}, projectRole("admin")}); err != nil {
		t.Fatal(err)
	}
	agree(true, w.project.ID, other.ID)

	// Acme forbids people to add members in its projects: closed, although
	// every role she holds still allows it on its own.
	if _, err := w.st.CreateGuardrail(ctx, NewGuardrail{OrganizationID: w.org.ID, Slug: "no-new-members", Name: "No new members",
		AppliesTo: model.GuardrailUsers, Permissions: []byte(`[{"subject":"member","action":["create"],"inverted":true}]`)}); err != nil {
		t.Fatal(err)
	}
	agree(false, w.project.ID, other.ID)

	// For identities only, it does not bind her.
	identities := model.GuardrailIdentities
	if _, err := w.st.UpdateGuardrail(ctx, w.org.ID, "no-new-members", GuardrailPatch{AppliesTo: &identities}); err != nil {
		t.Fatal(err)
	}
	agree(true, w.project.ID, other.ID)
	all := model.GuardrailAll
	if _, err := w.st.UpdateGuardrail(ctx, w.org.ID, "no-new-members", GuardrailPatch{AppliesTo: &all}); err != nil {
		t.Fatal(err)
	}
	agree(false, w.project.ID, other.ID)

	// An instance-level project she administers is not Acme's to close.
	homelab, _ := newProject(t, w.st, w.by, "homelab")
	if _, err := w.st.CreateProjectMembership(ctx, homelab.ID, userSubject(w.dana.ID), []NewRole{{Role: "admin"}}); err != nil {
		t.Fatal(err)
	}
	agree(true, w.project.ID, other.ID, homelab.ID)
	// Deleted, it opens nothing.
	if err := w.st.SoftDeleteProject(ctx, homelab.ID, now); err != nil {
		t.Fatal(err)
	}
	agree(false, w.project.ID, other.ID)

	// A project that leaves Acme leaves its guardrail behind.
	if _, err := w.st.SetProjectOrganization(ctx, other.ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.CreateProjectMembership(ctx, other.ID, userSubject(w.dana.ID), []NewRole{{Role: "admin"}}); err != nil {
		t.Fatal(err)
	}
	agree(true, w.project.ID, other.ID)
}

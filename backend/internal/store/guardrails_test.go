package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// A guardrail is a row of its organization with a slug unique there, and
// resolution reads the ones for the principal's kind, for members of the
// organization's live projects only.
func TestGuardrailsBindByKindInTheOrganizationsProjects(t *testing.T) {
	t.Parallel()
	w := newInheritance(t)
	ctx := context.Background()
	now := time.Now()
	doc := []byte(`[{"subject":"environments","inverted":true,"action":["delete"]}]`)
	g, err := w.st.CreateGuardrail(ctx, NewGuardrail{OrganizationID: w.org.ID, Slug: "no-env-deletes", Name: "No env deletes",
		AppliesTo: model.GuardrailUsers, Permissions: doc, CreatedBy: &w.by})
	if err != nil || g.AppliesTo != model.GuardrailUsers || g.CreatedBy == nil {
		t.Fatalf("create: %+v %v", g, err)
	}
	if _, err := w.st.CreateGuardrail(ctx, NewGuardrail{OrganizationID: w.org.ID, Slug: "no-env-deletes", Name: "x",
		AppliesTo: model.GuardrailAll, Permissions: doc}); !errors.Is(err, ErrConflict) {
		t.Fatalf("a slug twice: %v", err)
	}
	other := newOrganization(t, w.st, w.by, "globex")
	if _, err := w.st.CreateGuardrail(ctx, NewGuardrail{OrganizationID: other.ID, Slug: "no-env-deletes", Name: "x",
		AppliesTo: model.GuardrailAll, Permissions: doc}); err != nil {
		t.Fatalf("the same slug in another organization: %v", err)
	}

	// Not a member: nothing, guardrails included.
	if s, err := w.st.ProjectStanding(ctx, w.project.ID, user(w.dana.ID), now); err != nil || s.Member || len(s.Guardrails) != 0 {
		t.Fatalf("a stranger: %+v %v", s, err)
	}
	if _, err := w.st.CreateProjectMembership(ctx, w.project.ID, userSubject(w.dana.ID), []NewRole{{Role: "admin"}}); err != nil {
		t.Fatal(err)
	}
	s, err := w.st.ProjectStanding(ctx, w.project.ID, user(w.dana.ID), now)
	if err != nil || !s.Member || len(s.Guardrails) != 1 || s.Guardrails[0].Slug != "no-env-deletes" ||
		s.Guardrails[0].Organization != "acme" || len(s.Guardrails[0].Permissions) != 1 {
		t.Fatalf("a member: %+v %v", s, err)
	}

	// For identities only, it no longer binds a person.
	identities := model.GuardrailIdentities
	if _, err := w.st.UpdateGuardrail(ctx, w.org.ID, "no-env-deletes", GuardrailPatch{AppliesTo: &identities}); err != nil {
		t.Fatal(err)
	}
	if s, _ := w.st.ProjectStanding(ctx, w.project.ID, user(w.dana.ID), now); len(s.Guardrails) != 0 {
		t.Fatalf("an identities guardrail bound a person: %+v", s.Guardrails)
	}
	list, err := w.st.ListGuardrails(ctx, w.org.ID, "", PageQuery{Limit: 10})
	if err != nil || list.Total != 1 || list.Rows[0].AppliesTo != model.GuardrailIdentities {
		t.Fatalf("list: %+v %v", list, err)
	}
	all := model.GuardrailAll
	if _, err := w.st.UpdateGuardrail(ctx, w.org.ID, "no-env-deletes", GuardrailPatch{AppliesTo: &all}); err != nil {
		t.Fatal(err)
	}

	// A project that leaves the organization leaves its guardrails.
	if _, err := w.st.SetProjectOrganization(ctx, w.project.ID, nil); err != nil {
		t.Fatal(err)
	}
	if s, _ := w.st.ProjectStanding(ctx, w.project.ID, user(w.dana.ID), now); !s.Member || len(s.Guardrails) != 0 {
		t.Fatalf("after moving out: %+v", s)
	}
	if _, err := w.st.DeleteGuardrail(ctx, w.org.ID, "no-env-deletes"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.GetGuardrail(ctx, w.org.ID, "no-env-deletes"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	// Purging an organization takes its guardrails with it.
	if err := w.st.SoftDeleteOrganization(ctx, other.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.PurgeOrganization(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
}

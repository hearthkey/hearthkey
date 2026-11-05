package projects

import (
	"context"
	"errors"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

func newFixture(t *testing.T) (*Service, *audit.Memory, auth.Caller) {
	t.Helper()
	st := store.New(testdb.Open(t))
	u, err := st.CreateFirstUser(context.Background(), "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	sink := &audit.Memory{}
	return NewService(st, sink), sink, auth.Caller{Principal: model.Principal{Type: model.PrincipalUser, ID: u.ID}, User: &u}
}

func actions(sink *audit.Memory) []string {
	out := make([]string, 0, len(sink.Events))
	for _, e := range sink.Events {
		out = append(out, e.Action)
	}
	return out
}

// Creating a project records one event for it and one per environment, each
// naming the project and, where it applies, the environment.
func TestCreateRecordsTheProjectAndItsEnvironments(t *testing.T) {
	t.Parallel()
	svc, sink, c := newFixture(t)
	ctx := context.Background()

	p, err := svc.Create(ctx, c, ProjectInput{Name: "Billing service"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Slug != "billing-service" || len(p.Environments) != 3 {
		t.Fatalf("created: %+v", p)
	}
	if got := actions(sink); len(got) != 4 || got[0] != audit.ProjectCreated || got[3] != audit.EnvironmentCreated {
		t.Fatalf("events: %v", got)
	}
	for i, e := range sink.Events {
		if e.ProjectID != p.ID || e.Actor != c.Principal || e.ActorName != "Ada Lovelace" || e.At.IsZero() {
			t.Fatalf("event %d: %+v", i, e)
		}
	}
	if sink.Events[0].Environment != "" || sink.Events[1].Environment != "dev" {
		t.Fatalf("environments named: %+v", sink.Events)
	}
}

// Every write records one event, and a refused one records nothing.
func TestAuditCoversEveryChange(t *testing.T) {
	t.Parallel()
	svc, sink, c := newFixture(t)
	ctx := context.Background()
	p, err := svc.Create(ctx, c, ProjectInput{Name: "Homelab", Environments: []store.NewEnvironment{{Name: "Development", Slug: "dev"}}})
	if err != nil {
		t.Fatal(err)
	}
	sink.Events = nil

	name := "The homelab"
	if _, err := svc.Patch(ctx, c, "homelab", ProjectPatch{Name: &name}); err != nil {
		t.Fatal(err)
	}
	qa := "QA"
	if _, err := svc.CreateEnvironment(ctx, c, "homelab", EnvironmentInput{Name: &qa}); err != nil {
		t.Fatal(err)
	}
	live := "Live"
	if _, err := svc.PatchEnvironment(ctx, c, "homelab", "qa", EnvironmentInput{Name: &live}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteEnvironment(ctx, c, "homelab", "qa", "qa"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, c, "homelab", "homelab"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Restore(ctx, c, p.ID.String(), nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, c, "homelab", "homelab"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Purge(ctx, c, p.ID.String(), "homelab"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		audit.ProjectUpdated, audit.EnvironmentCreated, audit.EnvironmentUpdated, audit.EnvironmentDeleted,
		audit.ProjectDeleted, audit.ProjectRestored, audit.ProjectDeleted, audit.ProjectPurged,
	}
	got := actions(sink)
	if len(got) != len(want) {
		t.Fatalf("events: %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("event %d: %s, want %s", i, got[i], want[i])
		}
	}
}

func TestDestructiveRequestsNeedTheSlugBack(t *testing.T) {
	t.Parallel()
	svc, sink, c := newFixture(t)
	ctx := context.Background()
	if _, err := svc.Create(ctx, c, ProjectInput{Name: "Homelab"}); err != nil {
		t.Fatal(err)
	}
	sink.Events = nil

	if err := svc.Delete(ctx, c, "homelab", ""); !errors.Is(err, model.ErrConfirmationMismatch) {
		t.Fatalf("no confirmation: %v", err)
	}
	if err := svc.Delete(ctx, c, "homelab", "Homelab"); !errors.Is(err, model.ErrConfirmationMismatch) {
		t.Fatalf("the name is not the slug: %v", err)
	}
	if err := svc.DeleteEnvironment(ctx, c, "homelab", "dev", "prod"); !errors.Is(err, model.ErrConfirmationMismatch) {
		t.Fatalf("another environment's slug: %v", err)
	}
	if len(sink.Events) != 0 {
		t.Fatalf("a refused request was recorded: %+v", sink.Events)
	}
	// A confirmation is checked before the environment is looked up, so a
	// missing one cannot be probed for through it.
	if err := svc.DeleteEnvironment(ctx, c, "homelab", "nope", "wrong"); !errors.Is(err, model.ErrConfirmationMismatch) {
		t.Fatalf("unknown environment without confirmation: %v", err)
	}
	if err := svc.DeleteEnvironment(ctx, c, "homelab", "nope", "nope"); !errors.Is(err, ErrEnvironmentNotFound) {
		t.Fatalf("unknown environment: %v", err)
	}
}

func TestCreateValidatesAndCopies(t *testing.T) {
	t.Parallel()
	svc, _, c := newFixture(t)
	ctx := context.Background()

	// A name that yields no slug has to be given one.
	if _, err := svc.Create(ctx, c, ProjectInput{Name: "!!!"}); !errors.Is(err, model.ErrSlugInvalid) {
		t.Fatalf("unsluggable name: %v", err)
	}
	if p, err := svc.Create(ctx, c, ProjectInput{Name: "!!!", Slug: "bang"}); err != nil || p.Slug != "bang" {
		t.Fatalf("explicit slug: %+v %v", p, err)
	}
	// An environment list is validated the same way, and duplicates in one
	// request are refused before anything is written.
	if _, err := svc.Create(ctx, c, ProjectInput{Name: "Dup", Environments: []store.NewEnvironment{
		{Name: "One", Slug: "dev"}, {Name: "Two", Slug: "dev"}}}); !errors.Is(err, ErrEnvironmentSlugTaken) {
		t.Fatalf("duplicate environment slugs: %v", err)
	}
	if _, err := svc.Create(ctx, c, ProjectInput{Name: "Bad env", Environments: []store.NewEnvironment{{Name: "X", Slug: "Not A Slug"}}}); !errors.Is(err, model.ErrSlugInvalid) {
		t.Fatalf("bad environment slug: %v", err)
	}
	// An environment name with no slug of its own gets one suggested.
	p, err := svc.Create(ctx, c, ProjectInput{Name: "Suggested", Environments: []store.NewEnvironment{{Name: "Quality assurance"}}})
	if err != nil || len(p.Environments) != 1 || p.Environments[0].Slug != "quality-assurance" {
		t.Fatalf("suggested environment slug: %+v %v", p, err)
	}
	// environmentsFrom copies the list of a project the caller names.
	copied, err := svc.Create(ctx, c, ProjectInput{Name: "Copy", EnvironmentsFrom: "suggested"})
	if err != nil || len(copied.Environments) != 1 || copied.Environments[0].Slug != "quality-assurance" {
		t.Fatalf("copied: %+v %v", copied, err)
	}
	if _, err := svc.Create(ctx, c, ProjectInput{Name: "From nothing", EnvironmentsFrom: "nope"}); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("copying an unknown project: %v", err)
	}
	// A deleted project is invisible to every lookup, including this one.
	if err := svc.Delete(ctx, c, "suggested", "suggested"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, c, ProjectInput{Name: "From deleted", EnvironmentsFrom: "suggested"}); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("copying a deleted project: %v", err)
	}
}

// A path segment resolves to a project and an environment, or to nothing.
func TestAProjectIsFoundByIDOrSlugAndAnEnvironmentBySlugWithinIt(t *testing.T) {
	t.Parallel()
	svc, _, c := newFixture(t)
	ctx := context.Background()
	p, err := svc.Create(ctx, c, ProjectInput{Name: "Homelab"})
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"homelab", p.ID.String()} {
		project, err := svc.Project(ctx, ref)
		if err != nil || project.ID != p.ID {
			t.Fatalf("project %s: %+v %v", ref, project, err)
		}
		env, err := svc.Environment(ctx, project.ID, "prod")
		if err != nil || env.Slug != "prod" {
			t.Fatalf("environment of %s: %+v %v", ref, env, err)
		}
	}
	if _, err := svc.Environment(ctx, p.ID, "nope"); !errors.Is(err, ErrEnvironmentNotFound) {
		t.Fatalf("unknown environment: %v", err)
	}
	if _, err := svc.Project(ctx, "nope"); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("unknown project: %v", err)
	}
	// A reference that is neither an id nor a slug is not found, not an error.
	if _, err := svc.Project(ctx, "Not A Slug"); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("malformed reference: %v", err)
	}
	// An environment of another project is not this project's.
	other, err := svc.Create(ctx, c, ProjectInput{Name: "Billing"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Environment(ctx, other.ID, "prod"); err != nil {
		t.Fatalf("the other project's own: %v", err)
	}
}

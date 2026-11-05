package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

func order(list []model.Environment) string {
	out := make([]string, 0, len(list))
	for _, e := range list {
		out = append(out, fmt.Sprintf("%s:%d", e.Slug, e.Position))
	}
	return fmt.Sprint(out)
}

func TestEnvironmentCreateAndReorder(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab", "dev", "staging", "prod")

	list, err := st.ListEnvironments(ctx, p.ID)
	if err != nil || order(list) != "[dev:1 staging:2 prod:3]" {
		t.Fatalf("initial: %s %v", order(list), err)
	}

	// No position appends.
	if _, err := st.CreateEnvironment(ctx, p.ID, "QA", "qa", nil); err != nil {
		t.Fatal(err)
	}
	list, _ = st.ListEnvironments(ctx, p.ID)
	if order(list) != "[dev:1 staging:2 prod:3 qa:4]" {
		t.Fatalf("appended: %s", order(list))
	}
	// A position inserts there and pushes the rest down.
	at := 2
	env, err := st.CreateEnvironment(ctx, p.ID, "Canary", "canary", &at)
	if err != nil || env.Position != 2 {
		t.Fatalf("insert: %+v %v", env, err)
	}
	list, _ = st.ListEnvironments(ctx, p.ID)
	if order(list) != "[dev:1 canary:2 staging:3 prod:4 qa:5]" {
		t.Fatalf("inserted: %s", order(list))
	}
	// A taken slug is a conflict; another project's is free.
	if _, err := st.CreateEnvironment(ctx, p.ID, "Again", "dev", nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate slug: %v", err)
	}
	other, _ := newProject(t, st, by, "billing", "dev")
	if _, err := st.CreateEnvironment(ctx, other.ID, "QA", "qa", nil); err != nil {
		t.Fatalf("same slug in another project: %v", err)
	}

	// Moving one to the front renumbers the rest in the same transaction.
	front := 1
	if _, err := st.UpdateEnvironment(ctx, p.ID, "prod", nil, nil, &front, nil); err != nil {
		t.Fatal(err)
	}
	list, _ = st.ListEnvironments(ctx, p.ID)
	if order(list) != "[prod:1 dev:2 canary:3 staging:4 qa:5]" {
		t.Fatalf("moved to front: %s", order(list))
	}
	// And to the end, however far past it the request asks.
	far := 99
	if _, err := st.UpdateEnvironment(ctx, p.ID, "prod", nil, nil, &far, nil); err != nil {
		t.Fatal(err)
	}
	list, _ = st.ListEnvironments(ctx, p.ID)
	if order(list) != "[dev:1 canary:2 staging:3 qa:4 prod:5]" {
		t.Fatalf("moved to the end: %s", order(list))
	}
}

func TestEnvironmentRenameAndDelete(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab", "dev", "staging", "prod")

	name, slug := "Production", "production"
	env, err := st.UpdateEnvironment(ctx, p.ID, "prod", &name, &slug, nil, nil)
	if err != nil || env.Name != "Production" || env.Slug != "production" || env.Position != 3 {
		t.Fatalf("rename: %+v %v", env, err)
	}
	if _, err := st.GetEnvironment(ctx, p.ID, "prod"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old slug still resolves: %v", err)
	}
	if got, err := st.GetEnvironment(ctx, p.ID, "production"); err != nil || got.ID != env.ID {
		t.Fatalf("new slug: %+v %v", got, err)
	}
	taken := "dev"
	if _, err := st.UpdateEnvironment(ctx, p.ID, "production", nil, &taken, nil, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("re-slug onto a taken one: %v", err)
	}
	if _, err := st.UpdateEnvironment(ctx, p.ID, "nope", &name, nil, nil, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown environment: %v", err)
	}

	// A soft delete hides it, closes the gap it left and frees its slug.
	if err := st.SoftDeleteEnvironment(ctx, p.ID, "dev", time.Now()); err != nil {
		t.Fatal(err)
	}
	list, _ := st.ListEnvironments(ctx, p.ID)
	if order(list) != "[staging:1 production:2]" {
		t.Fatalf("after delete: %s", order(list))
	}
	if err := st.SoftDeleteEnvironment(ctx, p.ID, "dev", time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := st.CreateEnvironment(ctx, p.ID, "Development", "dev", nil); err != nil {
		t.Fatalf("slug not freed by the delete: %v", err)
	}
	// Its secrets stay in the database, out of every query's reach, until
	// the project is purged.
	var n int
	if err := st.pool.QueryRow(ctx, "SELECT count(*) FROM environments WHERE project_id = $1 AND deleted_at IS NOT NULL", p.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("deleted environment row: %d %v", n, err)
	}
}

func TestListEnvironmentsOfSeveralProjects(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	a, _ := newProject(t, st, by, "alpha", "dev", "prod")
	b, _ := newProject(t, st, by, "bravo", "dev")
	if err := st.SoftDeleteEnvironment(ctx, a.ID, "prod", time.Now()); err != nil {
		t.Fatal(err)
	}
	byProject, err := st.ListEnvironmentsOf(ctx, []uuid.UUID{a.ID, b.ID, uuid.New()})
	if err != nil || len(byProject) != 2 || order(byProject[a.ID]) != "[dev:1]" || order(byProject[b.ID]) != "[dev:1]" {
		t.Fatalf("by project: %+v %v", byProject, err)
	}
	empty, err := st.ListEnvironmentsOf(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("no projects: %+v %v", empty, err)
	}
}

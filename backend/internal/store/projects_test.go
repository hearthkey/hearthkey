package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

func projectsFixture(t *testing.T) (*Store, uuid.UUID) {
	t.Helper()
	st := New(testdb.Open(t))
	u, err := st.CreateFirstUser(context.Background(), "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	return st, u.ID
}

func newProject(t *testing.T, st *Store, by uuid.UUID, slug string, envs ...string) (model.Project, []model.Environment) {
	t.Helper()
	in := NewProject{Name: slug, Slug: slug, CreatedBy: by, Color: model.ColorBlue}
	if len(envs) == 0 {
		envs = []string{"dev", "staging", "prod"}
	}
	for _, e := range envs {
		in.Environments = append(in.Environments, NewEnvironment{Name: e, Slug: e})
	}
	p, created, err := st.CreateProject(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return p, created
}

func TestCreateAndResolveProject(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()

	p, envs, err := st.CreateProject(ctx, NewProject{Name: "Homelab", Slug: "homelab", Description: "the rack", CreatedBy: by, Color: model.ColorTeal,
		Environments: []NewEnvironment{{Name: "Development", Slug: "dev"}, {Name: "Production", Slug: "prod"}}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Homelab" || p.Slug != "homelab" || p.Description != "the rack" || p.CreatedBy != by || p.Color != model.ColorTeal || p.DeletedAt != nil {
		t.Fatalf("project %+v", p)
	}
	if len(envs) != 2 || envs[0].Slug != "dev" || envs[0].Position != 1 || envs[1].Slug != "prod" || envs[1].Position != 2 {
		t.Fatalf("environments %+v", envs)
	}
	// A project is addressable by id and by slug, and by nothing else.
	for _, ref := range []string{p.ID.String(), "homelab"} {
		got, err := st.GetProject(ctx, ref, false)
		if err != nil || got.ID != p.ID {
			t.Fatalf("get %q: %+v %v", ref, got, err)
		}
	}
	if _, err := st.GetProject(ctx, "nope", false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown slug: %v", err)
	}
	if _, err := st.GetProject(ctx, uuid.New().String(), false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
	// A taken slug is a conflict, and nothing of the losing request is left.
	if _, _, err := st.CreateProject(ctx, NewProject{Name: "Other", Slug: "homelab", CreatedBy: by, Color: model.ColorBlue,
		Environments: []NewEnvironment{{Name: "Development", Slug: "dev"}}}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate slug: %v", err)
	}
	var n int
	if err := st.pool.QueryRow(ctx, "SELECT count(*) FROM environments").Scan(&n); err != nil || n != 2 {
		t.Fatalf("a failed create left %d environments (%v)", n, err)
	}
}

func TestUpdateDeleteRestorePurgeProject(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	p, _ := newProject(t, st, by, "homelab")

	name, slug := "Rack", "rack"
	got, err := st.UpdateProject(ctx, p.ID, ProjectUpdate{Name: &name, Slug: &slug})
	if err != nil || got.Name != "Rack" || got.Slug != "rack" || got.Description != "" || got.OrganizationID != nil {
		t.Fatalf("update: %+v %v", got, err)
	}
	if _, err := st.UpdateProject(ctx, uuid.New(), ProjectUpdate{Name: &name}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update unknown: %v", err)
	}
	// The owning organization is a field of its own: moving the project in
	// leaves the rest alone, an update leaves the owner alone in turn, and a
	// nil moves it back out to the instance.
	org, err := st.CreateOrganization(ctx, NewOrganization{
		Name: "Acme", Slug: "acme", CreatedBy: &by, FirstAdmin: model.PrincipalSubject(model.Principal{Type: model.PrincipalUser, ID: by}), AdminRole: "admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := st.SetProjectOrganization(ctx, p.ID, &org.ID); err != nil || got.OrganizationID == nil || *got.OrganizationID != org.ID || got.Name != "Rack" {
		t.Fatalf("move in: %+v %v", got, err)
	}
	if got, err := st.UpdateProject(ctx, p.ID, ProjectUpdate{Name: &name}); err != nil || got.OrganizationID == nil {
		t.Fatalf("a later update cleared it: %+v %v", got, err)
	}
	if owner, err := st.ProjectOrganization(ctx, p.ID); err != nil || owner == nil || *owner != org.ID {
		t.Fatalf("project organization: %v %v", owner, err)
	}
	if got, err := st.SetProjectOrganization(ctx, p.ID, nil); err != nil || got.OrganizationID != nil {
		t.Fatalf("move out: %+v %v", got, err)
	}
	if owner, err := st.ProjectOrganization(ctx, uuid.New()); err != nil || owner != nil {
		t.Fatalf("unknown project's organization: %v %v", owner, err)
	}

	// A new project warns before an add overwrites; the setting and the
	// default environments change together and each leaves the other alone.
	if got, err := st.GetProject(ctx, p.ID.String(), false); err != nil || got.SecretOverwrite != model.OverwriteWarn {
		t.Fatalf("default overwrite: %+v %v", got, err)
	}
	overwrite, defaults := model.OverwriteError, []string{"dev", "prod", "qa"}
	if got, err := st.UpdateProject(ctx, p.ID, ProjectUpdate{SecretOverwrite: &overwrite, SecretDefaults: &defaults}); err != nil || got.SecretOverwrite != model.OverwriteError {
		t.Fatalf("secret settings: %+v %v", got, err)
	}
	marked := func() (out []string) {
		envs, err := st.ListEnvironments(ctx, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range envs {
			if e.SecretDefault {
				out = append(out, e.Slug)
			}
		}
		return out
	}
	if got := marked(); !slices.Equal(got, []string{"dev", "prod"}) {
		t.Fatalf("default environments: %v", got)
	}
	defaults = []string{"staging"}
	if _, err := st.UpdateProject(ctx, p.ID, ProjectUpdate{SecretDefaults: &defaults}); err != nil {
		t.Fatal(err)
	}
	if got := marked(); !slices.Equal(got, []string{"staging"}) {
		t.Fatalf("replaced default environments: %v", got)
	}
	if got, err := st.UpdateProject(ctx, p.ID, ProjectUpdate{Name: &name}); err != nil || got.SecretOverwrite != model.OverwriteError || !slices.Equal(marked(), []string{"staging"}) {
		t.Fatalf("a later update cleared them: %+v %v", got, err)
	}

	// The colour changes alone and leaves the rest alone, and the column
	// takes only the ten.
	color := model.ColorPink
	if got, err := st.UpdateProject(ctx, p.ID, ProjectUpdate{Color: &color}); err != nil || got.Color != model.ColorPink || got.Name != "Rack" || got.SecretOverwrite != model.OverwriteError {
		t.Fatalf("color: %+v %v", got, err)
	}
	if got, err := st.UpdateProject(ctx, p.ID, ProjectUpdate{Name: &name}); err != nil || got.Color != model.ColorPink {
		t.Fatalf("a later update cleared the color: %+v %v", got, err)
	}
	color = "mauve"
	if _, err := st.UpdateProject(ctx, p.ID, ProjectUpdate{Color: &color}); err == nil {
		t.Fatal("an unknown color was stored")
	}

	// Soft delete hides it from every read and frees the slug.
	if err := st.SoftDeleteProject(ctx, p.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetProject(ctx, "rack", false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted project still resolves: %v", err)
	}
	if got, err := st.GetProject(ctx, p.ID.String(), true); err != nil || got.DeletedAt == nil {
		t.Fatalf("deleted project not readable with its deletion: %+v %v", got, err)
	}
	if err := st.SoftDeleteProject(ctx, p.ID, time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	taken, _ := newProject(t, st, by, "rack")

	// Restoring under the taken slug conflicts; under a new one it works.
	if _, err := st.RestoreProject(ctx, p.ID, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("restore onto a taken slug: %v", err)
	}
	fresh := "rack-old"
	back, err := st.RestoreProject(ctx, p.ID, &fresh)
	if err != nil || back.Slug != "rack-old" || back.DeletedAt != nil {
		t.Fatalf("restore: %+v %v", back, err)
	}
	if _, err := st.RestoreProject(ctx, p.ID, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("restoring a live project: %v", err)
	}

	// Purge only touches a deleted project, and takes everything with it.
	if err := st.PurgeProject(ctx, taken.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("purging a live project: %v", err)
	}
	if err := st.SoftDeleteProject(ctx, taken.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.PurgeProject(ctx, taken.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := st.pool.QueryRow(ctx, "SELECT count(*) FROM environments WHERE project_id = $1", taken.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("purge left %d environments (%v)", n, err)
	}
}

func TestListProjectsPagesAndCounts(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	for _, slug := range []string{"alpha", "bravo", "charlie", "delta"} {
		newProject(t, st, by, slug, "dev")
	}
	gone, _ := newProject(t, st, by, "echo", "dev")
	if err := st.SoftDeleteProject(ctx, gone.ID, time.Now()); err != nil {
		t.Fatal(err)
	}

	live, _, err := rowsOf(st.ListProjects(ctx, ProjectFilter{}, PageQuery{Limit: 100}))
	if err != nil || slugs(live) != "[alpha bravo charlie delta]" {
		t.Fatalf("live: %s %v", slugs(live), err)
	}
	all, _, err := rowsOf(st.ListProjects(ctx, ProjectFilter{IncludeDeleted: true}, PageQuery{Limit: 100}))
	if err != nil || slugs(all) != "[alpha bravo charlie delta echo]" {
		t.Fatalf("all: %s %v", slugs(all), err)
	}
	first, _, err := rowsOf(st.ListProjects(ctx, ProjectFilter{}, PageQuery{Limit: 2}))
	if err != nil || slugs(first) != "[alpha bravo]" {
		t.Fatalf("first page: %s %v", slugs(first), err)
	}
	next, _, err := rowsOf(st.ListProjects(ctx, ProjectFilter{}, PageQuery{After: ProjectCursorKey(first[1]), Limit: 2}))
	if err != nil || slugs(next) != "[charlie delta]" {
		t.Fatalf("second page: %s %v", slugs(next), err)
	}
	// A cursor a client made up is read as a slug with the nil id, so the
	// listing resumes somewhere sensible rather than failing.
	if made, _, err := rowsOf(st.ListProjects(ctx, ProjectFilter{}, PageQuery{After: "bravo", Limit: 100})); err != nil || slugs(made) != "[bravo charlie delta]" {
		t.Fatalf("invented cursor: %s %v", slugs(made), err)
	}

	if n, err := st.CountProjects(ctx); err != nil || n != 4 {
		t.Fatalf("count projects: %d %v", n, err)
	}
	if n, err := st.CountEnvironments(ctx); err != nil || n != 4 {
		t.Fatalf("count environments: %d %v", n, err)
	}
}

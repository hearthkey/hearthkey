// Package projects is the service behind the project and environment API:
// it validates names and slugs, keeps a project and its environments
// consistent, and records every change with the audit sink. It is also where
// a path's {project} and {env} segments become rows, so every route below
// them works inside one environment and can see nothing outside it.
package projects

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

var (
	// ErrProjectNotFound answers an unknown, deleted or invisible project.
	ErrProjectNotFound = apierr.New("project_not_found", "no such project")
	// ErrProjectSlugTaken answers a slug another live project holds.
	ErrProjectSlugTaken = apierr.New("project_slug_taken", "a project with that slug already exists")
	// ErrEnvironmentNotFound answers an unknown or deleted environment.
	ErrEnvironmentNotFound = apierr.New("environment_not_found", "no such environment")
	// ErrEnvironmentSlugTaken answers a slug another live environment of the
	// same project holds.
	ErrEnvironmentSlugTaken = apierr.New("environment_slug_taken", "an environment with that slug already exists in this project")
	// ErrConfirmationMismatch answers a destructive request whose confirm
	// parameter does not repeat the slug.
	ErrConfirmationMismatch = apierr.New("confirmation_mismatch", "the confirmation does not match")
	// ErrTooManyEnvironments answers a create asking for more environments
	// than one project may hold.
	ErrTooManyEnvironments = apierr.New("too_many_environments", fmt.Sprintf("a project may have at most %d environments", MaxEnvironments)).
				With(map[string]any{"max": MaxEnvironments})
)

// MaxEnvironments bounds how many environments one project may hold. They
// are a grid column each in the UI and a dimension of every access rule, so
// the list is small by design; nothing about the schema needs the bound.
const MaxEnvironments = 50

// DefaultEnvironments are the three a project starts with when the request
// names none: the same three Infisical creates.
var DefaultEnvironments = []store.NewEnvironment{
	{Name: "Development", Slug: "dev"},
	{Name: "Staging", Slug: "staging"},
	{Name: "Production", Slug: "prod"},
}

// Service manages projects and environments.
type Service struct {
	st    *store.Store
	audit audit.Sink
	now   func() time.Time
}

// NewService wires the store and the audit sink every write reports to.
func NewService(st *store.Store, sink audit.Sink) *Service {
	return &Service{st: st, audit: sink, now: time.Now}
}

// Project is a project with its environments, which is how every route
// returns one.
type Project struct {
	model.Project
	Environments []model.Environment
}

// CreateInput is a request to create a project. An empty Slug is suggested
// from the name. Environments, when empty, is DefaultEnvironments, unless
// EnvironmentsFrom names a project to copy the environment list from.
type CreateInput struct {
	Name             string
	Slug             string
	Description      string
	Environments     []store.NewEnvironment
	EnvironmentsFrom string
}

// PatchInput changes a project. A nil field is left alone.
type PatchInput struct {
	Name        *string
	Slug        *string
	Description *string
}

// EnvironmentInput creates or changes an environment. A nil field is left
// alone; on create, Name and Slug are required and a nil Position appends.
type EnvironmentInput struct {
	Name     *string
	Slug     *string
	Position *int
	// RewriteRules asks for the roles and privileges that name the old slug
	// to be rewritten with it. Nothing names a slug yet, so it is accepted
	// and ignored until custom roles exist.
	RewriteRules bool
}

// Create makes a project, its environments and, once memberships exist, an
// admin membership for the caller, in one transaction.
func (s *Service) Create(ctx context.Context, c auth.Caller, in CreateInput) (Project, error) {
	name, err := model.NormalizeName(in.Name)
	if err != nil {
		return Project{}, err
	}
	description, err := model.NormalizeDescription(in.Description)
	if err != nil {
		return Project{}, err
	}
	slug := in.Slug
	if slug == "" {
		slug = model.SlugFrom(name)
	}
	if err := model.ValidateSlug(slug); err != nil {
		return Project{}, err
	}

	envs, err := s.environmentsFor(ctx, in)
	if err != nil {
		return Project{}, err
	}

	project, created, err := s.st.CreateProject(ctx, store.NewProject{
		Name: name, Slug: slug, Description: description, CreatedBy: c.Principal.ID, Environments: envs,
	})
	switch {
	case errors.Is(err, store.ErrConflict):
		return Project{}, ErrProjectSlugTaken
	case err != nil:
		return Project{}, fmt.Errorf("create project: %w", err)
	}
	s.record(ctx, c, audit.ProjectCreated, project.ID, "")
	for _, env := range created {
		s.record(ctx, c, audit.EnvironmentCreated, project.ID, env.Slug)
	}
	return Project{Project: project, Environments: created}, nil
}

// environmentsFor resolves the environment list a create asks for: the ones
// given, the ones of another project, or the three defaults.
func (s *Service) environmentsFor(ctx context.Context, in CreateInput) ([]store.NewEnvironment, error) {
	envs := in.Environments
	switch {
	case len(envs) > 0:
	case in.EnvironmentsFrom != "":
		from, err := s.resolve(ctx, in.EnvironmentsFrom)
		if err != nil {
			return nil, err
		}
		list, err := s.st.ListEnvironments(ctx, from.ID)
		if err != nil {
			return nil, fmt.Errorf("list environments: %w", err)
		}
		for _, e := range list {
			envs = append(envs, store.NewEnvironment{Name: e.Name, Slug: e.Slug})
		}
	default:
		envs = slices.Clone(DefaultEnvironments)
	}
	if len(envs) > MaxEnvironments {
		return nil, ErrTooManyEnvironments
	}
	seen := make(map[string]bool, len(envs))
	for i, e := range envs {
		name, err := model.NormalizeName(e.Name)
		if err != nil {
			return nil, err
		}
		slug := e.Slug
		if slug == "" {
			slug = model.SlugFrom(name)
		}
		if err := model.ValidateSlug(slug); err != nil {
			return nil, err
		}
		if seen[slug] {
			return nil, ErrEnvironmentSlugTaken
		}
		seen[slug] = true
		envs[i] = store.NewEnvironment{Name: name, Slug: slug}
	}
	return envs, nil
}

// Get returns a project and its environments. ref is an id or a slug.
func (s *Service) Get(ctx context.Context, ref string) (Project, error) {
	project, err := s.resolve(ctx, ref)
	if err != nil {
		return Project{}, err
	}
	return s.withEnvironments(ctx, project)
}

// List returns one page of projects in slug order and the cursor for the
// page after it, each with its environments. Deleted projects appear only
// when includeDeleted is set.
func (s *Service) List(ctx context.Context, includeDeleted bool, page httpx.Page) ([]Project, string, error) {
	rows, err := s.st.ListProjects(ctx, includeDeleted, page.After, page.Rows())
	if err != nil {
		return nil, "", fmt.Errorf("list projects: %w", err)
	}
	rows, next := httpx.NextCursor(rows, page, store.ProjectCursorKey)
	ids := make([]uuid.UUID, 0, len(rows))
	for _, p := range rows {
		ids = append(ids, p.ID)
	}
	byProject, err := s.st.ListEnvironmentsOf(ctx, ids)
	if err != nil {
		return nil, "", fmt.Errorf("list environments: %w", err)
	}
	list := make([]Project, 0, len(rows))
	for _, p := range rows {
		list = append(list, Project{Project: p, Environments: byProject[p.ID]})
	}
	return list, next, nil
}

// Patch changes a project's name, slug and/or description.
func (s *Service) Patch(ctx context.Context, c auth.Caller, ref string, in PatchInput) (Project, error) {
	project, err := s.resolve(ctx, ref)
	if err != nil {
		return Project{}, err
	}
	if in.Name != nil {
		name, err := model.NormalizeName(*in.Name)
		if err != nil {
			return Project{}, err
		}
		in.Name = &name
	}
	if in.Slug != nil {
		if err := model.ValidateSlug(*in.Slug); err != nil {
			return Project{}, err
		}
	}
	if in.Description != nil {
		description, err := model.NormalizeDescription(*in.Description)
		if err != nil {
			return Project{}, err
		}
		in.Description = &description
	}
	updated, err := s.st.UpdateProject(ctx, project.ID, in.Name, in.Slug, in.Description)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Project{}, ErrProjectNotFound
	case errors.Is(err, store.ErrConflict):
		return Project{}, ErrProjectSlugTaken
	case err != nil:
		return Project{}, fmt.Errorf("update project: %w", err)
	}
	s.record(ctx, c, audit.ProjectUpdated, updated.ID, "")
	return s.withEnvironments(ctx, updated)
}

// Delete soft-deletes a project once confirm repeats its slug. Every route
// answers project_not_found at once and the slug is free again; nothing is
// destroyed until a purge.
func (s *Service) Delete(ctx context.Context, c auth.Caller, ref, confirm string) error {
	project, err := s.resolve(ctx, ref)
	if err != nil {
		return err
	}
	if confirm != project.Slug {
		return ErrConfirmationMismatch
	}
	switch err := s.st.SoftDeleteProject(ctx, project.ID, s.now()); {
	case errors.Is(err, store.ErrNotFound):
		return ErrProjectNotFound
	case err != nil:
		return fmt.Errorf("delete project: %w", err)
	}
	s.record(ctx, c, audit.ProjectDeleted, project.ID, "")
	return nil
}

// Restore brings a deleted project back, under a new slug when one is given
// because the old one has been taken since.
func (s *Service) Restore(ctx context.Context, c auth.Caller, ref string, slug *string) (Project, error) {
	project, err := s.resolveDeleted(ctx, ref)
	if err != nil {
		return Project{}, err
	}
	if slug != nil {
		if err := model.ValidateSlug(*slug); err != nil {
			return Project{}, err
		}
	}
	restored, err := s.st.RestoreProject(ctx, project.ID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Project{}, ErrProjectNotFound
	case errors.Is(err, store.ErrConflict):
		return Project{}, ErrProjectSlugTaken
	case err != nil:
		return Project{}, fmt.Errorf("restore project: %w", err)
	}
	s.record(ctx, c, audit.ProjectRestored, restored.ID, "")
	return s.withEnvironments(ctx, restored)
}

// Purge destroys a deleted project and everything inside it, ciphertext
// included, once confirm repeats its slug. It is the only operation in this
// design that does.
func (s *Service) Purge(ctx context.Context, c auth.Caller, ref, confirm string) error {
	project, err := s.resolveDeleted(ctx, ref)
	if err != nil {
		return err
	}
	if confirm != project.Slug {
		return ErrConfirmationMismatch
	}
	switch err := s.st.PurgeProject(ctx, project.ID); {
	case errors.Is(err, store.ErrNotFound):
		return ErrProjectNotFound
	case err != nil:
		return fmt.Errorf("purge project: %w", err)
	}
	s.record(ctx, c, audit.ProjectPurged, project.ID, "")
	return nil
}

// ListEnvironments returns a project's environments in position order.
func (s *Service) ListEnvironments(ctx context.Context, ref string) ([]model.Environment, error) {
	project, err := s.resolve(ctx, ref)
	if err != nil {
		return nil, err
	}
	list, err := s.st.ListEnvironments(ctx, project.ID)
	if err != nil {
		return nil, fmt.Errorf("list environments: %w", err)
	}
	return list, nil
}

// CreateEnvironment adds an environment to a project, appending it unless
// the request asks for a position.
func (s *Service) CreateEnvironment(ctx context.Context, c auth.Caller, ref string, in EnvironmentInput) (model.Environment, error) {
	project, err := s.resolve(ctx, ref)
	if err != nil {
		return model.Environment{}, err
	}
	if in.Name == nil {
		return model.Environment{}, model.ErrNameEmpty
	}
	name, err := model.NormalizeName(*in.Name)
	if err != nil {
		return model.Environment{}, err
	}
	slug := ""
	if in.Slug != nil {
		slug = *in.Slug
	}
	if slug == "" {
		slug = model.SlugFrom(name)
	}
	if err := model.ValidateSlug(slug); err != nil {
		return model.Environment{}, err
	}
	existing, err := s.st.ListEnvironments(ctx, project.ID)
	if err != nil {
		return model.Environment{}, fmt.Errorf("list environments: %w", err)
	}
	if len(existing) >= MaxEnvironments {
		return model.Environment{}, ErrTooManyEnvironments
	}
	env, err := s.st.CreateEnvironment(ctx, project.ID, name, slug, in.Position)
	switch {
	case errors.Is(err, store.ErrConflict):
		return model.Environment{}, ErrEnvironmentSlugTaken
	case err != nil:
		return model.Environment{}, fmt.Errorf("create environment: %w", err)
	}
	s.record(ctx, c, audit.EnvironmentCreated, project.ID, env.Slug)
	return env, nil
}

// PatchEnvironment renames, re-slugs and/or repositions an environment. A
// re-slug will need rewriteRules once roles and privileges can name a slug;
// nothing does yet, so the flag is accepted and ignored.
func (s *Service) PatchEnvironment(ctx context.Context, c auth.Caller, ref, slug string, in EnvironmentInput) (model.Environment, error) {
	project, err := s.resolve(ctx, ref)
	if err != nil {
		return model.Environment{}, err
	}
	if in.Name != nil {
		name, err := model.NormalizeName(*in.Name)
		if err != nil {
			return model.Environment{}, err
		}
		in.Name = &name
	}
	if in.Slug != nil {
		if err := model.ValidateSlug(*in.Slug); err != nil {
			return model.Environment{}, err
		}
	}
	env, err := s.st.UpdateEnvironment(ctx, project.ID, slug, in.Name, in.Slug, in.Position)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Environment{}, ErrEnvironmentNotFound
	case errors.Is(err, store.ErrConflict):
		return model.Environment{}, ErrEnvironmentSlugTaken
	case err != nil:
		return model.Environment{}, fmt.Errorf("update environment: %w", err)
	}
	s.record(ctx, c, audit.EnvironmentUpdated, project.ID, env.Slug)
	return env, nil
}

// DeleteEnvironment soft-deletes an environment once confirm repeats its
// slug. Identities reading from it start getting environment_not_found at
// once; its secrets stay in the database until the project is purged.
func (s *Service) DeleteEnvironment(ctx context.Context, c auth.Caller, ref, slug, confirm string) error {
	project, err := s.resolve(ctx, ref)
	if err != nil {
		return err
	}
	if confirm != slug {
		return ErrConfirmationMismatch
	}
	switch err := s.st.SoftDeleteEnvironment(ctx, project.ID, slug, s.now()); {
	case errors.Is(err, store.ErrNotFound):
		return ErrEnvironmentNotFound
	case err != nil:
		return fmt.Errorf("delete environment: %w", err)
	}
	s.record(ctx, c, audit.EnvironmentDeleted, project.ID, slug)
	return nil
}

// Locate turns a {project} and {env} pair from a path into the rows behind
// them, which is what every route below an environment works with.
func (s *Service) Locate(ctx context.Context, ref, slug string) (model.Project, model.Environment, error) {
	project, err := s.resolve(ctx, ref)
	if err != nil {
		return model.Project{}, model.Environment{}, err
	}
	env, err := s.st.GetEnvironment(ctx, project.ID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Project{}, model.Environment{}, ErrEnvironmentNotFound
	case err != nil:
		return model.Project{}, model.Environment{}, fmt.Errorf("get environment: %w", err)
	}
	return project, env, nil
}

// resolve looks up a live project by id or slug. A ref that is neither is
// project_not_found, like one that does not exist.
func (s *Service) resolve(ctx context.Context, ref string) (model.Project, error) {
	return s.get(ctx, ref, false)
}

// resolveDeleted looks up a project that has been soft-deleted, for restore
// and purge. A live one is not found there.
func (s *Service) resolveDeleted(ctx context.Context, ref string) (model.Project, error) {
	project, err := s.get(ctx, ref, true)
	if err != nil {
		return model.Project{}, err
	}
	if project.DeletedAt == nil {
		return model.Project{}, ErrProjectNotFound
	}
	return project, nil
}

func (s *Service) get(ctx context.Context, ref string, includeDeleted bool) (model.Project, error) {
	if ref == "" {
		return model.Project{}, ErrProjectNotFound
	}
	if _, err := uuid.Parse(ref); err != nil {
		if err := model.ValidateSlug(ref); err != nil {
			return model.Project{}, ErrProjectNotFound
		}
	}
	project, err := s.st.GetProject(ctx, ref, includeDeleted)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Project{}, ErrProjectNotFound
	case err != nil:
		return model.Project{}, fmt.Errorf("get project: %w", err)
	}
	return project, nil
}

func (s *Service) withEnvironments(ctx context.Context, project model.Project) (Project, error) {
	envs, err := s.st.ListEnvironments(ctx, project.ID)
	if err != nil {
		return Project{}, fmt.Errorf("list environments: %w", err)
	}
	return Project{Project: project, Environments: envs}, nil
}

// record reports one change to the audit sink: who, what, which project and,
// where one applies, which environment.
func (s *Service) record(ctx context.Context, c auth.Caller, action string, projectID uuid.UUID, environment string) {
	s.audit.Record(ctx, audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: projectID, Environment: environment, At: s.now(),
	})
}

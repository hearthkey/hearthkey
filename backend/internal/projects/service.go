// Package projects is the service behind the project and environment API:
// it validates names and slugs, keeps a project and its environments
// consistent, and records every change with the audit sink. It is also where
// a path's {project} and {env} segments become rows, so every route below
// them works inside one environment and can see nothing outside it.
package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/license"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/organizations"
	"github.com/hearthkey/hearthkey/backend/internal/store"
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
	// ErrTooManyEnvironments answers a create asking for more environments
	// than one project may hold.
	ErrTooManyEnvironments = apierr.New("too_many_environments", fmt.Sprintf("a project may have at most %d environments", MaxEnvironments)).
				With(map[string]any{"max": MaxEnvironments})
	// ErrEnvironmentSlugInUse answers re-slugging an environment that the
	// project's rules name, without asking for them to be rewritten, or that
	// its organization's rules name, which a project's rename never rewrites.
	// Its params count the documents of each kind that would change meaning.
	ErrEnvironmentSlugInUse = apierr.New("environment_slug_in_use",
		"roles or privileges in this project name that environment slug")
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
	// lic answers whether organizations may grow: adding an external member
	// to a project an organization owns is growth. The community answer is
	// no.
	lic license.Features
	now func() time.Time
}

// NewService wires the store and the audit sink every write reports to.
func NewService(st *store.Store, sink audit.Sink) *Service {
	return &Service{st: st, audit: sink, lic: license.Community{}, now: time.Now}
}

// UseLicense wires the licence's feature checks in place of the community
// answer.
func (s *Service) UseLicense(f license.Features) {
	if f != nil {
		s.lic = f
	}
}

// Organization looks a live organization up by id or slug, for a request
// that names one as the owner of something; anything that is not one is
// organization_not_found.
func (s *Service) Organization(ctx context.Context, ref string) (model.Organization, error) {
	if _, err := uuid.Parse(ref); err != nil && model.ValidateSlug(ref) != nil {
		return model.Organization{}, organizations.ErrNotFound
	}
	org, err := s.st.GetOrganization(ctx, ref, false)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Organization{}, organizations.ErrNotFound
	case err != nil:
		return model.Organization{}, fmt.Errorf("get organization: %w", err)
	}
	return org, nil
}

// Project is a project with its environments, which is how every route
// returns one.
type Project struct {
	model.Project
	Environments []model.Environment
	// Organization names the organization that owns the project, nil for an
	// instance-level one.
	Organization *model.OrganizationRef
}

// ProjectInput is a request to create a project. An empty Slug is suggested
// from the name. Environments, when empty, is DefaultEnvironments, unless
// EnvironmentsFrom names a project to copy the environment list from.
type ProjectInput struct {
	Name        string
	Slug        string
	Description string
	// Color, when empty, is chosen at random from model.ProjectColors.
	Color            model.ProjectColor
	Environments     []store.NewEnvironment
	EnvironmentsFrom string
	// Organization is the organization the project is created in, nil for an
	// instance-level one. The caller has already been allowed to place a
	// project there.
	Organization *model.OrganizationRef
}

// ProjectPatch changes a project. A nil field is left alone.
type ProjectPatch struct {
	Name        *string
	Slug        *string
	Description *string
	// SecretOverwrite is what a write that adds a key does when it is there.
	SecretOverwrite *model.SecretOverwrite
	// DefaultEnvironments is the whole set of environment slugs a new secret
	// is offered in; empty leaves the choice to the client.
	DefaultEnvironments *[]string
	// Color is the project's chip in the UI.
	Color *model.ProjectColor
}

// EnvironmentInput creates or changes an environment. A nil field is left
// alone; on create, Name and Slug are required and a nil Position appends.
type EnvironmentInput struct {
	Name     *string
	Slug     *string
	Position *int
	// RewriteRules asks for the roles and privileges that name the old slug
	// to be rewritten with it. Without it, a rename that would change what
	// the rules match is refused rather than done quietly.
	RewriteRules bool
}

// Create makes a project, its environments and an admin membership for the
// caller, in one transaction: there is no moment at which a project exists
// that nobody administers.
func (s *Service) Create(ctx context.Context, c auth.Caller, in ProjectInput) (Project, error) {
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
	color := in.Color
	if color == "" {
		color = model.ProjectColors[rand.IntN(len(model.ProjectColors))] //nolint:gosec // a chip colour, not a secret
	}
	if !color.Valid() {
		return Project{}, auth.ErrSettingInvalid.With(map[string]any{"setting": "color"})
	}

	envs, err := s.environmentsFor(ctx, in)
	if err != nil {
		return Project{}, err
	}

	var organization *uuid.UUID
	if in.Organization != nil {
		organization = &in.Organization.ID
	}
	project, created, err := s.st.CreateProject(ctx, store.NewProject{
		Name: name, Slug: slug, Description: description, CreatedBy: c.Principal.ID, Color: color, Environments: envs,
		CreatorRole: string(authz.RoleAdmin), OrganizationID: organization,
	})
	switch {
	case errors.Is(err, store.ErrConflict):
		return Project{}, ErrProjectSlugTaken
	case err != nil:
		return Project{}, fmt.Errorf("create project: %w", err)
	}
	s.record(ctx, c, audit.ProjectCreated, project, "")
	for _, env := range created {
		s.record(ctx, c, audit.EnvironmentCreated, project, env.Slug)
	}
	return Project{Project: project, Environments: created, Organization: in.Organization}, nil
}

// environmentsFor resolves the environment list a create asks for: the ones
// given, the ones of another project, or the three defaults.
func (s *Service) environmentsFor(ctx context.Context, in ProjectInput) ([]store.NewEnvironment, error) {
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

// List returns one page of projects in slug order, each with its
// environments, the cursor for the page after it and how many projects the
// filter selects. The filter is what the caller
// may see: their own projects, or, for an instance administrator who asked,
// every project including the deleted ones.
func (s *Service) List(ctx context.Context, filter store.ProjectFilter, page httpx.Page) (httpx.Listing[Project], error) {
	if filter.At.IsZero() {
		filter.At = s.now()
	}
	got, err := s.st.ListProjects(ctx, filter, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[Project]{}, fmt.Errorf("list projects: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.ProjectCursorKey)
	ids := make([]uuid.UUID, 0, len(l.Rows))
	for _, p := range l.Rows {
		ids = append(ids, p.ID)
	}
	byProject, err := s.st.ListEnvironmentsOf(ctx, ids)
	if err != nil {
		return httpx.Listing[Project]{}, fmt.Errorf("list environments: %w", err)
	}
	owners, err := s.organizationsOf(ctx, l.Rows)
	if err != nil {
		return httpx.Listing[Project]{}, err
	}
	list := make([]Project, 0, len(l.Rows))
	for _, p := range l.Rows {
		list = append(list, Project{Project: p, Environments: byProject[p.ID], Organization: owners(p)})
	}
	return httpx.ListingOf(l, list), nil
}

// Patch changes a project's name, slug, description and settings. Its
// organization is a move of its own, SetOrganization.
func (s *Service) Patch(ctx context.Context, c auth.Caller, ref string, in ProjectPatch) (Project, error) {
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
	if in.SecretOverwrite != nil && !in.SecretOverwrite.Valid() {
		return Project{}, auth.ErrSettingInvalid.With(map[string]any{"setting": "secretOverwrite"})
	}
	if in.Color != nil && !in.Color.Valid() {
		return Project{}, auth.ErrSettingInvalid.With(map[string]any{"setting": "color"})
	}
	if in.DefaultEnvironments != nil {
		envs, err := s.st.ListEnvironments(ctx, project.ID)
		if err != nil {
			return Project{}, fmt.Errorf("list environments: %w", err)
		}
		for _, slug := range *in.DefaultEnvironments {
			if !slices.ContainsFunc(envs, func(e model.Environment) bool { return e.Slug == slug }) {
				return Project{}, auth.ErrSettingInvalid.With(map[string]any{"setting": "defaultEnvironments"})
			}
		}
	}
	updated, err := s.st.UpdateProject(ctx, project.ID, store.ProjectUpdate{
		Name: in.Name, Slug: in.Slug, Description: in.Description,
		SecretOverwrite: in.SecretOverwrite, Color: in.Color, SecretDefaults: in.DefaultEnvironments,
	})
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Project{}, ErrProjectNotFound
	case errors.Is(err, store.ErrConflict):
		return Project{}, ErrProjectSlugTaken
	case err != nil:
		return Project{}, fmt.Errorf("update project: %w", err)
	}
	s.record(ctx, c, audit.ProjectUpdated, updated, "")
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
		return model.ErrConfirmationMismatch
	}
	switch err := s.st.SoftDeleteProject(ctx, project.ID, s.now()); {
	case errors.Is(err, store.ErrNotFound):
		return ErrProjectNotFound
	case err != nil:
		return fmt.Errorf("delete project: %w", err)
	}
	s.record(ctx, c, audit.ProjectDeleted, project, "")
	return nil
}

// Restore brings a deleted project back, under a new slug when one is given
// because the old one has been taken since.
func (s *Service) Restore(ctx context.Context, c auth.Caller, ref string, slug *string) (Project, error) {
	project, err := s.resolveDeleted(ctx, ref)
	if err != nil {
		return Project{}, err
	}
	// A project whose organization has been deleted would come back inside
	// an organization every route answers organization_not_found for, so it
	// does not come back until the organization does; its owner can restore
	// that first, or purge it, which lets the project go to the instance.
	if project.OrganizationID != nil {
		if _, err := s.st.GetOrganization(ctx, project.OrganizationID.String(), false); errors.Is(err, store.ErrNotFound) {
			return Project{}, organizations.ErrNotFound
		} else if err != nil {
			return Project{}, fmt.Errorf("get organization: %w", err)
		}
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
	s.record(ctx, c, audit.ProjectRestored, restored, "")
	return s.withEnvironments(ctx, restored)
}

// Purge destroys a deleted project and everything inside it, ciphertext
// included, once confirm repeats its slug. It is the only operation that
// does.
func (s *Service) Purge(ctx context.Context, c auth.Caller, ref, confirm string) error {
	project, err := s.resolveDeleted(ctx, ref)
	if err != nil {
		return err
	}
	if confirm != project.Slug {
		return model.ErrConfirmationMismatch
	}
	switch err := s.st.PurgeProject(ctx, project.ID); {
	case errors.Is(err, store.ErrNotFound):
		return ErrProjectNotFound
	case err != nil:
		return fmt.Errorf("purge project: %w", err)
	}
	s.record(ctx, c, audit.ProjectPurged, project, "")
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
	s.record(ctx, c, audit.EnvironmentCreated, project, env.Slug)
	return env, nil
}

// PatchEnvironment renames, re-slugs and/or repositions an environment. A rule
// names an environment by its slug, so re-slugging one that rules mention is
// refused with environment_slug_in_use and the counts, unless the request
// carries rewriteRules, which rewrites them in the same transaction.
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
	env, err := s.st.UpdateEnvironment(ctx, project.ID, slug, in.Name, in.Slug, in.Position, s.rulesNaming(slug, in))
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Environment{}, ErrEnvironmentNotFound
	case errors.Is(err, store.ErrConflict):
		return model.Environment{}, ErrEnvironmentSlugTaken
	case err != nil:
		return model.Environment{}, fmt.Errorf("update environment: %w", err)
	}
	s.record(ctx, c, audit.EnvironmentUpdated, project, env.Slug)
	return env, nil
}

// rulesNaming is the check a re-slug runs, as the store's transaction runs it:
// which of the project's roles and privileges, and of the documents its
// organization applies in it, name the old slug. Without rewriteRules it
// refuses, with the counts, because renaming would silently change what those
// rules match; with it, the project's own rewritten documents go back in the
// same transaction as the rename. The organization's are never rewritten from
// here: they name the slug in every project it owns, and a project's
// administrator may not change them, so while one names the old slug the
// rename is refused, rewriteRules or not — renaming a guardrail's environment
// would otherwise walk the project out from under it. It is the one place a
// stored document is opened outside a permission decision, and it opens it
// through internal/authz.
func (s *Service) rulesNaming(slug string, in EnvironmentInput) store.RewriteFunc {
	if in.Slug == nil || *in.Slug == slug {
		return nil
	}
	return func(docs []store.RuleDocument) ([]store.RuleDocument, error) {
		counts := map[string]int{}
		rewrites := make([]store.RuleDocument, 0, len(docs))
		for _, d := range docs {
			var document authz.Document
			if err := json.Unmarshal(d.Permissions, &document); err != nil {
				return nil, fmt.Errorf("read permissions: %w", err)
			}
			rewritten, changed := authz.RewriteEnvironment(document, slug, *in.Slug)
			if !changed {
				continue
			}
			counts[d.Kind]++
			raw, err := json.Marshal(rewritten)
			if err != nil {
				return nil, fmt.Errorf("write permissions: %w", err)
			}
			rewrites = append(rewrites, store.RuleDocument{Kind: d.Kind, ID: d.ID, Permissions: raw})
		}
		if len(rewrites) == 0 {
			return nil, nil
		}
		inherited := counts[store.RuleDocumentOrganizationRole] + counts[store.RuleDocumentOrganizationPrivilege] + counts[store.RuleDocumentGuardrail]
		if !in.RewriteRules || inherited > 0 {
			return nil, ErrEnvironmentSlugInUse.With(map[string]any{
				"roles": counts[store.RuleDocumentRole], "privileges": counts[store.RuleDocumentPrivilege],
				"organizationRoles":      counts[store.RuleDocumentOrganizationRole],
				"organizationPrivileges": counts[store.RuleDocumentOrganizationPrivilege],
				"guardrails":             counts[store.RuleDocumentGuardrail],
			})
		}
		return rewrites, nil
	}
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
		return model.ErrConfirmationMismatch
	}
	switch err := s.st.SoftDeleteEnvironment(ctx, project.ID, slug, s.now()); {
	case errors.Is(err, store.ErrNotFound):
		return ErrEnvironmentNotFound
	case err != nil:
		return fmt.Errorf("delete environment: %w", err)
	}
	s.record(ctx, c, audit.EnvironmentDeleted, project, slug)
	return nil
}

// Project turns a {project} segment from a path into the row behind it. It is
// the first thing every project-scoped route does, because what the caller may
// do there is resolved against the project's id.
func (s *Service) Project(ctx context.Context, ref string) (model.Project, error) {
	return s.resolve(ctx, ref)
}

// Environment turns an {env} segment into the row behind it, inside the
// project already resolved. The pair is the only way rows below an environment
// are reached, so nothing in one project or environment can be named from
// another.
func (s *Service) Environment(ctx context.Context, projectID uuid.UUID, slug string) (model.Environment, error) {
	env, err := s.st.GetEnvironment(ctx, projectID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Environment{}, ErrEnvironmentNotFound
	case err != nil:
		return model.Environment{}, fmt.Errorf("get environment: %w", err)
	}
	return env, nil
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
	owners, err := s.organizationsOf(ctx, []model.Project{project})
	if err != nil {
		return Project{}, err
	}
	return Project{Project: project, Environments: envs, Organization: owners(project)}, nil
}

// organizationsOf names the organizations that own a page of projects, in one
// query, and answers a lookup from a project to its owner's ref.
func (s *Service) organizationsOf(ctx context.Context, list []model.Project) (func(model.Project) *model.OrganizationRef, error) {
	ids := make([]uuid.UUID, 0, len(list))
	for _, p := range list {
		if p.OrganizationID != nil && !slices.Contains(ids, *p.OrganizationID) {
			ids = append(ids, *p.OrganizationID)
		}
	}
	refs, err := s.st.OrganizationRefs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("organization refs: %w", err)
	}
	return func(p model.Project) *model.OrganizationRef {
		if p.OrganizationID == nil {
			return nil
		}
		if ref, ok := refs[*p.OrganizationID]; ok {
			return &ref
		}
		return nil
	}, nil
}

// SetOrganization moves a project into an organization, or out of one to the
// instance with nil, and records project.organization_changed under the
// organization it left and the one it joined. Whether the caller may is
// settled before the call; moving it where it already is changes nothing and
// records nothing.
func (s *Service) SetOrganization(ctx context.Context, c auth.Caller, project model.Project, to *uuid.UUID) (Project, error) {
	from := project.OrganizationID
	if (from == nil && to == nil) || (from != nil && to != nil && *from == *to) {
		return s.withEnvironments(ctx, project)
	}
	moved, err := s.st.SetProjectOrganization(ctx, project.ID, to)
	var held store.OrganizationRolesHeld
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Project{}, ErrProjectNotFound
	case errors.As(err, &held):
		return Project{}, ErrRoleInUse.With(map[string]any{"count": held.Count})
	case err != nil:
		return Project{}, fmt.Errorf("move project: %w", err)
	}
	e := audit.Event{
		Action: audit.ProjectOrganizationChanged, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: moved.ID, At: s.now(),
	}
	if to != nil {
		e.OrganizationID = *to
	}
	if from != nil {
		e.FromOrganizationID = *from
	}
	s.audit.Record(ctx, e)
	return s.withEnvironments(ctx, moved)
}

// record reports one change to the audit sink: who, what, which project and
// the organization that owns it, and where one applies, which environment.
func (s *Service) record(ctx context.Context, c auth.Caller, action string, project model.Project, environment string) {
	e := audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: project.ID, Environment: environment, At: s.now(),
	}
	if project.OrganizationID != nil {
		e.OrganizationID = *project.OrganizationID
	}
	s.audit.Record(ctx, e)
}

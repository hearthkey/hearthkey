// Package organizations is the enterprise organization layer: the service
// behind the /organizations routes, the door at an organization's projects,
// what organizations require at sign-in, and whether a project may be placed
// in or moved out of one. It implements the seam internal/organizations
// defines, and cmd/hearthkey-server wires it in; no open package imports this
// one.
//
// It reads and writes through internal/store and decides through
// internal/authz, like the open services: no SQL lives here and no role is
// inspected here. A licence that does not let organizations grow refuses
// creating one, joining one and placing a project in one, and nothing else:
// access, enforcement and every way out keep working whatever the licence
// says.
package organizations

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/license"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/organizations"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// Options are what the service is built from.
type Options struct {
	Store *store.Store
	// Audit records every change; nil writes to the log.
	Audit audit.Sink
	// License answers whether organizations may grow; nil is the community
	// answer, no.
	License license.Features
	Log     *slog.Logger
}

// Service is the organization layer.
type Service struct {
	st    *store.Store
	audit audit.Sink
	lic   license.Features
	log   *slog.Logger
	now   func() time.Time
}

var (
	_ organizations.Layer      = (*Service)(nil)
	_ authz.OrganizationGrants = (*Service)(nil)
)

// New builds the service.
func New(o Options) *Service {
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Audit == nil {
		o.Audit = audit.NewLogSink(o.Log)
	}
	if o.License == nil {
		o.License = license.Community{}
	}
	return &Service{st: o.Store, audit: o.Audit, lic: o.License, log: o.Log, now: time.Now}
}

// Organization is an organization with what the service derives for the caller
// who asked: where they stand in it, what it owns, who made it and, on an
// instance administrator's listing, who administers it.
type Organization struct {
	model.Organization
	Standing  authz.OrganizationResolution
	Counts    model.OrganizationCounts
	CreatedBy *model.User
	Admins    []model.User
}

// Access is where a caller stands at one live organization they may be told
// about, once they are through its door.
type Access struct {
	Organization  model.Organization
	Standing      authz.OrganizationResolution
	InstanceAdmin bool
}

// OrganizationStanding implements authz.OrganizationGrants: where a principal
// stands in one organization now, read from the store and never cached.
func (s *Service) OrganizationStanding(ctx context.Context, org uuid.UUID, p model.Principal) (authz.Standing, error) {
	return s.st.OrganizationStanding(ctx, org, p, s.now())
}

// Access resolves an {org} segment and the caller's standing there. An unknown
// or deleted organization, and one the caller holds no membership of and does
// not administer the instance, are the same answer, organization_not_found, so
// a slug cannot be probed. A caller who may be told is then asked at the door:
// a policy that binds everyone acting inside the organization binds its own
// routes as much as its projects.
func (s *Service) Access(ctx context.Context, c auth.Caller, ref string, instanceAdmin bool) (Access, error) {
	org, err := s.resolve(ctx, ref, false)
	if err != nil {
		return Access{}, err
	}
	standing, err := authz.ResolveOrganization(ctx, s, org.ID, c.Principal)
	if err != nil {
		return Access{}, fmt.Errorf("resolve organization: %w", err)
	}
	if !standing.Member && !instanceAdmin {
		return Access{}, organizations.ErrNotFound
	}
	if err := s.enter(ctx, c, org.ID); err != nil {
		return Access{}, err
	}
	return Access{Organization: org, Standing: standing, InstanceAdmin: instanceAdmin}, nil
}

// enter is the door at one organization: nil, or the refusal its policy gives
// this session.
func (s *Service) enter(ctx context.Context, c auth.Caller, org uuid.UUID) error {
	policies, err := s.DoorPolicies(ctx, c.Principal, []uuid.UUID{org})
	if err != nil {
		return err
	}
	return policies[org].Refusal(c.Token, s.now())
}

// DoorPolicies implements authz.Door: each organization's two-step
// requirement, and whether it applies to this principal given the
// organization roles they hold there. Policy binds everyone acting inside the
// organization however their access arrived, so an organization the principal
// holds no membership of is answered too, with no roles.
func (s *Service) DoorPolicies(ctx context.Context, p model.Principal, orgs []uuid.UUID) (map[uuid.UUID]authz.DoorPolicy, error) {
	rows, err := s.st.OrganizationPolicies(ctx, p, orgs, s.now())
	if err != nil {
		return nil, fmt.Errorf("organization policies: %w", err)
	}
	out := make(map[uuid.UUID]authz.DoorPolicy, len(rows))
	for _, r := range rows {
		out[r.Organization.ID] = authz.DoorPolicy{
			Organization:       r.Organization,
			RequiresMfa:        authz.OrganizationRequiresMfa(r.RequireMFA, r.Roles),
			SessionMaxLifetime: r.SessionMaxLifetime,
			IdentityTokenTTL:   r.IdentityTokenTTL,
		}
	}
	return out, nil
}

// SignInRequiresMFA implements auth.OrganizationPolicy: whether any live
// organization the person holds a membership of, their own or through a
// group, requires a second step of them. One that does is enough.
func (s *Service) SignInRequiresMFA(ctx context.Context, userID uuid.UUID) (bool, error) {
	rows, err := s.st.MemberOrganizationPolicies(ctx, userID, s.now())
	if err != nil {
		return false, fmt.Errorf("organization policies: %w", err)
	}
	for _, r := range rows {
		if authz.OrganizationRequiresMfa(r.RequireMFA, r.Roles) {
			return true, nil
		}
	}
	return false, nil
}

// PlaceProject implements organizations.Layer: a project may be created in an
// organization by somebody holding its project: create, through its door,
// while the licence lets organizations grow.
func (s *Service) PlaceProject(ctx context.Context, c auth.Caller, orgID uuid.UUID) (model.OrganizationRef, error) {
	if !s.lic.OrganizationsEnabled() {
		return model.OrganizationRef{}, organizations.LicenseRequired()
	}
	a, err := s.accessByID(ctx, c, orgID)
	if err != nil {
		return model.OrganizationRef{}, err
	}
	if err := a.Standing.Require(authz.SubjectProject, authz.ActionCreate); err != nil {
		return model.OrganizationRef{}, err
	}
	return a.Organization.Ref(), nil
}

// PlaceIdentity implements organizations.Layer: an identity may be made owned
// by an organization by somebody holding its identity: create, through its
// door, while the licence lets organizations grow.
func (s *Service) PlaceIdentity(ctx context.Context, c auth.Caller, orgID uuid.UUID) (model.OrganizationRef, error) {
	if !s.lic.OrganizationsEnabled() {
		return model.OrganizationRef{}, organizations.LicenseRequired()
	}
	a, err := s.accessByID(ctx, c, orgID)
	if err != nil {
		return model.OrganizationRef{}, err
	}
	if !a.InstanceAdmin {
		if err := a.Standing.Require(authz.SubjectIdentity, authz.ActionCreate); err != nil {
			return model.OrganizationRef{}, err
		}
	}
	return a.Organization.Ref(), nil
}

// MoveProject implements organizations.Layer. The caller already holds
// project: edit on the project. Into an organization needs its project: create
// and a licence that lets organizations grow, and is refused while the project
// has instance-level members an organization that keeps them out would not
// have. Out to the instance needs the organization's organization: edit and is
// refused while the organization's own principals are members, since they
// would be stranded outside it; it is a way out, so the licence never refuses
// it. From one organization straight to another is two moves.
func (s *Service) MoveProject(ctx context.Context, c auth.Caller, project model.Project, to *uuid.UUID) error {
	from := project.OrganizationID
	switch {
	case from == nil && to == nil, from != nil && to != nil && *from == *to:
		return nil
	case from != nil && to != nil:
		return organizations.ErrPrincipalOutOfScope
	case to != nil:
		return s.moveIn(ctx, c, project, *to)
	default:
		return s.moveOut(ctx, c, project, *from)
	}
}

func (s *Service) moveIn(ctx context.Context, c auth.Caller, project model.Project, orgID uuid.UUID) error {
	if !s.lic.OrganizationsEnabled() {
		return organizations.LicenseRequired()
	}
	a, err := s.accessByID(ctx, c, orgID)
	if err != nil {
		return err
	}
	if err := a.Standing.Require(authz.SubjectProject, authz.ActionCreate); err != nil {
		return err
	}
	if !a.Organization.AllowExternalMembers {
		n, err := s.st.CountInstanceLevelMembers(ctx, project.ID)
		if err != nil {
			return fmt.Errorf("count instance-level members: %w", err)
		}
		if n > 0 {
			return organizations.ErrExternalMembersNotAllowed.With(authz.OrganizationParams(a.Organization.Ref()))
		}
	}
	return nil
}

func (s *Service) moveOut(ctx context.Context, c auth.Caller, project model.Project, orgID uuid.UUID) error {
	standing, err := authz.ResolveOrganization(ctx, s, orgID, c.Principal)
	if err != nil {
		return fmt.Errorf("resolve organization: %w", err)
	}
	if err := standing.Require(authz.SubjectOrganization, authz.ActionEdit); err != nil {
		return err
	}
	// Who a project moving out would strand outside the organization: its
	// own users, identities and groups among the direct members. The store
	// asks again with the project locked when it moves it.
	owned, err := s.st.CountOwnedMembers(ctx, project.ID)
	if err != nil {
		return fmt.Errorf("count owned members: %w", err)
	}
	if !owned.None() {
		return organizations.ErrPrincipalOutOfScope.With(owned.Params())
	}
	// Nor while the project's own memberships hold the organization's custom
	// roles: outside it they would grant nothing yet stay, and come back to
	// life if the project ever returned. They are changed or removed first,
	// as the owned members are.
	held, err := s.st.CountOrganizationRoleAssignments(ctx, project.ID)
	if err != nil {
		return fmt.Errorf("count organization role assignments: %w", err)
	}
	if held > 0 {
		return projects.ErrRoleInUse.With(map[string]any{"count": held})
	}
	return nil
}

// accessByID is Access for an organization named by id in a request body,
// where the caller is a person or a machine with no route of its own to it.
func (s *Service) accessByID(ctx context.Context, c auth.Caller, orgID uuid.UUID) (Access, error) {
	admin, err := s.instanceAdmin(ctx, c)
	if err != nil {
		return Access{}, err
	}
	return s.Access(ctx, c, orgID.String(), admin)
}

// instanceAdmin reports whether the caller administers the instance.
func (s *Service) instanceAdmin(ctx context.Context, c auth.Caller) (bool, error) {
	if c.Principal.Type != model.PrincipalUser {
		return false, nil
	}
	role, err := s.st.InstanceRole(ctx, c.Principal.ID, s.now())
	if err != nil {
		return false, fmt.Errorf("instance role: %w", err)
	}
	return authz.InstanceRole(role) == authz.InstanceAdmin, nil
}

// List returns one page of organizations narrowed by filter, each with where
// the caller stands in it, what it owns and who made it, and, with
// withAdmins, who administers it.
func (s *Service) List(ctx context.Context, c auth.Caller, filter store.OrganizationFilter, page httpx.Page, withAdmins bool) (httpx.Listing[Organization], error) {
	got, err := s.st.ListOrganizations(ctx, filter, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[Organization]{}, fmt.Errorf("list organizations: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.OrganizationCursorKey)
	list, err := s.detail(ctx, c, l.Rows, withAdmins)
	if err != nil {
		return httpx.Listing[Organization]{}, err
	}
	return httpx.ListingOf(l, list), nil
}

// Get is one organization as a caller who passed Access sees it.
func (s *Service) Get(ctx context.Context, c auth.Caller, org model.Organization) (Organization, error) {
	list, err := s.detail(ctx, c, []model.Organization{org}, false)
	if err != nil {
		return Organization{}, err
	}
	return list[0], nil
}

// detail fills in what a page of organizations carries beside the row, one
// query per kind of answer for the whole page rather than one per row.
func (s *Service) detail(ctx context.Context, c auth.Caller, rows []model.Organization, withAdmins bool) ([]Organization, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	var people []uuid.UUID
	for _, o := range rows {
		ids = append(ids, o.ID)
		if o.CreatedBy != nil {
			people = append(people, *o.CreatedBy)
		}
	}
	standings, err := s.st.OrganizationStandings(ctx, c.Principal, ids, s.now())
	if err != nil {
		return nil, fmt.Errorf("organization standings: %w", err)
	}
	counts, err := s.st.CountOwned(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("count owned: %w", err)
	}
	var admins map[uuid.UUID][]uuid.UUID
	if withAdmins {
		if admins, err = s.st.OrganizationRoleHoldersOf(ctx, ids, string(authz.OrgRoleAdmin)); err != nil {
			return nil, fmt.Errorf("organization admins: %w", err)
		}
		for _, holders := range admins {
			people = append(people, holders...)
		}
	}
	users, err := s.st.GetUsersByID(ctx, people)
	if err != nil {
		return nil, fmt.Errorf("get users: %w", err)
	}
	byID := make(map[uuid.UUID]model.User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}
	out := make([]Organization, 0, len(rows))
	for _, o := range rows {
		item := Organization{
			Organization: o,
			Standing:     authz.OrganizationResolutionOf(standings[o.ID]),
			Counts:       counts[o.ID],
		}
		if o.CreatedBy != nil {
			if u, ok := byID[*o.CreatedBy]; ok {
				item.CreatedBy = &u
			}
		}
		if withAdmins {
			item.Admins = []model.User{}
			for _, id := range admins[o.ID] {
				if u, ok := byID[id]; ok {
					item.Admins = append(item.Admins, u)
				}
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// FirstAdmin is who an organization is created for: the creator (Kind
// "self"), an instance-level user by id ("user"), or an address to invite
// ("email").
type FirstAdmin struct {
	Kind   string
	UserID string
	Email  string
}

// The kinds of FirstAdmin.
const (
	FirstAdminSelf  = "self"
	FirstAdminUser  = "user"
	FirstAdminEmail = "email"
)

// CreateInput is a request to create an organization. An empty Slug is
// suggested from the name.
type CreateInput struct {
	Name        string
	Slug        string
	Description string
	FirstAdmin  FirstAdmin
}

// Create makes an organization and its first administrator's membership in one
// transaction, so none exists that nobody administers. mayCreate is the
// caller's instance organization: create, which the route asked of
// internal/authz; the licence is asked here, by name. A first administrator
// named by address is a new person the organization owns, invited in the same
// transaction and answered beside the organization, so the caller can issue
// their link.
func (s *Service) Create(ctx context.Context, c auth.Caller, mayCreate bool, in CreateInput) (Organization, *model.User, error) {
	if c.User == nil {
		return Organization{}, nil, auth.ErrForbidden
	}
	if !mayCreate {
		return Organization{}, nil, authz.Denied(authz.SubjectOrganization, authz.ActionCreate)
	}
	if !s.lic.OrganizationsEnabled() {
		return Organization{}, nil, organizations.LicenseRequired()
	}
	name, err := model.NormalizeName(in.Name)
	if err != nil {
		return Organization{}, nil, err
	}
	description, err := model.NormalizeDescription(in.Description)
	if err != nil {
		return Organization{}, nil, err
	}
	slug := in.Slug
	if slug == "" {
		slug = model.SlugFrom(name)
	}
	if err := model.ValidateSlug(slug); err != nil {
		return Organization{}, nil, err
	}
	creator := c.Principal.ID
	row := store.NewOrganization{
		Name: name, Slug: slug, Description: description, CreatedBy: &creator, AdminRole: string(authz.OrgRoleAdmin),
	}
	var (
		org     model.Organization
		invited *model.User
		first   model.Principal
	)
	if in.FirstAdmin.Kind == FirstAdminEmail {
		email, err := auth.NormalizeEmail(in.FirstAdmin.Email)
		if err != nil {
			return Organization{}, nil, err
		}
		var u model.User
		org, u, err = s.st.CreateOrganizationInviting(ctx, row, email, c.User.ID)
		if errors.Is(err, store.ErrEmailConflict) {
			return Organization{}, nil, auth.ErrEmailTaken
		}
		invited, first = &u, model.Principal{Type: model.PrincipalUser, ID: u.ID}
	} else {
		if first, err = s.firstAdmin(ctx, c, in.FirstAdmin); err != nil {
			return Organization{}, nil, err
		}
		row.FirstAdmin = model.PrincipalSubject(first)
		org, err = s.st.CreateOrganization(ctx, row)
	}
	switch {
	case errors.Is(err, store.ErrConflict):
		return Organization{}, nil, organizations.ErrSlugTaken
	case err != nil:
		return Organization{}, nil, fmt.Errorf("create organization: %w", err)
	}
	s.record(ctx, c, audit.OrganizationCreated, org.ID, func(e *audit.Event) { e.Target = &first })
	// The first administrator's membership, or an emailed one's home, was
	// written with the organization and is recorded as the membership routes
	// record one.
	s.record(ctx, c, audit.MembershipCreated, org.ID, func(e *audit.Event) { e.Target, e.Role = &first, string(authz.OrgRoleAdmin) })
	s.log.Info("organization created", "organization", org.ID, "by", c.Principal.ID)
	out, err := s.Get(ctx, c, org)
	return out, invited, err
}

// firstAdmin resolves who administers a new organization from the start.
func (s *Service) firstAdmin(ctx context.Context, c auth.Caller, in FirstAdmin) (model.Principal, error) {
	switch in.Kind {
	case "", FirstAdminSelf:
		return c.Principal, nil
	case FirstAdminUser:
		id, err := uuid.Parse(in.UserID)
		if err != nil {
			return model.Principal{}, auth.ErrUserNotFound
		}
		u, err := s.st.GetUser(ctx, id)
		switch {
		case errors.Is(err, store.ErrNotFound):
			return model.Principal{}, auth.ErrUserNotFound
		case err != nil:
			return model.Principal{}, fmt.Errorf("get user: %w", err)
		}
		// An organization is kept by an active person, so its first
		// administrator is one: somebody who can sign in today. Somebody
		// another organization owns cannot be given a membership here.
		if u.Status != model.UserActive {
			return model.Principal{}, auth.ErrSettingInvalid.With(map[string]any{"setting": "firstAdmin"})
		}
		if u.OrganizationID != nil {
			return model.Principal{}, organizations.ErrPrincipalOutOfScope
		}
		return model.Principal{Type: model.PrincipalUser, ID: u.ID}, nil
	}
	return model.Principal{}, auth.ErrSettingInvalid.With(map[string]any{"setting": "firstAdmin"})
}

// Patch is what a PATCH of an organization changes; a nil field is left alone.
type Patch struct {
	Name        *string
	Slug        *string
	Description *string
}

// Update renames, re-slugs or re-describes an organization, for a caller
// holding its organization: edit.
func (s *Service) Update(ctx context.Context, c auth.Caller, a Access, in Patch) (Organization, error) {
	if err := a.Standing.Require(authz.SubjectOrganization, authz.ActionEdit); err != nil {
		return Organization{}, err
	}
	if in.Name != nil {
		name, err := model.NormalizeName(*in.Name)
		if err != nil {
			return Organization{}, err
		}
		in.Name = &name
	}
	if in.Slug != nil {
		if err := model.ValidateSlug(*in.Slug); err != nil {
			return Organization{}, err
		}
	}
	if in.Description != nil {
		description, err := model.NormalizeDescription(*in.Description)
		if err != nil {
			return Organization{}, err
		}
		in.Description = &description
	}
	org, err := s.st.UpdateOrganization(ctx, a.Organization.ID, store.OrganizationUpdate{Name: in.Name, Slug: in.Slug, Description: in.Description})
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Organization{}, organizations.ErrNotFound
	case errors.Is(err, store.ErrConflict):
		return Organization{}, organizations.ErrSlugTaken
	case err != nil:
		return Organization{}, fmt.Errorf("update organization: %w", err)
	}
	s.record(ctx, c, audit.OrganizationUpdated, org.ID, nil)
	return s.Get(ctx, c, org)
}

// Delete soft-deletes an organization once confirm repeats its slug: every
// route answers organization_not_found at once and the slug is free again. It
// needs organization: delete there, or the instance's administration, and is
// refused while the organization owns anything live, which is emptied first.
func (s *Service) Delete(ctx context.Context, c auth.Caller, a Access, confirm string) error {
	if !a.InstanceAdmin {
		if err := a.Standing.Require(authz.SubjectOrganization, authz.ActionDelete); err != nil {
			return err
		}
	}
	if confirm != a.Organization.Slug {
		return model.ErrConfirmationMismatch
	}
	counts, err := s.counts(ctx, a.Organization.ID)
	if err != nil {
		return err
	}
	if !counts.Empty() {
		return organizations.ErrNotEmpty.With(map[string]any{
			"projects": counts.Projects, "users": counts.Users, "identities": counts.Identities, "groups": counts.Groups,
		})
	}
	switch err := s.st.SoftDeleteOrganization(ctx, a.Organization.ID, s.now()); {
	case errors.Is(err, store.ErrNotFound):
		return organizations.ErrNotFound
	case err != nil:
		return fmt.Errorf("delete organization: %w", err)
	}
	s.record(ctx, c, audit.OrganizationDeleted, a.Organization.ID, nil)
	return nil
}

// counts is what an organization owns that is live: its projects, people,
// identities and groups.
func (s *Service) counts(ctx context.Context, org uuid.UUID) (model.OrganizationCounts, error) {
	counts, err := s.st.CountOwned(ctx, []uuid.UUID{org})
	if err != nil {
		return model.OrganizationCounts{}, fmt.Errorf("count owned: %w", err)
	}
	return counts[org], nil
}

// Join gives an instance administrator the organization's admin role and no
// project roles. The capability cannot be taken away from whoever holds the
// root key and the database, so it is recorded instead, and the organization's
// other administrators see the membership. It adds an organization membership,
// so it needs a licence that lets organizations grow.
func (s *Service) Join(ctx context.Context, c auth.Caller, a Access) error {
	if !a.InstanceAdmin || c.User == nil {
		return organizations.ErrNotFound
	}
	if !s.lic.OrganizationsEnabled() {
		return organizations.LicenseRequired()
	}
	if _, err := s.st.GrantOrganizationRole(ctx, a.Organization.ID, model.PrincipalSubject(c.Principal), string(authz.OrgRoleAdmin)); err != nil {
		return fmt.Errorf("join organization: %w", err)
	}
	s.record(ctx, c, audit.OrganizationJoinedByAdmin, a.Organization.ID, nil)
	target := c.Principal
	s.record(ctx, c, audit.MembershipCreated, a.Organization.ID, func(e *audit.Event) { e.Target, e.Role = &target, string(authz.OrgRoleAdmin) })
	return nil
}

// Restore brings a deleted organization back, under a new slug when one is
// given because the old one has been taken since. It is an instance
// administrator's; it grows the live organizations, so it needs a licence that
// lets them grow.
func (s *Service) Restore(ctx context.Context, c auth.Caller, ref string, slug *string) (Organization, error) {
	org, err := s.resolveDeleted(ctx, ref)
	if err != nil {
		return Organization{}, err
	}
	if !s.lic.OrganizationsEnabled() {
		return Organization{}, organizations.LicenseRequired()
	}
	if slug != nil {
		if err := model.ValidateSlug(*slug); err != nil {
			return Organization{}, err
		}
	}
	restored, err := s.st.RestoreOrganization(ctx, org.ID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Organization{}, organizations.ErrNotFound
	case errors.Is(err, store.ErrConflict):
		return Organization{}, organizations.ErrSlugTaken
	case err != nil:
		return Organization{}, fmt.Errorf("restore organization: %w", err)
	}
	s.record(ctx, c, audit.OrganizationRestored, restored.ID, nil)
	return s.Get(ctx, c, restored)
}

// Purge destroys a deleted organization once confirm repeats its slug, with its
// memberships. There is no ciphertext at this level; the deleted projects it
// still owned become instance-level and keep their own restore and purge.
func (s *Service) Purge(ctx context.Context, c auth.Caller, ref, confirm string) error {
	org, err := s.resolveDeleted(ctx, ref)
	if err != nil {
		return err
	}
	if confirm != org.Slug {
		return model.ErrConfirmationMismatch
	}
	released, err := s.st.PurgeOrganization(ctx, org.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return organizations.ErrNotFound
	case err != nil:
		return fmt.Errorf("purge organization: %w", err)
	}
	s.record(ctx, c, audit.OrganizationPurged, org.ID, nil)
	s.log.Info("organization purged", "organization", org.ID, "deleted_projects_released", released)
	return nil
}

// Leave removes the caller's own organization membership. The last
// administrator may not leave, for the same reason nobody may remove them, and
// nor may a person the organization owns: their home membership is where they
// belong, and a transfer is how they leave.
func (s *Service) Leave(ctx context.Context, c auth.Caller, a Access) error {
	if c.User == nil {
		return auth.ErrForbidden
	}
	if c.User.OrganizationID != nil && *c.User.OrganizationID == a.Organization.ID {
		return organizations.ErrPrincipalOutOfScope
	}
	m, err := s.st.FindOrganizationMembership(ctx, a.Organization.ID, c.Principal)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return projects.ErrMembershipNotFound
	case err != nil:
		return fmt.Errorf("find membership: %w", err)
	}
	if holdsPermanentAdmin(m.Roles) {
		n, err := s.st.CountOrganizationRoleHolders(ctx, a.Organization.ID, string(authz.OrgRoleAdmin), m.ID)
		if err != nil {
			return fmt.Errorf("count administrators: %w", err)
		}
		if n == 0 {
			return auth.ErrLastAdmin
		}
	}
	switch err := s.st.DeleteOrganizationMembership(ctx, a.Organization.ID, m.ID); {
	case errors.Is(err, store.ErrNotFound):
		return projects.ErrMembershipNotFound
	case err != nil:
		return fmt.Errorf("leave organization: %w", err)
	}
	target := c.Principal
	s.record(ctx, c, audit.MembershipDeleted, a.Organization.ID, func(e *audit.Event) { e.Target = &target })
	return nil
}

// Transfer moves a user, an identity or a group into an organization or out of
// one to the instance: an instance administrator's alone, which the route has
// settled. from is the organization that owns it now, nil for the instance.
// Into an organization is growth, which needs a licence that lets
// organizations grow; out to the instance is a way out, which never does.
// What may move and what must stay behind is the store's, in one transaction
// with the principal locked.
func (s *Service) Transfer(ctx context.Context, c auth.Caller, subject model.Subject, from, to *uuid.UUID) error {
	if c.User == nil {
		return auth.ErrForbidden
	}
	if to != nil {
		if !s.lic.OrganizationsEnabled() {
			return organizations.LicenseRequired()
		}
		if _, err := s.resolve(ctx, to.String(), false); err != nil {
			return err
		}
	}
	err := s.st.TransferPrincipal(ctx, store.Transfer{
		Subject: subject, To: to,
		MemberRole: string(authz.OrgRoleMember), InstanceRole: string(authz.InstanceMember), AdminRole: string(authz.InstanceAdmin),
	})
	switch {
	case errors.Is(err, store.ErrNotFound):
		return organizations.ErrNotFound
	case err != nil:
		return err
	}
	e := audit.Event{Actor: c.Principal, ActorName: c.Name(), At: s.now()}
	if to != nil {
		e.OrganizationID = *to
	}
	if from != nil {
		e.FromOrganizationID = *from
	}
	switch subject.Kind {
	case model.SubjectGroup:
		e.Action, e.GroupID = audit.GroupTransferred, subject.ID
	case string(model.PrincipalIdentity):
		e.Action, e.Target = audit.IdentityTransferred, &model.Principal{Type: model.PrincipalIdentity, ID: subject.ID}
	default:
		e.Action, e.Target = audit.UserTransferred, &model.Principal{Type: model.PrincipalUser, ID: subject.ID}
	}
	s.audit.Record(ctx, e)
	s.log.Info("principal transferred", "kind", subject.Kind, "id", subject.ID, "from", from, "to", to, "by", c.Principal.ID)
	return nil
}

// holdsPermanentAdmin reports whether a membership carries the organization's
// admin role without a window: what keeps an organization administered.
func holdsPermanentAdmin(roles []model.RoleAssignment) bool {
	return slices.ContainsFunc(roles, func(r model.RoleAssignment) bool {
		return authz.RoleSlug(r.Role) == authz.OrgRoleAdmin && r.Temporary == nil
	})
}

// resolve looks up an organization by id or slug. A ref that is neither, an
// unknown one and, unless asked for, a deleted one are organization_not_found.
func (s *Service) resolve(ctx context.Context, ref string, includeDeleted bool) (model.Organization, error) {
	if ref == "" {
		return model.Organization{}, organizations.ErrNotFound
	}
	if _, err := uuid.Parse(ref); err != nil {
		if err := model.ValidateSlug(ref); err != nil {
			return model.Organization{}, organizations.ErrNotFound
		}
	}
	org, err := s.st.GetOrganization(ctx, ref, includeDeleted)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Organization{}, organizations.ErrNotFound
	case err != nil:
		return model.Organization{}, fmt.Errorf("get organization: %w", err)
	}
	return org, nil
}

// resolveDeleted looks up a soft-deleted organization, for restore and purge:
// by slug, the one deleted last that had it. A live one is not found there.
func (s *Service) resolveDeleted(ctx context.Context, ref string) (model.Organization, error) {
	if _, err := uuid.Parse(ref); err != nil {
		if err := model.ValidateSlug(ref); err != nil {
			return model.Organization{}, organizations.ErrNotFound
		}
	}
	org, err := s.st.GetDeletedOrganization(ctx, ref)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Organization{}, organizations.ErrNotFound
	case err != nil:
		return model.Organization{}, fmt.Errorf("get organization: %w", err)
	}
	return org, nil
}

// record reports one change to the audit sink, about one organization. more
// fills in what the event names beyond that.
func (s *Service) record(ctx context.Context, c auth.Caller, action string, org uuid.UUID, more func(*audit.Event)) {
	e := audit.Event{Action: action, Actor: c.Principal, ActorName: c.Name(), OrganizationID: org, At: s.now()}
	if more != nil {
		more(&e)
	}
	s.audit.Record(ctx, e)
}

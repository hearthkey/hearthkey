package projects

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/organizations"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// An organization's memberships and custom roles are the same rows a
// project's are, with the organization in place of the project, so they are
// read and written here beside them. An organization membership carries two
// kinds of grant: organization roles (admin, member, no-access, built-in
// only, one of them permanent) and organization privileges, which govern the
// organization, and project roles and project privileges, which apply in
// every live project it owns as if held there directly. An organization's
// custom roles use the project grammar and are usable in those project roles
// and on direct memberships of any of its projects.
//
// What a caller may do at the organization is settled before these are called;
// the licence is asked here, by name, because every write that grows an
// organization asks it and no way out ever does.

// OrganizationMembershipInput names a principal, the organization roles to
// give them and the project roles their membership applies in the
// organization's projects.
type OrganizationMembershipInput struct {
	SubjectType  string
	SubjectID    string
	Roles        []RoleAssignmentInput
	ProjectRoles []RoleAssignmentInput
}

// OrganizationStanding implements authz.OrganizationGrants: where a principal
// stands in one organization now, read from the store and never cached.
func (s *Service) OrganizationStanding(ctx context.Context, org uuid.UUID, p model.Principal) (authz.Standing, error) {
	standing, err := s.st.OrganizationStanding(ctx, org, p, s.now())
	if err != nil {
		return authz.Standing{}, fmt.Errorf("organization standing: %w", err)
	}
	return standing, nil
}

// organizationRoleScope is an organization membership's own roles: the three
// organization roles, nothing custom, nothing hidden.
func organizationRoleScope() roleScope {
	return roleScope{
		target: model.TargetScope,
		resolve: func(_ context.Context, r RoleAssignmentInput) (store.NewRole, string, error) {
			if r.CustomRoleID == "" {
				if _, ok := authz.BuiltInOrganizationRole(authz.RoleSlug(r.Role)); ok {
					return store.NewRole{Role: r.Role}, r.Role, nil
				}
			}
			return store.NewRole{}, "", authz.ErrRoleNotFound
		},
	}
}

// organizationProjectRoleScope is the project roles an organization membership
// applies in its projects: the built-in project roles and the organization's
// own custom roles, under the instance's hidden list and the organization's.
// A project's own custom roles are usable only in that project, so they are
// not among them, and nor is its own hidden list.
func (s *Service) organizationProjectRoleScope(ctx context.Context, orgID uuid.UUID) (roleScope, error) {
	instance, err := s.st.InstanceHiddenRoles(ctx)
	if err != nil {
		return roleScope{}, fmt.Errorf("instance hidden roles: %w", err)
	}
	organization, err := s.st.OrganizationHiddenRoles(ctx, orgID)
	if err != nil {
		return roleScope{}, fmt.Errorf("organization hidden roles: %w", err)
	}
	owner := store.OrganizationRoles(orgID)
	return roleScope{
		target: model.TargetProjects, hidden: hidden{instance: hideable(instance), organization: hideable(organization)},
		resolve: func(ctx context.Context, r RoleAssignmentInput) (store.NewRole, string, error) {
			return s.resolveRole(ctx, r, authz.BuiltInRoleSlug,
				func(slug string) (model.ProjectRole, error) { return s.st.GetRole(ctx, owner, slug) },
				func(id uuid.UUID) (model.ProjectRole, error) { return s.st.GetRoleByID(ctx, owner, id) })
		},
	}, nil
}

// OrganizationMemberships returns one page of an organization's memberships,
// oldest first, with the people, identities and groups named, each showing its
// organization roles and, beside them, its project roles.
func (s *Service) OrganizationMemberships(ctx context.Context, org model.OrganizationRef, f store.MembershipFilter, page httpx.Page) (httpx.Listing[Membership], error) {
	f.At = s.now()
	got, err := s.st.ListOrganizationMemberships(ctx, org.ID, f, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[Membership]{}, fmt.Errorf("list memberships: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.MembershipCursorKey)
	list, err := s.named(ctx, place{organization: &org}, l.Rows)
	if err != nil {
		return httpx.Listing[Membership]{}, err
	}
	return httpx.ListingOf(l, list), nil
}

// OrganizationMembership returns one membership of an organization by id.
func (s *Service) OrganizationMembership(ctx context.Context, org model.OrganizationRef, id uuid.UUID) (Membership, error) {
	row, err := s.st.GetOrganizationMembership(ctx, org.ID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Membership{}, ErrMembershipNotFound
	case err != nil:
		return Membership{}, fmt.Errorf("get membership: %w", err)
	}
	return s.namedAt(ctx, org, row)
}

// namedAt is one membership of an organization as the routes serve it.
func (s *Service) namedAt(ctx context.Context, org model.OrganizationRef, row model.Membership) (Membership, error) {
	list, err := s.named(ctx, place{organization: &org}, []model.Membership{row})
	if err != nil {
		return Membership{}, err
	}
	return list[0], nil
}

// AddOrganizationMembership attaches a principal to an organization with
// organization roles and, optionally, project roles. It grows the
// organization, so it needs the licence. Confinement is the store's: a
// principal another organization owns is principal_out_of_scope, and an
// instance-level one is an external member, which the organization's policy
// may refuse.
func (s *Service) AddOrganizationMembership(ctx context.Context, c auth.Caller, org model.OrganizationRef, in OrganizationMembershipInput) (Membership, error) {
	if !s.lic.OrganizationsEnabled() {
		return Membership{}, organizations.LicenseRequired()
	}
	roles, err := s.organizationRoles(ctx, org.ID, in.Roles, in.ProjectRoles, nil)
	if err != nil {
		return Membership{}, err
	}
	subject, err := s.subject(ctx, in.SubjectType, in.SubjectID)
	if err != nil {
		return Membership{}, err
	}
	row, err := s.st.CreateOrganizationMembership(ctx, org.ID, subject, rows(roles))
	switch {
	case errors.Is(err, store.ErrConflict):
		return Membership{}, ErrMembershipExists
	case err != nil:
		return Membership{}, organizationWriteError(err)
	}
	s.recordMembership(ctx, c, audit.MembershipCreated, organizationPlace(org.ID), subject, slugs(roles))
	return s.namedAt(ctx, org, row)
}

// organizationWriteError is the answer for a refused organization membership
// write, or a failure to report.
func organizationWriteError(err error) error {
	switch {
	case errors.Is(err, model.ErrPrincipalOutOfScope), errors.Is(err, model.ErrExternalMembersNotAllowed):
		return err
	case errors.Is(err, store.ErrNotFound):
		return organizations.ErrNotFound
	}
	if refusal := roleWriteError(err); refusal != nil {
		return refusal
	}
	return fmt.Errorf("write membership: %w", err)
}

// organizationRoles validates both sets a request names. The organization
// roles must hold exactly one permanent role beside any temporary ones, which
// is what keeps the organization's view of a member unambiguous; nil for
// either set means it is not being written. current is what the membership
// carries now.
func (s *Service) organizationRoles(ctx context.Context, orgID uuid.UUID, scopeRoles, projectRoles []RoleAssignmentInput, current []model.RoleAssignment) ([]assignment, error) {
	var out []assignment
	if scopeRoles != nil {
		roles, err := s.newRoles(ctx, organizationRoleScope(), scopeRoles, current)
		if err != nil {
			return nil, err
		}
		permanent := 0
		for _, r := range roles {
			if r.row.Temporary == nil {
				permanent++
			}
		}
		if permanent != 1 {
			return nil, auth.ErrSettingInvalid.With(map[string]any{"setting": "roles"})
		}
		out = append(out, roles...)
	}
	if projectRoles != nil {
		scope, err := s.organizationProjectRoleScope(ctx, orgID)
		if err != nil {
			return nil, err
		}
		roles, err := s.newRoles(ctx, scope, projectRoles, current)
		if err != nil {
			return nil, err
		}
		out = append(out, roles...)
	}
	return out, nil
}

// SetOrganizationMembershipRoles replaces the organization roles, the project
// roles, or both, that a membership carries; a nil set is left alone. Adding
// anything — a role it does not hold, or a fresh window — grows the
// organization and needs the licence; taking roles away never does. It is
// refused when it would leave the organization without a permanent
// administrator.
func (s *Service) SetOrganizationMembershipRoles(ctx context.Context, c auth.Caller, org model.OrganizationRef, id uuid.UUID, scopeRoles, projectRoles []RoleAssignmentInput) (Membership, error) {
	current, err := s.st.GetOrganizationMembership(ctx, org.ID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Membership{}, ErrMembershipNotFound
	case err != nil:
		return Membership{}, fmt.Errorf("get membership: %w", err)
	}
	roles, err := s.organizationRoles(ctx, org.ID, scopeRoles, projectRoles, current.Roles)
	if err != nil {
		return Membership{}, err
	}
	if grows(rows(roles), current.Roles) && !s.lic.OrganizationsEnabled() {
		return Membership{}, organizations.LicenseRequired()
	}
	sets := map[string][]store.NewRole{}
	if scopeRoles != nil {
		sets[model.TargetScope] = []store.NewRole{}
	}
	if projectRoles != nil {
		sets[model.TargetProjects] = []store.NewRole{}
	}
	for _, r := range rows(roles) {
		sets[r.Target] = append(sets[r.Target], r)
	}
	if scopeRoles != nil && !holdsPermanentOrgAdmin(sets[model.TargetScope]) {
		if err := s.keepsAnOrganizationAdministrator(ctx, org.ID, current); err != nil {
			return Membership{}, err
		}
	}
	row, err := s.st.ReplaceOrganizationMembershipRoles(ctx, org.ID, id, sets)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Membership{}, ErrMembershipNotFound
	case err != nil:
		return Membership{}, organizationWriteError(err)
	}
	s.recordMembership(ctx, c, audit.MembershipRolesUpdated, organizationPlace(org.ID), row.Subject(), slugs(roles))
	return s.namedAt(ctx, org, row)
}

// grows reports whether writing roles adds anything the membership does not
// already hold as it holds it: a role it lacks, or a window that is not the
// one already running.
func grows(roles []store.NewRole, current []model.RoleAssignment) bool {
	for _, r := range roles {
		kept := slices.ContainsFunc(ofTarget(current, r.Target), func(c model.RoleAssignment) bool {
			if !sameRole(c, r) {
				return false
			}
			switch {
			case c.Temporary == nil && r.Temporary == nil:
				return true
			case c.Temporary == nil || r.Temporary == nil:
				return false
			}
			return c.Temporary.Start.Equal(r.Temporary.Start) && c.Temporary.End.Equal(r.Temporary.End)
		})
		if !kept {
			return true
		}
	}
	return false
}

// RemoveOrganizationMembership takes a membership of an organization away.
// The last permanent administrator stays, and so does a person's home: an
// owned user's own membership of the organization that owns them is where
// they belong, and a transfer is how they leave. A removal is never refused
// by the licence.
func (s *Service) RemoveOrganizationMembership(ctx context.Context, c auth.Caller, org model.OrganizationRef, id uuid.UUID) error {
	current, err := s.st.GetOrganizationMembership(ctx, org.ID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrMembershipNotFound
	case err != nil:
		return fmt.Errorf("get membership: %w", err)
	}
	if current.UserID != nil {
		u, err := s.st.GetUser(ctx, *current.UserID)
		if err != nil {
			return fmt.Errorf("get user: %w", err)
		}
		if u.OrganizationID != nil && *u.OrganizationID == org.ID {
			return organizations.ErrPrincipalOutOfScope
		}
	}
	if err := s.keepsAnOrganizationAdministrator(ctx, org.ID, current); err != nil {
		return err
	}
	if err := s.st.DeleteOrganizationMembership(ctx, org.ID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrMembershipNotFound
		}
		return fmt.Errorf("delete membership: %w", err)
	}
	s.recordMembership(ctx, c, audit.MembershipDeleted, organizationPlace(org.ID), current.Subject(), nil)
	return nil
}

// keepsAnOrganizationAdministrator refuses a change that would leave the
// organization with no permanent administrator reaching an active person:
// the project guard's rule one level up. Project roles it applies in its
// projects are another target and never count.
func (s *Service) keepsAnOrganizationAdministrator(ctx context.Context, orgID uuid.UUID, m model.Membership) error {
	if !holdsPermanentOrgAdminRoles(ofTarget(m.Roles, model.TargetScope)) {
		return nil
	}
	switch {
	case m.UserID != nil:
	case m.GroupID != nil:
		live, err := s.st.GroupHasActiveUser(ctx, *m.GroupID)
		if err != nil {
			return fmt.Errorf("group members: %w", err)
		}
		if !live {
			return nil
		}
	default:
		return nil
	}
	others, err := s.st.CountOrganizationRoleHolders(ctx, orgID, string(authz.OrgRoleAdmin), m.ID)
	if err != nil {
		return fmt.Errorf("count administrators: %w", err)
	}
	if others == 0 {
		return auth.ErrLastAdmin
	}
	return nil
}

func holdsPermanentOrgAdmin(roles []store.NewRole) bool {
	return slices.ContainsFunc(roles, func(r store.NewRole) bool {
		return authz.RoleSlug(r.Role) == authz.OrgRoleAdmin && r.Temporary == nil
	})
}

func holdsPermanentOrgAdminRoles(roles []model.RoleAssignment) bool {
	return slices.ContainsFunc(roles, func(r model.RoleAssignment) bool {
		return authz.RoleSlug(r.Role) == authz.OrgRoleAdmin && r.Temporary == nil
	})
}

// RecordJoined reports the membership an organization's own code wrote for
// somebody — the home membership of a person it invites, or the one an
// instance administrator's :join gives them — as the membership routes would.
func (s *Service) RecordJoined(ctx context.Context, c auth.Caller, orgID uuid.UUID, target model.Subject, roles ...string) {
	s.recordMembership(ctx, c, audit.MembershipCreated, organizationPlace(orgID), target, roles)
}

// OrganizationRoles returns one page of an organization's roles whose name or
// slug contains search: its three organization roles first, in their fixed
// order and marked, then its custom roles in slug order, one sequence.
func (s *Service) OrganizationRoles(ctx context.Context, org model.OrganizationRef, search string, page httpx.Page) (httpx.Listing[Role], error) {
	builtIns := make([]Role, 0, len(authz.BuiltInOrganizationRoles()))
	for _, b := range authz.BuiltInOrganizationRoles() {
		if role := organizationRole(b); containsFold(search, role.Name, role.Slug) {
			builtIns = append(builtIns, role)
		}
	}
	return s.pageRoles(ctx, builtIns, page, &org, func(q store.PageQuery) (store.Paged[model.ProjectRole], error) {
		return s.st.ListOrganizationRoles(ctx, org.ID, search, q)
	})
}

// organizationRole is one organization role as the routes serve it.
func organizationRole(b authz.BuiltInRole) Role {
	role := Role{
		Slug: string(b.Slug), Name: b.Name, Description: b.Description, BuiltIn: true,
		Permissions: b.Permissions, Scope: RoleScopeOrganization,
	}
	if role.Permissions == nil {
		role.Permissions = authz.Document{}
	}
	return role
}

// OrganizationRole returns one of an organization's roles by slug.
func (s *Service) OrganizationRole(ctx context.Context, org model.OrganizationRef, slug string) (Role, error) {
	if b, ok := authz.BuiltInOrganizationRole(authz.RoleSlug(slug)); ok {
		return organizationRole(b), nil
	}
	row, err := s.st.GetRole(ctx, store.OrganizationRoles(org.ID), slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Role{}, authz.ErrRoleNotFound
	case err != nil:
		return Role{}, fmt.Errorf("get role: %w", err)
	}
	return s.counted(ctx, row)
}

// CreateOrganizationRole writes a custom role of an organization, in the
// project grammar. It grows the organization, so it needs the licence.
func (s *Service) CreateOrganizationRole(ctx context.Context, c auth.Caller, org model.OrganizationRef, in RoleInput) (Role, error) {
	if !s.lic.OrganizationsEnabled() {
		return Role{}, organizations.LicenseRequired()
	}
	name, err := model.NormalizeName(in.Name)
	if err != nil {
		return Role{}, err
	}
	description, err := model.NormalizeDescription(in.Description)
	if err != nil {
		return Role{}, err
	}
	slug := in.Slug
	if slug == "" {
		slug = model.SlugFrom(name)
	}
	if err := validateRoleSlug(slug); err != nil {
		return Role{}, err
	}
	document, err := parseDocument(in.Permissions)
	if err != nil {
		return Role{}, err
	}
	orgID := org.ID
	row, err := s.st.CreateProjectRole(ctx, store.NewProjectRole{
		OrganizationID: &orgID, Name: name, Slug: slug, Description: description, Permissions: document,
	})
	switch {
	case errors.Is(err, store.ErrConflict):
		return Role{}, ErrRoleSlugTaken
	case err != nil:
		return Role{}, fmt.Errorf("create role: %w", err)
	}
	s.recordRole(ctx, c, audit.RoleCreated, organizationPlace(org.ID), row.Slug, nil, row.Permissions)
	return customRole(row, 0, &org)
}

// PatchOrganizationRole changes a custom role of an organization; its three
// organization roles are read-only. Editing a role grows what it grants, or
// may, so it needs the licence.
func (s *Service) PatchOrganizationRole(ctx context.Context, c auth.Caller, org model.OrganizationRef, slug string, in RolePatch) (Role, error) {
	if authz.ReservedRoleSlug(authz.RoleSlug(slug)) {
		return Role{}, ErrRoleSlugReserved
	}
	if !s.lic.OrganizationsEnabled() {
		return Role{}, organizations.LicenseRequired()
	}
	owner := store.OrganizationRoles(org.ID)
	before, err := s.st.GetRole(ctx, owner, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Role{}, authz.ErrRoleNotFound
	case err != nil:
		return Role{}, fmt.Errorf("get role: %w", err)
	}
	patch, err := rolePatch(in)
	if err != nil {
		return Role{}, err
	}
	row, err := s.st.UpdateRole(ctx, owner, slug, patch)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Role{}, authz.ErrRoleNotFound
	case errors.Is(err, store.ErrConflict):
		return Role{}, ErrRoleSlugTaken
	case err != nil:
		return Role{}, fmt.Errorf("update role: %w", err)
	}
	s.recordRole(ctx, c, audit.RoleUpdated, organizationPlace(org.ID), row.Slug, before.Permissions, row.Permissions)
	return s.counted(ctx, row)
}

// DeleteOrganizationRole removes a custom role of an organization. One that
// is assigned anywhere — in a membership's project roles or on a project's
// own membership — stays, with the count in the refusal. Deleting is never
// refused by the licence.
func (s *Service) DeleteOrganizationRole(ctx context.Context, c auth.Caller, org model.OrganizationRef, slug string) error {
	if authz.ReservedRoleSlug(authz.RoleSlug(slug)) {
		return ErrRoleSlugReserved
	}
	owner := store.OrganizationRoles(org.ID)
	row, err := s.st.GetRole(ctx, owner, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return authz.ErrRoleNotFound
	case err != nil:
		return fmt.Errorf("get role: %w", err)
	}
	counts, err := s.st.CountCustomRoleAssignments(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return fmt.Errorf("count assignments: %w", err)
	}
	if n := counts[row.ID]; n > 0 {
		return ErrRoleInUse.With(map[string]any{"count": n})
	}
	if _, err := s.st.DeleteRole(ctx, owner, slug); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			return authz.ErrRoleNotFound
		case errors.Is(err, store.ErrConflict):
			return ErrRoleInUse.With(map[string]any{"count": 1})
		}
		return fmt.Errorf("delete role: %w", err)
	}
	s.recordRole(ctx, c, audit.RoleDeleted, organizationPlace(org.ID), slug, row.Permissions, nil)
	return nil
}

// CheckOrganization answers why a principal can or cannot do something at an
// organization: the organization resolution of that principal, exactly as a
// request by them would be resolved, and the rules that decided. The question
// is about an organization subject, which no secret address narrows.
func (s *Service) CheckOrganization(ctx context.Context, orgID uuid.UUID, in CheckInput) (authz.Decision, authz.OrganizationResolution, error) {
	subject := authz.Subject(in.On)
	action := authz.Action(in.Action)
	for field, value := range map[string]string{"environment": in.Environment, "secretPath": in.SecretPath, "secretName": in.SecretName} {
		if value != "" {
			return authz.Decision{}, authz.OrganizationResolution{}, auth.ErrFieldNotSupported.With(map[string]any{"field": field})
		}
	}
	switch {
	case !authz.KnownOrganizationSubject(subject):
		return authz.Decision{}, authz.OrganizationResolution{}, auth.ErrFieldNotSupported.With(map[string]any{"field": "on"})
	case !authz.KnownOrganizationAction(subject, action):
		return authz.Decision{}, authz.OrganizationResolution{}, auth.ErrFieldNotSupported.With(map[string]any{"field": "action"})
	}
	if in.SubjectType == SubjectGroup {
		return authz.Decision{}, authz.OrganizationResolution{}, auth.ErrFieldNotSupported.With(map[string]any{"field": "group"})
	}
	who, err := s.subject(ctx, in.SubjectType, in.SubjectID)
	if err != nil {
		return authz.Decision{}, authz.OrganizationResolution{}, err
	}
	principal := model.Principal{Type: model.PrincipalType(who.Kind), ID: who.ID}
	rules, err := authz.ResolveOrganization(ctx, s, orgID, principal)
	if err != nil {
		return authz.Decision{}, authz.OrganizationResolution{}, err
	}
	return rules.Decide(subject, action), rules, nil
}

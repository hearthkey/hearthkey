package projects

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/organizations"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// A project's memberships are who may reach it: one row per principal, each
// carrying one or more roles. They live here rather than in internal/auth
// because they belong to a project, like its environments; what a role means
// is internal/authz's, what is stored is internal/store's, and the lifecycle
// in between is this file.

var (
	// ErrMembershipExists answers adding a principal that already holds a
	// membership of the project. Change the one they have instead.
	ErrMembershipExists = apierr.New("membership_exists", "that principal is already a member of this project")
	// ErrMembershipNotFound answers a membership id this project does not
	// hold, including one that has just been removed.
	ErrMembershipNotFound = apierr.New("membership_not_found", "no such membership")
	// ErrIdentityNotFound answers an identity id nothing matches. The
	// identity routes raise the same code.
	ErrIdentityNotFound = auth.ErrIdentityNotFound
	// ErrMembershipInherited answers a write, through a project, to a
	// membership the project inherits from its organization: it is the
	// organization's, and is changed there. Its params name the organization.
	ErrMembershipInherited = apierr.New("membership_inherited",
		"that membership belongs to the project's organization; change it there")
)

// Membership is one attachment of a subject to a project as the routes serve
// it: the stored membership, with its assignments marked where their window
// has closed, and enough of the person, the identity or the group to show
// them. A user is named as they are shown to a non-administrator, without an
// address.
type Membership struct {
	model.Membership
	User     *model.User
	Identity *model.Identity
	// Group and GroupMembers name the group a membership attaches, nil and
	// zero when it attaches one principal.
	Group        *model.Group
	GroupMembers int
	// Privileges is how many additional privileges the membership carries,
	// expired ones included, which is what a listing shows beside the roles:
	// on an inherited row, the ones it applies in the organization's projects.
	Privileges int
	// ViaGroups is what this principal also holds where the membership
	// attaches through a group they are in, in slug order. It is empty on a
	// group's own row: a group reaches a project directly or not at all.
	ViaGroups []ViaGroup
	// Organization names the organization of an organization's membership,
	// whether it is listed there or, inherited, by one of its projects; nil
	// on a project's own.
	Organization *model.OrganizationRef
	// Inherited marks an organization's membership as a project it owns lists
	// it: Roles are then the project roles it applies there, and writes to it
	// through the project are refused.
	Inherited bool
	// External says the principal is instance-level and the membership is in
	// an organization or one of its projects.
	External bool
	// ProjectRoles are the project roles an organization's membership applies
	// in every project the organization owns, as the organization lists it;
	// empty on every other row.
	ProjectRoles []model.RoleAssignment
}

// ViaGroup is a group a principal's access also comes through, the roles that
// group's membership carries, and the organization whose membership the group
// holds when it reaches a project through it.
type ViaGroup struct {
	Slug         string
	Roles        []authz.RoleSlug
	Organization *model.OrganizationRef
}

// MembershipInput names a principal and the roles to give them.
type MembershipInput struct {
	SubjectType string
	SubjectID   string
	Roles       []RoleAssignmentInput
}

// RoleAssignmentInput is one role a request asks for: a built-in slug, a
// custom role's slug, or the marker with the custom role's id beside it, which
// is the shape Infisical uses and the one the CLI and the web UI send. A
// temporary assignment carries the range it should last; the window is
// derived here and never sent by a client.
type RoleAssignmentInput struct {
	Role           string
	CustomRoleID   string
	IsTemporary    bool
	TemporaryMode  string
	TemporaryRange string
}

// ProjectStanding answers internal/authz's one question about storage: where a
// principal stands in one project, with the expiry of a temporary assignment
// and of a temporary privilege filtered in the query rather than afterwards.
func (s *Service) ProjectStanding(ctx context.Context, project uuid.UUID, p model.Principal) (authz.Standing, error) {
	standing, err := s.st.ProjectStanding(ctx, project, p, s.now())
	if err != nil {
		return authz.Standing{}, fmt.Errorf("project standing: %w", err)
	}
	return standing, nil
}

// Rules resolves what a caller may do in one project. It is asked once per
// request and cached nowhere, so a membership that is removed or a grant that
// expires takes effect on the next call.
func (s *Service) Rules(ctx context.Context, project uuid.UUID, p model.Principal) (authz.Resolution, error) {
	return authz.Resolve(ctx, s, project, p)
}

// CheckInput is the question the access explainer asks: may this principal do
// this to that, here.
type CheckInput struct {
	SubjectType string
	SubjectID   string
	// On is the permission subject asked about and Action the action on it.
	On     string
	Action string
	// Environment, SecretPath and SecretName narrow the question to one
	// resource, where the subject has any.
	Environment string
	SecretPath  string
	SecretName  string
}

// Check answers "why can this person see that": the verdict for one principal,
// action and address, and the rules that produced it with where each came from.
// It resolves the named principal exactly as a request by them would be
// resolved, so the answer is the answer they would get.
func (s *Service) Check(ctx context.Context, projectID uuid.UUID, in CheckInput) (authz.Decision, authz.Resolution, error) {
	subject := authz.Subject(in.On)
	action := authz.Action(in.Action)
	switch {
	case !authz.KnownSubject(subject):
		return authz.Decision{}, authz.Resolution{}, auth.ErrFieldNotSupported.With(map[string]any{"field": "on"})
	case !authz.KnownAction(subject, action):
		return authz.Decision{}, authz.Resolution{}, auth.ErrFieldNotSupported.With(map[string]any{"field": "action"})
	}
	if in.SubjectType == SubjectGroup {
		// A group is a set of principals rather than one, and access is
		// resolved for a principal; the question to ask about a group is about
		// one of its members.
		return authz.Decision{}, authz.Resolution{}, auth.ErrFieldNotSupported.With(map[string]any{"field": "group"})
	}
	who, err := s.subject(ctx, in.SubjectType, in.SubjectID)
	if err != nil {
		return authz.Decision{}, authz.Resolution{}, err
	}
	principal := model.Principal{Type: model.PrincipalType(who.Kind), ID: who.ID}
	rules, err := s.Rules(ctx, projectID, principal)
	if err != nil {
		return authz.Decision{}, authz.Resolution{}, err
	}
	var resource authz.Resource
	switch subject {
	case authz.SubjectSecrets:
		resource = authz.SecretResource(in.Environment, in.SecretPath, in.SecretName)
	case authz.SubjectSecretFolders:
		resource = authz.FolderResource(in.SecretPath)
	}
	return authz.Decide(rules.Rules, subject, action, resource), rules, nil
}

// RolesOf returns where a principal stands in each of the projects named, for
// filling a listing. A project they belong to with nothing granted is in the
// map with no roles, which is what isMember and an empty roles list mean, and
// a project they reach only through a group is in it like any other.
func (s *Service) RolesOf(ctx context.Context, p model.Principal, ids []uuid.UUID) (map[uuid.UUID]authz.Standing, error) {
	out, err := s.st.ProjectRolesOf(ctx, p, ids, s.now())
	if err != nil {
		return nil, fmt.Errorf("project roles: %w", err)
	}
	return out, nil
}

// AdminsOf returns, for each of the projects named, the active users holding
// a live, non-temporary admin membership there, their own or one a group of
// theirs carries, named as a listing shows a person to a non-administrator.
// It is for GET /projects?all=true's "admins", an instance administrator's
// listing; a project with no such holder yet (mid-creation, or never joined)
// is simply absent from the map.
func (s *Service) AdminsOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]model.User, error) {
	byProject, err := s.st.ProjectRoleHoldersOf(ctx, ids, string(authz.RoleAdmin))
	if err != nil {
		return nil, fmt.Errorf("project admins: %w", err)
	}
	userIDs := make([]uuid.UUID, 0, len(byProject))
	for _, holders := range byProject {
		userIDs = append(userIDs, holders...)
	}
	users, err := s.st.GetUsersByID(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("get users: %w", err)
	}
	byUser := make(map[uuid.UUID]model.User, len(users))
	for _, u := range users {
		byUser[u.ID] = u
	}
	out := make(map[uuid.UUID][]model.User, len(byProject))
	for project, holders := range byProject {
		list := make([]model.User, 0, len(holders))
		for _, id := range holders {
			if u, ok := byUser[id]; ok {
				list = append(list, u)
			}
		}
		out[project] = list
	}
	return out, nil
}

// HoldsAnywhere reports whether there is a project where the caller's whole
// resolved rule list allows this permission. It is what a route that is not
// about one project asks — finding someone in the directory to give access
// to — and it is one query, which decides project by project in SQL: the
// roles and additional privileges held there, directly, through a group or
// through the organization, and the organization's guardrails, with a forbid
// winning inside that project only. Folding grants together across projects
// instead would let an allow in one project outvote a guardrail that closes
// it, or a forbid in one close another.
//
// An additional privilege counts exactly as a role does, because it is access
// held in a project like any other: a one-off grant of member: create opens
// the directory as the member role does.
func (s *Service) HoldsAnywhere(ctx context.Context, p model.Principal, subject authz.Subject, action authz.Action) (bool, error) {
	if !authz.KnownSubject(subject) || !authz.KnownAction(subject, action) {
		return false, nil
	}
	builtIn := map[authz.RoleSlug]authz.Document{}
	for _, role := range authz.BuiltInProjectRoles() {
		builtIn[role.Slug] = role.Permissions
	}
	allowed, err := s.st.HoldsInSomeProject(ctx, p, builtIn, subject, action, s.now())
	if err != nil {
		return false, fmt.Errorf("holds in some project: %w", err)
	}
	return allowed, nil
}

// Memberships returns one page of a project's memberships, oldest first, with
// the people and identities named, narrowed by the filter and counted across
// every page. The kinds asked for are the caller's to
// choose; the caller's permission to read each kind is settled before the
// call.
//
// The project's own memberships come first and then, marked as inherited,
// the memberships of its organization that carry a project role or a project
// privilege, each showing what it applies here.
func (s *Service) Memberships(ctx context.Context, projectID uuid.UUID, f store.MembershipFilter, page httpx.Page) (httpx.Listing[Membership], error) {
	f.At = s.now()
	got, err := s.st.ListProjectMemberships(ctx, projectID, f, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[Membership]{}, fmt.Errorf("list memberships: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.MembershipCursorKey)
	at, err := s.projectPlace(ctx, projectID)
	if err != nil {
		return httpx.Listing[Membership]{}, err
	}
	list, err := s.named(ctx, at, l.Rows)
	if err != nil {
		return httpx.Listing[Membership]{}, err
	}
	return httpx.ListingOf(l, list), nil
}

// Membership returns one membership of a project by id: its own, or one of its
// organization's that it inherits, marked.
func (s *Service) Membership(ctx context.Context, projectID, id uuid.UUID) (Membership, error) {
	row, err := s.st.GetProjectMembership(ctx, projectID, id)
	if errors.Is(err, store.ErrNotFound) {
		row, err = s.st.GetInheritedMembership(ctx, projectID, id)
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Membership{}, ErrMembershipNotFound
	case err != nil:
		return Membership{}, fmt.Errorf("get membership: %w", err)
	}
	return s.namedOne(ctx, projectID, row)
}

// namedOne is one membership of a project as the routes serve it.
func (s *Service) namedOne(ctx context.Context, projectID uuid.UUID, row model.Membership) (Membership, error) {
	at, err := s.projectPlace(ctx, projectID)
	if err != nil {
		return Membership{}, err
	}
	list, err := s.named(ctx, at, []model.Membership{row})
	if err != nil {
		return Membership{}, err
	}
	return list[0], nil
}

// Inherited is the refusal of a write, through a project, to a membership it
// inherits from its organization, naming that organization.
func Inherited(m Membership) error {
	if m.Organization == nil {
		return ErrMembershipInherited
	}
	return ErrMembershipInherited.With(authz.OrganizationParams(*m.Organization))
}

// AddMembership attaches a principal to a project with the roles given.
func (s *Service) AddMembership(ctx context.Context, c auth.Caller, projectID uuid.UUID, in MembershipInput) (Membership, error) {
	// The roles are checked before the principal is looked up, so a request
	// this server cannot act on is told which field is the problem rather than
	// which person could not be found.
	scope, err := s.projectRoleScope(ctx, projectID)
	if err != nil {
		return Membership{}, err
	}
	roles, err := s.newRoles(ctx, scope, in.Roles, nil)
	if err != nil {
		return Membership{}, err
	}
	subject, err := s.subject(ctx, in.SubjectType, in.SubjectID)
	if err != nil {
		return Membership{}, err
	}
	// Confinement is the store's, asked again inside the write; asking first
	// is what tells an external member, whom only a licence lets in, apart.
	placement, err := s.st.Placement(ctx, store.ProjectPlace(projectID), subject)
	if err != nil {
		return Membership{}, placementError(err)
	}
	if placement == model.PlacementExternal && !s.lic.OrganizationsEnabled() {
		return Membership{}, organizations.LicenseRequired()
	}
	row, err := s.st.CreateProjectMembership(ctx, projectID, subject, rows(roles))
	switch {
	case errors.Is(err, store.ErrConflict):
		return Membership{}, ErrMembershipExists
	case err != nil:
		return Membership{}, placementError(err)
	}
	s.recordMembership(ctx, c, audit.MembershipCreated, projectPlace(projectID), subject, slugs(roles))
	return s.namedOne(ctx, projectID, row)
}

// CheckPlacement answers whether a person owned by owner (nil for an
// instance-level one) who does not exist yet could be given a membership of
// this project, writing nothing: what an invitation asks before it makes the
// account. The organization's own are let in; an instance-level person in a
// project an organization owns is an external member, refused by its policy
// or, while the licence does not let organizations grow, as growth; anybody
// else is outside their scope.
func (s *Service) CheckPlacement(ctx context.Context, projectID uuid.UUID, owner *uuid.UUID) error {
	placement, err := s.st.PlacementOf(ctx, store.ProjectPlace(projectID), owner)
	if err != nil {
		return placementError(err)
	}
	if placement == model.PlacementExternal && !s.lic.OrganizationsEnabled() {
		return organizations.LicenseRequired()
	}
	return nil
}

// placementError is the answer for a confinement refusal from the store, or
// a failure to report.
func placementError(err error) error {
	switch {
	case errors.Is(err, model.ErrPrincipalOutOfScope), errors.Is(err, model.ErrExternalMembersNotAllowed):
		return err
	case errors.Is(err, store.ErrNotFound):
		return ErrProjectNotFound
	}
	if refusal := roleWriteError(err); refusal != nil {
		return refusal
	}
	return fmt.Errorf("create membership: %w", err)
}

// roleWriteError is the answer for the store refusing an assignment or a
// privilege that does not belong on its membership, or nil for any other
// error: a custom role that cannot be used there is a role this membership
// has no such thing as, and a target an organization's membership alone may
// carry is a setting that is not valid there.
func roleWriteError(err error) error {
	switch {
	case errors.Is(err, store.ErrRoleOutOfScope):
		return authz.ErrRoleNotFound
	case errors.Is(err, store.ErrTargetInvalid):
		return auth.ErrSettingInvalid.With(map[string]any{"setting": "target"})
	}
	return nil
}

// ValidateRoles answers whether the roles of a membership that does not exist
// yet could be assigned, writing nothing. It is the half of AddMembership that
// decides, from the same code, so that a caller who must write something else
// first — an invitation creates the account before the memberships — can refuse
// before it does rather than halfway through.
func (s *Service) ValidateRoles(ctx context.Context, projectID uuid.UUID, in []RoleAssignmentInput) error {
	scope, err := s.projectRoleScope(ctx, projectID)
	if err != nil {
		return err
	}
	_, err = s.newRoles(ctx, scope, in, nil)
	return err
}

// SetMembershipRoles replaces the roles a membership carries, which is what a
// PATCH means: the request sends the set rather than a change to it. It is
// refused when it would leave the project without an administrator.
func (s *Service) SetMembershipRoles(ctx context.Context, c auth.Caller, projectID, id uuid.UUID, in []RoleAssignmentInput) (Membership, error) {
	current, err := s.st.GetProjectMembership(ctx, projectID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Membership{}, ErrMembershipNotFound
	case err != nil:
		return Membership{}, fmt.Errorf("get membership: %w", err)
	}
	scope, err := s.projectRoleScope(ctx, projectID)
	if err != nil {
		return Membership{}, err
	}
	roles, err := s.newRoles(ctx, scope, in, current.Roles)
	if err != nil {
		return Membership{}, err
	}
	if !holdsPermanentAdmin(rows(roles)) {
		if err := s.keepsAnAdministrator(ctx, projectID, current); err != nil {
			return Membership{}, err
		}
	}
	row, err := s.st.ReplaceMembershipRoles(ctx, projectID, id, rows(roles))
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Membership{}, ErrMembershipNotFound
	case err != nil:
		if refusal := roleWriteError(err); refusal != nil {
			return Membership{}, refusal
		}
		return Membership{}, fmt.Errorf("replace roles: %w", err)
	}
	s.recordMembership(ctx, c, audit.MembershipRolesUpdated, projectPlace(projectID), row.Subject(), slugs(roles))
	return s.namedOne(ctx, projectID, row)
}

// RemoveMembership takes a principal's access away. It takes effect on their
// next request, because nothing caches what they hold.
func (s *Service) RemoveMembership(ctx context.Context, c auth.Caller, projectID, id uuid.UUID) error {
	current, err := s.st.GetProjectMembership(ctx, projectID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrMembershipNotFound
	case err != nil:
		return fmt.Errorf("get membership: %w", err)
	}
	if err := s.keepsAnAdministrator(ctx, projectID, current); err != nil {
		return err
	}
	if _, err := s.st.DeleteProjectMembership(ctx, projectID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrMembershipNotFound
		}
		return fmt.Errorf("delete membership: %w", err)
	}
	s.recordMembership(ctx, c, audit.MembershipDeleted, projectPlace(projectID), current.Subject(), nil)
	return nil
}

// Join gives an instance administrator an admin membership of a project they
// can see but are not in. It is recorded as what it is, and the project's
// other administrators see the membership like any other: the capability
// cannot be taken away — whoever holds the root key and the database can read
// everything — so it is made visible instead.
func (s *Service) Join(ctx context.Context, c auth.Caller, projectID uuid.UUID) error {
	_, err := s.st.CreateProjectMembership(ctx, projectID,
		model.PrincipalSubject(c.Principal), []store.NewRole{{Role: string(authz.RoleAdmin)}})
	switch {
	case errors.Is(err, store.ErrConflict):
		return ErrMembershipExists
	case err != nil:
		return fmt.Errorf("join project: %w", err)
	}
	s.audit.Record(ctx, audit.Event{
		Action: audit.ProjectJoinedByAdmin, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: projectID, Target: &c.Principal, Role: string(authz.RoleAdmin), At: s.now(),
	})
	return nil
}

// Leave removes the caller's own membership. The last administrator may not,
// for the same reason nobody may remove them.
func (s *Service) Leave(ctx context.Context, c auth.Caller, projectID uuid.UUID) error {
	current, err := s.st.FindProjectMembership(ctx, projectID, c.Principal)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrMembershipNotFound
	case err != nil:
		return fmt.Errorf("find membership: %w", err)
	}
	if err := s.keepsAnAdministrator(ctx, projectID, current); err != nil {
		return err
	}
	if _, err := s.st.DeleteProjectMembership(ctx, projectID, current.ID); err != nil {
		return fmt.Errorf("delete membership: %w", err)
	}
	s.recordMembership(ctx, c, audit.MembershipDeleted, projectPlace(projectID), model.PrincipalSubject(c.Principal), nil)
	return nil
}

// keepsAnAdministrator refuses a change that would leave the project with no
// permanent administrator that reaches a person. It is the project's half of
// the last_admin guard; the instance has its own.
//
// A group's administrator membership is one of those only while somebody who
// can sign in is in it: an empty group, or one of machine identities, is
// nobody to leave the project to, so detaching one is not what takes the last
// administrator away.
func (s *Service) keepsAnAdministrator(ctx context.Context, projectID uuid.UUID, m model.Membership) error {
	if !holdsPermanentAdminRoles(m.Roles) {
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
	others, err := s.st.CountProjectRoleHolders(ctx, projectID, string(authz.RoleAdmin), m.ID)
	if err != nil {
		return fmt.Errorf("count administrators: %w", err)
	}
	if others == 0 {
		return auth.ErrLastAdmin
	}
	return nil
}

// holdsPermanentAdmin reports whether the roles asked for include an
// administrator who does not expire.
func holdsPermanentAdmin(roles []store.NewRole) bool {
	return slices.ContainsFunc(roles, func(r store.NewRole) bool {
		return r.Role == string(authz.RoleAdmin) && r.Temporary == nil
	})
}

// holdsPermanentAdminRoles is the same question about what is stored.
func holdsPermanentAdminRoles(roles []model.RoleAssignment) bool {
	return slices.ContainsFunc(roles, func(r model.RoleAssignment) bool {
		return r.Role == string(authz.RoleAdmin) && r.Temporary == nil
	})
}

// slugs names the roles of a change, for the audit event: a custom role by its
// own slug rather than by the marker the row carries.
func slugs(roles []assignment) []string {
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		out = append(out, r.slug)
	}
	return out
}

// assignment is one role a request asked for, resolved: the row to write and
// the slug to record, which for a custom role is its own rather than the
// marker the row carries.
type assignment struct {
	row  store.NewRole
	slug string
}

// roleScope is where the roles of a request are looked up and written: which
// target they are for, which roles it takes, and which built-in ones are
// hidden there.
type roleScope struct {
	target string
	// resolve turns what a request named into the row to write and the slug
	// to show, or role_not_found.
	resolve func(ctx context.Context, r RoleAssignmentInput) (store.NewRole, string, error)
	hidden  hidden
}

// projectRoleScope is a project's own membership: the four built-in roles,
// the project's custom roles and its organization's.
func (s *Service) projectRoleScope(ctx context.Context, projectID uuid.UUID) (roleScope, error) {
	hid, err := s.hiddenRoles(ctx, projectID)
	if err != nil {
		return roleScope{}, err
	}
	return roleScope{
		target: model.TargetScope, hidden: hid,
		resolve: func(ctx context.Context, r RoleAssignmentInput) (store.NewRole, string, error) {
			return s.resolveRole(ctx, r, authz.BuiltInRoleSlug,
				func(slug string) (model.ProjectRole, error) { return s.st.GetUsableRole(ctx, projectID, slug) },
				func(id uuid.UUID) (model.ProjectRole, error) { return s.st.GetUsableRoleByID(ctx, projectID, id) })
		},
	}, nil
}

// newRoles validates the roles a request asks for and turns them into what the
// store writes. A slug this server has no role for is role_not_found rather
// than a membership that grants nothing; a hidden built-in role cannot be newly
// assigned, but one the membership already holds may be kept, so that editing
// an unrelated role does not take it away. An empty list is refused by the
// handler, which is where a request naming nothing to do is answered.
//
// current is what the membership carries now, empty when it is being created;
// only its assignments of the scope's target are compared. An assignment that
// is unchanged — the same role for the same range — keeps the window it already
// has: restarting the clock on every PATCH would extend a running grant
// whenever somebody edited another role.
func (s *Service) newRoles(ctx context.Context, scope roleScope, in []RoleAssignmentInput, current []model.RoleAssignment) ([]assignment, error) {
	current = ofTarget(current, scope.target)
	now := s.now()
	out := make([]assignment, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, r := range in {
		row, slug, err := scope.resolve(ctx, r)
		if err != nil {
			return nil, err
		}
		row.Target = scope.target
		held := slices.ContainsFunc(current, func(c model.RoleAssignment) bool { return sameRole(c, row) })
		if blocked, _ := scope.hidden.by(authz.RoleSlug(slug)); blocked && !held {
			return nil, ErrRoleHidden.With(map[string]any{"role": slug})
		}
		window, err := temporaryWindow(r, current, row, now)
		if err != nil {
			return nil, err
		}
		row.Temporary = window
		key := row.Role + "\x1f" + slug
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, assignment{row: row, slug: slug})
	}
	return out, nil
}

// ofTarget keeps the assignments of one target.
func ofTarget(roles []model.RoleAssignment, target string) []model.RoleAssignment {
	out := make([]model.RoleAssignment, 0, len(roles))
	for _, r := range roles {
		if r.Target == target || (r.Target == "" && target == model.TargetScope) {
			out = append(out, r)
		}
	}
	return out
}

// resolveRole turns what a request named into the row to write and the slug to
// show: a built-in slug, a custom role's slug, or the marker with an id. builtIn
// says which slugs are built-in where the role is asked for, and bySlug and byID
// look a custom role up among the ones usable there.
func (s *Service) resolveRole(_ context.Context, r RoleAssignmentInput, builtIn func(authz.RoleSlug) bool,
	bySlug func(string) (model.ProjectRole, error), byID func(uuid.UUID) (model.ProjectRole, error)) (store.NewRole, string, error) {
	var (
		row model.ProjectRole
		err error
	)
	switch {
	case r.CustomRoleID == "" && r.Role != string(authz.RoleCustom):
		if builtIn(authz.RoleSlug(r.Role)) {
			return store.NewRole{Role: r.Role}, r.Role, nil
		}
		// Not a built-in slug: a custom role by its own slug.
		row, err = bySlug(r.Role)
	default:
		id, perr := uuid.Parse(r.CustomRoleID)
		if perr != nil || byID == nil {
			// The marker names no role without an id, and an id that is not
			// one names no role either.
			return store.NewRole{}, "", authz.ErrRoleNotFound
		}
		row, err = byID(id)
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return store.NewRole{}, "", authz.ErrRoleNotFound
	case err != nil:
		return store.NewRole{}, "", fmt.Errorf("get role: %w", err)
	}
	return store.NewRole{Role: string(authz.RoleCustom), CustomRoleID: &row.ID}, row.Slug, nil
}

// temporaryWindow decides what window an assignment gets: none, the one it
// already had, or a fresh one from the range the request named. The window is
// always derived from the service clock and never taken from the request, so
// nobody grants themselves a start in the past or an end in the far future.
func temporaryWindow(r RoleAssignmentInput, current []model.RoleAssignment, row store.NewRole, now time.Time) (*model.TemporaryWindow, error) {
	if !r.IsTemporary && r.TemporaryRange == "" && r.TemporaryMode == "" {
		return nil, nil
	}
	if r.TemporaryMode != "" && r.TemporaryMode != model.TemporaryModeRelative {
		// One mode exists; anything else would be a window this server cannot
		// derive, and granting a permanent role instead would be worse.
		return nil, model.ErrTemporaryRangeInvalid
	}
	d, err := model.ParseTemporaryRange(r.TemporaryRange)
	if err != nil {
		return nil, err
	}
	for _, c := range current {
		if !sameRole(c, row) || c.Temporary == nil || c.Temporary.Range != r.TemporaryRange {
			continue
		}
		// Unchanged: the same role for the same length. It keeps the window it
		// is already running, so an edit elsewhere on the membership does not
		// silently extend it.
		return &model.TemporaryWindow{
			Mode: model.TemporaryModeRelative, Range: r.TemporaryRange,
			Start: c.Temporary.Start, End: c.Temporary.End,
		}, nil
	}
	return &model.TemporaryWindow{
		Mode: model.TemporaryModeRelative, Range: r.TemporaryRange, Start: now, End: now.Add(d),
	}, nil
}

// sameRole reports whether a stored assignment and one being written name the
// same role: the same slug, and the same custom role where they name one.
func sameRole(c model.RoleAssignment, row store.NewRole) bool {
	if c.Role != row.Role {
		return false
	}
	switch {
	case c.CustomRoleID == nil && row.CustomRoleID == nil:
		return true
	case c.CustomRoleID == nil || row.CustomRoleID == nil:
		return false
	}
	return *c.CustomRoleID == *row.CustomRoleID
}

// rows is what the store writes, and names what the audit event records.
func rows(list []assignment) []store.NewRole {
	out := make([]store.NewRole, 0, len(list))
	for _, a := range list {
		out = append(out, a.row)
	}
	return out
}

// subject resolves the subject of a membership: which kind, and who. A subject
// this server cannot attach is named rather than ignored.
func (s *Service) subject(ctx context.Context, kind, id string) (model.Subject, error) {
	parsed, err := uuid.Parse(id)
	switch kind {
	case string(model.PrincipalUser), "":
		if err != nil {
			return model.Subject{}, auth.ErrUserNotFound
		}
		if _, err := s.st.GetUser(ctx, parsed); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return model.Subject{}, auth.ErrUserNotFound
			}
			return model.Subject{}, fmt.Errorf("get user: %w", err)
		}
		return model.PrincipalSubject(model.Principal{Type: model.PrincipalUser, ID: parsed}), nil
	case string(model.PrincipalIdentity):
		if err != nil {
			return model.Subject{}, ErrIdentityNotFound
		}
		if _, err := s.st.GetIdentity(ctx, parsed); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return model.Subject{}, ErrIdentityNotFound
			}
			return model.Subject{}, fmt.Errorf("get identity: %w", err)
		}
		return model.PrincipalSubject(model.Principal{Type: model.PrincipalIdentity, ID: parsed}), nil
	case SubjectGroup:
		if err != nil {
			return model.Subject{}, auth.ErrGroupNotFound
		}
		if _, err := s.st.GetGroup(ctx, parsed); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return model.Subject{}, auth.ErrGroupNotFound
			}
			return model.Subject{}, fmt.Errorf("get group: %w", err)
		}
		return model.GroupSubject(parsed), nil
	default:
		return model.Subject{}, auth.ErrFieldNotSupported.With(map[string]any{"field": "subject"})
	}
}

// SubjectGroup is the subject type of a membership a group holds. Groups are
// not principals — a group is a set of them — so it is not a
// model.PrincipalType.
const SubjectGroup = model.SubjectGroup

// place is where a page of memberships is listed: a project, with the
// organization that owns it if one does, or an organization itself.
type place struct {
	// project is the project listed, the zero id for an organization.
	project uuid.UUID
	// organization owns the project, or is the organization listed; nil for
	// an instance-level project.
	organization *model.OrganizationRef
}

// projectPlace reads the place a project's memberships are listed at.
func (s *Service) projectPlace(ctx context.Context, projectID uuid.UUID) (place, error) {
	p, err := s.st.GetProject(ctx, projectID.String(), true)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return place{}, ErrProjectNotFound
	case err != nil:
		return place{}, fmt.Errorf("get project: %w", err)
	}
	at := place{project: projectID}
	if p.OrganizationID != nil {
		refs, err := s.st.OrganizationRefs(ctx, []uuid.UUID{*p.OrganizationID})
		if err != nil {
			return place{}, fmt.Errorf("organization: %w", err)
		}
		if ref, ok := refs[*p.OrganizationID]; ok {
			at.organization = &ref
		}
	}
	return at, nil
}

// named fills in the people, identities and groups a page of memberships
// points at, and what each principal also holds through a group, in one query
// per kind rather than one per row. At a project, an organization's
// membership is inherited and shows the project roles it applies there; at
// the organization it shows both kinds side by side.
func (s *Service) named(ctx context.Context, at place, rows []model.Membership) ([]Membership, error) {
	users, identities := make([]uuid.UUID, 0, len(rows)), make([]uuid.UUID, 0, len(rows))
	groups := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		switch {
		case r.UserID != nil:
			users = append(users, *r.UserID)
		case r.IdentityID != nil:
			identities = append(identities, *r.IdentityID)
		case r.GroupID != nil:
			groups = append(groups, *r.GroupID)
		}
	}
	people, err := s.st.GetUsersByID(ctx, users)
	if err != nil {
		return nil, fmt.Errorf("name members: %w", err)
	}
	byUser := make(map[uuid.UUID]model.User, len(people))
	for _, p := range people {
		byUser[p.ID] = p
	}
	machines, err := s.st.GetIdentitiesByID(ctx, identities)
	if err != nil {
		return nil, fmt.Errorf("name identities: %w", err)
	}
	byIdentity := make(map[uuid.UUID]model.Identity, len(machines))
	for _, m := range machines {
		byIdentity[m.ID] = m
	}
	named, err := s.st.GetGroupsByID(ctx, groups)
	if err != nil {
		return nil, fmt.Errorf("name groups: %w", err)
	}
	byGroup := make(map[uuid.UUID]model.Group, len(named))
	for _, g := range named {
		byGroup[g.ID] = g
	}
	counts, err := s.st.CountGroupMembers(ctx, groups)
	if err != nil {
		return nil, fmt.Errorf("count group members: %w", err)
	}
	now := s.now()
	// What each person and identity on the page also reaches through a group,
	// read for the page rather than once per row.
	var via map[uuid.UUID][]authz.GroupRoles
	if at.project != uuid.Nil {
		via, err = s.st.ViaGroups(ctx, at.project, users, identities, now)
	} else {
		via, err = s.st.OrganizationViaGroups(ctx, at.organization.ID, users, identities, now)
	}
	if err != nil {
		return nil, fmt.Errorf("groups of members: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	privileges, err := s.st.CountAdditionalPrivileges(ctx, ids, "")
	if err != nil {
		return nil, fmt.Errorf("count privileges: %w", err)
	}
	projectPrivileges, err := s.st.CountAdditionalPrivileges(ctx, ids, model.TargetProjects)
	if err != nil {
		return nil, fmt.Errorf("count privileges: %w", err)
	}

	list := make([]Membership, 0, len(rows))
	for _, r := range rows {
		m := Membership{
			Membership: r, ViaGroups: []ViaGroup{}, Privileges: privileges[r.ID],
			ProjectRoles: []model.RoleAssignment{},
		}
		roles := assignments(r.Roles, now)
		switch {
		case r.OrganizationID == nil:
			m.Roles = roles
		case at.project != uuid.Nil:
			// Inherited: what applies here is what it applies in every
			// project of the organization.
			m.Inherited, m.Organization = true, at.organization
			m.Roles, m.Privileges = ofTarget(roles, model.TargetProjects), projectPrivileges[r.ID]
		default:
			m.Organization = at.organization
			m.Roles, m.ProjectRoles = ofTarget(roles, model.TargetScope), ofTarget(roles, model.TargetProjects)
		}
		var owner *uuid.UUID
		switch {
		case r.UserID != nil:
			if u, ok := byUser[*r.UserID]; ok {
				m.User, owner = &u, u.OrganizationID
			}
			m.ViaGroups = viaGroups(via[*r.UserID], at.organization)
		case r.IdentityID != nil:
			if i, ok := byIdentity[*r.IdentityID]; ok {
				m.Identity, owner = &i, i.OrganizationID
			}
			m.ViaGroups = viaGroups(via[*r.IdentityID], at.organization)
		case r.GroupID != nil:
			if g, ok := byGroup[*r.GroupID]; ok {
				m.Group, owner = &g, g.OrganizationID
			}
			m.GroupMembers = counts[*r.GroupID]
		}
		// An external member is an instance-level principal inside an
		// organization or one of its projects.
		m.External = owner == nil && at.organization != nil
		list = append(list, m)
	}
	return list, nil
}

// viaGroups names the groups a principal's access comes through, with the
// organization whose membership a group holds where that is how it reaches.
// Only one organization is ever in play — the project's or the one listed —
// so a group's organization slug is that one.
func viaGroups(groups []authz.GroupRoles, organization *model.OrganizationRef) []ViaGroup {
	out := make([]ViaGroup, 0, len(groups))
	for _, g := range groups {
		v := ViaGroup{Slug: g.Slug, Roles: g.Roles}
		if g.Organization != "" {
			v.Organization = organization
		}
		out = append(out, v)
	}
	return out
}

// assignments marks the stored assignments whose window has closed. Expiry is
// decided against the service clock, the same moment the resolution query was
// asked about.
func assignments(roles []model.RoleAssignment, at time.Time) []model.RoleAssignment {
	out := make([]model.RoleAssignment, 0, len(roles))
	for _, r := range roles {
		r.Expired = r.Temporary.Expired(at)
		out = append(out, r)
	}
	return out
}

// auditPlace is where a membership change happened, for the event: a project,
// or an organization.
type auditPlace struct {
	project      uuid.UUID
	organization uuid.UUID
}

func projectPlace(id uuid.UUID) auditPlace      { return auditPlace{project: id} }
func organizationPlace(id uuid.UUID) auditPlace { return auditPlace{organization: id} }

// recordMembership reports a change to who may reach a project or an
// organization: who did it, whose access changed, and which roles are on the
// membership now. A group is not a principal, so it is named as the group the
// change was about rather than as the target. A change at an organization
// carries it; one inside a project an organization owns gains it from the
// sink the server wraps around this one.
func (s *Service) recordMembership(ctx context.Context, c auth.Caller, action string, at auditPlace, target model.Subject, roles []string) {
	e := audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: at.project, OrganizationID: at.organization, Role: strings.Join(roles, ","), At: s.now(),
	}
	if target.Kind == model.SubjectGroup {
		e.GroupID = target.ID
	} else {
		principal := model.Principal{Type: model.PrincipalType(target.Kind), ID: target.ID}
		e.Target = &principal
	}
	s.audit.Record(ctx, e)
}

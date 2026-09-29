package projects

import (
	"context"
	"encoding/json"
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
)

// Membership is one attachment of a subject to a project as the routes serve
// it: who, the roles they carry, and enough of the person, the identity or the
// group to show them. A user is named as they are shown to a non-administrator,
// without an address.
type Membership struct {
	ID       uuid.UUID
	Subject  store.Subject
	User     *model.User
	Identity *model.Identity
	// Group and GroupMembers name the group a membership attaches, nil and
	// zero when it attaches one principal.
	Group        *model.Group
	GroupMembers int
	Roles        []RoleAssignment
	// Privileges is how many additional privileges the membership carries,
	// expired ones included, which is what a listing shows beside the roles.
	Privileges int
	// ViaGroups is what this principal also holds in the project through a
	// group they are in, in slug order. It is empty on a group's own row: a
	// group reaches a project directly or not at all.
	ViaGroups []store.GroupRoles
	CreatedAt time.Time
}

// RoleAssignment is one role a membership carries, with the five temporary
// fields and whether the window has closed. An expired assignment is listed,
// marked, until somebody removes it: "who had prod access last Tuesday" is
// the question it answers.
type RoleAssignment struct {
	ID   uuid.UUID
	Role string
	// CustomRoleID and CustomRoleSlug are the custom role this assignment
	// names, both nil when Role is a built-in slug.
	CustomRoleID             *uuid.UUID
	CustomRoleSlug           *string
	IsTemporary              bool
	TemporaryMode            string
	TemporaryRange           string
	TemporaryAccessStartTime *time.Time
	TemporaryAccessEndTime   *time.Time
	Expired                  bool
}

// MembershipInput names a principal and the roles to give them.
type MembershipInput struct {
	SubjectType string
	SubjectID   string
	Roles       []RoleInput
}

// RoleInput is one role a request asks for: a built-in slug, a custom role's
// slug, or the marker with the custom role's id beside it, which is the shape
// Infisical uses and the one the CLI and the web UI send. A temporary
// assignment carries the range it should last; the window is derived here and
// never sent by a client.
type RoleInput struct {
	Role           string
	CustomRoleID   string
	IsTemporary    bool
	TemporaryMode  string
	TemporaryRange string
}

// MembershipQuery narrows a listing to one kind of principal.
type MembershipQuery struct {
	// Type is "user", "identity" or "group"; empty is every kind the caller
	// may read.
	Type string
}

// ProjectStanding answers internal/authz's one question about storage: where a
// principal stands in one project, with the expiry of a temporary assignment
// and of a temporary privilege filtered in the query rather than afterwards.
func (s *Service) ProjectStanding(ctx context.Context, project uuid.UUID, p model.Principal) (authz.Standing, error) {
	standing, err := s.st.ProjectStanding(ctx, project, p, s.now())
	if err != nil {
		return authz.Standing{}, fmt.Errorf("project standing: %w", err)
	}
	return resolvedStanding(standing)
}

// resolvedStanding turns what the store read into what internal/authz reads.
// The group rows come back with it because the query that finds a caller's
// memberships is the one that joins group_members.
func resolvedStanding(in store.Standing) (authz.Standing, error) {
	out := authz.Standing{Member: in.Member, Roles: roleSlugs(in.Roles)}
	for _, g := range in.Groups {
		out.Groups = append(out.Groups, authz.GroupRoles{Slug: g.Slug, Roles: roleSlugs(g.Roles)})
	}
	for _, g := range in.RoleGrants {
		grant, err := resolvedGrant(g)
		if err != nil {
			return authz.Standing{}, err
		}
		out.RoleGrants = append(out.RoleGrants, grant)
	}
	for _, g := range in.Privileges {
		grant, err := resolvedGrant(g)
		if err != nil {
			return authz.Standing{}, err
		}
		out.Privileges = append(out.Privileges, grant)
	}
	return out, nil
}

// resolvedGrant reads one stored grant. A document is stored whole and read
// whole; it was validated on the way in, so anything unreadable here is a
// broken row rather than a refusal to report to the caller.
func resolvedGrant(in store.Grant) (authz.Grant, error) {
	out := authz.Grant{Slug: authz.RoleSlug(in.Slug), Group: in.GroupSlug, EndsAt: in.EndsAt}
	if in.Permissions == nil {
		return out, nil
	}
	if err := json.Unmarshal(in.Permissions, &out.Permissions); err != nil {
		return authz.Grant{}, fmt.Errorf("read permissions: %w", err)
	}
	return out, nil
}

// roleSlugs is a list of stored role names as internal/authz names them.
func roleSlugs(roles []string) []authz.RoleSlug {
	out := make([]authz.RoleSlug, 0, len(roles))
	for _, role := range roles {
		out = append(out, authz.RoleSlug(role))
	}
	return out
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
	rows, err := s.st.ProjectRolesOf(ctx, p, ids, s.now())
	if err != nil {
		return nil, fmt.Errorf("project roles: %w", err)
	}
	out := make(map[uuid.UUID]authz.Standing, len(rows))
	for id, standing := range rows {
		resolved, err := resolvedStanding(standing)
		if err != nil {
			return nil, err
		}
		out[id] = resolved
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

// HoldsAnywhere reports whether the caller holds this permission in any
// project at all. It is what a route that is not about one project asks —
// finding someone in the directory to give access to — and it is one query,
// because the grants are expanded here rather than in SQL.
//
// An additional privilege counts exactly as a role does, because it is access
// held in a project like any other: a one-off grant of member: create opens
// the directory as the member role does. A privilege's rules are its own
// document, never looked up among the built-in roles, for the reason
// authz.Resolve keeps the two apart.
func (s *Service) HoldsAnywhere(ctx context.Context, p model.Principal, subject authz.Subject, action authz.Action) (bool, error) {
	roles, privileges, err := s.st.ProjectGrantsOfPrincipal(ctx, p, s.now())
	if err != nil {
		return false, fmt.Errorf("project grants: %w", err)
	}
	for _, held := range roles {
		grant, err := resolvedGrant(held)
		if err != nil {
			return false, err
		}
		document := grant.Permissions
		if role, ok := authz.BuiltInProjectRole(grant.Slug); ok {
			document = role.Permissions
		}
		if authz.Allowed(document, subject, action, nil) {
			return true, nil
		}
	}
	for _, held := range privileges {
		grant, err := resolvedGrant(held)
		if err != nil {
			return false, err
		}
		if authz.Allowed(grant.Permissions, subject, action, nil) {
			return true, nil
		}
	}
	return false, nil
}

// Memberships returns one page of a project's memberships, oldest first, with
// the people and identities named, narrowed by the filter and counted across
// every page. The kinds asked for are the caller's to
// choose; the caller's permission to read each kind is settled before the
// call.
func (s *Service) Memberships(ctx context.Context, projectID uuid.UUID, f store.MembershipFilter, page httpx.Page) (httpx.Listing[Membership], error) {
	f.At = s.now()
	got, err := s.st.ListProjectMemberships(ctx, projectID, f, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[Membership]{}, fmt.Errorf("list memberships: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.MembershipCursorKey)
	list, err := s.named(ctx, projectID, l.Rows)
	if err != nil {
		return httpx.Listing[Membership]{}, err
	}
	return httpx.ListingOf(l, list), nil
}

// Membership returns one membership of a project by id.
func (s *Service) Membership(ctx context.Context, projectID, id uuid.UUID) (Membership, error) {
	row, err := s.st.GetProjectMembership(ctx, projectID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Membership{}, ErrMembershipNotFound
	case err != nil:
		return Membership{}, fmt.Errorf("get membership: %w", err)
	}
	list, err := s.named(ctx, projectID, []store.Membership{row})
	if err != nil {
		return Membership{}, err
	}
	return list[0], nil
}

// AddMembership attaches a principal to a project with the roles given.
func (s *Service) AddMembership(ctx context.Context, c auth.Caller, projectID uuid.UUID, in MembershipInput) (Membership, error) {
	// The roles are checked before the principal is looked up, so a request
	// this server cannot act on is told which field is the problem rather than
	// which person could not be found.
	roles, err := s.newRoles(ctx, projectID, in.Roles, nil)
	if err != nil {
		return Membership{}, err
	}
	subject, err := s.subject(ctx, in.SubjectType, in.SubjectID)
	if err != nil {
		return Membership{}, err
	}
	row, err := s.st.CreateProjectMembership(ctx, projectID, subject, rows(roles))
	switch {
	case errors.Is(err, store.ErrConflict):
		return Membership{}, ErrMembershipExists
	case err != nil:
		return Membership{}, fmt.Errorf("create membership: %w", err)
	}
	s.recordMembership(ctx, c, audit.MembershipCreated, projectID, subject, slugs(roles))
	list, err := s.named(ctx, projectID, []store.Membership{row})
	if err != nil {
		return Membership{}, err
	}
	return list[0], nil
}

// ValidateRoles answers whether the roles of a membership that does not exist
// yet could be assigned, writing nothing. It is the half of AddMembership that
// decides, from the same code, so that a caller who must write something else
// first — an invitation creates the account before the memberships — can refuse
// before it does rather than halfway through.
func (s *Service) ValidateRoles(ctx context.Context, projectID uuid.UUID, in []RoleInput) error {
	_, err := s.newRoles(ctx, projectID, in, nil)
	return err
}

// SetMembershipRoles replaces the roles a membership carries, which is what a
// PATCH means: the request sends the set rather than a change to it. It is
// refused when it would leave the project without an administrator.
func (s *Service) SetMembershipRoles(ctx context.Context, c auth.Caller, projectID, id uuid.UUID, in []RoleInput) (Membership, error) {
	current, err := s.st.GetProjectMembership(ctx, projectID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Membership{}, ErrMembershipNotFound
	case err != nil:
		return Membership{}, fmt.Errorf("get membership: %w", err)
	}
	roles, err := s.newRoles(ctx, projectID, in, current.Roles)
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
		return Membership{}, fmt.Errorf("replace roles: %w", err)
	}
	s.recordMembership(ctx, c, audit.MembershipRolesUpdated, projectID, row.Subject(), slugs(roles))
	list, err := s.named(ctx, projectID, []store.Membership{row})
	if err != nil {
		return Membership{}, err
	}
	return list[0], nil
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
	s.recordMembership(ctx, c, audit.MembershipDeleted, projectID, current.Subject(), nil)
	return nil
}

// Join gives an instance administrator an admin membership of a project they
// can see but are not in. It is recorded as what it is, and the project's
// other administrators see the membership like any other: the capability
// cannot be taken away — whoever holds the root key and the database can read
// everything — so it is made visible instead.
func (s *Service) Join(ctx context.Context, c auth.Caller, projectID uuid.UUID) error {
	_, err := s.st.CreateProjectMembership(ctx, projectID,
		store.PrincipalSubject(c.Principal), []store.NewRole{{Role: string(authz.RoleAdmin)}})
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
	s.recordMembership(ctx, c, audit.MembershipDeleted, projectID, store.PrincipalSubject(c.Principal), nil)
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
func (s *Service) keepsAnAdministrator(ctx context.Context, projectID uuid.UUID, m store.Membership) error {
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
func holdsPermanentAdminRoles(roles []store.MembershipRole) bool {
	return slices.ContainsFunc(roles, func(r store.MembershipRole) bool {
		return r.Role == string(authz.RoleAdmin) && !r.IsTemporary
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

// newRoles validates the roles a request asks for and turns them into what the
// store writes. A slug this server has no role for is role_not_found rather
// than a membership that grants nothing; a hidden built-in role cannot be newly
// assigned, but one the membership already holds may be kept, so that editing
// an unrelated role does not take it away. An empty list is refused by the
// handler, which is where a request naming nothing to do is answered.
//
// current is what the membership carries now, empty when it is being created.
// An assignment that is unchanged — the same role for the same range — keeps
// the window it already has: restarting the clock on every PATCH would extend a
// running grant whenever somebody edited another role.
func (s *Service) newRoles(ctx context.Context, projectID uuid.UUID, in []RoleInput, current []store.MembershipRole) ([]assignment, error) {
	hid, err := s.hiddenRoles(ctx, projectID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]assignment, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, r := range in {
		row, slug, err := s.resolveRole(ctx, projectID, r)
		if err != nil {
			return nil, err
		}
		held := slices.ContainsFunc(current, func(c store.MembershipRole) bool { return sameRole(c, row) })
		if blocked, _ := hid.by(authz.RoleSlug(slug)); blocked && !held {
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

// resolveRole turns what a request named into the row to write and the slug to
// show: a built-in slug, a custom role's slug, or the marker with an id.
func (s *Service) resolveRole(ctx context.Context, projectID uuid.UUID, r RoleInput) (store.NewRole, string, error) {
	if r.CustomRoleID == "" && r.Role != string(authz.RoleCustom) {
		if authz.BuiltInRoleSlug(authz.RoleSlug(r.Role)) {
			return store.NewRole{Role: r.Role}, r.Role, nil
		}
		// Not a built-in slug: a custom role of this project by its own slug.
		row, err := s.st.GetProjectRole(ctx, projectID, r.Role)
		switch {
		case errors.Is(err, store.ErrNotFound):
			return store.NewRole{}, "", authz.ErrRoleNotFound
		case err != nil:
			return store.NewRole{}, "", fmt.Errorf("get role: %w", err)
		}
		return store.NewRole{Role: string(authz.RoleCustom), CustomRoleID: &row.ID}, row.Slug, nil
	}
	id, err := uuid.Parse(r.CustomRoleID)
	if err != nil {
		// The marker names no role without an id, and an id that is not one
		// names no role either.
		return store.NewRole{}, "", authz.ErrRoleNotFound
	}
	row, err := s.st.GetProjectRoleByID(ctx, projectID, id)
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
func temporaryWindow(r RoleInput, current []store.MembershipRole, row store.NewRole, now time.Time) (*store.TemporaryWindow, error) {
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
		if !sameRole(c, row) || !c.IsTemporary || deref(c.TemporaryRange) != r.TemporaryRange {
			continue
		}
		if c.TemporaryAccessStartTime == nil || c.TemporaryAccessEndTime == nil {
			break
		}
		// Unchanged: the same role for the same length. It keeps the window it
		// is already running, so an edit elsewhere on the membership does not
		// silently extend it.
		return &store.TemporaryWindow{
			Mode: model.TemporaryModeRelative, Range: r.TemporaryRange,
			Start: *c.TemporaryAccessStartTime, End: *c.TemporaryAccessEndTime,
		}, nil
	}
	return &store.TemporaryWindow{
		Mode: model.TemporaryModeRelative, Range: r.TemporaryRange, Start: now, End: now.Add(d),
	}, nil
}

// sameRole reports whether a stored assignment and one being written name the
// same role: the same slug, and the same custom role where they name one.
func sameRole(c store.MembershipRole, row store.NewRole) bool {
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

// deref is the empty string for a nil pointer, for the stored fields that are
// null on an assignment that does not expire.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// subject resolves the subject of a membership: which kind, and who. A subject
// this server cannot attach is named rather than ignored.
func (s *Service) subject(ctx context.Context, kind, id string) (store.Subject, error) {
	parsed, err := uuid.Parse(id)
	switch kind {
	case string(model.PrincipalUser), "":
		if err != nil {
			return store.Subject{}, auth.ErrUserNotFound
		}
		if _, err := s.st.GetUser(ctx, parsed); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return store.Subject{}, auth.ErrUserNotFound
			}
			return store.Subject{}, fmt.Errorf("get user: %w", err)
		}
		return store.PrincipalSubject(model.Principal{Type: model.PrincipalUser, ID: parsed}), nil
	case string(model.PrincipalIdentity):
		if err != nil {
			return store.Subject{}, ErrIdentityNotFound
		}
		if _, err := s.st.GetIdentity(ctx, parsed); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return store.Subject{}, ErrIdentityNotFound
			}
			return store.Subject{}, fmt.Errorf("get identity: %w", err)
		}
		return store.PrincipalSubject(model.Principal{Type: model.PrincipalIdentity, ID: parsed}), nil
	case SubjectGroup:
		if err != nil {
			return store.Subject{}, auth.ErrGroupNotFound
		}
		if _, err := s.st.GetGroup(ctx, parsed); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return store.Subject{}, auth.ErrGroupNotFound
			}
			return store.Subject{}, fmt.Errorf("get group: %w", err)
		}
		return store.GroupSubject(parsed), nil
	default:
		return store.Subject{}, auth.ErrFieldNotSupported.With(map[string]any{"field": "subject"})
	}
}

// SubjectGroup is the subject type of a membership a group holds. Groups are
// not principals — a group is a set of them — so it is not a
// model.PrincipalType.
const SubjectGroup = store.SubjectGroup

// named fills in the people, identities and groups a page of memberships
// points at, and what each principal also holds through a group, in one query
// per kind rather than one per row.
func (s *Service) named(ctx context.Context, projectID uuid.UUID, rows []store.Membership) ([]Membership, error) {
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
	at := s.now()
	// What each person and identity on the page also reaches through a group,
	// read for the page rather than once per row.
	via, err := s.st.ViaGroups(ctx, projectID, users, identities, at)
	if err != nil {
		return nil, fmt.Errorf("groups of members: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	privileges, err := s.st.CountAdditionalPrivileges(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("count privileges: %w", err)
	}

	list := make([]Membership, 0, len(rows))
	for _, r := range rows {
		m := Membership{
			ID: r.ID, Subject: r.Subject(), CreatedAt: r.CreatedAt,
			Roles: assignments(r.Roles, at), ViaGroups: []store.GroupRoles{},
			Privileges: privileges[r.ID],
		}
		switch {
		case r.UserID != nil:
			if u, ok := byUser[*r.UserID]; ok {
				m.User = &u
			}
			m.ViaGroups = append(m.ViaGroups, via[*r.UserID]...)
		case r.IdentityID != nil:
			if i, ok := byIdentity[*r.IdentityID]; ok {
				m.Identity = &i
			}
			m.ViaGroups = append(m.ViaGroups, via[*r.IdentityID]...)
		case r.GroupID != nil:
			if g, ok := byGroup[*r.GroupID]; ok {
				m.Group = &g
			}
			m.GroupMembers = counts[*r.GroupID]
		}
		list = append(list, m)
	}
	return list, nil
}

// assignments turns stored role rows into what the routes serve, marking the
// ones whose window has closed. Expiry is decided against the service clock,
// the same moment the resolution query was asked about.
func assignments(roles []store.MembershipRole, at time.Time) []RoleAssignment {
	out := make([]RoleAssignment, 0, len(roles))
	for _, r := range roles {
		a := RoleAssignment{
			ID: r.ID, Role: r.Role, CustomRoleID: r.CustomRoleID, CustomRoleSlug: r.CustomRoleSlug,
			IsTemporary:              r.IsTemporary,
			TemporaryAccessStartTime: r.TemporaryAccessStartTime,
			TemporaryAccessEndTime:   r.TemporaryAccessEndTime,
			Expired:                  r.IsTemporary && r.TemporaryAccessEndTime != nil && !r.TemporaryAccessEndTime.After(at),
		}
		if r.TemporaryMode != nil {
			a.TemporaryMode = *r.TemporaryMode
		}
		if r.TemporaryRange != nil {
			a.TemporaryRange = *r.TemporaryRange
		}
		out = append(out, a)
	}
	return out
}

// recordMembership reports a change to who may reach a project: who did it,
// whose access changed, and which roles are on the membership now. A group is
// not a principal, so it is named as the group the change was about rather
// than as the target.
func (s *Service) recordMembership(ctx context.Context, c auth.Caller, action string, projectID uuid.UUID, target store.Subject, roles []string) {
	e := audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: projectID, Role: strings.Join(roles, ","), At: s.now(),
	}
	if target.Kind == store.SubjectGroup {
		e.GroupID = target.ID
	} else {
		principal := model.Principal{Type: model.PrincipalType(target.Kind), ID: target.ID}
		e.Target = &principal
	}
	s.audit.Record(ctx, e)
}

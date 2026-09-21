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
	ID                       uuid.UUID
	Role                     string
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

// RoleInput is one role a request asks for. The temporary fields and a custom
// role are part of the shape and are refused until TB-12 serves them, rather
// than silently granting something other than what was asked for.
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
	out := resolvedStanding(standing)
	out.Privileges = make([]authz.Document, 0, len(standing.Privileges))
	for _, b := range standing.Privileges {
		// A document is stored whole and read whole; it was validated on the
		// way in, so anything unreadable here is a broken row rather than a
		// refusal to report to the caller.
		var d authz.Document
		if err := json.Unmarshal(b, &d); err != nil {
			return authz.Standing{}, fmt.Errorf("read privilege permissions: %w", err)
		}
		out.Privileges = append(out.Privileges, d)
	}
	return out, nil
}

// resolvedStanding turns what the store read into what internal/authz reads,
// bar the additional privileges, whose documents only the resolution query
// reads. The group rows come back with it because the query that finds a
// caller's memberships is the one that joins group_members.
func resolvedStanding(in store.Standing) authz.Standing {
	out := authz.Standing{Member: in.Member, Roles: roleSlugs(in.Roles)}
	for _, g := range in.Groups {
		out.Groups = append(out.Groups, authz.GroupRoles{Slug: g.Slug, Roles: roleSlugs(g.Roles)})
	}
	return out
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
		out[id] = resolvedStanding(standing)
	}
	return out, nil
}

// AdminsOf returns, for each of the projects named, the users holding a
// live, non-temporary admin membership there directly, named as a listing
// shows a person to a non-administrator. It is for GET /projects?all=true's
// "admins", an instance administrator's listing; a project with no such
// holder yet (mid-creation, or never joined) is simply absent from the map.
// Until TB-13 a group cannot hold a role directly, so the store query gains
// one clause once it can.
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
// because the roles are expanded here rather than in SQL.
func (s *Service) HoldsAnywhere(ctx context.Context, p model.Principal, subject authz.Subject, action authz.Action) (bool, error) {
	roles, err := s.st.ProjectRolesOfPrincipal(ctx, p, s.now())
	if err != nil {
		return false, fmt.Errorf("project roles: %w", err)
	}
	for _, slug := range roles {
		role, ok := authz.BuiltInProjectRole(authz.RoleSlug(slug))
		if !ok {
			continue
		}
		if authz.Allowed(role.Permissions, subject, action, nil) {
			return true, nil
		}
	}
	return false, nil
}

// Memberships returns one page of a project's memberships, oldest first, with
// the people and identities named. The kinds asked for are the caller's to
// choose; the caller's permission to read each kind is settled before the
// call.
func (s *Service) Memberships(ctx context.Context, projectID uuid.UUID, f store.MembershipFilter, page httpx.Page) ([]Membership, string, error) {
	rows, err := s.st.ListProjectMemberships(ctx, projectID, f, page.After, page.Rows())
	if err != nil {
		return nil, "", fmt.Errorf("list memberships: %w", err)
	}
	rows, next := httpx.NextCursor(rows, page, store.MembershipCursorKey)
	list, err := s.named(ctx, projectID, rows)
	if err != nil {
		return nil, "", err
	}
	return list, next, nil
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
	roles, err := newRoles(in.Roles)
	if err != nil {
		return Membership{}, err
	}
	subject, err := s.subject(ctx, in.SubjectType, in.SubjectID)
	if err != nil {
		return Membership{}, err
	}
	row, err := s.st.CreateProjectMembership(ctx, projectID, subject, roles)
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
	roles, err := newRoles(in)
	if err != nil {
		return Membership{}, err
	}
	if !holdsPermanentAdmin(roles) {
		if err := s.keepsAnAdministrator(ctx, projectID, current); err != nil {
			return Membership{}, err
		}
	}
	row, err := s.st.ReplaceMembershipRoles(ctx, projectID, id, roles)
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

// slugs names the roles of a change, for the audit event.
func slugs(roles []store.NewRole) []string {
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		out = append(out, r.Role)
	}
	return out
}

// newRoles validates the roles a request asks for and turns them into what the
// store writes. A slug this server has no role for is role_not_found rather
// than a membership that grants nothing. An empty list is refused by the
// handler, which is where a request naming nothing to do is answered.
func newRoles(in []RoleInput) ([]store.NewRole, error) {
	out := make([]store.NewRole, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, r := range in {
		switch {
		case r.CustomRoleID != "" || r.Role == string(authz.RoleCustom):
			// Custom roles are rows, and TB-12 adds them. Refusing is better
			// than storing a membership that points at nothing.
			return nil, auth.ErrFieldNotSupported.With(map[string]any{"field": "customRoleId"})
		case r.IsTemporary || r.TemporaryRange != "" || r.TemporaryMode != "":
			// Granting a temporary role is TB-12's; the five fields are read
			// back today, and a request that asks for one is told so rather
			// than given access that never expires.
			return nil, auth.ErrFieldNotSupported.With(map[string]any{"field": "temporaryRange"})
		case !authz.ReservedRoleSlug(authz.RoleSlug(r.Role)):
			return nil, authz.ErrRoleNotFound
		case seen[r.Role]:
			continue
		}
		seen[r.Role] = true
		out = append(out, store.NewRole{Role: r.Role})
	}
	return out, nil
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

	list := make([]Membership, 0, len(rows))
	for _, r := range rows {
		m := Membership{
			ID: r.ID, Subject: r.Subject(), CreatedAt: r.CreatedAt,
			Roles: assignments(r.Roles, at), ViaGroups: []store.GroupRoles{},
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
			ID: r.ID, Role: r.Role, IsTemporary: r.IsTemporary,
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

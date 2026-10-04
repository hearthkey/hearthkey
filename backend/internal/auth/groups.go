package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// A group is a named set of principals that joins a project as one, so that
// access follows team membership. Managing one is an instance permission, and
// it lives in this package for the reason instance privileges do: a group
// holds an instance role and instance grants, and its members are the users
// and identities this package owns. What a role means is internal/authz's,
// what is stored is internal/store's, and the lifecycle in between is here.
//
// Groups do not nest: there is no column for one in group_members, so the
// schema itself is what says so.

var (
	// ErrGroupNotFound answers a group id nothing matches, including an id
	// that is not a UUID, as an unknown user does.
	ErrGroupNotFound = apierr.New("group_not_found", "no such group")
	// ErrGroupSlugTaken answers a slug another group already holds.
	ErrGroupSlugTaken = apierr.New("group_slug_taken", "a group with that slug already exists")
	// ErrGroupReadOnly answers every write to a group a directory owns. No
	// such group can exist yet; the check is here so that one cannot be
	// changed here the moment directory sync writes the first.
	ErrGroupReadOnly = apierr.New("group_read_only", "this group is managed by a directory and cannot be changed here")
	// ErrGroupMemberNotFound answers a member id this group does not hold,
	// including one that has just been removed.
	ErrGroupMemberNotFound = apierr.New("group_member_not_found", "no such group member")
	// ErrGroupMemberExists answers adding a principal the group already holds.
	ErrGroupMemberExists = apierr.New("group_member_exists", "that principal is already in this group")
)

// GroupDetails is a group as the routes serve it: the row, the instance role
// its membership carries, whether that lets its people create projects, and
// how many principals it holds.
type GroupDetails struct {
	model.Group
	// InstanceRole is the role the group's instance membership carries, empty
	// when it holds none. It applies to the people in the group.
	InstanceRole authz.InstanceRole
	// CanCreateProjects is the resolved answer for the group: its instance
	// role, or a grant of its own that is in force. Its user members inherit
	// it; its identities never may, because creating a project is a
	// user-session route.
	CanCreateProjects bool
	MemberCount       int
	// Organization names the organization that owns the group, nil for an
	// instance-level one.
	Organization *model.OrganizationRef
}

// GroupMemberDetails is one principal in a group, named as they are shown to
// somebody who is not an administrator of them.
type GroupMemberDetails struct {
	ID        uuid.UUID
	Subject   model.Principal
	User      *model.User
	Identity  *model.Identity
	CreatedAt time.Time
}

// GroupInput is a request to create a group. An empty slug is derived from the
// name, as a project's is. Organization, when set, is the organization that
// will own it, which the caller has settled the creator may do; a group it
// owns holds nothing on the instance, so InstanceRole must then be empty.
type GroupInput struct {
	Name         string
	Slug         string
	Description  string
	InstanceRole string
	Organization *model.OrganizationRef
}

// GroupPatch changes a group. A nil field is left alone; an InstanceRole
// pointing at the empty string takes the role away.
type GroupPatch struct {
	Name         *string
	Slug         *string
	Description  *string
	InstanceRole *string
}

// Groups returns one page of groups in slug order narrowed by the filter, and
// how many groups that is across every page.
func (u *Users) Groups(ctx context.Context, f store.GroupFilter, page httpx.Page) (httpx.Listing[GroupDetails], error) {
	got, err := u.st.ListGroups(ctx, f, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[GroupDetails]{}, fmt.Errorf("list groups: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.GroupCursorKey)
	list, err := u.groupDetails(ctx, l.Rows)
	if err != nil {
		return httpx.Listing[GroupDetails]{}, err
	}
	return httpx.ListingOf(l, list), nil
}

// Group returns one group by id.
func (u *Users) Group(ctx context.Context, id uuid.UUID) (GroupDetails, error) {
	row, err := u.group(ctx, id)
	if err != nil {
		return GroupDetails{}, err
	}
	list, err := u.groupDetails(ctx, []model.Group{row})
	if err != nil {
		return GroupDetails{}, err
	}
	return list[0], nil
}

// GroupProjects returns the live projects a group is attached to, with the
// roles each membership carries. It is what "where does this group reach"
// asks, and what GET /groups/{id} answers beside the group itself.
func (u *Users) GroupProjects(ctx context.Context, id uuid.UUID) ([]model.GroupProject, error) {
	rows, err := u.st.GroupProjects(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("group projects: %w", err)
	}
	// Expiry is decided against this service's clock, never against SQL's now.
	at := u.now()
	for _, r := range rows {
		for i := range r.Roles {
			r.Roles[i].Expired = r.Roles[i].Temporary.Expired(at)
		}
	}
	return rows, nil
}

// GroupsOf returns the groups one principal is in, in slug order. It is what
// the account page and an administrator's view of a person show.
func (u *Users) GroupsOf(ctx context.Context, p model.Principal) ([]model.Group, error) {
	list, err := u.st.GroupsOf(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("groups of principal: %w", err)
	}
	return list, nil
}

// CreateGroup makes a group, optionally with an instance role. Nothing reaches
// it yet: a group gives access once it is attached to a project or granted
// something on the instance.
func (u *Users) CreateGroup(ctx context.Context, c Caller, in GroupInput) (GroupDetails, error) {
	if c.User == nil {
		return GroupDetails{}, ErrForbidden
	}
	name, err := model.NormalizeName(in.Name)
	if err != nil {
		return GroupDetails{}, err
	}
	slug := in.Slug
	if slug == "" {
		slug = model.SlugFrom(name)
	}
	if err := model.ValidateSlug(slug); err != nil {
		return GroupDetails{}, err
	}
	description, err := model.NormalizeDescription(in.Description)
	if err != nil {
		return GroupDetails{}, err
	}
	role, err := instanceRole(in.InstanceRole)
	if err != nil {
		return GroupDetails{}, err
	}
	var owner *uuid.UUID
	if in.Organization != nil {
		if role != "" {
			return GroupDetails{}, model.ErrPrincipalOutOfScope
		}
		owner = &in.Organization.ID
	}

	group, err := u.st.CreateGroup(ctx, store.NewGroup{Name: name, Slug: slug, Description: description, OrganizationID: owner})
	switch {
	case errors.Is(err, store.ErrConflict):
		return GroupDetails{}, ErrGroupSlugTaken
	case err != nil:
		return GroupDetails{}, fmt.Errorf("create group: %w", err)
	}
	if role != "" {
		if err := u.st.SetGroupInstanceRole(ctx, group.ID, string(role)); err != nil {
			return GroupDetails{}, fmt.Errorf("set group instance role: %w", err)
		}
	}
	u.recordGroup(ctx, c, audit.GroupCreated, group, nil)
	u.log.Info("group created", "group", group.ID, "slug", group.Slug, "role", role, "organization", owner, "by", c.User.ID)
	return u.Group(ctx, group.ID)
}

// UpdateGroup changes what the patch names. A group a directory owns is
// refused every write.
func (u *Users) UpdateGroup(ctx context.Context, c Caller, id uuid.UUID, in GroupPatch) (GroupDetails, error) {
	if c.User == nil {
		return GroupDetails{}, ErrForbidden
	}
	current, err := u.writableGroup(ctx, id)
	if err != nil {
		return GroupDetails{}, err
	}
	// Everything is checked before anything is written, so a patch that is
	// going to be refused changes nothing at all.
	patch := store.GroupPatch{}
	if in.Name != nil {
		name, err := model.NormalizeName(*in.Name)
		if err != nil {
			return GroupDetails{}, err
		}
		patch.Name = &name
	}
	if in.Slug != nil {
		if err := model.ValidateSlug(*in.Slug); err != nil {
			return GroupDetails{}, err
		}
		patch.Slug = in.Slug
	}
	if in.Description != nil {
		description, err := model.NormalizeDescription(*in.Description)
		if err != nil {
			return GroupDetails{}, err
		}
		patch.Description = &description
	}
	var role authz.InstanceRole
	if in.InstanceRole != nil {
		if role, err = instanceRole(*in.InstanceRole); err != nil {
			return GroupDetails{}, err
		}
		// A group an organization owns holds nothing on the instance; the
		// store refuses it too, and asking here refuses the whole patch.
		if role != "" && current.OrganizationID != nil {
			return GroupDetails{}, model.ErrPrincipalOutOfScope
		}
	}

	if patch != (store.GroupPatch{}) {
		if _, err := u.st.UpdateGroup(ctx, current.ID, patch); err != nil {
			switch {
			case errors.Is(err, store.ErrConflict):
				return GroupDetails{}, ErrGroupSlugTaken
			case errors.Is(err, store.ErrNotFound):
				return GroupDetails{}, ErrGroupNotFound
			}
			return GroupDetails{}, fmt.Errorf("update group: %w", err)
		}
	}
	if in.InstanceRole != nil {
		// An instance role on a group applies to its people, so taking it away
		// is a removal of access and is recorded as a change to the group.
		if role == "" {
			err = u.st.ClearGroupInstanceRole(ctx, current.ID)
		} else {
			err = u.st.SetGroupInstanceRole(ctx, current.ID, string(role))
		}
		if err != nil {
			return GroupDetails{}, fmt.Errorf("set group instance role: %w", err)
		}
	}
	u.recordGroup(ctx, c, audit.GroupUpdated, current, nil)
	u.log.Info("group updated", "group", current.ID, "by", c.User.ID)
	return u.Group(ctx, current.ID)
}

// DeleteGroup removes a group. Its members, its memberships and its instance
// grants go with it by cascade, so everybody in it loses what it reached on
// their next request.
func (u *Users) DeleteGroup(ctx context.Context, c Caller, id uuid.UUID) error {
	if c.User == nil {
		return ErrForbidden
	}
	current, err := u.writableGroup(ctx, id)
	if err != nil {
		return err
	}
	if err := u.st.DeleteGroup(ctx, current.ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrGroupNotFound
		}
		return fmt.Errorf("delete group: %w", err)
	}
	u.recordGroup(ctx, c, audit.GroupDeleted, current, nil)
	u.log.Info("group deleted", "group", current.ID, "slug", current.Slug, "by", c.User.ID)
	return nil
}

// GroupMembers returns one page of a group's members, oldest first, whose
// name contains search, and how many members that is across every page.
func (u *Users) GroupMembers(ctx context.Context, id uuid.UUID, search string, page httpx.Page) (httpx.Listing[GroupMemberDetails], error) {
	if _, err := u.group(ctx, id); err != nil {
		return httpx.Listing[GroupMemberDetails]{}, err
	}
	got, err := u.st.ListGroupMembers(ctx, id, search, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[GroupMemberDetails]{}, fmt.Errorf("list group members: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.GroupMemberCursorKey)
	list, err := u.namedGroupMembers(ctx, l.Rows)
	if err != nil {
		return httpx.Listing[GroupMemberDetails]{}, err
	}
	return httpx.ListingOf(l, list), nil
}

// AddGroupMember puts one user or identity in a group. They hold what the
// group reaches on their next request, because nothing is cached.
func (u *Users) AddGroupMember(ctx context.Context, c Caller, id uuid.UUID, kind, subject string) (GroupMemberDetails, error) {
	if c.User == nil {
		return GroupMemberDetails{}, ErrForbidden
	}
	group, err := u.writableGroup(ctx, id)
	if err != nil {
		return GroupMemberDetails{}, err
	}
	principal, err := u.groupPrincipal(ctx, kind, subject)
	if err != nil {
		return GroupMemberDetails{}, err
	}
	// Confinement is the store's, asked again in the write; asking first is
	// what tells an external member, whom only a licence lets in, apart.
	if err := u.admitToGroup(ctx, group.ID, model.PrincipalSubject(principal), nil); err != nil {
		return GroupMemberDetails{}, err
	}
	row, err := u.st.AddGroupMember(ctx, group.ID, principal)
	switch {
	case errors.Is(err, store.ErrConflict):
		return GroupMemberDetails{}, ErrGroupMemberExists
	case err != nil:
		return GroupMemberDetails{}, groupMemberError(err)
	}
	u.recordGroup(ctx, c, audit.GroupMemberAdded, group, &principal)
	u.log.Info("group member added", "group", group.ID,
		"member_type", principal.Type, "member", principal.ID, "by", c.User.ID)
	list, err := u.namedGroupMembers(ctx, []store.GroupMember{row})
	if err != nil {
		return GroupMemberDetails{}, err
	}
	return list[0], nil
}

// RemoveGroupMember takes one principal out of a group. They lose what it
// reaches on their next request.
func (u *Users) RemoveGroupMember(ctx context.Context, c Caller, id, memberID uuid.UUID) error {
	if c.User == nil {
		return ErrForbidden
	}
	group, err := u.writableGroup(ctx, id)
	if err != nil {
		return err
	}
	row, err := u.st.DeleteGroupMember(ctx, group.ID, memberID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrGroupMemberNotFound
	case err != nil:
		return fmt.Errorf("remove group member: %w", err)
	}
	principal := row.Principal()
	u.recordGroup(ctx, c, audit.GroupMemberRemoved, group, &principal)
	u.log.Info("group member removed", "group", group.ID,
		"member_type", principal.Type, "member", principal.ID, "by", c.User.ID)
	return nil
}

// resolveGroups reads the groups an invitation names, before anything is
// written, and asks of each whether a person owned by owner (nil for an
// instance-level one) may sit in it, so that a request naming one that does
// not exist or one they may not join creates no account and attaches nobody
// to anything.
func (u *Users) resolveGroups(ctx context.Context, ids []string, owner *uuid.UUID) ([]model.Group, error) {
	groups := make([]model.Group, 0, len(ids))
	for _, id := range ids {
		parsed, err := uuid.Parse(id)
		if err != nil {
			return nil, ErrGroupNotFound
		}
		group, err := u.writableGroup(ctx, parsed)
		if err != nil {
			return nil, err
		}
		if err := u.admitToGroup(ctx, group.ID, model.Subject{}, owner); err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, nil
}

// admitToGroup asks confinement whether a principal may sit in a group: the
// subject named, or, with a zero subject, a person owned by owner who does not
// exist yet. An external member of a group an organization owns is growth,
// which a licence that does not let organizations grow refuses.
func (u *Users) admitToGroup(ctx context.Context, group uuid.UUID, subject model.Subject, owner *uuid.UUID) error {
	var (
		placement model.Placement
		err       error
	)
	if subject.ID == uuid.Nil {
		placement, err = u.st.PlacementOf(ctx, store.GroupPlace(group), owner)
	} else {
		placement, err = u.st.Placement(ctx, store.GroupPlace(group), subject)
	}
	switch {
	case err != nil:
		return groupMemberError(err)
	case placement == model.PlacementExternal && !u.lic.OrganizationsEnabled():
		return organizationsRequired()
	}
	return nil
}

// groupMemberError is the answer for a store failure writing a seat in a
// group: the confinement refusals as they are, a vanished group or principal
// as not found, and anything else wrapped.
func groupMemberError(err error) error {
	switch {
	case errors.Is(err, model.ErrPrincipalOutOfScope), errors.Is(err, model.ErrExternalMembersNotAllowed):
		return err
	case errors.Is(err, store.ErrNotFound):
		return ErrGroupNotFound
	}
	return fmt.Errorf("add group member: %w", err)
}

// attachGroups puts a user in each of the groups already resolved, which is
// what an invitation's "groups" does.
func (u *Users) attachGroups(ctx context.Context, c Caller, user model.User, groups []model.Group) error {
	principal := model.Principal{Type: model.PrincipalUser, ID: user.ID}
	for _, group := range groups {
		_, err := u.st.AddGroupMember(ctx, group.ID, principal)
		switch {
		case errors.Is(err, store.ErrConflict):
			// The same group named twice, or one they are already in: the
			// asked-for state is what is there.
			continue
		case err != nil:
			return groupMemberError(err)
		}
		u.recordGroup(ctx, c, audit.GroupMemberAdded, group, &principal)
	}
	return nil
}

// group loads a row or answers ErrGroupNotFound.
func (u *Users) group(ctx context.Context, id uuid.UUID) (model.Group, error) {
	group, err := u.st.GetGroup(ctx, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Group{}, ErrGroupNotFound
	case err != nil:
		return model.Group{}, fmt.Errorf("get group: %w", err)
	}
	return group, nil
}

// writableGroup loads a group a write is about. A group a directory owns is
// refused: what it holds is the directory's answer, and changing it here would
// be undone by the next sync.
func (u *Users) writableGroup(ctx context.Context, id uuid.UUID) (model.Group, error) {
	group, err := u.group(ctx, id)
	if err != nil {
		return model.Group{}, err
	}
	if !group.Source.Local() {
		return model.Group{}, ErrGroupReadOnly
	}
	return group, nil
}

// groupPrincipal resolves the subject of a group member: which kind, and who.
// A group is never one of them, which is where "groups do not nest" is
// answered to a request that asks for it.
func (u *Users) groupPrincipal(ctx context.Context, kind, id string) (model.Principal, error) {
	parsed, err := uuid.Parse(id)
	switch kind {
	case string(model.PrincipalUser), "":
		if err != nil {
			return model.Principal{}, ErrUserNotFound
		}
		if _, err := u.user(ctx, parsed); err != nil {
			return model.Principal{}, err
		}
		return model.Principal{Type: model.PrincipalUser, ID: parsed}, nil
	case string(model.PrincipalIdentity):
		if err != nil {
			return model.Principal{}, ErrIdentityNotFound
		}
		if _, err := u.st.GetIdentity(ctx, parsed); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return model.Principal{}, ErrIdentityNotFound
			}
			return model.Principal{}, fmt.Errorf("get identity: %w", err)
		}
		return model.Principal{Type: model.PrincipalIdentity, ID: parsed}, nil
	default:
		// A group named as a member is a group inside a group, which there is
		// no column for; it is refused here by the same code any other subject
		// this server cannot act on gets.
		return model.Principal{}, ErrFieldNotSupported.With(map[string]any{"field": "subject"})
	}
}

// groupDetails fills in the instance standing and the member count of a page
// of groups, each in one query for the page rather than one per row.
func (u *Users) groupDetails(ctx context.Context, rows []model.Group) ([]GroupDetails, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, g := range rows {
		ids = append(ids, g.ID)
	}
	standings, err := u.st.GroupStandings(ctx, ids, u.now())
	if err != nil {
		return nil, fmt.Errorf("group standings: %w", err)
	}
	counts, err := u.st.CountGroupMembers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("count group members: %w", err)
	}
	owners := make([]uuid.UUID, 0, len(rows))
	for _, g := range rows {
		if g.OrganizationID != nil {
			owners = append(owners, *g.OrganizationID)
		}
	}
	refs, err := u.st.OrganizationRefs(ctx, owners)
	if err != nil {
		return nil, fmt.Errorf("organization refs: %w", err)
	}
	list := make([]GroupDetails, 0, len(rows))
	for _, g := range rows {
		standing := standings[g.ID]
		docs, err := documents(standing.Permissions)
		if err != nil {
			return nil, err
		}
		role := authz.InstanceRole(standing.Role)
		d := GroupDetails{
			Group: g, InstanceRole: role,
			CanCreateProjects: authz.GrantsProjectCreation(role, docs),
			MemberCount:       counts[g.ID],
		}
		if g.OrganizationID != nil {
			if ref, ok := refs[*g.OrganizationID]; ok {
				d.Organization = &ref
			}
		}
		list = append(list, d)
	}
	return list, nil
}

// namedGroupMembers names the people and identities a page of member rows
// points at, in one query per kind rather than one per row.
func (u *Users) namedGroupMembers(ctx context.Context, rows []store.GroupMember) ([]GroupMemberDetails, error) {
	users, identities := make([]uuid.UUID, 0, len(rows)), make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		if r.UserID != nil {
			users = append(users, *r.UserID)
		}
		if r.IdentityID != nil {
			identities = append(identities, *r.IdentityID)
		}
	}
	people, err := u.st.GetUsersByID(ctx, users)
	if err != nil {
		return nil, fmt.Errorf("name group members: %w", err)
	}
	byUser := make(map[uuid.UUID]model.User, len(people))
	for _, p := range people {
		byUser[p.ID] = p
	}
	machines, err := u.st.GetIdentitiesByID(ctx, identities)
	if err != nil {
		return nil, fmt.Errorf("name identities: %w", err)
	}
	byIdentity := make(map[uuid.UUID]model.Identity, len(machines))
	for _, m := range machines {
		byIdentity[m.ID] = m
	}
	list := make([]GroupMemberDetails, 0, len(rows))
	for _, r := range rows {
		m := GroupMemberDetails{ID: r.ID, Subject: r.Principal(), CreatedAt: r.CreatedAt}
		if r.UserID != nil {
			if p, ok := byUser[*r.UserID]; ok {
				m.User = &p
			}
		}
		if r.IdentityID != nil {
			if i, ok := byIdentity[*r.IdentityID]; ok {
				m.Identity = &i
			}
		}
		list = append(list, m)
	}
	return list, nil
}

// instanceRole reads the role a request asks a group to hold. The empty string
// is no role at all, which is what clearing it means.
func instanceRole(name string) (authz.InstanceRole, error) {
	if name == "" {
		return "", nil
	}
	role := authz.InstanceRole(name)
	if !role.Valid() {
		return "", authz.ErrRoleNotFound
	}
	return role, nil
}

// recordGroup reports a change to a group: who did it, which group and the
// organization that owns it, and the principal whose access changed when one
// did.
func (u *Users) recordGroup(ctx context.Context, c Caller, action string, group model.Group, target *model.Principal) {
	e := audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		GroupID: group.ID, Target: target, At: u.now(),
	}
	if group.OrganizationID != nil {
		e.OrganizationID = *group.OrganizationID
	}
	u.audit.Record(ctx, e)
}

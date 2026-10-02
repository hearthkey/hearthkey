package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// Groups are instance-level sets of principals. Nothing here decides who may
// read or write one — that is settled before the call — and no role vocabulary
// lives here: an instance role on a group is a membership row with a NULL
// project, written through the same statements a user's is.
//
// A group holds users and identities and never another group: there is no
// column for one, which is where "groups do not nest" is enforced.

const groupColumns = "g.id, g.name, g.slug, g.description, g.source, g.external_id, g.organization_id, g.created_at, g.updated_at"

const groupMemberColumns = "gm.id, gm.group_id, gm.user_id, gm.identity_id, gm.created_at"

// GroupMember is one principal in a group: exactly one of the two ids is set.
type GroupMember struct {
	ID         uuid.UUID
	GroupID    uuid.UUID
	UserID     *uuid.UUID
	IdentityID *uuid.UUID
	CreatedAt  time.Time
}

// Principal is who the member row is for.
func (m GroupMember) Principal() model.Principal {
	switch {
	case m.UserID != nil:
		return model.Principal{Type: model.PrincipalUser, ID: *m.UserID}
	case m.IdentityID != nil:
		return model.Principal{Type: model.PrincipalIdentity, ID: *m.IdentityID}
	}
	return model.Principal{}
}

// NewGroup is a group to write. OrganizationID is the organization that owns
// it, nil for an instance-level one.
type NewGroup struct {
	Name           string
	Slug           string
	Description    string
	OrganizationID *uuid.UUID
}

// GroupPatch changes a group. A nil field is left alone.
type GroupPatch struct {
	Name        *string
	Slug        *string
	Description *string
}

// GroupCursorKey is the sort key a group listing pages on. Slugs are unique,
// so nothing more is needed to make the listing advance.
func GroupCursorKey(g model.Group) string { return g.Slug }

// GroupMemberCursorKey is the sort key a member listing pages on: when the
// person joined and the row's id, because several are added in one request.
func GroupMemberCursorKey(m GroupMember) string { return timeCursorKey(m.CreatedAt, m.ID) }

// CreateGroup inserts a group. A taken slug is ErrConflict.
func (s *Store) CreateGroup(ctx context.Context, in NewGroup) (model.Group, error) {
	rows, err := s.pool.Query(ctx,
		"INSERT INTO groups AS g (name, slug, description, organization_id) VALUES ($1, $2, $3, $4) RETURNING "+groupColumns,
		in.Name, in.Slug, in.Description, in.OrganizationID)
	if err != nil {
		return model.Group{}, wrapErr(err)
	}
	g, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Group])
	return g, wrapErr(err)
}

// GetGroup looks a group up by id.
func (s *Store) GetGroup(ctx context.Context, id uuid.UUID) (model.Group, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+groupColumns+" FROM groups g WHERE g.id = $1", id)
	if err != nil {
		return model.Group{}, wrapErr(err)
	}
	g, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Group])
	return g, wrapErr(err)
}

// GetGroupBySlug looks a group up by the slug a person names it by.
func (s *Store) GetGroupBySlug(ctx context.Context, slug string) (model.Group, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+groupColumns+" FROM groups g WHERE g.slug = $1", slug)
	if err != nil {
		return model.Group{}, wrapErr(err)
	}
	g, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Group])
	return g, wrapErr(err)
}

// GetGroupsByID returns the groups with these ids, in slug order. It is how a
// listing of something else names the groups its rows point at without asking
// once per row.
func (s *Store) GetGroupsByID(ctx context.Context, ids []uuid.UUID) ([]model.Group, error) {
	if len(ids) == 0 {
		return []model.Group{}, nil
	}
	rows, err := s.pool.Query(ctx, "SELECT "+groupColumns+" FROM groups g WHERE g.id = ANY($1) ORDER BY g.slug", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.Group])
	return list, wrapErr(err)
}

// ListGroups returns one page of groups in slug order narrowed by the filter,
// and how many groups that is across every page.
func (s *Store) ListGroups(ctx context.Context, f GroupFilter, page PageQuery) (Paged[model.Group], error) {
	l := newListing("groups g")
	l.where(searchAny(f.Search, &l.args, "g.name", "g.slug"), f.Owner.predicate("g.organization_id", &l.args))
	return listPage(ctx, s, l, columns(groupColumns), "g.slug", afterOne("g.slug", page.After), page, pgx.RowToStructByName[model.Group])
}

// UpdateGroup changes what the patch names. ErrNotFound when the group is
// gone, ErrConflict when the new slug is taken.
func (s *Store) UpdateGroup(ctx context.Context, id uuid.UUID, in GroupPatch) (model.Group, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE groups AS g SET name = COALESCE($2, g.name), slug = COALESCE($3, g.slug), "+
			"description = COALESCE($4, g.description) WHERE g.id = $1 RETURNING "+groupColumns,
		id, in.Name, in.Slug, in.Description)
	if err != nil {
		return model.Group{}, wrapErr(err)
	}
	g, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Group])
	return g, wrapErr(err)
}

// DeleteGroup removes a group. Its members, its memberships and its instance
// privileges go with it by cascade, so everybody in it loses what it reached
// on their next request. ErrNotFound when there is no such group.
func (s *Store) DeleteGroup(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, "DELETE FROM groups WHERE id = $1", id)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CountGroups returns how many groups exist, for the metrics gauge.
func (s *Store) CountGroups(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM groups").Scan(&n)
	return n, wrapErr(err)
}

// ListGroupMembers returns one page of a group's members, oldest first, whose
// name contains search (a person's display, first or last name or email, an
// identity's name; every member when it is empty), and how many members that
// is across every page.
func (s *Store) ListGroupMembers(ctx context.Context, groupID uuid.UUID, search string, page PageQuery) (Paged[GroupMember], error) {
	l := newListing("group_members gm LEFT JOIN users u ON u.id = gm.user_id LEFT JOIN identities i ON i.id = gm.identity_id", groupID)
	l.where("gm.group_id = $1",
		searchAny(search, &l.args, "u.display_name", "u.first_name", "u.last_name", "u.email", "i.name"))
	at, id := splitTimeCursor(page.After)
	return listPage(ctx, s, l, columns(groupMemberColumns), "gm.created_at, gm.id", afterPair("gm.created_at", "gm.id", at, id), page,
		pgx.RowToStructByName[GroupMember])
}

// AddGroupMember puts one principal in a group. ErrConflict when they are
// already in it; principal_out_of_scope or external_members_not_allowed when
// confinement refuses it.
func (s *Store) AddGroupMember(ctx context.Context, groupID uuid.UUID, p model.Principal) (GroupMember, error) {
	var user, identity *uuid.UUID
	switch p.Type {
	case model.PrincipalUser:
		user = &p.ID
	case model.PrincipalIdentity:
		identity = &p.ID
	default:
		return GroupMember{}, ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return GroupMember{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := confine(ctx, tx, GroupPlace(groupID), model.PrincipalSubject(p)); err != nil {
		return GroupMember{}, err
	}
	rows, err := tx.Query(ctx,
		"INSERT INTO group_members AS gm (group_id, user_id, identity_id) VALUES ($1, $2, $3) RETURNING "+groupMemberColumns,
		groupID, user, identity)
	if err != nil {
		return GroupMember{}, wrapErr(err)
	}
	m, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[GroupMember])
	if err != nil {
		return GroupMember{}, wrapErr(err)
	}
	return m, wrapErr(tx.Commit(ctx))
}

// GetGroupMember reads one member row of a group. An id from another group is
// ErrNotFound, as an unknown one is.
func (s *Store) GetGroupMember(ctx context.Context, groupID, id uuid.UUID) (GroupMember, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+groupMemberColumns+" FROM group_members gm WHERE gm.id = $1 AND gm.group_id = $2", id, groupID)
	if err != nil {
		return GroupMember{}, wrapErr(err)
	}
	m, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[GroupMember])
	return m, wrapErr(err)
}

// DeleteGroupMember takes one principal out of a group and returns the row it
// removed, so the caller can record whose access ended. They lose what the
// group reaches on their next request.
func (s *Store) DeleteGroupMember(ctx context.Context, groupID, id uuid.UUID) (GroupMember, error) {
	rows, err := s.pool.Query(ctx,
		"DELETE FROM group_members AS gm WHERE gm.id = $1 AND gm.group_id = $2 RETURNING "+groupMemberColumns, id, groupID)
	if err != nil {
		return GroupMember{}, wrapErr(err)
	}
	m, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[GroupMember])
	return m, wrapErr(err)
}

// CountGroupMembers returns how many principals each of these groups holds,
// for a page of rows in one query rather than one per row.
func (s *Store) CountGroupMembers(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT gm.group_id AS group_id, count(*) AS members FROM group_members gm "+
			"WHERE gm.group_id = ANY($1) GROUP BY gm.group_id", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		GroupID uuid.UUID
		Members int
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, r := range list {
		out[r.GroupID] = r.Members
	}
	return out, nil
}

// GroupHasActiveUser reports whether anybody who can sign in is in the group.
// It is what makes a group's administrator membership count towards the
// last_admin guard: an empty group, or one of machine identities, is nobody to
// leave a project to.
func (s *Store) GroupHasActiveUser(ctx context.Context, groupID uuid.UUID) (bool, error) {
	var found bool
	err := s.pool.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM group_members gm JOIN users u ON u.id = gm.user_id "+
			"WHERE gm.group_id = $1 AND u.status = $2)", groupID, model.UserActive).Scan(&found)
	return found, wrapErr(err)
}

// GroupsOf returns the groups one principal is in, in slug order.
func (s *Store) GroupsOf(ctx context.Context, p model.Principal) ([]model.Group, error) {
	column, ok := groupMemberColumn(p)
	if !ok {
		return []model.Group{}, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+groupColumns+" FROM groups g JOIN group_members gm ON gm.group_id = g.id "+
			"WHERE "+column+" = $1 ORDER BY g.slug", p.ID)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.Group])
	return list, wrapErr(err)
}

// GroupsOfUsers returns the groups each of these people is in, for a page of
// users in one query rather than one per person.
func (s *Store) GroupsOfUsers(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]model.Group, error) {
	out := map[uuid.UUID][]model.Group{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT gm.user_id AS user_id, "+groupColumns+" FROM groups g JOIN group_members gm ON gm.group_id = g.id "+
			"WHERE gm.user_id = ANY($1) ORDER BY g.slug", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		UserID uuid.UUID
		model.Group
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, r := range list {
		out[r.UserID] = append(out[r.UserID], r.Group)
	}
	return out, nil
}

// GroupProjects returns the live projects a group reaches, with the roles each
// membership carries there: first the projects it is attached to itself, in
// slug order, then, marked Inherited and naming the organization, the live
// projects of every live organization whose membership of the group carries a
// project role (expired ones included, as a listing shows them), in slug
// order, each with those project roles. It is what "what would this group
// lose" and "where does this group reach" both ask.
func (s *Store) GroupProjects(ctx context.Context, groupID uuid.UUID) ([]model.GroupProject, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT m.id AS membership_id, false AS inherited, NULL::uuid AS org_id, NULL::text AS org_slug, NULL::text AS org_name, "+
			projectColumns+" FROM memberships m "+
			"JOIN projects p ON p.id = m.project_id AND p.deleted_at IS NULL "+
			"WHERE m.group_id = $1 "+
			"UNION ALL "+
			"SELECT m.id AS membership_id, true AS inherited, o.id AS org_id, o.slug AS org_slug, o.name AS org_name, "+
			projectColumns+" FROM memberships m "+
			"JOIN organizations o ON o.id = m.organization_id AND o.deleted_at IS NULL "+
			"JOIN projects p ON p.organization_id = o.id AND p.deleted_at IS NULL "+
			"WHERE m.group_id = $1 AND m.project_id IS NULL AND EXISTS (SELECT 1 FROM membership_roles xr "+
			"WHERE xr.membership_id = m.id AND xr.target = '"+model.TargetProjects+"') "+
			"ORDER BY inherited, slug", groupID)
	if err != nil {
		return nil, wrapErr(err)
	}
	type row struct {
		MembershipID uuid.UUID
		Inherited    bool
		OrgID        *uuid.UUID
		OrgSlug      *string
		OrgName      *string
		model.Project
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[row])
	if err != nil {
		return nil, wrapErr(err)
	}
	ids := make([]uuid.UUID, 0, len(list))
	for _, r := range list {
		ids = append(ids, r.MembershipID)
	}
	roles, err := s.membershipRoles(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]model.GroupProject, 0, len(list))
	for _, r := range list {
		gp := model.GroupProject{Project: r.Project, Roles: []model.RoleAssignment{}}
		if !r.Inherited {
			gp.Roles = append(gp.Roles, roles[r.MembershipID]...)
			out = append(out, gp)
			continue
		}
		// An organization membership's own roles govern the organization;
		// only its project roles reach the project.
		for _, role := range roles[r.MembershipID] {
			if role.Target == model.TargetProjects {
				gp.Roles = append(gp.Roles, role)
			}
		}
		gp.Inherited = true
		gp.Organization = &model.OrganizationRef{ID: *r.OrgID, Slug: deref(r.OrgSlug), Name: deref(r.OrgName)}
		out = append(out, gp)
	}
	return out, nil
}

// GroupStanding is where a group stands on the instance itself: the role its
// membership carries ("" for none) and the documents of its grants in force.
type GroupStanding struct {
	Role        string
	Permissions [][]byte
}

// GroupStandings returns that answer for each group named, which is what
// canCreateProjects on a group is resolved from — for a page in one query per
// half rather than one per row.
//
// The window of a temporary grant is filtered here against the moment passed
// in, never by a job: the planned cleanup is housekeeping for long-expired
// rows and this filter stays as the enforcement.
func (s *Store) GroupStandings(ctx context.Context, ids []uuid.UUID, at time.Time) (map[uuid.UUID]GroupStanding, error) {
	out := map[uuid.UUID]GroupStanding{}
	if len(ids) == 0 {
		return out, nil
	}
	roles, err := s.pool.Query(ctx,
		"SELECT m.group_id AS group_id, mr.role AS role FROM memberships m "+
			"JOIN membership_roles mr ON mr.membership_id = m.id AND "+liveRole("$2")+" "+
			"WHERE "+instanceScope+" AND m.group_id = ANY($1) ORDER BY mr.role",
		ids, at)
	if err != nil {
		return nil, wrapErr(err)
	}
	type roleRow struct {
		GroupID uuid.UUID
		Role    string
	}
	roleList, err := pgx.CollectRows(roles, pgx.RowToStructByName[roleRow])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, r := range roleList {
		standing := out[r.GroupID]
		if standing.Role == "" {
			standing.Role = r.Role
		}
		out[r.GroupID] = standing
	}

	grants, err := s.pool.Query(ctx,
		"SELECT ip.group_id AS group_id, ip.permissions AS permissions FROM instance_privileges ip "+
			"WHERE ip.group_id = ANY($1) AND "+liveInstancePrivilege("$2")+" ORDER BY ip.created_at",
		ids, at)
	if err != nil {
		return nil, wrapErr(err)
	}
	type grantRow struct {
		GroupID     uuid.UUID
		Permissions []byte
	}
	grantList, err := pgx.CollectRows(grants, pgx.RowToStructByName[grantRow])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, g := range grantList {
		standing := out[g.GroupID]
		standing.Permissions = append(standing.Permissions, g.Permissions)
		out[g.GroupID] = standing
	}
	return out, nil
}

// groupMemberColumn is the group_members column that holds this kind of
// principal. It is chosen from the type here rather than built from anything a
// request carried, so no caller can name a column.
func groupMemberColumn(p model.Principal) (string, bool) {
	switch p.Type {
	case model.PrincipalUser:
		return "gm.user_id", true
	case model.PrincipalIdentity:
		return "gm.identity_id", true
	}
	return "", false
}

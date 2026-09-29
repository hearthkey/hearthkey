package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// Instance privileges sit beside the instance role, in this package, because
// they are the other half of where a person stands on the instance: the role
// says whether they administer it, the privileges say what else they were
// given. What the documents mean is internal/authz's; what is stored is
// internal/store's; the lifecycle in between is here, as it is for the role.

// HolderGroup is the subject type of a grant a group holds. Groups are not
// principals, so it is not a model.PrincipalType.
const HolderGroup = model.SubjectGroup

// ErrInstancePrivilegeNotFound answers an id that is no grant of this
// instance, including one that has just been revoked.
var ErrInstancePrivilegeNotFound = apierr.New("instance_privilege_not_found", "no such instance privilege")

// InstancePrivilege is one grant as the routes serve it: who holds it, what it
// grants, how long for, and who gave it.
type InstancePrivilege struct {
	ID uuid.UUID
	// Holder is the user who holds it and Group the group that does; exactly
	// one of the two is set.
	Holder *model.User
	Group  *model.Group
	// GroupMembers is how many principals that group holds, for the shape a
	// group is named by; zero for a grant a person holds.
	GroupMembers int
	// Permissions is the document, read back through internal/authz so that
	// what is served is what that package understands.
	Permissions authz.Document
	// IsTemporary and the four fields under it are the design's five, and are
	// empty on a grant that does not expire.
	IsTemporary              bool
	TemporaryMode            string
	TemporaryRange           string
	TemporaryAccessStartTime *time.Time
	TemporaryAccessEndTime   *time.Time
	// Expired says the window has closed. The row is kept and listed, marked,
	// because "who could do this last Tuesday" is a question it answers.
	Expired bool
	// CreatedBy is the administrator who granted it, nil once their row is
	// gone. CreatedAt is when.
	CreatedBy *model.User
	CreatedAt time.Time
}

// GrantInput is a request to grant one. Permissions is the raw document from
// the body: it is parsed here rather than by the decoder, so that a rule this
// server will not accept answers permissions_invalid naming the rule, not a
// malformed body.
type GrantInput struct {
	SubjectType string
	SubjectID   string
	Permissions json.RawMessage
	// TemporaryRange, when set, limits the grant to that long from now.
	TemporaryRange string
}

// PrivilegeQuery narrows a listing of grants.
type PrivilegeQuery struct {
	// Type is "user" or "group"; empty is both.
	Type string
	// SubjectID narrows to one holder; empty does not filter.
	SubjectID string
}

// InstanceStanding is where a user stands on the instance itself: the role
// their membership carries and the documents of the grants in force right now.
// It is what internal/authz asks, and the expiry filter is in the query behind
// it rather than here.
func (u *Users) InstanceStanding(ctx context.Context, userID uuid.UUID) (authz.InstanceRole, []authz.Document, error) {
	role, raw, err := u.st.InstanceStanding(ctx, userID, u.now())
	if err != nil {
		return "", nil, fmt.Errorf("instance standing: %w", err)
	}
	docs, err := documents(raw)
	if err != nil {
		return "", nil, err
	}
	return authz.InstanceRole(role), docs, nil
}

// CanCreateProjects answers, for one caller, the question POST /projects and
// every client asks. The rule itself is authz's; this only reads.
func (u *Users) CanCreateProjects(ctx context.Context, caller model.Principal) (bool, error) {
	return authz.CanCreateProjects(ctx, u, caller)
}

// InstancePrivileges returns one page of grants, oldest first, with expired
// ones included and marked, and how many grants the query selects.
func (u *Users) InstancePrivileges(ctx context.Context, q PrivilegeQuery, page httpx.Page) (httpx.Listing[InstancePrivilege], error) {
	switch q.Type {
	case "", string(model.PrincipalUser), HolderGroup:
	default:
		return httpx.Listing[InstancePrivilege]{}, fieldNotSupported("type")
	}
	filter := store.InstancePrivilegeFilter{
		UsersOnly:  q.Type == string(model.PrincipalUser),
		GroupsOnly: q.Type == HolderGroup,
	}
	if q.SubjectID != "" {
		id, err := uuid.Parse(q.SubjectID)
		if err != nil {
			// A subject id that is not an id is a holder nobody is.
			return httpx.Listing[InstancePrivilege]{Rows: []InstancePrivilege{}}, nil
		}
		filter.HolderID = id
	}
	got, err := u.st.ListInstancePrivileges(ctx, filter, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[InstancePrivilege]{}, fmt.Errorf("list instance privileges: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.InstancePrivilegeCursorKey)
	list, err := u.privileges(ctx, l.Rows)
	if err != nil {
		return httpx.Listing[InstancePrivilege]{}, err
	}
	return httpx.ListingOf(l, list), nil
}

// GrantInstancePrivilege gives one user or one group an instance permission,
// optionally for a limited time. Granting to an administrator is allowed and
// changes nothing until they stop being one; a grant a group holds reaches its
// user members, and never its identities, because creating a project is a
// user-session route.
func (u *Users) GrantInstancePrivilege(ctx context.Context, c Caller, in GrantInput) (InstancePrivilege, error) {
	if c.User == nil {
		return InstancePrivilege{}, ErrForbidden
	}
	switch in.SubjectType {
	case "", string(model.PrincipalUser), HolderGroup:
	default:
		return InstancePrivilege{}, fieldNotSupported("subject")
	}
	var doc authz.Document
	if len(in.Permissions) > 0 {
		if err := json.Unmarshal(in.Permissions, &doc); err != nil {
			return InstancePrivilege{}, err
		}
	}
	if err := authz.ValidateInstanceDocument(doc); err != nil {
		return InstancePrivilege{}, err
	}
	now := u.now()
	var window *model.TemporaryWindow
	if in.TemporaryRange != "" {
		d, err := model.ParseTemporaryRange(in.TemporaryRange)
		if err != nil {
			return InstancePrivilege{}, err
		}
		// The window is derived here and never taken from the request, so
		// nobody grants themselves a start in the past or an end in the far
		// future by writing one.
		window = &model.TemporaryWindow{
			Mode: model.TemporaryModeRelative, Range: in.TemporaryRange, Start: now, End: now.Add(d),
		}
	}
	holder, err := u.grantee(ctx, in.SubjectType, in.SubjectID)
	if err != nil {
		return InstancePrivilege{}, err
	}
	permissions, err := json.Marshal(doc)
	if err != nil {
		return InstancePrivilege{}, fmt.Errorf("write permissions: %w", err)
	}
	row, err := u.st.CreateInstancePrivilege(ctx, store.NewInstancePrivilege{
		Holder: holder, Permissions: permissions, Temporary: window, CreatedBy: c.User.ID,
	})
	if err != nil {
		return InstancePrivilege{}, fmt.Errorf("grant instance privilege: %w", err)
	}
	u.recordPrivilege(ctx, c, audit.InstancePrivilegeGranted, row.ID, holder)
	u.log.Info("instance privilege granted", "privilege", row.ID,
		"holder_type", holder.Kind, "holder", holder.ID, "by", c.User.ID,
		"temporary_range", in.TemporaryRange)
	return u.privilege(ctx, row)
}

// RevokeInstancePrivilege removes one grant. The holder loses it on their next
// request, because nothing caches the answer.
func (u *Users) RevokeInstancePrivilege(ctx context.Context, c Caller, id uuid.UUID) error {
	if c.User == nil {
		return ErrForbidden
	}
	row, err := u.st.DeleteInstancePrivilege(ctx, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrInstancePrivilegeNotFound
	case err != nil:
		return fmt.Errorf("revoke instance privilege: %w", err)
	}
	holder := model.Subject{}
	switch {
	case row.UserID != nil:
		holder = model.PrincipalSubject(model.Principal{Type: model.PrincipalUser, ID: *row.UserID})
	case row.GroupID != nil:
		holder = model.GroupSubject(*row.GroupID)
	}
	u.recordPrivilege(ctx, c, audit.InstancePrivilegeRevoked, row.ID, holder)
	u.log.Info("instance privilege revoked", "privilege", row.ID,
		"holder_type", holder.Kind, "holder", holder.ID, "by", c.User.ID)
	return nil
}

// grantee loads the holder a grant is for. Someone who was deleted is nobody:
// the row is kept for the history that points at it, not to be given access.
func (u *Users) grantee(ctx context.Context, kind, id string) (model.Subject, error) {
	parsed, err := uuid.Parse(id)
	if kind == HolderGroup {
		if err != nil {
			return model.Subject{}, ErrGroupNotFound
		}
		group, err := u.group(ctx, parsed)
		if err != nil {
			return model.Subject{}, err
		}
		return model.GroupSubject(group.ID), nil
	}
	if err != nil {
		return model.Subject{}, ErrUserNotFound
	}
	user, err := u.user(ctx, parsed)
	if err != nil {
		return model.Subject{}, err
	}
	if deleted(user) {
		return model.Subject{}, ErrUserNotFound
	}
	return model.PrincipalSubject(model.Principal{Type: model.PrincipalUser, ID: user.ID}), nil
}

// deleted reports whether this row is an anonymised person: the placeholder
// address Delete writes, which no live account can hold.
func deleted(u model.User) bool {
	return u.Email == "deleted-"+u.ID.String()+"@"+deletedEmailDomain
}

// privilege turns one stored row into what the routes serve.
func (u *Users) privilege(ctx context.Context, row store.InstancePrivilege) (InstancePrivilege, error) {
	list, err := u.privileges(ctx, []store.InstancePrivilege{row})
	if err != nil {
		return InstancePrivilege{}, err
	}
	return list[0], nil
}

// privileges turns stored rows into what the routes serve, naming the people
// they point at in one query rather than one per row.
func (u *Users) privileges(ctx context.Context, rows []store.InstancePrivilege) ([]InstancePrivilege, error) {
	ids := make([]uuid.UUID, 0, 2*len(rows))
	groupIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		if r.UserID != nil {
			ids = append(ids, *r.UserID)
		}
		if r.GroupID != nil {
			groupIDs = append(groupIDs, *r.GroupID)
		}
		if r.CreatedBy != nil {
			ids = append(ids, *r.CreatedBy)
		}
	}
	people, err := u.st.GetUsersByID(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("name holders: %w", err)
	}
	byID := make(map[uuid.UUID]model.User, len(people))
	for _, p := range people {
		byID[p.ID] = p
	}
	named, err := u.st.GetGroupsByID(ctx, groupIDs)
	if err != nil {
		return nil, fmt.Errorf("name group holders: %w", err)
	}
	byGroup := make(map[uuid.UUID]model.Group, len(named))
	for _, g := range named {
		byGroup[g.ID] = g
	}
	counts, err := u.st.CountGroupMembers(ctx, groupIDs)
	if err != nil {
		return nil, fmt.Errorf("count group members: %w", err)
	}
	at := u.now()
	list := make([]InstancePrivilege, 0, len(rows))
	for _, r := range rows {
		var doc authz.Document
		if err := json.Unmarshal(r.Permissions, &doc); err != nil {
			return nil, fmt.Errorf("read permissions: %w", err)
		}
		p := InstancePrivilege{
			ID: r.ID, Permissions: doc, IsTemporary: r.IsTemporary,
			TemporaryAccessStartTime: r.TemporaryAccessStartTime,
			TemporaryAccessEndTime:   r.TemporaryAccessEndTime,
			Expired:                  r.IsTemporary && r.TemporaryAccessEndTime != nil && !r.TemporaryAccessEndTime.After(at),
			CreatedAt:                r.CreatedAt,
		}
		if r.TemporaryMode != nil {
			p.TemporaryMode = *r.TemporaryMode
		}
		if r.TemporaryRange != nil {
			p.TemporaryRange = *r.TemporaryRange
		}
		if r.UserID != nil {
			if holder, ok := byID[*r.UserID]; ok {
				p.Holder = &holder
			}
		}
		if r.GroupID != nil {
			if group, ok := byGroup[*r.GroupID]; ok {
				p.Group = &group
			}
			p.GroupMembers = counts[*r.GroupID]
		}
		if r.CreatedBy != nil {
			if granter, ok := byID[*r.CreatedBy]; ok {
				p.CreatedBy = &granter
			}
		}
		list = append(list, p)
	}
	return list, nil
}

// documents reads stored permission documents.
func documents(raw [][]byte) ([]authz.Document, error) {
	docs := make([]authz.Document, 0, len(raw))
	for _, b := range raw {
		var d authz.Document
		if err := json.Unmarshal(b, &d); err != nil {
			return nil, fmt.Errorf("read permissions: %w", err)
		}
		docs = append(docs, d)
	}
	return docs, nil
}

// recordPrivilege reports a grant or a revocation: who did it, whose access
// changed, and which grant. A group is not a principal, so it is named as the
// group the change was about rather than as the target. Never an address.
func (u *Users) recordPrivilege(ctx context.Context, c Caller, action string, privilege uuid.UUID, holder model.Subject) {
	e := audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		PrivilegeID: privilege, At: u.now(),
	}
	if holder.Kind == model.SubjectGroup {
		e.GroupID = holder.ID
	} else {
		e.Target = &model.Principal{Type: model.PrincipalUser, ID: holder.ID}
	}
	u.audit.Record(ctx, e)
}

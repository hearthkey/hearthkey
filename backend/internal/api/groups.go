package api

import (
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

// GroupResponse is a group as the instance routes serve it.
type GroupResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	// InstanceRole is the role the group carries on the instance itself, null
	// when it holds none. It applies to the people in the group.
	InstanceRole *string `json:"instanceRole"`
	// CanCreateProjects is the resolved answer for the group: its instance
	// role, or a grant of its own in force. Its user members inherit it.
	CanCreateProjects bool `json:"canCreateProjects"`
	// Source is local for a group made here. A group a directory owns is read
	// only and answers group_read_only to every write.
	Source      string     `json:"source"`
	MemberCount int        `json:"memberCount"`
	CreatedAt   httpx.Time `json:"createdAt"`
	UpdatedAt   httpx.Time `json:"updatedAt"`
}

// GroupDetailResponse is one group with the projects it reaches, which is what
// "what would this group lose" asks.
type GroupDetailResponse struct {
	GroupResponse
	Projects []GroupProjectResponse `json:"projects"`
}

// GroupProjectResponse is one project a group is attached to, with the roles
// its membership carries there.
type GroupProjectResponse struct {
	ID    string                   `json:"id"`
	Slug  string                   `json:"slug"`
	Name  string                   `json:"name"`
	Roles []RoleAssignmentResponse `json:"roles"`
}

// GroupMemberResponse is one principal in a group. Exactly one of user and
// identity is set.
type GroupMemberResponse struct {
	ID        string       `json:"id"`
	Subject   Subject      `json:"subject"`
	User      *PersonRef   `json:"user"`
	Identity  *IdentityRef `json:"identity"`
	CreatedAt httpx.Time   `json:"createdAt"`
}

// GroupListResponse is returned by GET /groups.
type GroupListResponse struct {
	Groups []GroupResponse `json:"groups"`
	httpx.PageInfo
}

// GroupMemberListResponse is returned by GET /groups/{id}/members.
type GroupMemberListResponse struct {
	Members []GroupMemberResponse `json:"members"`
	httpx.PageInfo
}

// GroupRequest is the body of POST /groups.
type GroupRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	// InstanceRole is admin or member; empty or absent is no instance role.
	InstanceRole string `json:"instanceRole"`
}

// PatchGroupRequest is the body of PATCH /groups/{id}; an absent field is
// left alone.
type PatchGroupRequest struct {
	Name        *string `json:"name"`
	Slug        *string `json:"slug"`
	Description *string `json:"description"`
	// InstanceRole set to null or the empty string takes the role away, which
	// is the only way a client asks for that.
	InstanceRole *string `json:"instanceRole"`
}

// GroupMemberRequest is the body of POST /groups/{id}/members: the user or
// identity to put in the group.
type GroupMemberRequest struct {
	Subject Subject `json:"subject"`
}

// NewGroupResponse renders one group.
func NewGroupResponse(g auth.GroupDetails) GroupResponse {
	res := GroupResponse{
		ID: g.ID.String(), Name: g.Name, Slug: g.Slug, Description: g.Description,
		CanCreateProjects: g.CanCreateProjects,
		Source:            string(g.Source), MemberCount: g.MemberCount,
		CreatedAt: httpx.NewTime(g.CreatedAt), UpdatedAt: httpx.NewTime(g.UpdatedAt),
	}
	if g.InstanceRole != "" {
		role := string(g.InstanceRole)
		res.InstanceRole = &role
	}
	return res
}

// NewGroupMemberResponse renders one principal in a group.
func NewGroupMemberResponse(m auth.GroupMemberDetails) GroupMemberResponse {
	res := GroupMemberResponse{
		ID: m.ID.String(), Subject: Subject{Type: string(m.Subject.Type), ID: m.Subject.ID.String()},
		CreatedAt: httpx.NewTime(m.CreatedAt),
	}
	if m.User != nil {
		person := NewPersonRef(*m.User)
		res.User = &person
	}
	if m.Identity != nil {
		identity := NewIdentityRef(*m.Identity)
		res.Identity = &identity
	}
	return res
}

// NewGroupListResponse renders one page of groups.
func NewGroupListResponse(list httpx.Listing[auth.GroupDetails]) GroupListResponse {
	res := GroupListResponse{Groups: make([]GroupResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, g := range list.Rows {
		res.Groups = append(res.Groups, NewGroupResponse(g))
	}
	return res
}

// NewGroupDetailResponse renders one group with the projects it reaches and
// the roles each membership carries.
func NewGroupDetailResponse(group auth.GroupDetails, reached []auth.GroupProject) GroupDetailResponse {
	res := GroupDetailResponse{
		GroupResponse: NewGroupResponse(group),
		Projects:      make([]GroupProjectResponse, 0, len(reached)),
	}
	for _, p := range reached {
		res.Projects = append(res.Projects, NewGroupProjectResponse(p))
	}
	return res
}

// NewGroupProjectResponse renders one project a group reaches. A group's
// assignment names its role by slug alone, so the custom-role fields stay
// null.
func NewGroupProjectResponse(p auth.GroupProject) GroupProjectResponse {
	res := GroupProjectResponse{
		ID: p.ID.String(), Slug: p.Slug, Name: p.Name,
		Roles: make([]RoleAssignmentResponse, 0, len(p.Roles)),
	}
	for _, role := range p.Roles {
		res.Roles = append(res.Roles, RoleAssignmentResponse{
			ID: role.ID.String(), Role: role.Role,
			TemporaryWindowResponse: TemporaryWindowResponse{
				IsTemporary: role.IsTemporary, TemporaryMode: role.TemporaryMode, TemporaryRange: role.TemporaryRange,
				TemporaryAccessStartTime: httpx.NewTimePtr(role.TemporaryAccessStartTime),
				TemporaryAccessEndTime:   httpx.NewTimePtr(role.TemporaryAccessEndTime),
				Expired:                  role.Expired,
			},
		})
	}
	return res
}

// NewGroupMemberListResponse renders one page of a group's members.
func NewGroupMemberListResponse(list httpx.Listing[auth.GroupMemberDetails]) GroupMemberListResponse {
	res := GroupMemberListResponse{
		Members: make([]GroupMemberResponse, 0, len(list.Rows)), PageInfo: list.Info(),
	}
	for _, m := range list.Rows {
		res.Members = append(res.Members, NewGroupMemberResponse(m))
	}
	return res
}

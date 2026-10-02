package api

import (
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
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
	Source      string `json:"source"`
	MemberCount int    `json:"memberCount"`
	// Organization names the organization that owns the group, null for an
	// instance-level one.
	Organization *OrganizationRef `json:"organization"`
	CreatedAt    httpx.Time       `json:"createdAt"`
	UpdatedAt    httpx.Time       `json:"updatedAt"`
}

// GroupDetailResponse is one group with the projects it reaches, which is what
// "what would this group lose" asks.
type GroupDetailResponse struct {
	GroupResponse
	Projects []GroupProjectResponse `json:"projects"`
}

// GroupProjectResponse is one project a group reaches, with the roles its
// membership carries there. An inherited one is reached through the
// organization that owns the project, which Organization names, with the
// project roles of the group's membership of it; both are false and null on a
// project the group is attached to itself.
type GroupProjectResponse struct {
	ID           string                   `json:"id"`
	Slug         string                   `json:"slug"`
	Name         string                   `json:"name"`
	Roles        []RoleAssignmentResponse `json:"roles"`
	Inherited    bool                     `json:"inherited"`
	Organization *OrganizationRef         `json:"organization"`
}

// GroupMemberResponse is one principal in a group. Exactly one of user and
// identity is set.
type GroupMemberResponse struct {
	ID        string       `json:"id"`
	Subject   Subject      `json:"subject"`
	User      *UserRef     `json:"user"`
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
		Organization: NewOrganizationRef(g.Organization),
		CreatedAt:    httpx.NewTime(g.CreatedAt), UpdatedAt: httpx.NewTime(g.UpdatedAt),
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
		person := NewUserRef(*m.User)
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
func NewGroupDetailResponse(group auth.GroupDetails, reached []model.GroupProject) GroupDetailResponse {
	res := GroupDetailResponse{
		GroupResponse: NewGroupResponse(group),
		Projects:      make([]GroupProjectResponse, 0, len(reached)),
	}
	for _, p := range reached {
		res.Projects = append(res.Projects, NewGroupProjectResponse(p))
	}
	return res
}

// NewGroupProjectResponse renders one project a group reaches, each role as a
// membership's is rendered, a custom one (the project's or its
// organization's) named by its id and slug.
func NewGroupProjectResponse(p model.GroupProject) GroupProjectResponse {
	res := GroupProjectResponse{
		ID: p.ID.String(), Slug: p.Slug, Name: p.Name,
		Roles:     make([]RoleAssignmentResponse, 0, len(p.Roles)),
		Inherited: p.Inherited, Organization: NewOrganizationRef(p.Organization),
	}
	for _, role := range p.Roles {
		res.Roles = append(res.Roles, NewRoleAssignmentResponse(role))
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

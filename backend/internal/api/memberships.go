package api

import (
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
)

// MembershipResponse is one membership as the routes serve it.
type MembershipResponse struct {
	ID      string  `json:"id"`
	Subject Subject `json:"subject"`
	// User, Identity and Group name the subject; exactly one is set.
	User     *PersonRef               `json:"user"`
	Identity *IdentityRef             `json:"identity"`
	Group    *GroupSubject            `json:"group"`
	Roles    []RoleAssignmentResponse `json:"roles"`
	// PrivilegeCount is how many additional privileges the membership carries,
	// expired ones included.
	PrivilegeCount int `json:"privilegeCount"`
	// ViaGroups is what this principal also holds through a group they are in.
	// It is empty on a group's own row: a group reaches a project directly or
	// not at all.
	ViaGroups []ViaGroupResponse `json:"viaGroups"`
	CreatedAt httpx.Time         `json:"createdAt"`
}

// ViaGroupResponse is a group a principal's access also comes through.
type ViaGroupResponse struct {
	Slug  string   `json:"slug"`
	Roles []string `json:"roles"`
}

// RoleAssignmentResponse is one role a membership carries, with the five
// temporary fields and whether the window has closed.
type RoleAssignmentResponse struct {
	ID   string `json:"id"`
	Role string `json:"role"`
	// CustomRoleID and CustomRoleSlug name the custom role this assignment
	// points at; both are null when Role is a built-in slug.
	CustomRoleID   *string `json:"customRoleId"`
	CustomRoleSlug *string `json:"customRoleSlug"`
	TemporaryWindowResponse
}

// MembershipListResponse is returned by GET …/memberships.
type MembershipListResponse struct {
	Memberships []MembershipResponse `json:"memberships"`
	httpx.PageInfo
}

// MembershipRequest is the body of POST …/memberships: the principal to add
// and the roles they arrive with.
type MembershipRequest struct {
	Subject Subject                 `json:"subject"`
	Roles   []RoleAssignmentRequest `json:"roles"`
}

// RoleAssignmentRequest is one role a request asks a membership to carry: a
// built-in slug in Role, or a custom role by CustomRoleID, for good or for a
// window.
type RoleAssignmentRequest struct {
	Role         string `json:"role"`
	CustomRoleID string `json:"customRoleId"`
	TemporaryWindowRequest
}

// PatchMembershipRequest is the body of PATCH …/memberships/{id}, which
// replaces the roles a membership carries.
type PatchMembershipRequest struct {
	Roles []RoleAssignmentRequest `json:"roles"`
}

// NewMembershipResponse renders one membership.
func NewMembershipResponse(m projects.Membership) MembershipResponse {
	res := MembershipResponse{
		ID: m.ID.String(), Subject: Subject{Type: m.Subject.Kind, ID: m.Subject.ID.String()},
		Roles: make([]RoleAssignmentResponse, 0, len(m.Roles)), PrivilegeCount: m.Privileges,
		ViaGroups: []ViaGroupResponse{},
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
	if m.Group != nil {
		group := NewGroupSubject(*m.Group, m.GroupMembers)
		res.Group = &group
	}
	for _, g := range m.ViaGroups {
		res.ViaGroups = append(res.ViaGroups, ViaGroupResponse{Slug: g.Slug, Roles: roleSlugs(g.Roles)})
	}
	for _, role := range m.Roles {
		res.Roles = append(res.Roles, NewRoleAssignmentResponse(role))
	}
	return res
}

// NewRoleAssignmentResponse renders one role a membership carries.
func NewRoleAssignmentResponse(role projects.RoleAssignment) RoleAssignmentResponse {
	res := RoleAssignmentResponse{
		ID: role.ID.String(), Role: role.Role, CustomRoleSlug: role.CustomRoleSlug,
		TemporaryWindowResponse: TemporaryWindowResponse{
			IsTemporary: role.IsTemporary, TemporaryMode: role.TemporaryMode, TemporaryRange: role.TemporaryRange,
			TemporaryAccessStartTime: httpx.NewTimePtr(role.TemporaryAccessStartTime),
			TemporaryAccessEndTime:   httpx.NewTimePtr(role.TemporaryAccessEndTime),
			Expired:                  role.Expired,
		},
	}
	if role.CustomRoleID != nil {
		id := role.CustomRoleID.String()
		res.CustomRoleID = &id
	}
	return res
}

// NewMembershipListResponse renders one page of a project's memberships.
func NewMembershipListResponse(list httpx.Listing[projects.Membership]) MembershipListResponse {
	res := MembershipListResponse{Memberships: make([]MembershipResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, m := range list.Rows {
		res.Memberships = append(res.Memberships, NewMembershipResponse(m))
	}
	return res
}

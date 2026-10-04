package api

import (
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/projects"
)

// MembershipResponse is one membership as the routes serve it.
type MembershipResponse struct {
	ID      string  `json:"id"`
	Subject Subject `json:"subject"`
	// User, Identity and Group name the subject; exactly one is set.
	User     *UserRef                 `json:"user"`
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
	// Scope is where the membership attaches: "project", or "organization"
	// for an organization's own and for one a project inherits from it.
	Scope string `json:"scope"`
	// Organization names the organization when Scope is "organization".
	Organization *OrganizationRef `json:"organization"`
	// Inherited marks, on a project's listing, a membership of its
	// organization whose project roles apply there; Roles are those.
	Inherited bool `json:"inherited"`
	// External says the subject is instance-level and the membership is in
	// an organization or one of its projects.
	External bool `json:"external"`
	// ProjectRoles are the project roles an organization's membership
	// applies in every project it owns; empty on every other row.
	ProjectRoles []RoleAssignmentResponse `json:"projectRoles"`
}

// ViaGroupResponse is a group a principal's access also comes through, and
// the organization whose membership the group holds when that is how it
// reaches.
type ViaGroupResponse struct {
	Slug         string           `json:"slug"`
	Roles        []string         `json:"roles"`
	Organization *OrganizationRef `json:"organization"`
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
// and the roles they arrive with, and, at an organization only, the project
// roles their membership applies in its projects.
type MembershipRequest struct {
	Subject      Subject                 `json:"subject"`
	Roles        []RoleAssignmentRequest `json:"roles"`
	ProjectRoles []RoleAssignmentRequest `json:"projectRoles"`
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
// replaces the roles a membership carries, and, at an organization, the
// project roles it applies in its projects; each set is replaced when it is
// present and left alone when it is absent.
type PatchMembershipRequest struct {
	Roles        []RoleAssignmentRequest `json:"roles"`
	ProjectRoles []RoleAssignmentRequest `json:"projectRoles"`
}

// Where a membership attaches, which is what scope answers.
const (
	MembershipScopeProject      = "project"
	MembershipScopeOrganization = "organization"
)

// NewMembershipResponse renders one membership.
func NewMembershipResponse(m projects.Membership) MembershipResponse {
	res := MembershipResponse{
		ID: m.ID.String(), Subject: Subject{Type: m.Subject().Kind, ID: m.Subject().ID.String()},
		Roles: make([]RoleAssignmentResponse, 0, len(m.Roles)), PrivilegeCount: m.Privileges,
		ViaGroups: []ViaGroupResponse{},
		CreatedAt: httpx.NewTime(m.CreatedAt),
		Scope:     MembershipScopeProject, Inherited: m.Inherited, External: m.External,
		ProjectRoles: make([]RoleAssignmentResponse, 0, len(m.ProjectRoles)),
	}
	if m.OrganizationID != nil {
		res.Scope, res.Organization = MembershipScopeOrganization, NewOrganizationRef(m.Organization)
	}
	for _, role := range m.ProjectRoles {
		res.ProjectRoles = append(res.ProjectRoles, NewRoleAssignmentResponse(role))
	}
	if m.User != nil {
		person := NewUserRef(*m.User)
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
		res.ViaGroups = append(res.ViaGroups, ViaGroupResponse{
			Slug: g.Slug, Roles: roleSlugs(g.Roles), Organization: NewOrganizationRef(g.Organization),
		})
	}
	for _, role := range m.Roles {
		res.Roles = append(res.Roles, NewRoleAssignmentResponse(role))
	}
	return res
}

// NewRoleAssignmentResponse renders one role a membership carries.
func NewRoleAssignmentResponse(role model.RoleAssignment) RoleAssignmentResponse {
	res := RoleAssignmentResponse{
		ID: role.ID.String(), Role: role.Role, CustomRoleSlug: role.CustomRoleSlug,
		TemporaryWindowResponse: NewTemporaryWindowResponse(role.Temporary, role.Expired),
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

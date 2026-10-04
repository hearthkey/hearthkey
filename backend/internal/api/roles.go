package api

import (
	"encoding/json"

	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/projects"
)

// RoleResponse is one role as the routes serve it.
type RoleResponse struct {
	// ID is the row's; null for a built-in role, which has none.
	ID          *string        `json:"id"`
	Slug        string         `json:"slug"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	BuiltIn     bool           `json:"builtIn"`
	Permissions authz.Document `json:"permissions"`
	// AssignedCount is how many memberships name it, expired grants included.
	AssignedCount int `json:"assignedCount"`
	// Hidden says the role is not offered and cannot be newly assigned;
	// HiddenBy is "instance", "organization", "project" or null. Neither changes what the role
	// means to whoever already holds it.
	Hidden    bool        `json:"hidden"`
	HiddenBy  *string     `json:"hiddenBy"`
	CreatedAt *httpx.Time `json:"createdAt"`
	UpdatedAt *httpx.Time `json:"updatedAt"`
	// Scope is where the role grants: "project" for every project role,
	// an organization's custom ones included, and "organization" for the
	// organization roles.
	Scope string `json:"scope"`
	// Organization names the organization that defined a custom role it
	// owns; null for a project's own and for a built-in role.
	Organization *OrganizationRef `json:"organization"`
}

// RoleListResponse is returned by GET …/roles: the built-in roles first,
// marked, then the project's own in slug order.
type RoleListResponse struct {
	Roles []RoleResponse `json:"roles"`
	httpx.PageInfo
}

// RoleRequest is the body of POST and PATCH …/roles; PATCH leaves an absent
// field alone.
type RoleRequest struct {
	Slug        *string         `json:"slug"`
	Name        *string         `json:"name"`
	Description *string         `json:"description"`
	Permissions json.RawMessage `json:"permissions"`
	// Hidden is the one field a built-in role accepts, and the one a custom
	// role does not.
	Hidden *bool `json:"hidden"`
}

// NewRoleResponse renders one role, built-in or custom. A role with no
// document answers an empty one, never null.
func NewRoleResponse(r projects.Role) RoleResponse {
	res := RoleResponse{
		Slug: r.Slug, Name: r.Name, Description: r.Description, BuiltIn: r.BuiltIn,
		Permissions: r.Permissions, AssignedCount: r.AssignedCount, Hidden: r.Hidden,
		Scope: r.Scope, Organization: NewOrganizationRef(r.Organization),
	}
	if res.Permissions == nil {
		res.Permissions = authz.Document{}
	}
	if r.ID != nil {
		id := r.ID.String()
		res.ID = &id
	}
	if r.HiddenBy != "" {
		by := r.HiddenBy
		res.HiddenBy = &by
	}
	if r.CreatedAt != nil {
		res.CreatedAt = httpx.NewTimePtr(r.CreatedAt)
	}
	if r.UpdatedAt != nil {
		res.UpdatedAt = httpx.NewTimePtr(r.UpdatedAt)
	}
	return res
}

// NewRoleListResponse renders one page of a project's roles.
func NewRoleListResponse(list httpx.Listing[projects.Role]) RoleListResponse {
	res := RoleListResponse{Roles: make([]RoleResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, role := range list.Rows {
		res.Roles = append(res.Roles, NewRoleResponse(role))
	}
	return res
}

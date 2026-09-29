package api

import (
	"encoding/json"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// InstancePrivilegeResponse is one grant of an instance permission: who holds
// it, what it grants, how long for, and who gave it.
type InstancePrivilegeResponse struct {
	ID      string  `json:"id"`
	Subject Subject `json:"subject"`
	// User is the holder and Group the group that is; exactly one is set.
	User  *PersonRef    `json:"user"`
	Group *GroupSubject `json:"group"`
	// Permissions is the document, as it is stored.
	Permissions authz.Document `json:"permissions"`
	// The five temporary fields. They are empty on a grant that does not
	// expire, and Expired says the window has closed on one that does: the row
	// is kept and listed, marked, until someone removes it.
	TemporaryWindowResponse
	CreatedBy *PersonRef `json:"createdBy"`
	CreatedAt httpx.Time `json:"createdAt"`
}

// InstancePrivilegeListResponse is returned by GET /instance/privileges.
type InstancePrivilegeListResponse struct {
	Privileges []InstancePrivilegeResponse `json:"privileges"`
	httpx.PageInfo
}

// NewInstancePrivilegeResponse renders one instance grant with its holder
// and who gave it.
func NewInstancePrivilegeResponse(p auth.InstancePrivilege) InstancePrivilegeResponse {
	res := InstancePrivilegeResponse{
		ID: p.ID.String(), Permissions: p.Permissions,
		TemporaryWindowResponse: TemporaryWindowResponse{
			IsTemporary: p.IsTemporary, TemporaryMode: p.TemporaryMode, TemporaryRange: p.TemporaryRange,
			TemporaryAccessStartTime: httpx.NewTimePtr(p.TemporaryAccessStartTime),
			TemporaryAccessEndTime:   httpx.NewTimePtr(p.TemporaryAccessEndTime),
			Expired:                  p.Expired,
		},
		CreatedAt: httpx.NewTime(p.CreatedAt),
	}
	if p.Holder != nil {
		ref := NewPersonRef(*p.Holder)
		res.Subject = Subject{Type: string(model.PrincipalUser), ID: ref.ID}
		res.User = &ref
	}
	if p.Group != nil {
		ref := NewGroupSubject(*p.Group, p.GroupMembers)
		res.Subject = Subject{Type: auth.HolderGroup, ID: ref.ID}
		res.Group = &ref
	}
	if p.CreatedBy != nil {
		ref := NewPersonRef(*p.CreatedBy)
		res.CreatedBy = &ref
	}
	return res
}

// InstancePrivilegeRequest is the body of POST /instance/privileges.
type InstancePrivilegeRequest struct {
	Subject Subject `json:"subject"`
	// Permissions is kept raw so that a rule this server will not accept
	// answers permissions_invalid naming the rule, rather than a malformed
	// body: the decoder cannot say which rule was at fault.
	Permissions json.RawMessage `json:"permissions"`
	// TemporaryRange limits the grant to that long from now; empty is forever.
	TemporaryRange string `json:"temporaryRange"`
}

// NewInstancePrivilegeListResponse renders one page of instance grants.
func NewInstancePrivilegeListResponse(list httpx.Listing[auth.InstancePrivilege]) InstancePrivilegeListResponse {
	res := InstancePrivilegeListResponse{
		Privileges: make([]InstancePrivilegeResponse, 0, len(list.Rows)), PageInfo: list.Info(),
	}
	for _, p := range list.Rows {
		res.Privileges = append(res.Privileges, NewInstancePrivilegeResponse(p))
	}
	return res
}

// InstanceSettingsResponse is returned by GET and PATCH /instance/settings.
type InstanceSettingsResponse struct {
	// ID is the instance's own id, stable for the life of the server.
	ID         string `json:"id"`
	RequireMFA string `json:"requireMfa"`
	// HiddenBuiltInRoles are the built-in project roles no project offers.
	// Hiding removes a choice and never removes access.
	HiddenBuiltInRoles []string `json:"hiddenBuiltInRoles"`
	// UsersWithoutMFA is how many active people have no second factor, scoped
	// by ?for= to the population that level of the policy would apply to.
	UsersWithoutMFA int `json:"usersWithoutMfa"`
	// HiddenRoleAssignments is read-only: how many memberships hold each
	// built-in slug now, for the confirmation shown before hiding one. A slug
	// nobody holds is absent.
	HiddenRoleAssignments map[string]int `json:"hiddenRoleAssignments"`
}

// PatchInstanceSettingsRequest is the body of PATCH /instance/settings; an
// absent field is left alone.
type PatchInstanceSettingsRequest struct {
	RequireMFA *string `json:"requireMfa"`
	// HiddenBuiltInRoles replaces the whole set; an empty list clears it.
	HiddenBuiltInRoles *[]string `json:"hiddenBuiltInRoles"`
}

// NewInstanceSettingsResponse renders the instance settings.
func NewInstanceSettingsResponse(s auth.InstanceSettings) InstanceSettingsResponse {
	return InstanceSettingsResponse{
		ID: s.ID.String(), RequireMFA: string(s.RequireMFA),
		HiddenBuiltInRoles:    s.HiddenBuiltInRoles,
		UsersWithoutMFA:       s.UsersWithoutMFA,
		HiddenRoleAssignments: s.HiddenRoleAssignments,
	}
}

package api

import (
	"encoding/json"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
)

// PrivilegeResponse is one additional privilege as the routes serve it.
type PrivilegeResponse struct {
	ID string `json:"id"`
	// Target is "scope", or "projects" for a privilege an organization's
	// membership applies in every project it owns.
	Target      string         `json:"target"`
	Slug        string         `json:"slug"`
	Permissions authz.Document `json:"permissions"`
	// The five temporary fields, empty on a grant that does not expire, and
	// whether the window has closed. The row stays, marked, until somebody
	// removes it.
	TemporaryWindowResponse
	CreatedAt httpx.Time `json:"createdAt"`
	UpdatedAt httpx.Time `json:"updatedAt"`
}

// PrivilegeListResponse is returned by GET …/memberships/{id}/privileges.
type PrivilegeListResponse struct {
	Privileges []PrivilegeResponse `json:"privileges"`
	httpx.PageInfo
}

// PrivilegeRequest is the body of both writes to an additional privilege:
// POST reads an absent field as its zero value and PATCH leaves it alone,
// which is why every field is one that can be absent.
type PrivilegeRequest struct {
	// Target is "scope" (the default) or "projects", which only an
	// organization's membership takes; it cannot change.
	Target      *string         `json:"target"`
	Slug        *string         `json:"slug"`
	Permissions json.RawMessage `json:"permissions"`
	TemporaryWindowRequest
}

// NewPrivilegeResponse renders one additional privilege. A privilege with no
// document answers an empty one, never null.
func NewPrivilegeResponse(p projects.Privilege) PrivilegeResponse {
	res := PrivilegeResponse{
		ID: p.ID.String(), Target: p.Target, Slug: p.Slug, Permissions: p.Document,
		TemporaryWindowResponse: NewTemporaryWindowResponse(p.Temporary, p.Expired),
		CreatedAt:               httpx.NewTime(p.CreatedAt), UpdatedAt: httpx.NewTime(p.UpdatedAt),
	}
	if res.Permissions == nil {
		res.Permissions = authz.Document{}
	}
	return res
}

// NewPrivilegeListResponse renders one page of a membership's additional
// privileges.
func NewPrivilegeListResponse(list httpx.Listing[projects.Privilege]) PrivilegeListResponse {
	res := PrivilegeListResponse{Privileges: make([]PrivilegeResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, p := range list.Rows {
		res.Privileges = append(res.Privileges, NewPrivilegeResponse(p))
	}
	return res
}

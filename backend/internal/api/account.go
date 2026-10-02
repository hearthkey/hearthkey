package api

import (
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
)

// AccountResponse is returned by GET and PATCH /account: the caller's own
// record, the language they chose, the address they are waiting to confirm,
// and what they can reach.
type AccountResponse struct {
	User   AdminUserResponse `json:"user"`
	Locale *string           `json:"locale"`
	// PendingEmail is null unless a change is waiting to be confirmed; until
	// it is, the address in User is still theirs.
	PendingEmail      *PendingEmailResponse `json:"pendingEmail"`
	PasswordChangedAt *httpx.Time           `json:"passwordChangedAt"`
	// Groups is every group the caller is in and Projects every project they
	// belong to, with the roles they hold there. The page they fill is
	// read-only either way.
	Groups   []GroupRef               `json:"groups"`
	Projects []AccountProjectResponse `json:"projects"`
	// Organization names the organization that owns the account and manages
	// it, null for an instance-level one; Organizations is every organization
	// the caller holds a membership of, directly or through a group.
	Organization  *OrganizationRef               `json:"organization"`
	Organizations []OrganizationStandingResponse `json:"organizations"`
}

// PendingEmailResponse is an address waiting to be confirmed.
type PendingEmailResponse struct {
	Email     string     `json:"email"`
	ExpiresAt httpx.Time `json:"expiresAt"`
}

// AccountProjectResponse is one project the caller can reach, with the roles
// they hold in it and where each comes from.
type AccountProjectResponse struct {
	ID    string             `json:"id"`
	Slug  string             `json:"slug"`
	Name  string             `json:"name"`
	Color model.ProjectColor `json:"color"`
	// Organization names the organization that owns the project, null for an
	// instance-level one.
	Organization *OrganizationRef      `json:"organization"`
	ViaGroups    []string              `json:"viaGroups"`
	Roles        []AccountRoleResponse `json:"roles"`
}

// AccountRoleResponse is one role assignment, with its expiry when it is
// temporary.
type AccountRoleResponse struct {
	Role                   string      `json:"role"`
	TemporaryAccessEndTime *httpx.Time `json:"temporaryAccessEndTime"`
}

// NewAccountResponse renders the caller's own account with the projects they
// belong to, mine, and the roles they hold in each, which a temporary
// assignment shows with the moment it runs out.
func NewAccountResponse(a auth.Account, mine []projects.Project, roles map[uuid.UUID]authz.Standing) AccountResponse {
	res := AccountResponse{
		User:              NewAdminUserResponse(a.UserDetails),
		Locale:            a.Locale,
		PasswordChangedAt: httpx.NewTimePtr(a.PasswordChangedAt),
		Groups:            NewGroupRefs(a.Groups),
		Projects:          make([]AccountProjectResponse, 0, len(mine)),
		Organization:      NewOrganizationRef(a.Organization),
		Organizations:     NewOrganizationStandingResponses(a.Organizations),
	}
	if a.PendingEmail != nil {
		pending := NewPendingEmailResponse(*a.PendingEmail)
		res.PendingEmail = &pending
	}
	for _, p := range mine {
		res.Projects = append(res.Projects, NewAccountProjectResponse(p, roles[p.ID]))
	}
	return res
}

// NewAccountProjectResponse renders one project the caller belongs to with
// the roles their standing there carries.
func NewAccountProjectResponse(p projects.Project, standing authz.Standing) AccountProjectResponse {
	res := AccountProjectResponse{
		ID: p.ID.String(), Slug: p.Slug, Name: p.Name, Color: p.Color,
		Organization: NewOrganizationRef(p.Organization),
		ViaGroups:    groupSlugs(standing.Groups), Roles: []AccountRoleResponse{},
	}
	for _, role := range standing.Roles {
		res.Roles = append(res.Roles, AccountRoleResponse{
			Role: string(role), TemporaryAccessEndTime: httpx.NewTimePtr(endsAt(standing, role)),
		})
	}
	return res
}

// NewPendingEmailResponse renders an address waiting to be confirmed.
func NewPendingEmailResponse(p auth.PendingEmail) PendingEmailResponse {
	return PendingEmailResponse{Email: p.Email, ExpiresAt: httpx.NewTime(p.ExpiresAt)}
}

// NewPendingEmailChangeResponse renders the address a change now waits on.
func NewPendingEmailChangeResponse(p auth.PendingEmail) PendingEmailChangeResponse {
	return PendingEmailChangeResponse{PendingEmail: NewPendingEmailResponse(p)}
}

// PatchAccountRequest is the body of PATCH /account; an absent field is left
// alone and an empty display name or locale clears it.
type PatchAccountRequest struct {
	FirstName   *string `json:"firstName"`
	LastName    *string `json:"lastName"`
	DisplayName *string `json:"displayName"`
	Locale      *string `json:"locale"`
}

// endsAt is when a role somebody holds runs out, nil when it does not. A role
// held twice — their own and a group's — runs until the last of them ends, and
// one that does not expire ends never.
func endsAt(standing authz.Standing, role authz.RoleSlug) *time.Time {
	var latest *time.Time
	for _, g := range standing.RoleGrants {
		if g.Slug != role {
			continue
		}
		if g.EndsAt == nil {
			return nil
		}
		if latest == nil || g.EndsAt.After(*latest) {
			latest = g.EndsAt
		}
	}
	return latest
}

// PendingEmailChangeResponse is returned by POST /account/email: the address
// now waiting to be confirmed. Until it is, nothing has changed.
type PendingEmailChangeResponse struct {
	PendingEmail PendingEmailResponse `json:"pendingEmail"`
}

// EmailChangeRequest is the body of POST /account/email.
type EmailChangeRequest struct {
	NewEmail        string `json:"newEmail"`
	CurrentPassword string `json:"currentPassword"`
}

// ConfirmEmailChangeRequest is the body of POST /account/email:confirm: the
// token from the link, which is the whole credential.
type ConfirmEmailChangeRequest struct {
	Token string `json:"token"`
}

// AccountSessionResponse is one row of GET /account/sessions. It carries the
// token row's id and what the login looked like, and nothing derived from the
// token: the server holds only its SHA-256, and that never leaves either.
type AccountSessionResponse struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Label describes a CLI session; empty for a browser one.
	Label       string `json:"label"`
	UserAgent   string `json:"userAgent"`
	CreatedFrom string `json:"createdFrom"`
	// AuthMethods is how this session signed in: "pwd", and whatever second
	// step went with it.
	AuthMethods []string `json:"authMethods"`
	// Current marks the session this request came in on.
	Current    bool        `json:"current"`
	CreatedAt  httpx.Time  `json:"createdAt"`
	LastUsedAt *httpx.Time `json:"lastUsedAt"`
	ExpiresAt  httpx.Time  `json:"expiresAt"`
}

// SessionListResponse is returned by GET /account/sessions.
type SessionListResponse struct {
	Sessions []AccountSessionResponse `json:"sessions"`
}

// RevokedSessionsResponse is returned by POST /account/sessions:revoke-others.
type RevokedSessionsResponse struct {
	Revoked int64 `json:"revoked"`
}

// NewAccountSessionResponse renders one live session.
func NewAccountSessionResponse(s auth.SessionInfo) AccountSessionResponse {
	return AccountSessionResponse{
		ID: s.ID.String(), Kind: string(s.Kind), Label: s.Label,
		UserAgent: s.UserAgent, CreatedFrom: s.CreatedFrom,
		AuthMethods: s.AuthMethods.Strings(),
		Current:     s.Current,
		CreatedAt:   httpx.NewTime(s.CreatedAt), LastUsedAt: httpx.NewTimePtr(s.LastUsedAt),
		ExpiresAt: httpx.NewTime(s.ExpiresAt),
	}
}

// NewSessionListResponse renders every live session of the caller.
func NewSessionListResponse(list []auth.SessionInfo) SessionListResponse {
	res := SessionListResponse{Sessions: make([]AccountSessionResponse, 0, len(list))}
	for _, info := range list {
		res.Sessions = append(res.Sessions, NewAccountSessionResponse(info))
	}
	return res
}

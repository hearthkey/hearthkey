package api

import (
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// AdminUserResponse is a person as the administrative routes return them:
// the whole record, which only an instance administrator sees. Everyone else
// sees UserRef.
type AdminUserResponse struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	FirstName   string `json:"firstName"`
	LastName    string `json:"lastName"`
	DisplayName string `json:"displayName"`
	// Name is what to show, by the one rule model.User.Name holds.
	Name string `json:"name"`
	// PhotoURL is the versioned address of their photo, null when they have
	// none and a client draws initials instead.
	PhotoURL *string `json:"photoUrl"`
	Status   string  `json:"status"`
	// InstanceRole is the role their instance membership carries, null for a
	// person an organization owns, who holds nothing on the instance.
	InstanceRole *string `json:"instanceRole"`
	// Organization names the organization that owns them, null for an
	// instance-level person.
	Organization *OrganizationRef `json:"organization"`
	// CanCreateProjects is the resolved answer, so no client evaluates the
	// rule: today that is exactly the administrators.
	CanCreateProjects bool `json:"canCreateProjects"`
	// CanCreateIdentities is the same answer for making machine identities.
	CanCreateIdentities bool `json:"canCreateIdentities"`
	// MFA is what they have set up for two-step verification: whether there
	// is an authenticator and how many passkeys, never anything about either.
	MFA MFASummaryResponse `json:"mfa"`
	// Groups are the groups they are in, in slug order.
	Groups          []GroupRef  `json:"groups"`
	InviteExpiresAt *httpx.Time `json:"inviteExpiresAt"`
	LastLoginAt     *httpx.Time `json:"lastLoginAt"`
	CreatedAt       httpx.Time  `json:"createdAt"`
	UpdatedAt       httpx.Time  `json:"updatedAt"`
}

// MFASummaryResponse is what a user has set up for two-step verification.
type MFASummaryResponse struct {
	TOTP     bool `json:"totp"`
	Passkeys int  `json:"passkeys"`
}

// UserListResponse is returned by GET /users.
type UserListResponse struct {
	Users []AdminUserResponse `json:"users"`
	httpx.PageInfo
}

// DirectoryListResponse is returned by GET /directory/users.
type DirectoryListResponse struct {
	Users []UserRef `json:"users"`
}

// InviteResponse is returned by POST /users: the person, and the link to
// give them. The link is returned whether or not a message went out, because
// on an install with no relay it is the only path.
type InviteResponse struct {
	User          AdminUserResponse `json:"user"`
	Link          string            `json:"link"`
	LinkExpiresAt httpx.Time        `json:"linkExpiresAt"`
	MailSent      bool              `json:"mailSent"`
}

// LinkResponse is returned by the two routes that reissue a link.
type LinkResponse struct {
	Link          string     `json:"link"`
	LinkExpiresAt httpx.Time `json:"linkExpiresAt"`
	MailSent      bool       `json:"mailSent"`
}

// NewAdminUserResponse renders a person's whole record.
func NewAdminUserResponse(d auth.UserDetails) AdminUserResponse {
	return AdminUserResponse{
		ID: d.ID.String(), Email: d.Email,
		FirstName: d.FirstName, LastName: d.LastName, DisplayName: d.DisplayName,
		Name:                d.Name(),
		PhotoURL:            photoURL(d.ID, d.PhotoVersion),
		Status:              string(d.Status),
		InstanceRole:        roleOrNull(d.InstanceRole),
		Organization:        NewOrganizationRef(d.Organization),
		CanCreateProjects:   d.CanCreateProjects,
		CanCreateIdentities: d.CanCreateIdentities,
		MFA:                 MFASummaryResponse{TOTP: d.TOTP, Passkeys: d.Passkeys},
		Groups:              NewGroupRefs(d.Groups),
		InviteExpiresAt:     httpx.NewTimePtr(d.InviteExpiresAt),
		LastLoginAt:         httpx.NewTimePtr(d.LastLoginAt),
		CreatedAt:           httpx.NewTime(d.CreatedAt), UpdatedAt: httpx.NewTime(d.UpdatedAt),
	}
}

// roleOrNull is a role slug, or null for none.
func roleOrNull(role string) *string {
	if role == "" {
		return nil
	}
	return &role
}

// OrganizationUserResponse is one of an organization's people: a person it
// owns, or an external member. The instance role is always null here, the
// groups are the organization's own, and what they may create is answered in
// the organization.
type OrganizationUserResponse struct {
	AdminUserResponse
	// External is an instance-level person who holds a membership in the
	// organization or one of its projects. Their account is not the
	// organization's to change.
	External bool `json:"external"`
}

// OrganizationUserListResponse is returned by GET /organizations/{org}/users.
type OrganizationUserListResponse struct {
	Users []OrganizationUserResponse `json:"users"`
	httpx.PageInfo
}

// OrganizationInviteResponse is returned by POST /organizations/{org}/users:
// InviteResponse with the person as an organization's.
type OrganizationInviteResponse struct {
	User          OrganizationUserResponse `json:"user"`
	Link          string                   `json:"link"`
	LinkExpiresAt httpx.Time               `json:"linkExpiresAt"`
	MailSent      bool                     `json:"mailSent"`
}

// NewOrganizationUserResponse renders one of an organization's people. full
// says the caller may see what only the organization's administrators and the
// instance's do — when they last signed in, when their invitation runs out,
// their groups and what they may create; anybody else who may read the
// organization's people sees their name, address, status, second factors and
// whether they are external.
func NewOrganizationUserResponse(d auth.OrganizationUserDetails, full bool) OrganizationUserResponse {
	res := OrganizationUserResponse{AdminUserResponse: NewAdminUserResponse(d.UserDetails), External: d.External}
	res.InstanceRole = nil
	if !full {
		res.LastLoginAt, res.InviteExpiresAt = nil, nil
		res.Groups = []GroupRef{}
		res.CanCreateProjects, res.CanCreateIdentities = false, false
	}
	return res
}

// NewOrganizationUserListResponse renders one page of an organization's
// people.
func NewOrganizationUserListResponse(list httpx.Listing[auth.OrganizationUserDetails], full bool) OrganizationUserListResponse {
	res := OrganizationUserListResponse{Users: make([]OrganizationUserResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, d := range list.Rows {
		res.Users = append(res.Users, NewOrganizationUserResponse(d, full))
	}
	return res
}

// NewOrganizationInviteResponse renders a person an organization invited and
// the link to give them.
func NewOrganizationInviteResponse(user auth.OrganizationUserDetails, link auth.Link) OrganizationInviteResponse {
	return OrganizationInviteResponse{
		User: NewOrganizationUserResponse(user, true), Link: link.URL,
		LinkExpiresAt: httpx.NewTime(link.ExpiresAt), MailSent: link.MailSent,
	}
}

// InviteOrganizationUserRequest is the body of POST
// /organizations/{org}/users. InstanceRole is read only to refuse it: a person
// an organization owns holds nothing on the instance.
type InviteOrganizationUserRequest struct {
	Email        string                     `json:"email"`
	OrgRole      string                     `json:"orgRole"`
	InstanceRole *string                    `json:"instanceRole"`
	Groups       []string                   `json:"groups"`
	Projects     []ProjectAssignmentRequest `json:"projects"`
	SendMail     *bool                      `json:"sendMail"`
}

// TransferRequest is the body of the three :transfer routes: the
// organization the principal moves into, or null for out to the instance.
type TransferRequest struct {
	OrganizationID Nullable[string] `json:"organizationId,omitzero"`
}

// NewLinkResponse renders a reissued link and whether it went out by mail.
func NewLinkResponse(l auth.Link) LinkResponse {
	return LinkResponse{Link: l.URL, LinkExpiresAt: httpx.NewTime(l.ExpiresAt), MailSent: l.MailSent}
}

// InviteUserRequest is the body of POST /users.
type InviteUserRequest struct {
	Email        string `json:"email"`
	InstanceRole string `json:"instanceRole"`
	// Groups are the groups to put them in at once, by id; projects are
	// memberships, each naming a project and the roles to give in it.
	Groups   []string                   `json:"groups"`
	Projects []ProjectAssignmentRequest `json:"projects"`
	SendMail *bool                      `json:"sendMail"`
}

// ProjectAssignmentRequest is one project an invitation adds the person to,
// by id or slug, with the role slugs to give them there.
type ProjectAssignmentRequest struct {
	Project string   `json:"project"`
	Roles   []string `json:"roles"`
}

// SendMailRequest is the optional body of the two routes that reissue a
// link; an absent sendMail means send.
type SendMailRequest struct {
	SendMail *bool `json:"sendMail"`
}

// PatchUserRequest is the body of PATCH /users/{id}; an absent field is left
// alone.
type PatchUserRequest struct {
	InstanceRole *string `json:"instanceRole"`
	Status       *string `json:"status"`
	FirstName    *string `json:"firstName"`
	LastName     *string `json:"lastName"`
	Email        *string `json:"email"`
}

// NewUserListResponse renders one page of people.
func NewUserListResponse(list httpx.Listing[auth.UserDetails]) UserListResponse {
	res := UserListResponse{Users: make([]AdminUserResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, d := range list.Rows {
		res.Users = append(res.Users, NewAdminUserResponse(d))
	}
	return res
}

// NewDirectoryListResponse renders the people a directory search found, each
// as the ref everybody may see.
func NewDirectoryListResponse(list []auth.UserDetails) DirectoryListResponse {
	res := DirectoryListResponse{Users: make([]UserRef, 0, len(list))}
	for _, d := range list {
		res.Users = append(res.Users, NewUserRef(d.User))
	}
	return res
}

// NewInviteResponse renders an invited person and the link to give them.
func NewInviteResponse(user auth.UserDetails, link auth.Link) InviteResponse {
	return InviteResponse{
		User: NewAdminUserResponse(user), Link: link.URL,
		LinkExpiresAt: httpx.NewTime(link.ExpiresAt), MailSent: link.MailSent,
	}
}

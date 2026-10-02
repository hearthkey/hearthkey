package api

import (
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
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
	PhotoURL     *string `json:"photoUrl"`
	Status       string  `json:"status"`
	InstanceRole string  `json:"instanceRole"`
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
		InstanceRole:        d.InstanceRole,
		CanCreateProjects:   d.CanCreateProjects,
		CanCreateIdentities: d.CanCreateIdentities,
		MFA:                 MFASummaryResponse{TOTP: d.TOTP, Passkeys: d.Passkeys},
		Groups:              NewGroupRefs(d.Groups),
		InviteExpiresAt:     httpx.NewTimePtr(d.InviteExpiresAt),
		LastLoginAt:         httpx.NewTimePtr(d.LastLoginAt),
		CreatedAt:           httpx.NewTime(d.CreatedAt), UpdatedAt: httpx.NewTime(d.UpdatedAt),
	}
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

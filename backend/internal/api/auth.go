package api

import (
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// UserResponse is a user as the API returns it.
type UserResponse struct {
	ID          string     `json:"id"`
	Email       string     `json:"email"`
	FirstName   string     `json:"firstName"`
	LastName    string     `json:"lastName"`
	DisplayName string     `json:"displayName"`
	PhotoURL    *string    `json:"photoUrl"`
	CreatedAt   httpx.Time `json:"createdAt"`
	UpdatedAt   httpx.Time `json:"updatedAt"`
}

// NewUserResponse renders a user.
func NewUserResponse(u model.User) UserResponse {
	return UserResponse{
		ID:          u.ID.String(),
		Email:       u.Email,
		FirstName:   u.FirstName,
		LastName:    u.LastName,
		DisplayName: u.DisplayName,
		PhotoURL:    photoURL(u.ID, u.PhotoVersion),
		CreatedAt:   httpx.NewTime(u.CreatedAt),
		UpdatedAt:   httpx.NewTime(u.UpdatedAt),
	}
}

// SessionResponse is returned by setup and login. Token is absent when the
// session was issued as a cookie instead.
type SessionResponse struct {
	Token     string       `json:"token,omitempty"`
	ExpiresAt httpx.Time   `json:"expiresAt"`
	User      UserResponse `json:"user"`
}

// NewSessionResponse renders a new session with the user it belongs to.
func NewSessionResponse(u model.User, sess auth.Session) SessionResponse {
	return SessionResponse{Token: sess.Token, ExpiresAt: httpx.NewTime(sess.ExpiresAt), User: NewUserResponse(u)}
}

// MeResponse is returned by GET /auth/me.
type MeResponse struct {
	Type model.PrincipalType `json:"type"`
	ID   string              `json:"id"`
	Name string              `json:"name"`
	// Email and the names are set for users.
	Email       string `json:"email,omitempty"`
	FirstName   string `json:"firstName,omitempty"`
	LastName    string `json:"lastName,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	// InstanceRole is the role a user holds on the instance, null for one an
	// organization owns, who holds none; absent for an identity.
	InstanceRole OptionalNullable[string] `json:"instanceRole,omitzero"`
	// Locale is the language a user chose, null when they chose none.
	Locale *string `json:"locale"`
	// PhotoURL is a user's photo, null when they have none and for an
	// identity, which has no profile.
	PhotoURL *string `json:"photoUrl"`
	// ClientID is set for identities.
	ClientID string `json:"clientId,omitempty"`
	// CanCreateProjects is the resolved answer to whether this caller may
	// create a project, so a client offers the control rather than working the
	// rule out. Always false for an identity.
	CanCreateProjects bool `json:"canCreateProjects"`
	// CanCreateIdentities is the same answer for making machine identities,
	// which a client asks before offering the control. Always false for an
	// identity.
	CanCreateIdentities bool `json:"canCreateIdentities"`
	// CanCreateOrganizations is the instance's organization: create, while
	// the licence lets organizations grow. Always false for an identity.
	CanCreateOrganizations bool `json:"canCreateOrganizations"`
	// Organization names the organization that owns the caller, null for an
	// instance-level user or identity.
	Organization *OrganizationRef `json:"organization"`
	// Organizations is every organization the caller holds a membership of,
	// directly or through a group, with where they stand there.
	Organizations []OrganizationStandingResponse `json:"organizations"`
	// AuthMethods is what this session proved when it was made: "pwd", and
	// whatever second step went with it. Always present.
	AuthMethods    []string   `json:"authMethods"`
	TokenExpiresAt httpx.Time `json:"tokenExpiresAt"`
}

// SetupRequest is the body of POST /setup, which creates the first
// administrator.
type SetupRequest struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	// SetupToken is what a server started with HEARTHKEY_REQUIRE_SETUP_TOKEN
	// asks for; it is ignored by one that does not.
	SetupToken string `json:"setupToken"`
	// Cookie asks for the session as an http-only cookie instead of a token.
	Cookie bool `json:"cookie"`
}

// LoginRequest is the body of POST /auth/login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	// Cookie asks for the session as an http-only cookie instead of a token.
	Cookie bool `json:"cookie"`
}

// LogoutRequest is the optional body of POST /auth/logout.
type LogoutRequest struct {
	// Everywhere revokes every session of the caller, not only this one.
	Everywhere bool `json:"everywhere"`
}

// ChangePasswordRequest is the body of PUT /auth/password.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// InvitationResponse is what an invitation link tells whoever opens it. It
// carries nothing else about the account, and every link that will not
// resolve answers invitation_invalid instead, whatever the reason.
type InvitationResponse struct {
	Email         string     `json:"email"`
	InvitedByName string     `json:"invitedByName"`
	ExpiresAt     httpx.Time `json:"expiresAt"`
	// Organization is the organization the account will belong to, null for
	// an instance-level one.
	Organization *OrganizationRef `json:"organization"`
}

// AcceptInvitationRequest is the body of POST /invitations/{token}:accept.
type AcceptInvitationRequest struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Password  string `json:"password"`
	// Cookie asks for the session as an http-only cookie instead of a token.
	Cookie bool `json:"cookie"`
}

// ForgotPasswordRequest is the body of POST /auth/password/forgot.
type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

// ResetPasswordRequest is the body of POST /auth/password/reset: the token
// from the link and the password to set.
type ResetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"newPassword"`
}

// MeCapabilities is what the caller may do, resolved by internal/authz before
// the response is built.
type MeCapabilities struct {
	CanCreateProjects      bool
	CanCreateIdentities    bool
	CanCreateOrganizations bool
}

// MeOrganizations is where the caller stands with organizations: the one that
// owns them, nil for an instance-level caller, and every one they hold a
// membership of.
type MeOrganizations struct {
	Owner     *model.OrganizationRef
	Standings []auth.OrganizationStanding
}

// NewMeResponse describes the calling principal. can is the resolved answers
// for them, role the instance role a user holds (empty for none, which an
// identity always is) and orgs where they stand with organizations.
func NewMeResponse(c auth.Caller, can MeCapabilities, role authz.InstanceRole, orgs MeOrganizations) MeResponse {
	res := MeResponse{
		Type:                   c.Principal.Type,
		ID:                     c.Principal.ID.String(),
		Name:                   c.Name(),
		CanCreateProjects:      can.CanCreateProjects,
		CanCreateIdentities:    can.CanCreateIdentities,
		CanCreateOrganizations: can.CanCreateOrganizations,
		Organization:           NewOrganizationRef(orgs.Owner),
		Organizations:          NewOrganizationStandingResponses(orgs.Standings),
		AuthMethods:            c.Token.AuthMethods.Strings(),
		TokenExpiresAt:         httpx.NewTime(c.Token.ExpiresAt),
	}
	switch {
	case c.User != nil:
		res.Email, res.FirstName, res.LastName, res.DisplayName = c.User.Email, c.User.FirstName, c.User.LastName, c.User.DisplayName
		res.Locale = c.User.Locale
		res.PhotoURL = photoURL(c.User.ID, c.User.PhotoVersion)
		res.InstanceRole = OptionalNullable[string]{Present: true, Value: roleOrNull(string(role))}
	case c.Identity != nil:
		res.ClientID = c.Identity.ClientID.String()
	}
	return res
}

// ForgotPasswordResponse is the empty object POST /auth/password/forgot
// always answers, whatever the address was.
type ForgotPasswordResponse struct{}

// NewInvitationResponse renders what an invitation link tells whoever opens
// it.
func NewInvitationResponse(inv auth.Invitation) InvitationResponse {
	return InvitationResponse{
		Email: inv.Email, InvitedByName: inv.InvitedByName, ExpiresAt: httpx.NewTime(inv.ExpiresAt),
		Organization: NewOrganizationRef(inv.Organization),
	}
}

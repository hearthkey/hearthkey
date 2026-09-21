package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// AdminUserResponse is a person as the administrative routes return them:
// the whole record, which only an instance administrator sees. Everyone else
// sees PersonRefResponse.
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
	// MFA is what they have set up for two-step verification: whether there
	// is an authenticator and how many passkeys, never anything about either.
	MFA MFASummaryResponse `json:"mfa"`
	// Groups are the groups they are in, in slug order.
	Groups          []GroupRefResponse `json:"groups"`
	InviteExpiresAt *httpx.Time        `json:"inviteExpiresAt"`
	LastLoginAt     *httpx.Time        `json:"lastLoginAt"`
	CreatedAt       httpx.Time         `json:"createdAt"`
	UpdatedAt       httpx.Time         `json:"updatedAt"`
}

// MFASummaryResponse is what a user has set up for two-step verification.
type MFASummaryResponse struct {
	TOTP     bool `json:"totp"`
	Passkeys int  `json:"passkeys"`
}

// GroupRefResponse names a group a user belongs to.
type GroupRefResponse struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// groupRefs names a person's groups, in the order the store read them.
func groupRefs(groups []model.Group) []GroupRefResponse {
	out := make([]GroupRefResponse, 0, len(groups))
	for _, g := range groups {
		out = append(out, newGroupRefResponse(g))
	}
	return out
}

// DirectoryUserResponse is how someone appears to a caller who is not an
// administrator but needs to find them: a name, and the address they were
// looked up by. Nothing about their access.
type DirectoryUserResponse struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	PhotoURL *string `json:"photoUrl"`
	Status   string  `json:"status"`
	Email    string  `json:"email"`
}

// UserListResponse is returned by GET /users.
type UserListResponse struct {
	Users      []AdminUserResponse `json:"users"`
	NextCursor *string             `json:"nextCursor"`
}

// DirectoryListResponse is returned by GET /directory/users.
type DirectoryListResponse struct {
	Users []DirectoryUserResponse `json:"users"`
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

func newAdminUserResponse(d auth.UserDetails) AdminUserResponse {
	return AdminUserResponse{
		ID: d.ID.String(), Email: d.Email,
		FirstName: d.FirstName, LastName: d.LastName, DisplayName: d.DisplayName,
		Name:              d.Name(),
		PhotoURL:          photoURL(d.ID, d.PhotoVersion),
		Status:            string(d.Status),
		InstanceRole:      string(d.InstanceRole),
		CanCreateProjects: d.CanCreateProjects,
		MFA:               MFASummaryResponse{TOTP: d.TOTP, Passkeys: d.Passkeys},
		Groups:            groupRefs(d.Groups),
		InviteExpiresAt:   httpx.NewTimePtr(d.InviteExpiresAt),
		LastLoginAt:       httpx.NewTimePtr(d.LastLoginAt),
		CreatedAt:         httpx.NewTime(d.CreatedAt), UpdatedAt: httpx.NewTime(d.UpdatedAt),
	}
}

func newDirectoryUserResponse(d auth.UserDetails) DirectoryUserResponse {
	return DirectoryUserResponse{
		ID: d.ID.String(), Name: d.Name(), PhotoURL: photoURL(d.ID, d.PhotoVersion),
		Status: string(d.Status), Email: d.Email,
	}
}

func newLinkResponse(l auth.Link) LinkResponse {
	return LinkResponse{Link: l.URL, LinkExpiresAt: httpx.NewTime(l.ExpiresAt), MailSent: l.MailSent}
}

type inviteUserRequest struct {
	Email        string `json:"email"`
	InstanceRole string `json:"instanceRole"`
	// Groups are the groups to put them in at once, by id; projects are
	// memberships, each naming a project and the roles to give in it.
	Groups   []string                `json:"groups"`
	Projects []projectAssignmentBody `json:"projects"`
	SendMail *bool                   `json:"sendMail"`
}

type projectAssignmentBody struct {
	Project string   `json:"project"`
	Roles   []string `json:"roles"`
}

type sendMailRequest struct {
	SendMail *bool `json:"sendMail"`
}

type patchUserRequest struct {
	InstanceRole *string `json:"instanceRole"`
	Status       *string `json:"status"`
	FirstName    *string `json:"firstName"`
	LastName     *string `json:"lastName"`
	Email        *string `json:"email"`
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	q := r.URL.Query()
	filter := store.UserFilter{
		Status: model.UserStatus(q.Get("status")),
		Role:   q.Get("role"),
		Search: q.Get("search"),
	}
	list, next, err := s.users.List(r.Context(), filter, page)
	if err != nil {
		// A filter naming a state or a role that does not exist is a bad
		// request, not the conflict the same code means elsewhere.
		if errors.Is(err, auth.ErrUserStatusInvalid) || errors.Is(err, authz.ErrRoleNotFound) {
			httpx.Fail(w, http.StatusBadRequest, err)
			return
		}
		s.internalError(w, r, err)
		return
	}
	res := UserListResponse{Users: make([]AdminUserResponse, 0, len(list)), NextCursor: httpx.Cursor(next)}
	for _, d := range list {
		res.Users = append(res.Users, newAdminUserResponse(d))
	}
	httpx.JSON(w, http.StatusOK, res)
}

// inviteUser creates an invited person and, where the request asks for them,
// their first memberships. Every project is resolved, the inviter's own
// grant-privileges there checked and every role validated by the projects
// service itself before the account is made, so a refusal leaves nothing
// behind: no row, no link, no message and nothing counted. A project the
// inviter is not a member of is project_not_found, as it is everywhere else.
func (s *Server) inviteUser(w http.ResponseWriter, r *http.Request) {
	var req inviteUserRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	in := auth.InviteInput{
		Email: req.Email, InstanceRole: req.InstanceRole, Groups: req.Groups, SendMail: req.SendMail,
	}
	c, _ := auth.CallerFrom(r.Context())
	assignments, ok := s.invitedProjects(w, r, c, req.Projects)
	if !ok {
		return
	}
	user, link, err := s.users.Invite(r.Context(), c, in)
	if err == nil {
		s.recordInvitation(linkIssued)
	}
	if s.userError(w, r, err) {
		return
	}
	for _, a := range assignments {
		if _, err := s.projects.AddMembership(r.Context(), c, a.project, projects.MembershipInput{
			SubjectType: string(model.PrincipalUser), SubjectID: user.ID.String(), Roles: a.roles,
		}); err != nil {
			s.membershipError(w, r, err)
			return
		}
	}
	httpx.JSON(w, http.StatusCreated, InviteResponse{
		User: newAdminUserResponse(user), Link: link.URL,
		LinkExpiresAt: httpx.NewTime(link.ExpiresAt), MailSent: link.MailSent,
	})
}

// invitedProject is one membership an invitation asks for, resolved and
// checked before anything is written.
type invitedProject struct {
	project uuid.UUID
	roles   []projects.RoleInput
}

// invitedProjects resolves the projects an invitation names and refuses the
// ones the inviter may not grant access to. Being an instance administrator is
// not enough: administering the instance is not membership of a project, so
// the inviter has to hold grant-privileges there like anybody else. The roles
// are put to projects.Service.ValidateRoles, the same code AddMembership
// decides with, so that nothing it would refuse is discovered after the
// account exists; the same project twice is the one refusal left that is about
// the membership rather than the roles.
func (s *Server) invitedProjects(w http.ResponseWriter, r *http.Request, c auth.Caller, asked []projectAssignmentBody) ([]invitedProject, bool) {
	out := make([]invitedProject, 0, len(asked))
	seen := make(map[uuid.UUID]bool, len(asked))
	for _, a := range asked {
		project, err := s.projects.Project(r.Context(), a.Project)
		if s.projectError(w, r, err) {
			return nil, false
		}
		rules, err := s.projects.Rules(r.Context(), project.ID, c.Principal)
		if err != nil {
			s.internalError(w, r, err)
			return nil, false
		}
		if !rules.Member {
			httpx.Fail(w, http.StatusNotFound, projects.ErrProjectNotFound)
			return nil, false
		}
		for _, action := range []authz.Action{authz.ActionCreate, authz.ActionGrantPrivileges} {
			if !rules.Allowed(authz.SubjectMember, action, nil) {
				s.denied(w, r, permission{project: project, caller: c, rules: rules}, authz.SubjectMember, action)
				return nil, false
			}
		}
		if len(a.Roles) == 0 {
			httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
			return nil, false
		}
		if seen[project.ID] {
			httpx.Fail(w, http.StatusConflict, projects.ErrMembershipExists)
			return nil, false
		}
		seen[project.ID] = true
		roles := make([]projects.RoleInput, 0, len(a.Roles))
		for _, role := range a.Roles {
			roles = append(roles, projects.RoleInput{Role: role})
		}
		if err := s.projects.ValidateRoles(r.Context(), project.ID, roles); err != nil {
			s.membershipError(w, r, err)
			return nil, false
		}
		out = append(out, invitedProject{project: project.ID, roles: roles})
	}
	return out, true
}

func (s *Server) getUser(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	user, err := s.users.Get(r.Context(), id)
	if s.userError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, newAdminUserResponse(user))
}

func (s *Server) patchUser(w http.ResponseWriter, r *http.Request) {
	var req patchUserRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if req.InstanceRole == nil && req.Status == nil && req.FirstName == nil && req.LastName == nil && req.Email == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	user, err := s.users.Patch(r.Context(), c, id, auth.PatchInput{
		InstanceRole: req.InstanceRole, Status: req.Status,
		FirstName: req.FirstName, LastName: req.LastName, Email: req.Email,
	})
	if s.userError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, newAdminUserResponse(user))
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	err := s.users.Delete(r.Context(), c, id, r.URL.Query().Get("confirm"))
	if s.userError(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) resendInvite(w http.ResponseWriter, r *http.Request) {
	req, ok := s.sendMailBody(w, r)
	if !ok {
		return
	}
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	link, err := s.users.ResendInvite(r.Context(), c, id, req.SendMail)
	if err == nil {
		s.recordInvitation(linkResent)
	}
	if s.userError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, newLinkResponse(link))
}

func (s *Server) resetUserPassword(w http.ResponseWriter, r *http.Request) {
	req, ok := s.sendMailBody(w, r)
	if !ok {
		return
	}
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	link, err := s.users.IssueResetLink(r.Context(), c, id, req.SendMail)
	if err == nil {
		s.recordResetLink(linkIssued)
	}
	if s.userError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, newLinkResponse(link))
}

// directoryUsers answers "who is this person" for somebody who has to find a
// colleague to give access to. It is not an administrator's route, but it is
// not everyone's either: the caller must be able to add a member somewhere, or
// administer the instance. Anyone else is told they may not, without a listing
// of who exists.
func (s *Server) directoryUsers(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	admin, err := s.isInstanceAdmin(r, c)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !admin {
		allowed, err := s.projects.HoldsAnywhere(r.Context(), c.Principal, authz.SubjectMember, authz.ActionCreate)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if !allowed {
			s.log.Warn("permission denied", "actor_type", c.Principal.Type, "actor_id", c.Principal.ID,
				"subject", authz.SubjectMember, "action", authz.ActionCreate)
			httpx.Fail(w, http.StatusForbidden, authz.Denied(authz.SubjectMember, authz.ActionCreate))
			return
		}
	}
	list, err := s.users.Directory(r.Context(), r.URL.Query().Get("query"))
	if s.userError(w, r, err) {
		return
	}
	res := DirectoryListResponse{Users: make([]DirectoryUserResponse, 0, len(list))}
	for _, d := range list {
		res.Users = append(res.Users, newDirectoryUserResponse(d))
	}
	httpx.JSON(w, http.StatusOK, res)
}

// sendMailBody reads the optional {"sendMail": false} body the two reissue
// routes take; no body at all means send.
func (s *Server) sendMailBody(w http.ResponseWriter, r *http.Request) (sendMailRequest, bool) {
	var req sendMailRequest
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &req); err != nil {
			httpx.Fail(w, http.StatusBadRequest, err)
			return req, false
		}
	}
	return req, true
}

// userID reads the {id} path parameter. Anything that is not a UUID is the
// same answer as a user who does not exist.
func (s *Server) userID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, auth.ErrUserNotFound)
		return uuid.Nil, false
	}
	return id, true
}

// userError writes the response for a lifecycle error and reports whether it
// did. A nil error writes nothing.
func (s *Server) userError(w http.ResponseWriter, r *http.Request, err error) bool {
	var limited *auth.RateLimitedError
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrUserNotFound), errors.Is(err, authz.ErrRoleNotFound),
		errors.Is(err, auth.ErrSessionNotFound), errors.Is(err, auth.ErrGroupNotFound),
		errors.Is(err, auth.ErrGroupMemberNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, auth.ErrEmailTaken), errors.Is(err, auth.ErrLastAdmin),
		errors.Is(err, auth.ErrCannotModifySelf), errors.Is(err, auth.ErrUserStatusInvalid),
		errors.Is(err, auth.ErrMailNotConfigured), errors.Is(err, auth.ErrGroupSlugTaken),
		errors.Is(err, auth.ErrGroupMemberExists), errors.Is(err, auth.ErrGroupReadOnly):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, auth.ErrForbidden):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.As(err, &limited):
		rateLimited(w, retryAfterSeconds(limited.RetryAfter))
	case errors.Is(err, auth.ErrFieldNotSupported), errors.Is(err, auth.ErrInvitationInvalid),
		errors.Is(err, auth.ErrResetTokenInvalid), errors.Is(err, auth.ErrEmailChangeInvalid),
		errors.Is(err, auth.ErrInvalidEmail),
		errors.Is(err, auth.ErrWeakPassword), errors.Is(err, model.ErrConfirmationMismatch),
		errors.Is(err, model.ErrLocaleInvalid), isNameError(err):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		s.internalError(w, r, err)
	}
	return true
}

// requireInstanceAdmin refuses anyone who is not an instance administrator.
// It is the instance permission check for everything an administrator alone
// may do; the one permission that can be granted person by person, creating a
// project, has its own guard. Identities never hold one, so they are refused
// as they are on any user-session route.
//
// The subject is what the refusal names: member on the people routes and
// groups on the group ones, because a caller is told which permission they
// were short of, not merely that they are not an administrator.
func (s *Server) requireInstanceAdmin(subject authz.Subject, action authz.Action) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, ok := auth.CallerFrom(r.Context())
			if !ok || c.User == nil {
				httpx.Fail(w, http.StatusForbidden, auth.ErrForbidden)
				return
			}
			role, err := s.users.InstanceRole(r.Context(), c.User.ID)
			if err != nil {
				s.internalError(w, r, err)
				return
			}
			if role != authz.InstanceAdmin {
				s.log.Warn("instance permission denied", "user", c.User.ID, "subject", subject, "action", action)
				httpx.Fail(w, http.StatusForbidden, authz.Denied(subject, action))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

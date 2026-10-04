package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/license"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/organizations"
	"github.com/hearthkey/hearthkey/backend/internal/projects"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	q := r.URL.Query()
	owner, ok := s.ownerFilter(w, r)
	if !ok {
		return
	}
	filter := store.UserFilter{
		Status: model.UserStatus(q.Get("status")),
		Role:   q.Get("role"),
		Search: q.Get("search"),
		Owner:  owner,
	}
	list, err := s.users.List(r.Context(), filter, page)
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
	httpx.JSON(w, http.StatusOK, api.NewUserListResponse(list))
}

// inviteUser creates an invited person and, where the request asks for them,
// their first memberships. Every project is resolved, the inviter's own
// grant-privileges there checked and every role validated by the projects
// service itself before the account is made, so a refusal leaves nothing
// behind: no row, no link, no message and nothing counted. A project the
// inviter is not a member of is project_not_found, as it is everywhere else.
func (s *Server) inviteUser(w http.ResponseWriter, r *http.Request) {
	var req api.InviteUserRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	in := auth.InviteInput{
		Email: req.Email, InstanceRole: req.InstanceRole, Groups: req.Groups, SendMail: req.SendMail,
	}
	user, link, ok := s.InviteUser(w, r, in, req.Projects)
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewInviteResponse(user, link))
}

// InviteUser is the whole of an invitation — the projects it names checked,
// the person made, the link issued and the memberships given — for the
// instance's route and an organization's alike, writing the refusal itself
// when there is one. An organization's names it in in.Organization, and the
// projects are then held to the organization by the same check every
// membership is.
func (s *Server) InviteUser(w http.ResponseWriter, r *http.Request, in auth.InviteInput, asked []api.ProjectAssignmentRequest) (auth.UserDetails, auth.Link, bool) {
	c, _ := auth.CallerFrom(r.Context())
	var owner *uuid.UUID
	if in.Organization != nil {
		owner = &in.Organization.ID
	}
	assignments, ok := s.invitedProjects(w, r, c, asked, owner)
	if !ok {
		return auth.UserDetails{}, auth.Link{}, false
	}
	user, link, err := s.users.Invite(r.Context(), c, in)
	if err == nil {
		s.recordInvitation(linkIssued)
	}
	if s.userError(w, r, err) {
		return auth.UserDetails{}, auth.Link{}, false
	}
	for _, a := range assignments {
		if _, err := s.projects.AddMembership(r.Context(), c, a.project, projects.MembershipInput{
			SubjectType: string(model.PrincipalUser), SubjectID: user.ID.String(), Roles: a.roles,
		}); err != nil {
			s.membershipError(w, r, err)
			return auth.UserDetails{}, auth.Link{}, false
		}
	}
	return user, link, true
}

// invitedProject is one membership an invitation asks for, resolved and
// checked before anything is written.
type invitedProject struct {
	project uuid.UUID
	roles   []projects.RoleAssignmentInput
}

// invitedProjects resolves the projects an invitation names and refuses the
// ones the inviter may not grant access to. Being an instance administrator is
// not enough: administering the instance is not membership of a project, so
// the inviter has to hold grant-privileges there like anybody else. The roles
// are put to projects.Service.ValidateRoles, the same code AddMembership
// decides with, so that nothing it would refuse is discovered after the
// account exists; the same project twice is the one refusal left that is about
// the membership rather than the roles. Each project is also asked whether a
// person owned by owner (nil for an instance-level one) may hold a membership
// there at all, which is confinement, and the licence question an external
// member raises.
func (s *Server) invitedProjects(w http.ResponseWriter, r *http.Request, c auth.Caller, asked []api.ProjectAssignmentRequest, owner *uuid.UUID) ([]invitedProject, bool) {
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
		roles := make([]projects.RoleAssignmentInput, 0, len(a.Roles))
		for _, role := range a.Roles {
			roles = append(roles, projects.RoleAssignmentInput{Role: role})
		}
		if err := s.projects.ValidateRoles(r.Context(), project.ID, roles); err != nil {
			s.membershipError(w, r, err)
			return nil, false
		}
		if err := s.projects.CheckPlacement(r.Context(), project.ID, owner); err != nil {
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
	httpx.JSON(w, http.StatusOK, api.NewAdminUserResponse(user))
}

func (s *Server) patchUser(w http.ResponseWriter, r *http.Request) {
	var req api.PatchUserRequest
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
	user, err := s.users.Patch(r.Context(), c, id, auth.UserPatch{
		InstanceRole: req.InstanceRole, Status: req.Status,
		FirstName: req.FirstName, LastName: req.LastName, Email: req.Email,
	})
	if s.userError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewAdminUserResponse(user))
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
	httpx.JSON(w, http.StatusOK, api.NewLinkResponse(link))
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
	httpx.JSON(w, http.StatusOK, api.NewLinkResponse(link))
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
	list, err := s.users.Directory(r.Context(), c, r.URL.Query().Get("query"), admin)
	if s.userError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewDirectoryListResponse(list))
}

// sendMailBody reads the optional {"sendMail": false} body the two reissue
// routes take; no body at all means send.
func (s *Server) sendMailBody(w http.ResponseWriter, r *http.Request) (api.SendMailRequest, bool) {
	var req api.SendMailRequest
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
	case errors.Is(err, auth.ErrForbidden), errors.Is(err, license.ErrRequired), errors.Is(err, authz.ErrPermissionDenied):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, organizations.ErrNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, model.ErrExternalMembersNotAllowed), errors.Is(err, model.ErrPrincipalHasOutsideAccess):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, model.ErrPrincipalOutOfScope):
		httpx.Fail(w, http.StatusBadRequest, err)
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

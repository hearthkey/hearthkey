package server

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// Host is what the open server lends the routes an Extension mounts: the
// answers only it can give — who administers the instance, what a page of
// projects looks like to the caller — so that routes served from outside the
// open packages say the same things the open routes do, in the same words.
type Host interface {
	// IsInstanceAdmin reports whether the caller administers the instance.
	IsInstanceAdmin(r *http.Request) (bool, error)
	// InstanceGrants answers where a user stands on the instance itself, for
	// the instance permissions in internal/authz.
	InstanceGrants() authz.InstanceGrants
	// WriteProjects answers one page of projects narrowed by filter, each as
	// GET /projects renders it for the caller: their roles there, whether
	// they are a member, and the two-step requirement that binds them.
	WriteProjects(w http.ResponseWriter, r *http.Request, filter store.ProjectFilter)
	// InternalError logs an unexpected failure and answers 500 without
	// saying why.
	InternalError(w http.ResponseWriter, r *http.Request, err error)
	// Users is the account lifecycle and the groups; Identities the machine
	// identities. An organization's people, groups and identities are read and
	// written through them, as the instance's are.
	Users() *auth.Users
	Identities() *auth.Service
	// InviteUser is the whole of an invitation, as POST /users does it,
	// writing the refusal itself and reporting whether it succeeded.
	InviteUser(w http.ResponseWriter, r *http.Request, in auth.InviteInput, projects []api.ProjectAssignmentRequest) (auth.UserDetails, auth.Link, bool)
	// UserError, GroupError and IdentityError write the open answer to a
	// failure of the people, group and identity services, reporting whether
	// they wrote one.
	UserError(w http.ResponseWriter, r *http.Request, err error) bool
	GroupError(w http.ResponseWriter, r *http.Request, err error) bool
	IdentityError(w http.ResponseWriter, r *http.Request, err error) bool
	// OpenHandlers is the open handlers an organization's routes call once
	// they have settled that the {id} is theirs.
	OpenHandlers() OpenHandlers
	// Projects is the projects service, which holds an organization's
	// memberships, privileges and custom roles beside a project's, because
	// they are the same rows.
	Projects() *projects.Service
	// MembershipError writes the open answer to a failure of a membership,
	// privilege or role write, which is the same at an organization as at a
	// project.
	MembershipError(w http.ResponseWriter, r *http.Request, err error)
}

var _ Host = (*Server)(nil)

// ErrNothingToChange answers a partial update that names no field, for the
// routes an Extension serves.
var ErrNothingToChange = errNothingToChange

// IsInstanceAdmin implements Host.
func (s *Server) IsInstanceAdmin(r *http.Request) (bool, error) {
	c, _ := auth.CallerFrom(r.Context())
	return s.isInstanceAdmin(r, c)
}

// InstanceGrants implements Host.
func (s *Server) InstanceGrants() authz.InstanceGrants { return s.users }

// InternalError implements Host.
func (s *Server) InternalError(w http.ResponseWriter, r *http.Request, err error) {
	s.internalError(w, r, err)
}

// WriteProjects implements Host.
func (s *Server) WriteProjects(w http.ResponseWriter, r *http.Request, filter store.ProjectFilter) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	filter.Search = r.URL.Query().Get("search")
	list, err := s.projects.List(r.Context(), filter, page)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	ids := make([]uuid.UUID, 0, len(list.Rows))
	for _, p := range list.Rows {
		ids = append(ids, p.ID)
	}
	roles, err := s.projects.RolesOf(r.Context(), c.Principal, ids)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	doors, err := s.projectDoors(r.Context(), c, list.Rows)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewProjectListResponse(list, roles, false, nil, doors))
}

// The people, identity and group routes an organization serves are the open
// ones scoped to it: an Extension resolves the organization and the caller's
// standing there, and then reads and writes through the same services, writes
// the same refusals and, where the shape is the same, calls the same handler.

// Users implements Host.
func (s *Server) Users() *auth.Users { return s.users }

// Identities implements Host.
func (s *Server) Identities() *auth.Service { return s.auth }

// UserError implements Host.
func (s *Server) UserError(w http.ResponseWriter, r *http.Request, err error) bool {
	return s.userError(w, r, err)
}

// GroupError implements Host.
func (s *Server) GroupError(w http.ResponseWriter, r *http.Request, err error) bool {
	return s.groupError(w, r, err)
}

// Projects implements Host.
func (s *Server) Projects() *projects.Service { return s.projects }

// MembershipError implements Host.
func (s *Server) MembershipError(w http.ResponseWriter, r *http.Request, err error) {
	s.membershipError(w, r, err)
}

// OpenHandlers is the open handlers whose answer is the same when an
// organization serves them, once it has said the {id} is its own.
type OpenHandlers struct {
	DeleteUser        http.HandlerFunc
	ResendInvite      http.HandlerFunc
	ResetPassword     http.HandlerFunc
	ResetMFA          http.HandlerFunc
	GetGroup          http.HandlerFunc
	PatchGroup        http.HandlerFunc
	DeleteGroup       http.HandlerFunc
	ListGroupMembers  http.HandlerFunc
	AddGroupMember    http.HandlerFunc
	RemoveGroupMember http.HandlerFunc
}

// OpenHandlers implements Host.
func (s *Server) OpenHandlers() OpenHandlers {
	return OpenHandlers{
		DeleteUser: s.deleteUser, ResendInvite: s.resendInvite, ResetPassword: s.resetUserPassword, ResetMFA: s.resetUserMFA,
		GetGroup: s.getGroup, PatchGroup: s.patchGroup, DeleteGroup: s.deleteGroup,
		ListGroupMembers: s.listGroupMembers, AddGroupMember: s.addGroupMember, RemoveGroupMember: s.removeGroupMember,
	}
}

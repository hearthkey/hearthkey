package server

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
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

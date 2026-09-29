package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

func (s *Server) listInstancePrivileges(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	q := r.URL.Query()
	list, err := s.users.InstancePrivileges(r.Context(),
		auth.InstancePrivilegeFilter{Type: q.Get("type"), SubjectID: q.Get("subjectId")}, page)
	if s.privilegeError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewInstancePrivilegeListResponse(list))
}

func (s *Server) grantInstancePrivilege(w http.ResponseWriter, r *http.Request) {
	var req api.InstancePrivilegeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	granted, err := s.users.GrantInstancePrivilege(r.Context(), c, auth.InstancePrivilegeInput{
		SubjectType: req.Subject.Type, SubjectID: req.Subject.ID,
		Permissions: req.Permissions, TemporaryRange: req.TemporaryRange,
	})
	if s.privilegeError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewInstancePrivilegeResponse(granted))
}

func (s *Server) revokeInstancePrivilege(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		// An id that is not a UUID is the same answer as a grant that is not
		// there, as it is everywhere else.
		httpx.Fail(w, http.StatusNotFound, auth.ErrInstancePrivilegeNotFound)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if s.privilegeError(w, r, s.users.RevokeInstancePrivilege(r.Context(), c, id)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// privilegeError writes the response for an instance privilege error and
// reports whether it did. Everything it does not name is a lifecycle error,
// answered as the people routes answer it.
func (s *Server) privilegeError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrInstancePrivilegeNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, authz.ErrPermissionsInvalid), errors.Is(err, model.ErrTemporaryRangeInvalid):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		return s.userError(w, r, err)
	}
	return true
}

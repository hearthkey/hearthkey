package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/projects"
)

// An additional privilege hangs off one membership. Reading one is read on the
// kind of principal the membership is about, because it is part of what that
// membership carries and a client shows the two together; writing one is
// grant-privileges there, like changing a role, because it changes what
// somebody else may do.

// listPrivileges answers with the privileges one membership carries, expired
// ones included and marked.
func (s *Server) listPrivileges(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.membership(w, r, authz.ActionRead)
	if !ok {
		return
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	list, err := s.projects.Privileges(r.Context(), m, page)
	if err != nil {
		s.roleError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewPrivilegeListResponse(list))
}

// addPrivilege attaches a rule list to one membership.
func (s *Server) addPrivilege(w http.ResponseWriter, r *http.Request) {
	var req api.PrivilegeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	perm, m, ok := s.membership(w, r, authz.ActionGrantPrivileges)
	if !ok {
		return
	}
	p, err := s.projects.GrantPrivilege(r.Context(), perm.caller, m, projects.PrivilegeInput{
		Target: deref(req.Target), Slug: deref(req.Slug), Permissions: req.Permissions,
		IsTemporary:   deref(req.IsTemporary),
		TemporaryMode: deref(req.TemporaryMode), TemporaryRange: deref(req.TemporaryRange),
	})
	if err != nil {
		s.roleError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewPrivilegeResponse(p))
}

// patchPrivilege changes one. A range that is unchanged keeps the window it is
// already running, as an unchanged role assignment does.
func (s *Server) patchPrivilege(w http.ResponseWriter, r *http.Request) {
	var req api.PrivilegeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	perm, m, ok := s.membership(w, r, authz.ActionGrantPrivileges)
	if !ok {
		return
	}
	if req.Target == nil && req.Slug == nil && req.Permissions == nil && req.IsTemporary == nil &&
		req.TemporaryMode == nil && req.TemporaryRange == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	p, err := s.projects.PatchPrivilege(r.Context(), perm.caller, m, chi.URLParam(r, "slug"), PrivilegePatch(req))
	if err != nil {
		s.roleError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewPrivilegeResponse(p))
}

// deletePrivilege takes one away. The holder loses it on their next request.
func (s *Server) deletePrivilege(w http.ResponseWriter, r *http.Request) {
	perm, m, ok := s.membership(w, r, authz.ActionGrantPrivileges)
	if !ok {
		return
	}
	if err := s.projects.RevokePrivilege(r.Context(), perm.caller, m, chi.URLParam(r, "slug")); err != nil {
		s.roleError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PrivilegePatch is what a PATCH of a privilege asks the service to change.
func PrivilegePatch(req api.PrivilegeRequest) projects.PrivilegePatch {
	return projects.PrivilegePatch{
		Target: req.Target, Slug: req.Slug, Permissions: req.Permissions, IsTemporary: req.IsTemporary,
		TemporaryMode: req.TemporaryMode, TemporaryRange: req.TemporaryRange,
	}
}

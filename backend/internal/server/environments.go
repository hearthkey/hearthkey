package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
)

func (s *Server) listEnvironments(w http.ResponseWriter, r *http.Request) {
	perm, ok := s.require(w, r, authz.SubjectEnvironments, authz.ActionRead)
	if !ok {
		return
	}
	list, err := s.projects.ListEnvironments(r.Context(), perm.project.ID.String())
	if s.projectError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewEnvironmentListResponse(list))
}

func (s *Server) createEnvironment(w http.ResponseWriter, r *http.Request) {
	var req api.EnvironmentRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	perm, ok := s.require(w, r, authz.SubjectEnvironments, authz.ActionCreate)
	if !ok {
		return
	}
	env, err := s.projects.CreateEnvironment(r.Context(), perm.caller, perm.project.ID.String(), projects.EnvironmentInput{
		Name: req.Name, Slug: req.Slug, Position: req.Position, RewriteRules: req.RewriteRules,
	})
	if s.projectError(w, r, err) {
		return
	}
	noteProject(r.Context(), perm.project.Slug, env.Slug)
	httpx.JSON(w, http.StatusCreated, api.NewEnvironmentResponse(env))
}

func (s *Server) patchEnvironment(w http.ResponseWriter, r *http.Request) {
	var req api.EnvironmentRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	perm, ok := s.require(w, r, authz.SubjectEnvironments, authz.ActionEdit)
	if !ok {
		return
	}
	if req.Name == nil && req.Slug == nil && req.Position == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	env, err := s.projects.PatchEnvironment(r.Context(), perm.caller, perm.project.ID.String(), chi.URLParam(r, "env"), projects.EnvironmentInput{
		Name: req.Name, Slug: req.Slug, Position: req.Position, RewriteRules: req.RewriteRules,
	})
	if s.projectError(w, r, err) {
		return
	}
	noteProject(r.Context(), perm.project.Slug, env.Slug)
	httpx.JSON(w, http.StatusOK, api.NewEnvironmentResponse(env))
}

func (s *Server) deleteEnvironment(w http.ResponseWriter, r *http.Request) {
	perm, ok := s.require(w, r, authz.SubjectEnvironments, authz.ActionDelete)
	if !ok {
		return
	}
	err := s.projects.DeleteEnvironment(r.Context(), perm.caller, perm.project.ID.String(), chi.URLParam(r, "env"), r.URL.Query().Get("confirm"))
	if s.projectError(w, r, err) {
		return
	}
	noteProject(r.Context(), perm.project.Slug, chi.URLParam(r, "env"))
	w.WriteHeader(http.StatusNoContent)
}

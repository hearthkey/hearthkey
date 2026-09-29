package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
)

// A project's roles: the four built-in ones, which are Go values, and the ones
// it wrote itself. Reading them is role: read, writing one role: create, edit
// or delete. A built-in role cannot be edited — the only thing a PATCH may say
// about one is whether it is hidden — and a custom role cannot be hidden,
// because deleting it is the way to take it out of the pickers.

// RoleResponse is one role as the routes serve it.
type RoleResponse struct {
	// ID is the row's; null for a built-in role, which has none.
	ID          *string        `json:"id"`
	Slug        string         `json:"slug"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	BuiltIn     bool           `json:"builtIn"`
	Permissions authz.Document `json:"permissions"`
	// AssignedCount is how many memberships name it, expired grants included.
	AssignedCount int `json:"assignedCount"`
	// Hidden says the role is not offered and cannot be newly assigned;
	// HiddenBy is "instance", "project" or null. Neither changes what the role
	// means to whoever already holds it.
	Hidden    bool        `json:"hidden"`
	HiddenBy  *string     `json:"hiddenBy"`
	CreatedAt *httpx.Time `json:"createdAt"`
	UpdatedAt *httpx.Time `json:"updatedAt"`
}

// RoleListResponse is returned by GET …/roles: the built-in roles first,
// marked, then the project's own in slug order.
type RoleListResponse struct {
	Roles []RoleResponse `json:"roles"`
	httpx.PageInfo
}

type roleRequest struct {
	Slug        *string         `json:"slug"`
	Name        *string         `json:"name"`
	Description *string         `json:"description"`
	Permissions json.RawMessage `json:"permissions"`
	// Hidden is the one field a built-in role accepts, and the one a custom
	// role does not.
	Hidden *bool `json:"hidden"`
}

func newRoleResponse(r projects.Role) RoleResponse {
	res := RoleResponse{
		Slug: r.Slug, Name: r.Name, Description: r.Description, BuiltIn: r.BuiltIn,
		Permissions: r.Permissions, AssignedCount: r.AssignedCount, Hidden: r.Hidden,
	}
	if res.Permissions == nil {
		res.Permissions = authz.Document{}
	}
	if r.ID != nil {
		id := r.ID.String()
		res.ID = &id
	}
	if r.HiddenBy != "" {
		by := r.HiddenBy
		res.HiddenBy = &by
	}
	if r.CreatedAt != nil {
		res.CreatedAt = httpx.NewTimePtr(r.CreatedAt)
	}
	if r.UpdatedAt != nil {
		res.UpdatedAt = httpx.NewTimePtr(r.UpdatedAt)
	}
	return res
}

// listRoles answers with one page of the project's roles, narrowed by
// ?search= over the name and slug: the built-in ones first, in their fixed
// order, then the custom ones by slug, paged as one sequence.
func (s *Server) listRoles(w http.ResponseWriter, r *http.Request) {
	perm, ok := s.require(w, r, authz.SubjectRole, authz.ActionRead)
	if !ok {
		return
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	list, err := s.projects.Roles(r.Context(), perm.project.ID, r.URL.Query().Get("search"), page)
	if err != nil {
		s.roleError(w, r, err)
		return
	}
	res := RoleListResponse{Roles: make([]RoleResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, role := range list.Rows {
		res.Roles = append(res.Roles, newRoleResponse(role))
	}
	httpx.JSON(w, http.StatusOK, res)
}

// getRole answers with one role, built-in or custom.
func (s *Server) getRole(w http.ResponseWriter, r *http.Request) {
	perm, ok := s.require(w, r, authz.SubjectRole, authz.ActionRead)
	if !ok {
		return
	}
	role, err := s.projects.Role(r.Context(), perm.project.ID, chi.URLParam(r, "slug"))
	if err != nil {
		s.roleError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, newRoleResponse(role))
}

// createRole writes a custom role.
func (s *Server) createRole(w http.ResponseWriter, r *http.Request) {
	var req roleRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	perm, ok := s.require(w, r, authz.SubjectRole, authz.ActionCreate)
	if !ok {
		return
	}
	if req.Hidden != nil {
		// A custom role is deleted rather than hidden; hiding is for the
		// built-in ones, which cannot be deleted.
		httpx.Fail(w, http.StatusBadRequest, auth.ErrFieldNotSupported.With(map[string]any{"field": "hidden"}))
		return
	}
	if req.Name == nil {
		httpx.Fail(w, http.StatusBadRequest, model.ErrNameEmpty)
		return
	}
	role, err := s.projects.CreateRole(r.Context(), perm.caller, perm.project.ID, projects.RoleInputCreate{
		Slug: deref(req.Slug), Name: *req.Name, Description: deref(req.Description), Permissions: req.Permissions,
	})
	if err != nil {
		s.roleError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, newRoleResponse(role))
}

// patchRole changes a custom role, or hides and shows a built-in one, which is
// the only thing a PATCH may say about a built-in role.
func (s *Server) patchRole(w http.ResponseWriter, r *http.Request) {
	var req roleRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	perm, ok := s.require(w, r, authz.SubjectRole, authz.ActionEdit)
	if !ok {
		return
	}
	slug := chi.URLParam(r, "slug")
	edits := req.Slug != nil || req.Name != nil || req.Description != nil || req.Permissions != nil
	if authz.BuiltInRoleSlug(authz.RoleSlug(slug)) {
		if edits {
			// A built-in role is a Go value: it gains the right actions when a
			// new subject ships and cannot be edited into something surprising.
			httpx.Fail(w, http.StatusBadRequest, projects.ErrRoleSlugReserved)
			return
		}
		if req.Hidden == nil {
			httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
			return
		}
		role, err := s.projects.SetRoleHidden(r.Context(), perm.caller, perm.project.ID, slug, *req.Hidden)
		if err != nil {
			s.roleError(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, newRoleResponse(role))
		return
	}
	if req.Hidden != nil {
		httpx.Fail(w, http.StatusBadRequest, auth.ErrFieldNotSupported.With(map[string]any{"field": "hidden"}))
		return
	}
	if !edits {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	role, err := s.projects.PatchRole(r.Context(), perm.caller, perm.project.ID, slug, projects.RolePatchInput{
		Slug: req.Slug, Name: req.Name, Description: req.Description, Permissions: req.Permissions,
	})
	if err != nil {
		s.roleError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, newRoleResponse(role))
}

// deleteRole removes a custom role. One that is assigned stays, with the count
// in the refusal.
func (s *Server) deleteRole(w http.ResponseWriter, r *http.Request) {
	perm, ok := s.require(w, r, authz.SubjectRole, authz.ActionDelete)
	if !ok {
		return
	}
	if err := s.projects.DeleteRole(r.Context(), perm.caller, perm.project.ID, chi.URLParam(r, "slug")); err != nil {
		s.roleError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// roleError writes the response for a role or privilege failure, and falls
// back to the project and validation codes for everything else.
func (s *Server) roleError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case err == nil:
		return
	case errors.Is(err, authz.ErrRoleNotFound), errors.Is(err, projects.ErrPrivilegeNotFound),
		errors.Is(err, projects.ErrMembershipNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, projects.ErrRoleSlugTaken), errors.Is(err, projects.ErrRoleInUse),
		errors.Is(err, projects.ErrRoleHidden), errors.Is(err, projects.ErrPrivilegeExists),
		errors.Is(err, projects.ErrEnvironmentSlugInUse):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, projects.ErrRoleSlugReserved), errors.Is(err, authz.ErrRoleCannotBeHidden),
		errors.Is(err, authz.ErrPermissionsInvalid), errors.Is(err, model.ErrTemporaryRangeInvalid),
		errors.Is(err, auth.ErrFieldNotSupported):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		s.projectError(w, r, err)
	}
}

// deref is the zero value for an absent field, for the bodies where a
// pointer says whether the field was there at all.
func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

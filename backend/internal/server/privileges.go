package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
)

// An additional privilege hangs off one membership. Reading one is read on the
// kind of principal the membership is about, because it is part of what that
// membership carries and a client shows the two together; writing one is
// grant-privileges there, like changing a role, because it changes what
// somebody else may do.

// PrivilegeResponse is one additional privilege as the routes serve it.
type PrivilegeResponse struct {
	ID          string         `json:"id"`
	Slug        string         `json:"slug"`
	Permissions authz.Document `json:"permissions"`
	// The five temporary fields, empty on a grant that does not expire.
	IsTemporary              bool        `json:"isTemporary"`
	TemporaryMode            string      `json:"temporaryMode"`
	TemporaryRange           string      `json:"temporaryRange"`
	TemporaryAccessStartTime *httpx.Time `json:"temporaryAccessStartTime"`
	TemporaryAccessEndTime   *httpx.Time `json:"temporaryAccessEndTime"`
	// Expired says the window has closed. The row stays, marked, until
	// somebody removes it.
	Expired   bool       `json:"expired"`
	CreatedAt httpx.Time `json:"createdAt"`
	UpdatedAt httpx.Time `json:"updatedAt"`
}

// PrivilegeListResponse is returned by GET …/memberships/{id}/privileges.
type PrivilegeListResponse struct {
	Privileges []PrivilegeResponse `json:"privileges"`
	NextCursor *string             `json:"nextCursor"`
}

type privilegeRequest struct {
	Slug           *string         `json:"slug"`
	Permissions    json.RawMessage `json:"permissions"`
	IsTemporary    *bool           `json:"isTemporary"`
	TemporaryMode  *string         `json:"temporaryMode"`
	TemporaryRange *string         `json:"temporaryRange"`
}

func newPrivilegeResponse(p projects.Privilege) PrivilegeResponse {
	res := PrivilegeResponse{
		ID: p.ID.String(), Slug: p.Slug, Permissions: p.Permissions,
		IsTemporary: p.IsTemporary, TemporaryMode: p.TemporaryMode, TemporaryRange: p.TemporaryRange,
		TemporaryAccessStartTime: httpx.NewTimePtr(p.TemporaryAccessStartTime),
		TemporaryAccessEndTime:   httpx.NewTimePtr(p.TemporaryAccessEndTime),
		Expired:                  p.Expired,
		CreatedAt:                httpx.NewTime(p.CreatedAt), UpdatedAt: httpx.NewTime(p.UpdatedAt),
	}
	if res.Permissions == nil {
		res.Permissions = authz.Document{}
	}
	return res
}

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
	list, next, err := s.projects.Privileges(r.Context(), m.ID, page)
	if err != nil {
		s.roleError(w, r, err)
		return
	}
	res := PrivilegeListResponse{Privileges: make([]PrivilegeResponse, 0, len(list)), NextCursor: httpx.Cursor(next)}
	for _, p := range list {
		res.Privileges = append(res.Privileges, newPrivilegeResponse(p))
	}
	httpx.JSON(w, http.StatusOK, res)
}

// addPrivilege attaches a rule list to one membership.
func (s *Server) addPrivilege(w http.ResponseWriter, r *http.Request) {
	var req privilegeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	perm, m, ok := s.membership(w, r, authz.ActionGrantPrivileges)
	if !ok {
		return
	}
	p, err := s.projects.GrantPrivilege(r.Context(), perm.caller, perm.project.ID, m, projects.PrivilegeInput{
		Slug: deref(req.Slug), Permissions: req.Permissions,
		IsTemporary:   req.IsTemporary != nil && *req.IsTemporary,
		TemporaryMode: deref(req.TemporaryMode), TemporaryRange: deref(req.TemporaryRange),
	})
	if err != nil {
		s.roleError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, newPrivilegeResponse(p))
}

// patchPrivilege changes one. A range that is unchanged keeps the window it is
// already running, as an unchanged role assignment does.
func (s *Server) patchPrivilege(w http.ResponseWriter, r *http.Request) {
	var req privilegeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	perm, m, ok := s.membership(w, r, authz.ActionGrantPrivileges)
	if !ok {
		return
	}
	if req.Slug == nil && req.Permissions == nil && req.IsTemporary == nil &&
		req.TemporaryMode == nil && req.TemporaryRange == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	p, err := s.projects.PatchPrivilege(r.Context(), perm.caller, perm.project.ID, m, chi.URLParam(r, "slug"),
		projects.PrivilegePatchInput{
			Slug: req.Slug, Permissions: req.Permissions, IsTemporary: req.IsTemporary,
			TemporaryMode: req.TemporaryMode, TemporaryRange: req.TemporaryRange,
		})
	if err != nil {
		s.roleError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, newPrivilegeResponse(p))
}

// deletePrivilege takes one away. The holder loses it on their next request.
func (s *Server) deletePrivilege(w http.ResponseWriter, r *http.Request) {
	perm, m, ok := s.membership(w, r, authz.ActionGrantPrivileges)
	if !ok {
		return
	}
	if err := s.projects.RevokePrivilege(r.Context(), perm.caller, perm.project.ID, m, chi.URLParam(r, "slug")); err != nil {
		s.roleError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

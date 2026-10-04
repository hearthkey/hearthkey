package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// Groups are instance-level: an administrator makes them and decides who is in
// them, and a project administrator attaches one to their project without
// being able to change who it holds. That split is the point — a project
// administrator can use a group but cannot add themselves to one that reaches
// somewhere else — so these routes are an instance administrator's and the
// membership routes are the project's.

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	owner, ok := s.ownerFilter(w, r)
	if !ok {
		return
	}
	list, err := s.users.Groups(r.Context(), store.GroupFilter{Search: r.URL.Query().Get("search"), Owner: owner}, page)
	if s.groupError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewGroupListResponse(list))
}

// getGroup answers with one group and the projects it reaches, with the roles
// each membership carries, so that an administrator can see what being in it
// is worth before they add somebody.
func (s *Server) getGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := s.groupID(w, r)
	if !ok {
		return
	}
	group, err := s.users.Group(r.Context(), id)
	if s.groupError(w, r, err) {
		return
	}
	reached, err := s.users.GroupProjects(r.Context(), id)
	if s.groupError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewGroupDetailResponse(group, reached))
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	var req api.GroupRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	group, err := s.users.CreateGroup(r.Context(), c, auth.GroupInput{
		Name: req.Name, Slug: req.Slug, Description: req.Description, InstanceRole: req.InstanceRole,
	})
	if s.groupError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewGroupResponse(group))
}

func (s *Server) patchGroup(w http.ResponseWriter, r *http.Request) {
	var req api.PatchGroupRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if req.Name == nil && req.Slug == nil && req.Description == nil && req.InstanceRole == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	id, ok := s.groupID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	group, err := s.users.UpdateGroup(r.Context(), c, id, auth.GroupPatch{
		Name: req.Name, Slug: req.Slug, Description: req.Description, InstanceRole: req.InstanceRole,
	})
	if s.groupError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewGroupResponse(group))
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := s.groupID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if s.groupError(w, r, s.users.DeleteGroup(r.Context(), c, id)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listGroupMembers(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	id, ok := s.groupID(w, r)
	if !ok {
		return
	}
	list, err := s.users.GroupMembers(r.Context(), id, r.URL.Query().Get("search"), page)
	if s.groupError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewGroupMemberListResponse(list))
}

// addGroupMember puts a user or an identity in the group and answers with the
// member row it created. A group named as the subject is refused: groups do
// not nest, and there is no column that would hold one.
func (s *Server) addGroupMember(w http.ResponseWriter, r *http.Request) {
	var req api.GroupMemberRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	id, ok := s.groupID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	member, err := s.users.AddGroupMember(r.Context(), c, id, req.Subject.Type, req.Subject.ID)
	if s.groupError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewGroupMemberResponse(member))
}

func (s *Server) removeGroupMember(w http.ResponseWriter, r *http.Request) {
	id, ok := s.groupID(w, r)
	if !ok {
		return
	}
	memberID, err := uuid.Parse(chi.URLParam(r, "memberId"))
	if err != nil {
		// An id that is not a UUID is the same answer as one this group does
		// not hold, as it is everywhere else.
		httpx.Fail(w, http.StatusNotFound, auth.ErrGroupMemberNotFound)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if s.groupError(w, r, s.users.RemoveGroupMember(r.Context(), c, id, memberID)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// groupID reads the {id} path parameter. Anything that is not a UUID is the
// same answer as a group that does not exist.
func (s *Server) groupID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, auth.ErrGroupNotFound)
		return uuid.Nil, false
	}
	return id, true
}

// groupError writes the response for a group failure and reports whether it
// did. It adds the validation codes a group's own fields raise, which are the
// name, slug and description codes a project raises for the same reasons; everything
// else, the group codes included, is answered as the people routes answer it,
// because a group id reaches them too — through an invitation and through an
// instance grant.
func (s *Server) groupError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, model.ErrSlugInvalid), errors.Is(err, model.ErrDescriptionTooLong),
		errors.Is(err, model.ErrNameEmpty), errors.Is(err, model.ErrNameTooLong),
		errors.Is(err, model.ErrNameInvalid):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		return s.userError(w, r, err)
	}
	return true
}

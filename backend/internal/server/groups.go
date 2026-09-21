package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// Groups are instance-level: an administrator makes them and decides who is in
// them, and a project administrator attaches one to their project without
// being able to change who it holds. That split is the point — a project
// administrator can use a group but cannot add themselves to one that reaches
// somewhere else — so these routes are an instance administrator's and the
// membership routes are the project's.

// GroupResponse is a group as the instance routes serve it.
type GroupResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	// InstanceRole is the role the group carries on the instance itself, null
	// when it holds none. It applies to the people in the group.
	InstanceRole *string `json:"instanceRole"`
	// CanCreateProjects is the resolved answer for the group: its instance
	// role, or a grant of its own in force. Its user members inherit it.
	CanCreateProjects bool `json:"canCreateProjects"`
	// Source is local for a group made here. A group a directory owns is read
	// only and answers group_read_only to every write.
	Source      string     `json:"source"`
	MemberCount int        `json:"memberCount"`
	CreatedAt   httpx.Time `json:"createdAt"`
	UpdatedAt   httpx.Time `json:"updatedAt"`
}

// GroupDetailResponse is one group with the projects it reaches, which is what
// "what would this group lose" asks.
type GroupDetailResponse struct {
	GroupResponse
	Projects []GroupProjectResponse `json:"projects"`
}

// GroupProjectResponse is one project a group is attached to, with the roles
// its membership carries there.
type GroupProjectResponse struct {
	ID    string                   `json:"id"`
	Slug  string                   `json:"slug"`
	Name  string                   `json:"name"`
	Roles []RoleAssignmentResponse `json:"roles"`
}

// GroupSubjectResponse is a group named as the subject of something else — a
// project membership, an instance grant — with how many principals it holds,
// so a client can say "the 5 people in platform" without a second request.
type GroupSubjectResponse struct {
	GroupRefResponse
	MemberCount int `json:"memberCount"`
}

// GroupMemberResponse is one principal in a group. Exactly one of user and
// identity is set.
type GroupMemberResponse struct {
	ID        string               `json:"id"`
	Subject   SubjectResponse      `json:"subject"`
	User      *PersonRefResponse   `json:"user"`
	Identity  *IdentityRefResponse `json:"identity"`
	CreatedAt httpx.Time           `json:"createdAt"`
}

// GroupListResponse is returned by GET /groups.
type GroupListResponse struct {
	Groups     []GroupResponse `json:"groups"`
	NextCursor *string         `json:"nextCursor"`
}

// GroupMemberListResponse is returned by GET /groups/{id}/members.
type GroupMemberListResponse struct {
	Members    []GroupMemberResponse `json:"members"`
	NextCursor *string               `json:"nextCursor"`
}

type groupRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	// InstanceRole is admin or member; empty or absent is no instance role.
	InstanceRole string `json:"instanceRole"`
}

type patchGroupRequest struct {
	Name        *string `json:"name"`
	Slug        *string `json:"slug"`
	Description *string `json:"description"`
	// InstanceRole set to null or the empty string takes the role away, which
	// is the only way a client asks for that.
	InstanceRole *string `json:"instanceRole"`
}

type groupMemberRequest struct {
	Subject subjectBody `json:"subject"`
}

func newGroupRefResponse(g model.Group) GroupRefResponse {
	return GroupRefResponse{ID: g.ID.String(), Slug: g.Slug, Name: g.Name}
}

func newGroupResponse(g auth.GroupDetails) GroupResponse {
	res := GroupResponse{
		ID: g.ID.String(), Name: g.Name, Slug: g.Slug, Description: g.Description,
		CanCreateProjects: g.CanCreateProjects,
		Source:            string(g.Source), MemberCount: g.MemberCount,
		CreatedAt: httpx.NewTime(g.CreatedAt), UpdatedAt: httpx.NewTime(g.UpdatedAt),
	}
	if g.InstanceRole != "" {
		role := string(g.InstanceRole)
		res.InstanceRole = &role
	}
	return res
}

func newGroupMemberResponse(m auth.GroupMemberDetails) GroupMemberResponse {
	res := GroupMemberResponse{
		ID: m.ID.String(), Subject: SubjectResponse{Type: string(m.Subject.Type), ID: m.Subject.ID.String()},
		CreatedAt: httpx.NewTime(m.CreatedAt),
	}
	if m.User != nil {
		person := newPersonRefResponse(*m.User)
		res.User = &person
	}
	if m.Identity != nil {
		res.Identity = &IdentityRefResponse{ID: m.Identity.ID.String(), Name: m.Identity.Name}
	}
	return res
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	list, next, err := s.users.Groups(r.Context(), page)
	if s.groupError(w, r, err) {
		return
	}
	res := GroupListResponse{Groups: make([]GroupResponse, 0, len(list)), NextCursor: httpx.Cursor(next)}
	for _, g := range list {
		res.Groups = append(res.Groups, newGroupResponse(g))
	}
	httpx.JSON(w, http.StatusOK, res)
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
	res := GroupDetailResponse{
		GroupResponse: newGroupResponse(group),
		Projects:      make([]GroupProjectResponse, 0, len(reached)),
	}
	for _, p := range reached {
		entry := GroupProjectResponse{
			ID: p.ID.String(), Slug: p.Slug, Name: p.Name,
			Roles: make([]RoleAssignmentResponse, 0, len(p.Roles)),
		}
		for _, role := range p.Roles {
			entry.Roles = append(entry.Roles, RoleAssignmentResponse{
				ID: role.ID.String(), Role: role.Role, IsTemporary: role.IsTemporary,
				TemporaryMode: role.TemporaryMode, TemporaryRange: role.TemporaryRange,
				TemporaryAccessStartTime: httpx.NewTimePtr(role.TemporaryAccessStartTime),
				TemporaryAccessEndTime:   httpx.NewTimePtr(role.TemporaryAccessEndTime),
				Expired:                  role.Expired,
			})
		}
		res.Projects = append(res.Projects, entry)
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	var req groupRequest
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
	httpx.JSON(w, http.StatusCreated, newGroupResponse(group))
}

func (s *Server) patchGroup(w http.ResponseWriter, r *http.Request) {
	var req patchGroupRequest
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
	httpx.JSON(w, http.StatusOK, newGroupResponse(group))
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
	list, next, err := s.users.GroupMembers(r.Context(), id, page)
	if s.groupError(w, r, err) {
		return
	}
	res := GroupMemberListResponse{
		Members: make([]GroupMemberResponse, 0, len(list)), NextCursor: httpx.Cursor(next),
	}
	for _, m := range list {
		res.Members = append(res.Members, newGroupMemberResponse(m))
	}
	httpx.JSON(w, http.StatusOK, res)
}

// addGroupMember puts a user or an identity in the group and answers with the
// member row it created. A group named as the subject is refused: groups do
// not nest, and there is no column that would hold one.
func (s *Server) addGroupMember(w http.ResponseWriter, r *http.Request) {
	var req groupMemberRequest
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
	httpx.JSON(w, http.StatusCreated, newGroupMemberResponse(member))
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

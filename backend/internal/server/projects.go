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
	"github.com/hearthkey/hearthkey-backend/internal/projects"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// EnvironmentResponse is an environment as the API returns it.
type EnvironmentResponse struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Slug      string     `json:"slug"`
	Position  int        `json:"position"`
	CreatedAt httpx.Time `json:"createdAt"`
	UpdatedAt httpx.Time `json:"updatedAt"`
}

func newEnvironmentResponse(e model.Environment) EnvironmentResponse {
	return EnvironmentResponse{
		ID: e.ID.String(), Name: e.Name, Slug: e.Slug, Position: e.Position,
		CreatedAt: httpx.NewTime(e.CreatedAt), UpdatedAt: httpx.NewTime(e.UpdatedAt),
	}
}

// ProjectResponse is a project with its environments inline, as every
// project route returns it.
type ProjectResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	// EnforceMFA is the project's own setting: whoever opens it must have
	// signed in with a second step. MFARequired is what that means for the
	// caller reading this — true only when they are the one it refuses, which
	// is why a listing can still name a project they may not open and say why.
	EnforceMFA   bool                  `json:"enforceMfa"`
	MFARequired  bool                  `json:"mfaRequired"`
	Environments []EnvironmentResponse `json:"environments"`
	// Roles are the caller's role slugs in this project, ViaGroups the slugs
	// of the groups the access comes through and IsMember whether they are a
	// member at all. A caller who is not a member holds no role here, which an
	// instance administrator's ?all=true listing shows as an empty list.
	Roles     []string    `json:"roles"`
	ViaGroups []string    `json:"viaGroups"`
	IsMember  bool        `json:"isMember"`
	DeletedAt *httpx.Time `json:"deletedAt"`
	// Admins is who holds the admin role here, directly or through a group:
	// set only on an instance administrator's ?all=true listing, and omitted
	// everywhere else, which is what a nil pointer says.
	Admins    *[]api.PersonRef `json:"admins,omitempty"`
	CreatedAt httpx.Time       `json:"createdAt"`
	UpdatedAt httpx.Time       `json:"updatedAt"`
}

// newProjectResponse renders a project with what the caller holds in it.
// The standing is the zero value for somebody who is not a member, and
// carries no role for a member whose memberships carry nothing. The caller is
// here for one more answer: whether this project is one their session may not
// open for want of a second step.
func newProjectResponse(p projects.Project, standing authz.Standing, member bool, c auth.Caller) ProjectResponse {
	res := ProjectResponse{
		ID: p.ID.String(), Name: p.Name, Slug: p.Slug, Description: p.Description,
		EnforceMFA:   p.EnforceMFA,
		MFARequired:  authz.MfaRequired(p.EnforceMFA, c.Token),
		Environments: make([]EnvironmentResponse, 0, len(p.Environments)),
		Roles:        roleSlugs(standing.Roles), ViaGroups: groupSlugs(standing.Groups), IsMember: member,
		DeletedAt: httpx.NewTimePtr(p.DeletedAt),
		CreatedAt: httpx.NewTime(p.CreatedAt), UpdatedAt: httpx.NewTime(p.UpdatedAt),
	}
	for _, e := range p.Environments {
		res.Environments = append(res.Environments, newEnvironmentResponse(e))
	}
	return res
}

// ProjectListResponse is returned by GET /projects.
type ProjectListResponse struct {
	Projects []ProjectResponse `json:"projects"`
	httpx.PageInfo
}

// EnvironmentListResponse is returned by GET /projects/{project}/environments.
type EnvironmentListResponse struct {
	Environments []EnvironmentResponse `json:"environments"`
}

type createProjectRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	// Environments, when empty, is the three defaults, unless
	// EnvironmentsFrom names a project to copy the list from.
	Environments     []newEnvironmentRequest `json:"environments"`
	EnvironmentsFrom string                  `json:"environmentsFrom"`
}

type newEnvironmentRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type patchProjectRequest struct {
	Name        *string `json:"name"`
	Slug        *string `json:"slug"`
	Description *string `json:"description"`
	// EnforceMFA turns the second-step requirement on or off. It takes effect
	// on the next request anybody makes, because what a caller may do here is
	// resolved per request and cached nowhere.
	EnforceMFA *bool `json:"enforceMfa"`
}

type restoreProjectRequest struct {
	// Slug renames the project as it comes back, for when the old slug has
	// been taken since.
	Slug *string `json:"slug"`
}

// listProjects answers with the caller's projects. ?all=true is an instance
// administrator asking past their own, which also brings in the deleted ones,
// since finding one to restore or purge is what it is for; for anybody else it
// is still their own projects, because that is everything they may be told
// about.
func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	admin, err := s.isInstanceAdmin(r, c)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	wantAdmins := admin && r.URL.Query().Get("all") == "true"
	filter := store.ProjectFilter{MemberOf: &c.Principal}
	if wantAdmins {
		filter = store.ProjectFilter{IncludeDeleted: true}
	}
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
	// The roles of the whole page in one query rather than one per project:
	// a project the caller belongs to is in the map, with its roles.
	roles, err := s.projects.RolesOf(r.Context(), c.Principal, ids)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	// Who administers each project, the same way: one query for the page
	// rather than one per project, and only for the listing that shows it.
	var admins map[uuid.UUID][]model.User
	if wantAdmins {
		if admins, err = s.projects.AdminsOf(r.Context(), ids); err != nil {
			s.internalError(w, r, err)
			return
		}
	}
	res := ProjectListResponse{Projects: make([]ProjectResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, p := range list.Rows {
		held, member := roles[p.ID]
		out := newProjectResponse(p, held, member, c)
		if wantAdmins {
			refs := make([]api.PersonRef, 0, len(admins[p.ID]))
			for _, u := range admins[p.ID] {
				refs = append(refs, api.NewPersonRef(u))
			}
			out.Admins = &refs
		}
		res.Projects = append(res.Projects, out)
	}
	httpx.JSON(w, http.StatusOK, res)
}

// requireProjectCreation refuses a caller who may not create a project. The
// question is asked of internal/authz on every request and nothing is cached,
// so a grant and a revocation both take effect at once; an identity never
// passes, as on any user-session route.
func (s *Server) requireProjectCreation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := auth.CallerFrom(r.Context())
		if !ok || c.User == nil {
			httpx.Fail(w, http.StatusForbidden, auth.ErrForbidden)
			return
		}
		allowed, err := s.users.CanCreateProjects(r.Context(), c.Principal)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if !allowed {
			s.log.Warn("instance permission denied", "user", c.User.ID,
				"subject", authz.SubjectProject, "action", authz.ActionCreate)
			httpx.Fail(w, http.StatusForbidden, authz.Denied(authz.SubjectProject, authz.ActionCreate))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var req createProjectRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	in := projects.CreateInput{Name: req.Name, Slug: req.Slug, Description: req.Description, EnvironmentsFrom: req.EnvironmentsFrom}
	for _, e := range req.Environments {
		in.Environments = append(in.Environments, store.NewEnvironment{Name: e.Name, Slug: e.Slug})
	}
	c, _ := auth.CallerFrom(r.Context())
	p, err := s.projects.Create(r.Context(), c, in)
	if s.projectError(w, r, err) {
		return
	}
	noteProject(r.Context(), p.Slug, "")
	// The creator is the project's first administrator, written with it.
	httpx.JSON(w, http.StatusCreated, newProjectResponse(p, authz.Standing{Member: true, Roles: []authz.RoleSlug{authz.RoleAdmin}}, true, c))
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	perm, ok := s.authorize(w, r)
	if !ok {
		return
	}
	p, err := s.projects.Get(r.Context(), perm.project.ID.String())
	if s.projectError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, newProjectResponse(p, perm.rules.Standing(), true, perm.caller))
}

func (s *Server) patchProject(w http.ResponseWriter, r *http.Request) {
	var req patchProjectRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	// What the caller may do is settled before the body is judged, so that a
	// request to a project they may not see answers the same way whatever it
	// carries.
	perm, ok := s.require(w, r, authz.SubjectProject, authz.ActionEdit)
	if !ok {
		return
	}
	if req.Name == nil && req.Slug == nil && req.Description == nil && req.EnforceMFA == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	// Turning the requirement on from a session it would refuse would lock the
	// caller out of the project at once, turning it off again included, so it
	// is refused with the answer that session would get on its next request.
	// Turning it off, or asking for what is already set, never is.
	if req.EnforceMFA != nil && *req.EnforceMFA && authz.MfaRequired(true, perm.caller.Token) {
		httpx.Fail(w, http.StatusForbidden, authz.ErrMfaRequiredForProject)
		return
	}
	p, err := s.projects.Patch(r.Context(), perm.caller, perm.project.ID.String(),
		projects.PatchInput{Name: req.Name, Slug: req.Slug, Description: req.Description, EnforceMFA: req.EnforceMFA})
	if s.projectError(w, r, err) {
		return
	}
	noteProject(r.Context(), p.Slug, "")
	httpx.JSON(w, http.StatusOK, newProjectResponse(p, perm.rules.Standing(), true, perm.caller))
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	perm, ok := s.require(w, r, authz.SubjectProject, authz.ActionDelete)
	if !ok {
		return
	}
	err := s.projects.Delete(r.Context(), perm.caller, perm.project.ID.String(), r.URL.Query().Get("confirm"))
	if s.projectError(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// restoreProject and purgeProject are an instance administrator's: a deleted
// project is invisible to everyone else, membership and all, so anybody who is
// not one is told there is no such project rather than that they may not.
func (s *Server) restoreProject(w http.ResponseWriter, r *http.Request) {
	var req restoreProjectRequest
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &req); err != nil {
			httpx.Fail(w, http.StatusBadRequest, err)
			return
		}
	}
	c, ok := s.instanceAdminOrNotFound(w, r)
	if !ok {
		return
	}
	p, err := s.projects.Restore(r.Context(), c, chi.URLParam(r, "project"), req.Slug)
	if s.projectError(w, r, err) {
		return
	}
	noteProject(r.Context(), p.Slug, "")
	roles, member, err := s.rolesIn(r, c, p.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, newProjectResponse(p, roles, member, c))
}

func (s *Server) purgeProject(w http.ResponseWriter, r *http.Request) {
	c, ok := s.instanceAdminOrNotFound(w, r)
	if !ok {
		return
	}
	err := s.projects.Purge(r.Context(), c, chi.URLParam(r, "project"), r.URL.Query().Get("confirm"))
	if s.projectError(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// joinProject gives an instance administrator an admin membership of a
// project. The capability cannot be removed — whoever holds the root key and
// the database can read everything anyway — so it is recorded and the
// project's other administrators see the membership like any other.
func (s *Server) joinProject(w http.ResponseWriter, r *http.Request) {
	c, ok := s.instanceAdminOrNotFound(w, r)
	if !ok {
		return
	}
	project, err := s.projects.Project(r.Context(), chi.URLParam(r, "project"))
	if s.projectError(w, r, err) {
		return
	}
	noteProject(r.Context(), project.Slug, "")
	if err := s.projects.Join(r.Context(), c, project.ID); err != nil {
		s.membershipError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// leaveProject removes the caller's own membership. The last administrator
// may not leave, for the same reason nobody may remove them.
func (s *Server) leaveProject(w http.ResponseWriter, r *http.Request) {
	perm, ok := s.authorize(w, r)
	if !ok {
		return
	}
	if err := s.projects.Leave(r.Context(), perm.caller, perm.project.ID); err != nil {
		s.membershipError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// instanceAdminOrNotFound answers project_not_found to anyone who is not an
// instance administrator, because the routes that use it are about projects a
// non-administrator may not be told exist.
func (s *Server) instanceAdminOrNotFound(w http.ResponseWriter, r *http.Request) (auth.Caller, bool) {
	c, _ := auth.CallerFrom(r.Context())
	admin, err := s.isInstanceAdmin(r, c)
	if err != nil {
		s.internalError(w, r, err)
		return auth.Caller{}, false
	}
	if !admin {
		httpx.Fail(w, http.StatusNotFound, projects.ErrProjectNotFound)
		return auth.Caller{}, false
	}
	return c, true
}

// rolesIn is where the caller stands in one project, for a response that names
// their roles on a route that did not resolve them first.
func (s *Server) rolesIn(r *http.Request, c auth.Caller, projectID uuid.UUID) (authz.Standing, bool, error) {
	roles, err := s.projects.RolesOf(r.Context(), c.Principal, []uuid.UUID{projectID})
	if err != nil {
		return authz.Standing{}, false, err
	}
	held, member := roles[projectID]
	return held, member, nil
}

// projectError writes the response for a project or environment service
// error and reports whether it did. A nil error writes nothing.
func (s *Server) projectError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, projects.ErrProjectNotFound), errors.Is(err, projects.ErrEnvironmentNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, projects.ErrProjectSlugTaken), errors.Is(err, projects.ErrEnvironmentSlugTaken),
		errors.Is(err, projects.ErrEnvironmentSlugInUse):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, model.ErrConfirmationMismatch), errors.Is(err, projects.ErrTooManyEnvironments),
		errors.Is(err, model.ErrSlugInvalid), errors.Is(err, model.ErrNameEmpty), errors.Is(err, model.ErrNameTooLong),
		errors.Is(err, model.ErrNameInvalid), errors.Is(err, model.ErrDescriptionTooLong):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		s.internalError(w, r, err)
	}
	return true
}

package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/license"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/organizations"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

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
	doors, err := s.projectDoors(r.Context(), c, list.Rows)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewProjectListResponse(list, roles, wantAdmins, admins, doors))
}

// projectDoors is what the two-step requirements that bind each project come
// to for the caller: the organization's, read for every organization on the
// page in one call, and otherwise the instance's, read once. A machine
// identity is never required to take a second step, so it is told of none.
func (s *Server) projectDoors(ctx context.Context, c auth.Caller, list []projects.Project) (map[uuid.UUID]api.ProjectDoor, error) {
	out := make(map[uuid.UUID]api.ProjectDoor, len(list))
	if c.Principal.Type != model.PrincipalUser {
		return out, nil
	}
	var orgs []uuid.UUID
	for _, p := range list {
		if p.OrganizationID != nil && !slices.Contains(orgs, *p.OrganizationID) {
			orgs = append(orgs, *p.OrganizationID)
		}
	}
	policies := map[uuid.UUID]authz.DoorPolicy{}
	if len(orgs) > 0 {
		var err error
		if policies, err = s.orgs.DoorPolicies(ctx, c.Principal, orgs); err != nil {
			return nil, fmt.Errorf("organization door: %w", err)
		}
	}
	var instance *bool
	for _, p := range list {
		var policy authz.DoorPolicy
		if p.OrganizationID != nil {
			policy = policies[*p.OrganizationID]
		}
		if policy.RequiresMfa {
			out[p.ID] = api.ProjectDoor{RequiredBy: api.MFARequiredByOrganization, Refused: authz.MfaRequired(policy.RequiresMfa, c.Token)}
			continue
		}
		if instance == nil {
			required, err := s.auth.InstanceRequiresMFA(ctx, c.Principal)
			if err != nil {
				return nil, err
			}
			instance = &required
		}
		if *instance {
			out[p.ID] = api.ProjectDoor{RequiredBy: api.MFARequiredByInstance}
		}
	}
	return out, nil
}

// projectDoor is projectDoors for one project.
func (s *Server) projectDoor(ctx context.Context, c auth.Caller, p projects.Project) (api.ProjectDoor, error) {
	doors, err := s.projectDoors(ctx, c, []projects.Project{p})
	if err != nil {
		return api.ProjectDoor{}, err
	}
	return doors[p.ID], nil
}

// writeProject answers with one project, its door worked out for the caller.
func (s *Server) writeProject(w http.ResponseWriter, r *http.Request, status int, p projects.Project, standing authz.Standing, member bool, c auth.Caller) {
	door, err := s.projectDoor(r.Context(), c, p)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	httpx.JSON(w, status, api.NewProjectResponse(p, standing, member, door))
}

// mayCreateInstanceProjects refuses a caller who may not create an
// instance-level project, writing the refusal itself. The question is asked of
// internal/authz on every request and nothing is cached, so a grant and a
// revocation both take effect at once; an identity never passes, as on any
// user-session route.
func (s *Server) mayCreateInstanceProjects(w http.ResponseWriter, r *http.Request, c auth.Caller) bool {
	allowed, err := s.users.CanCreateProjects(r.Context(), c.Principal)
	if err != nil {
		s.internalError(w, r, err)
		return false
	}
	if !allowed {
		s.log.Warn("instance permission denied", "user", c.Principal.ID,
			"subject", authz.SubjectProject, "action", authz.ActionCreate)
		httpx.Fail(w, http.StatusForbidden, authz.Denied(authz.SubjectProject, authz.ActionCreate))
		return false
	}
	return true
}

// createProject makes a project at the instance, which needs the instance's
// project: create, or in the organization the request names, which needs that
// organization's and a licence that lets organizations grow.
func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var req api.ProjectRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	in := projects.ProjectInput{
		Name: req.Name, Slug: req.Slug, Description: req.Description, Color: req.Color, EnvironmentsFrom: req.EnvironmentsFrom,
	}
	for _, e := range req.Environments {
		in.Environments = append(in.Environments, store.NewEnvironment{Name: e.Name, Slug: e.Slug})
	}
	// A person an organization owns creates projects there and nowhere
	// else: naming no organization means theirs.
	target := req.OrganizationID.Value
	if owner := c.User.OrganizationID; owner != nil {
		if req.OrganizationID.Set && (target == nil || *target != *owner) {
			httpx.Fail(w, http.StatusBadRequest, organizations.ErrPrincipalOutOfScope)
			return
		}
		target = owner
	}
	if target != nil {
		org, err := s.orgs.PlaceProject(r.Context(), c, *target)
		if s.projectError(w, r, err) {
			return
		}
		in.Organization = &org
	} else if !s.mayCreateInstanceProjects(w, r, c) {
		return
	}
	p, err := s.projects.Create(r.Context(), c, in)
	if s.projectError(w, r, err) {
		return
	}
	noteProject(r.Context(), p.Slug, "")
	// The creator is the project's first administrator, written with it.
	s.writeProject(w, r, http.StatusCreated, p, authz.Standing{Member: true, Roles: []authz.RoleSlug{authz.RoleAdmin}}, true, c)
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
	s.writeProject(w, r, http.StatusOK, p, perm.rules.Standing(), true, perm.caller)
}

func (s *Server) patchProject(w http.ResponseWriter, r *http.Request) {
	var req api.PatchProjectRequest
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
	settings := req.Name != nil || req.Slug != nil || req.Description != nil ||
		req.SecretOverwrite != nil || req.DefaultEnvironments != nil || req.Color != nil
	// Naming the organization the project is already in is not a move.
	move := req.OrganizationID.Set && !sameOrganization(perm.project.OrganizationID, req.OrganizationID.Value)
	if !settings && !move {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	// A move is judged before anything changes, so a refused one leaves the
	// rest of the request undone too: the organization layer says whether the
	// caller may take the project out of where it is and into where it goes.
	if move {
		if err := s.orgs.MoveProject(r.Context(), perm.caller, perm.project, req.OrganizationID.Value); s.projectError(w, r, err) {
			return
		}
	}
	var (
		p   projects.Project
		err error
	)
	if settings {
		p, err = s.projects.Patch(r.Context(), perm.caller, perm.project.ID.String(),
			projects.ProjectPatch{
				Name: req.Name, Slug: req.Slug, Description: req.Description,
				SecretOverwrite: req.SecretOverwrite, DefaultEnvironments: req.DefaultEnvironments, Color: req.Color,
			})
		if s.projectError(w, r, err) {
			return
		}
	} else {
		p = projects.Project{Project: perm.project}
	}
	if move {
		p, err = s.projects.SetOrganization(r.Context(), perm.caller, p.Project, req.OrganizationID.Value)
		if s.projectError(w, r, err) {
			return
		}
	}
	noteProject(r.Context(), p.Slug, "")
	s.writeProject(w, r, http.StatusOK, p, perm.rules.Standing(), true, perm.caller)
}

// sameOrganization reports whether a and b name the same organization, or
// both none.
func sameOrganization(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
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
	var req api.RestoreProjectRequest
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
	s.writeProject(w, r, http.StatusOK, p, roles, member, c)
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
	case errors.Is(err, projects.ErrProjectNotFound), errors.Is(err, projects.ErrEnvironmentNotFound),
		errors.Is(err, organizations.ErrNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, projects.ErrProjectSlugTaken), errors.Is(err, projects.ErrEnvironmentSlugTaken),
		errors.Is(err, projects.ErrEnvironmentSlugInUse), errors.Is(err, organizations.ErrExternalMembersNotAllowed),
		errors.Is(err, projects.ErrRoleInUse):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, authz.ErrPermissionDenied), errors.Is(err, license.ErrRequired), authz.IsDoorRefusal(err):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, organizations.ErrPrincipalOutOfScope):
		httpx.Fail(w, http.StatusBadRequest, err)
	case errors.Is(err, model.ErrConfirmationMismatch), errors.Is(err, projects.ErrTooManyEnvironments),
		errors.Is(err, model.ErrSlugInvalid), errors.Is(err, model.ErrNameEmpty), errors.Is(err, model.ErrNameTooLong),
		errors.Is(err, model.ErrNameInvalid), errors.Is(err, model.ErrDescriptionTooLong), errors.Is(err, auth.ErrSettingInvalid):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		s.internalError(w, r, err)
	}
	return true
}

// The /organizations routes. Handlers here read the request, ask the
// organization service, and write the answer in the shapes internal/api
// defines. Decisions are internal/authz's, asked through the service; the
// people, identity and group routes an organization serves are the instance's
// ones scoped to it, reading and writing through the same services and
// answering the same refusals.

package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/organizations"
	"github.com/hearthkey/hearthkey/backend/internal/projects"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// orgHandlers is the organization routes, over the server and its
// organization service.
type orgHandlers struct {
	s    *Server
	orgs *organizations.Service
}

// mountOrganizations mounts the organization routes. Every route here sits
// inside the authenticated group.
func (s *Server) mountOrganizations(r chi.Router) {
	h := &orgHandlers{s: s, orgs: s.organizations}
	r.Get("/organizations", h.list)
	r.With(requireUser).Post("/organizations", h.create)
	r.Get("/organizations/{org}", h.get)
	r.Patch("/organizations/{org}", h.patch)
	r.Delete("/organizations/{org}", h.delete)
	// The three that are an instance administrator's answer
	// organization_not_found to everybody else, because a stranger may not
	// learn the organization is there.
	r.With(requireUser).Post("/organizations/{org}:join", h.join)
	r.With(requireUser).Post("/organizations/{org}:restore", h.restore)
	r.With(requireUser).Post("/organizations/{org}:purge", h.purge)
	r.With(requireUser).Post("/organizations/{org}:leave", h.leave)
	r.Get("/organizations/{org}/projects", h.projects)
	r.Get("/organizations/{org}/policy", h.policy)
	r.Patch("/organizations/{org}/policy", h.patchPolicy)
	h.mountPrincipals(r)
	h.mountAccess(r)
	h.mountGuardrails(r)
}

// isInstanceAdmin reports whether the caller administers the instance.
func (h *orgHandlers) isInstanceAdmin(r *http.Request) (bool, error) {
	c, _ := auth.CallerFrom(r.Context())
	return h.s.isInstanceAdmin(r, c)
}

// access resolves the {org} segment and where the caller stands there, writing
// the refusal itself when the caller may not be told the organization exists
// or is turned away at its door.
func (h *orgHandlers) access(w http.ResponseWriter, r *http.Request) (auth.Caller, organizations.Access, bool) {
	c, _ := auth.CallerFrom(r.Context())
	admin, err := h.isInstanceAdmin(r)
	if err != nil {
		h.s.internalError(w, r, err)
		return auth.Caller{}, organizations.Access{}, false
	}
	a, err := h.orgs.Access(r.Context(), c, chi.URLParam(r, "org"), admin)
	if h.fail(w, r, err) {
		return auth.Caller{}, organizations.Access{}, false
	}
	return c, a, true
}

// instanceAdminOrNotFound answers organization_not_found to anyone who is not
// an instance administrator, on the routes that are about organizations a
// non-administrator may not be told exist.
func (h *orgHandlers) instanceAdminOrNotFound(w http.ResponseWriter, r *http.Request) (auth.Caller, bool) {
	c, _ := auth.CallerFrom(r.Context())
	admin, err := h.isInstanceAdmin(r)
	if err != nil {
		h.s.internalError(w, r, err)
		return auth.Caller{}, false
	}
	if !admin {
		httpx.Fail(w, http.StatusNotFound, organizations.ErrNotFound)
		return auth.Caller{}, false
	}
	return c, true
}

// list answers with the organizations the caller holds a membership of,
// directly or through a group. ?all=true is an instance administrator asking
// for every one, deleted ones included, each naming who administers it; for
// anybody else it is still their own.
func (h *orgHandlers) list(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	admin, err := h.isInstanceAdmin(r)
	if err != nil {
		h.s.internalError(w, r, err)
		return
	}
	all := admin && r.URL.Query().Get("all") == "true"
	filter := store.OrganizationFilter{MemberOf: &c.Principal}
	if all {
		filter = store.OrganizationFilter{IncludeDeleted: true}
	}
	filter.Search = r.URL.Query().Get("search")
	list, err := h.orgs.List(r.Context(), c, filter, page, all)
	if err != nil {
		h.s.internalError(w, r, err)
		return
	}
	res := api.OrganizationListResponse{
		Organizations: make([]api.OrganizationResponse, 0, len(list.Rows)),
		PageInfo:      list.Info(),
	}
	for _, o := range list.Rows {
		out := organizationResponse(o)
		if all {
			out = out.WithAdmins(o.Admins)
		}
		res.Organizations = append(res.Organizations, out)
	}
	httpx.JSON(w, http.StatusOK, res)
}

func organizationResponse(o organizations.Organization) api.OrganizationResponse {
	return api.NewOrganizationResponse(o.Organization, o.Standing, o.Counts, o.CreatedBy)
}

// create makes an organization for whoever holds the instance's
// organization: create, while organizations are on.
func (h *orgHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req api.CreateOrganizationRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	may, err := authz.CanCreateOrganizations(r.Context(), h.s.users, c.Principal)
	if err != nil {
		h.s.internalError(w, r, err)
		return
	}
	in := organizations.CreateInput{Name: req.Name, Slug: req.Slug, Description: req.Description}
	if req.FirstAdmin != nil {
		in.FirstAdmin = organizations.FirstAdmin{Kind: req.FirstAdmin.Type, UserID: req.FirstAdmin.ID, Email: req.FirstAdmin.Email}
	}
	o, invited, err := h.orgs.Create(r.Context(), c, may, in)
	if h.fail(w, r, err) {
		return
	}
	res := api.CreateOrganizationResponse{Organization: organizationResponse(o)}
	if invited != nil {
		// The first administrator was invited with the organization; their
		// link is issued now and returned whether or not a message went out,
		// as POST /users does.
		link, err := h.s.users.SendInvitation(r.Context(), c, *invited, req.SendMail)
		if h.s.userError(w, r, err) {
			return
		}
		user, err := h.s.users.Get(r.Context(), invited.ID)
		if h.s.userError(w, r, err) {
			return
		}
		user.InviteExpiresAt = &link.ExpiresAt
		inv := api.NewInviteResponse(user, link)
		res.Invite = &inv
	}
	httpx.JSON(w, http.StatusCreated, res)
}

// get answers with one organization: to its members, and to an instance
// administrator, who sees every organization exists and what it owns.
func (h *orgHandlers) get(w http.ResponseWriter, r *http.Request) {
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	if !a.InstanceAdmin && h.fail(w, r, a.Standing.Require(authz.SubjectOrganization, authz.ActionRead)) {
		return
	}
	o, err := h.orgs.Get(r.Context(), c, a.Organization)
	if h.fail(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, organizationResponse(o))
}

func (h *orgHandlers) patch(w http.ResponseWriter, r *http.Request) {
	var req api.PatchOrganizationRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	// What the caller may do is settled before the body is judged, so a
	// request to an organization they may not see answers the same way
	// whatever it carries.
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	if h.fail(w, r, a.Standing.Require(authz.SubjectOrganization, authz.ActionEdit)) {
		return
	}
	if req.Name == nil && req.Slug == nil && req.Description == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	o, err := h.orgs.Update(r.Context(), c, a, organizations.Patch{Name: req.Name, Slug: req.Slug, Description: req.Description})
	if h.fail(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, organizationResponse(o))
}

func (h *orgHandlers) delete(w http.ResponseWriter, r *http.Request) {
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	if h.fail(w, r, h.orgs.Delete(r.Context(), c, a, r.URL.Query().Get("confirm"))) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// join gives an instance administrator the organization's admin role. It is
// recorded, and the organization's other administrators see the membership.
func (h *orgHandlers) join(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.instanceAdminOrNotFound(w, r); !ok {
		return
	}
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	if h.fail(w, r, h.orgs.Join(r.Context(), c, a)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *orgHandlers) restore(w http.ResponseWriter, r *http.Request) {
	var req api.RestoreOrganizationRequest
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &req); err != nil {
			httpx.Fail(w, http.StatusBadRequest, err)
			return
		}
	}
	c, ok := h.instanceAdminOrNotFound(w, r)
	if !ok {
		return
	}
	o, err := h.orgs.Restore(r.Context(), c, chi.URLParam(r, "org"), req.Slug)
	if h.fail(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, organizationResponse(o))
}

func (h *orgHandlers) purge(w http.ResponseWriter, r *http.Request) {
	c, ok := h.instanceAdminOrNotFound(w, r)
	if !ok {
		return
	}
	if h.fail(w, r, h.orgs.Purge(r.Context(), c, chi.URLParam(r, "org"), r.URL.Query().Get("confirm"))) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// leave gives up the caller's own organization membership. The last
// administrator may not leave.
func (h *orgHandlers) leave(w http.ResponseWriter, r *http.Request) {
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	if h.fail(w, r, h.orgs.Leave(r.Context(), c, a)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// projects lists the organization's live projects, each as GET /projects
// renders it for the caller: whether they are a member, the roles they hold
// there, and the two-step requirement that binds them.
func (h *orgHandlers) projects(w http.ResponseWriter, r *http.Request) {
	_, a, ok := h.access(w, r)
	if !ok {
		return
	}
	if !a.InstanceAdmin && h.fail(w, r, a.Standing.Require(authz.SubjectOrganization, authz.ActionRead)) {
		return
	}
	id := a.Organization.ID
	h.s.writeProjects(w, r, store.ProjectFilter{Organization: &id})
}

func (h *orgHandlers) policy(w http.ResponseWriter, r *http.Request) {
	_, a, ok := h.access(w, r)
	if !ok {
		return
	}
	p, err := h.orgs.Policy(r.Context(), a)
	if h.fail(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewOrganizationPolicyResponse(p.Organization, p.ExternalMembers))
}

func (h *orgHandlers) patchPolicy(w http.ResponseWriter, r *http.Request) {
	var req api.PatchPolicyRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	if h.fail(w, r, a.Standing.Require(authz.SubjectPolicy, authz.ActionEdit)) {
		return
	}
	if req.RequireMFA == nil && !req.SessionIdleTimeout.Set && !req.SessionMaxLifetime.Set && !req.IdentityTokenTTL.Set &&
		req.AllowExternalMembers == nil && req.HiddenRoles == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	p, err := h.orgs.UpdatePolicy(r.Context(), c, a, organizations.PolicyPatch{
		RequireMFA:           req.RequireMFA,
		SessionIdleTimeout:   organizations.DurationPatch{Set: req.SessionIdleTimeout.Set, Seconds: req.SessionIdleTimeout.Value},
		SessionMaxLifetime:   organizations.DurationPatch{Set: req.SessionMaxLifetime.Set, Seconds: req.SessionMaxLifetime.Value},
		IdentityTokenTTL:     organizations.DurationPatch{Set: req.IdentityTokenTTL.Set, Seconds: req.IdentityTokenTTL.Value},
		AllowExternalMembers: req.AllowExternalMembers,
		HiddenRoles:          req.HiddenRoles,
	})
	if h.fail(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewOrganizationPolicyResponse(p.Organization, p.ExternalMembers))
}

// fail writes the response for an error from the organization service and
// reports whether it did. A nil error writes nothing.
func (h *orgHandlers) fail(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, organizations.ErrNotFound), errors.Is(err, projects.ErrMembershipNotFound),
		errors.Is(err, auth.ErrUserNotFound), errors.Is(err, organizations.ErrGuardrailNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, organizations.ErrSlugTaken), errors.Is(err, organizations.ErrNotEmpty),
		errors.Is(err, auth.ErrLastAdmin), errors.Is(err, auth.ErrEmailTaken),
		errors.Is(err, organizations.ErrExternalMembersNotAllowed), errors.Is(err, organizations.ErrPrincipalHasOutsideAccess),
		errors.Is(err, organizations.ErrGuardrailSlugTaken):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, authz.ErrPermissionDenied), errors.Is(err, organizations.ErrDisabled),
		authz.IsDoorRefusal(err), errors.Is(err, auth.ErrForbidden):
		if errors.Is(err, authz.ErrPermissionDenied) {
			c, _ := auth.CallerFrom(r.Context())
			h.s.log.Warn("permission denied", "actor_type", c.Principal.Type, "actor_id", c.Principal.ID,
				"organization", chi.URLParam(r, "org"), "err", err)
		}
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, model.ErrConfirmationMismatch), errors.Is(err, model.ErrSlugInvalid),
		errors.Is(err, model.ErrNameEmpty), errors.Is(err, model.ErrNameTooLong), errors.Is(err, model.ErrNameInvalid),
		errors.Is(err, model.ErrDescriptionTooLong), errors.Is(err, auth.ErrSettingInvalid),
		errors.Is(err, auth.ErrFieldNotSupported), errors.Is(err, organizations.ErrPolicyExceedsInstance),
		errors.Is(err, authz.ErrRoleCannotBeHidden), errors.Is(err, organizations.ErrPrincipalOutOfScope),
		errors.Is(err, auth.ErrInvalidEmail), errors.Is(err, organizations.ErrGuardrailAllows),
		errors.Is(err, authz.ErrPermissionsInvalid):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		h.s.internalError(w, r, err)
	}
	return true
}

// writeProjects answers one page of projects narrowed by filter, each as GET
// /projects renders it for the caller: their roles there, whether they are a
// member, and the two-step requirement that binds them.
func (s *Server) writeProjects(w http.ResponseWriter, r *http.Request, filter store.ProjectFilter) {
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

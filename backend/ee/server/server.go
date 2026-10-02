// Package server is the enterprise routes: the /organizations tree, mounted
// into the open router through the Extension seam internal/server defines.
// cmd/hearthkey-server wires it in; no open package imports this one.
//
// Handlers here read the request, ask the organization service, and write the
// answer in the shapes internal/api defines, which is the public contract and
// the same for every build. Decisions are internal/authz's, asked through the
// service; the open server lends what only it can say through its Host.
package server

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	eeorgs "github.com/hearthkey/hearthkey-backend/ee/organizations"
	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/license"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/organizations"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
	"github.com/hearthkey/hearthkey-backend/internal/server"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// Routes is the organization routes, an internal/server Extension.
type Routes struct {
	orgs *eeorgs.Service
	lic  license.Manager
	log  *slog.Logger
}

var _ server.Extension = (*Routes)(nil)

// New builds the routes over the organization service and the licence, whose
// state an organization listing shows a banner from.
func New(orgs *eeorgs.Service, lic license.Manager, log *slog.Logger) *Routes {
	if lic == nil {
		lic = license.Community{}
	}
	if log == nil {
		log = slog.Default()
	}
	return &Routes{orgs: orgs, lic: lic, log: log}
}

// handlers is the routes with the open server's Host in hand.
type handlers struct {
	*Routes
	host server.Host
}

// Mount implements server.Extension. Every route here sits inside the open
// server's authenticated group.
func (rt *Routes) Mount(r chi.Router, host server.Host) {
	h := &handlers{Routes: rt, host: host}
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

// requireUser refuses a machine identity on a route that belongs to a person.
func requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, ok := auth.CallerFrom(r.Context()); !ok || !c.IsUser() {
			httpx.Fail(w, http.StatusForbidden, auth.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// access resolves the {org} segment and where the caller stands there, writing
// the refusal itself when the caller may not be told the organization exists
// or is turned away at its door.
func (h *handlers) access(w http.ResponseWriter, r *http.Request) (auth.Caller, eeorgs.Access, bool) {
	c, _ := auth.CallerFrom(r.Context())
	admin, err := h.host.IsInstanceAdmin(r)
	if err != nil {
		h.host.InternalError(w, r, err)
		return auth.Caller{}, eeorgs.Access{}, false
	}
	a, err := h.orgs.Access(r.Context(), c, chi.URLParam(r, "org"), admin)
	if h.fail(w, r, err) {
		return auth.Caller{}, eeorgs.Access{}, false
	}
	return c, a, true
}

// instanceAdminOrNotFound answers organization_not_found to anyone who is not
// an instance administrator, on the routes that are about organizations a
// non-administrator may not be told exist.
func (h *handlers) instanceAdminOrNotFound(w http.ResponseWriter, r *http.Request) (auth.Caller, bool) {
	c, _ := auth.CallerFrom(r.Context())
	admin, err := h.host.IsInstanceAdmin(r)
	if err != nil {
		h.host.InternalError(w, r, err)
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
// anybody else it is still their own. Beside them is the licence's state, for
// a banner an organization administrator who cannot read the licence page
// still sees.
func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	admin, err := h.host.IsInstanceAdmin(r)
	if err != nil {
		h.host.InternalError(w, r, err)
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
		h.host.InternalError(w, r, err)
		return
	}
	status, err := h.lic.Status(r.Context())
	if err != nil {
		h.host.InternalError(w, r, err)
		return
	}
	res := api.OrganizationListResponse{
		Organizations: make([]api.OrganizationResponse, 0, len(list.Rows)),
		License:       api.NewLicenseBannerResponse(status),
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

func organizationResponse(o eeorgs.Organization) api.OrganizationResponse {
	return api.NewOrganizationResponse(o.Organization, o.Standing, o.Counts, o.CreatedBy)
}

// create makes an organization for whoever holds the instance's
// organization: create, while the licence lets organizations grow.
func (h *handlers) create(w http.ResponseWriter, r *http.Request) {
	var req api.CreateOrganizationRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	may, err := authz.CanCreateOrganizations(r.Context(), h.host.InstanceGrants(), c.Principal)
	if err != nil {
		h.host.InternalError(w, r, err)
		return
	}
	in := eeorgs.CreateInput{Name: req.Name, Slug: req.Slug, Description: req.Description}
	if req.FirstAdmin != nil {
		in.FirstAdmin = eeorgs.FirstAdmin{Kind: req.FirstAdmin.Type, UserID: req.FirstAdmin.ID, Email: req.FirstAdmin.Email}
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
		link, err := h.host.Users().SendInvitation(r.Context(), c, *invited, req.SendMail)
		if h.host.UserError(w, r, err) {
			return
		}
		user, err := h.host.Users().Get(r.Context(), invited.ID)
		if h.host.UserError(w, r, err) {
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
func (h *handlers) get(w http.ResponseWriter, r *http.Request) {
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

func (h *handlers) patch(w http.ResponseWriter, r *http.Request) {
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
		httpx.Fail(w, http.StatusBadRequest, server.ErrNothingToChange)
		return
	}
	o, err := h.orgs.Update(r.Context(), c, a, eeorgs.Patch{Name: req.Name, Slug: req.Slug, Description: req.Description})
	if h.fail(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, organizationResponse(o))
}

func (h *handlers) delete(w http.ResponseWriter, r *http.Request) {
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
func (h *handlers) join(w http.ResponseWriter, r *http.Request) {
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

func (h *handlers) restore(w http.ResponseWriter, r *http.Request) {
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

func (h *handlers) purge(w http.ResponseWriter, r *http.Request) {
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
func (h *handlers) leave(w http.ResponseWriter, r *http.Request) {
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
func (h *handlers) projects(w http.ResponseWriter, r *http.Request) {
	_, a, ok := h.access(w, r)
	if !ok {
		return
	}
	if !a.InstanceAdmin && h.fail(w, r, a.Standing.Require(authz.SubjectOrganization, authz.ActionRead)) {
		return
	}
	id := a.Organization.ID
	h.host.WriteProjects(w, r, store.ProjectFilter{Organization: &id})
}

func (h *handlers) policy(w http.ResponseWriter, r *http.Request) {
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

func (h *handlers) patchPolicy(w http.ResponseWriter, r *http.Request) {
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
		httpx.Fail(w, http.StatusBadRequest, server.ErrNothingToChange)
		return
	}
	p, err := h.orgs.UpdatePolicy(r.Context(), c, a, eeorgs.PolicyPatch{
		RequireMFA:           req.RequireMFA,
		SessionIdleTimeout:   eeorgs.DurationPatch{Set: req.SessionIdleTimeout.Set, Seconds: req.SessionIdleTimeout.Value},
		SessionMaxLifetime:   eeorgs.DurationPatch{Set: req.SessionMaxLifetime.Set, Seconds: req.SessionMaxLifetime.Value},
		IdentityTokenTTL:     eeorgs.DurationPatch{Set: req.IdentityTokenTTL.Set, Seconds: req.IdentityTokenTTL.Value},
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
func (h *handlers) fail(w http.ResponseWriter, r *http.Request, err error) bool {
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
	case errors.Is(err, authz.ErrPermissionDenied), errors.Is(err, license.ErrRequired),
		errors.Is(err, authz.ErrMfaRequiredByOrganization), errors.Is(err, auth.ErrForbidden):
		if errors.Is(err, authz.ErrPermissionDenied) {
			c, _ := auth.CallerFrom(r.Context())
			h.log.Warn("permission denied", "actor_type", c.Principal.Type, "actor_id", c.Principal.ID,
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
		h.host.InternalError(w, r, err)
	}
	return true
}

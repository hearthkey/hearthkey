package server

import (
	"net/http"
	"strconv"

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

// Who holds what in an organization: its memberships, each carrying
// organization roles, organization privileges and the project roles and
// project privileges it applies in every project the organization owns; its
// custom roles, in the project grammar; and the explainer. The rows are the
// projects service's, as a project's are, and the permission asked is the
// organization's: read, create, delete or grant-privileges on the kind of
// principal a membership is about, and role: read, create, edit or delete.
// Granting at the organization needs grant-privileges there, with no subset
// comparison, so an administrator may give themselves project roles in the
// open: it is recorded, and every project shows it as inherited.
//
// None of these answers an instance administrator who has not joined beyond
// what any non-member gets: changing who holds what in an organization is
// done by joining it, which is recorded.

// mountAccess mounts the membership, role and permission routes.
func (h *orgHandlers) mountAccess(r chi.Router) {
	const ms = "/organizations/{org}/memberships"
	r.Get(ms, h.listMemberships)
	r.Post(ms, h.addMembership)
	r.Get(ms+"/{id}", h.getMembership)
	r.Patch(ms+"/{id}", h.patchMembership)
	r.Delete(ms+"/{id}", h.deleteMembership)
	r.Get(ms+"/{id}/privileges", h.listPrivileges)
	r.Post(ms+"/{id}/privileges", h.addPrivilege)
	r.Patch(ms+"/{id}/privileges/{slug}", h.patchPrivilege)
	r.Delete(ms+"/{id}/privileges/{slug}", h.deletePrivilege)

	const roles = "/organizations/{org}/roles"
	r.Get(roles, h.listRoles)
	r.Post(roles, h.createRole)
	r.Get(roles+"/{slug}", h.getRole)
	r.Patch(roles+"/{slug}", h.patchRole)
	r.Delete(roles+"/{slug}", h.deleteRole)

	r.Get("/organizations/{org}/permissions", h.permissions)
	r.Post("/organizations/{org}/permissions:check", h.checkPermissions)
}

// asks reports whether the caller's organization rules allow subject: action,
// writing the refusal when they do not.
func (h *orgHandlers) asks(w http.ResponseWriter, r *http.Request, a organizations.Access, subject authz.Subject, action authz.Action) bool {
	return !h.fail(w, r, a.Standing.Require(subject, action))
}

func (h *orgHandlers) listMemberships(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	_, a, ok := h.access(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	kind := q.Get("type")
	if kind != "" {
		if _, known := subjectFor(kind); !known {
			httpx.Fail(w, http.StatusBadRequest, auth.ErrFieldNotSupported.With(map[string]any{"field": "type"}))
			return
		}
	}
	filter := store.MembershipFilter{Search: q.Get("search"), Role: q.Get("role")}
	if raw := q.Get("external"); raw != "" {
		external, err := strconv.ParseBool(raw)
		if err != nil {
			httpx.Fail(w, http.StatusBadRequest, auth.ErrSettingInvalid.With(map[string]any{"setting": "external"}))
			return
		}
		filter.External = &external
	}
	// Reading each kind is a permission of its own, so the listing asks for
	// each kind it would return and refuses only when none may be read.
	allowed := false
	for _, k := range []string{string(model.PrincipalUser), string(model.PrincipalIdentity), model.SubjectGroup} {
		subject, _ := subjectFor(k)
		if (kind != "" && kind != k) || !a.Standing.Allowed(subject, authz.ActionRead) {
			continue
		}
		allowed = true
		switch k {
		case string(model.PrincipalUser):
			filter.Users = true
		case string(model.PrincipalIdentity):
			filter.Identities = true
		default:
			filter.Groups = true
		}
	}
	if !allowed {
		subject := authz.SubjectMember
		if kind != "" {
			subject, _ = subjectFor(kind)
		}
		h.fail(w, r, authz.Denied(subject, authz.ActionRead))
		return
	}
	list, err := h.s.projects.OrganizationMemberships(r.Context(), a.Organization.Ref(), filter, page)
	if err != nil {
		h.s.internalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewMembershipListResponse(list))
}

// addMembership gives a principal organization roles and, optionally,
// project roles in every project the organization owns. It needs create and
// grant-privileges on the kind of principal, and grows the organization, so
// it needs organizations on.
func (h *orgHandlers) addMembership(w http.ResponseWriter, r *http.Request) {
	var req api.MembershipRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	subject, known := subjectFor(req.Subject.Type)
	if !known {
		field := "subject"
		if req.Subject.Type == "" {
			field = "type"
		}
		httpx.Fail(w, http.StatusBadRequest, auth.ErrFieldNotSupported.With(map[string]any{"field": field}))
		return
	}
	for _, action := range []authz.Action{authz.ActionCreate, authz.ActionGrantPrivileges} {
		if !h.asks(w, r, a, subject, action) {
			return
		}
	}
	if len(req.Roles) == 0 {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	m, err := h.s.projects.AddOrganizationMembership(r.Context(), c, a.Organization.Ref(), projects.OrganizationMembershipInput{
		SubjectType: req.Subject.Type, SubjectID: req.Subject.ID,
		Roles: roleInputs(req.Roles), ProjectRoles: roleInputs(req.ProjectRoles),
	})
	if err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewMembershipResponse(m))
}

func (h *orgHandlers) getMembership(w http.ResponseWriter, r *http.Request) {
	_, _, m, ok := h.membership(w, r, authz.ActionRead)
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewMembershipResponse(m))
}

// patchMembership replaces the organization roles, the project roles, or both.
// It is a grant whichever way the sets move, so it asks for grant-privileges;
// whether organizations are on is asked only when it adds something.
func (h *orgHandlers) patchMembership(w http.ResponseWriter, r *http.Request) {
	var req api.PatchMembershipRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, m, ok := h.membership(w, r, authz.ActionGrantPrivileges)
	if !ok {
		return
	}
	if req.Roles == nil && req.ProjectRoles == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	updated, err := h.s.projects.SetOrganizationMembershipRoles(r.Context(), c, a.Organization.Ref(), m.ID,
		roleInputs(req.Roles), roleInputs(req.ProjectRoles))
	if err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewMembershipResponse(updated))
}

// deleteMembership takes a membership of the organization away, which
// organizations being off never refuses.
func (h *orgHandlers) deleteMembership(w http.ResponseWriter, r *http.Request) {
	c, a, m, ok := h.membership(w, r, authz.ActionDelete)
	if !ok {
		return
	}
	if err := h.s.projects.RemoveOrganizationMembership(r.Context(), c, a.Organization.Ref(), m.ID); err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// membership resolves the membership in the path and asks for one action on
// the kind of principal it is about. One the caller may not even read is one
// that is not there.
func (h *orgHandlers) membership(w http.ResponseWriter, r *http.Request, action authz.Action) (auth.Caller, organizations.Access, projects.Membership, bool) {
	c, a, ok := h.access(w, r)
	if !ok {
		return auth.Caller{}, organizations.Access{}, projects.Membership{}, false
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, projects.ErrMembershipNotFound)
		return auth.Caller{}, organizations.Access{}, projects.Membership{}, false
	}
	m, err := h.s.projects.OrganizationMembership(r.Context(), a.Organization.Ref(), id)
	if err != nil {
		h.s.membershipError(w, r, err)
		return auth.Caller{}, organizations.Access{}, projects.Membership{}, false
	}
	subject, known := subjectFor(m.Subject().Kind)
	if !known || !a.Standing.Allowed(subject, authz.ActionRead) {
		httpx.Fail(w, http.StatusNotFound, projects.ErrMembershipNotFound)
		return auth.Caller{}, organizations.Access{}, projects.Membership{}, false
	}
	if !h.asks(w, r, a, subject, action) {
		return auth.Caller{}, organizations.Access{}, projects.Membership{}, false
	}
	return c, a, m, true
}

func (h *orgHandlers) listPrivileges(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	_, _, m, ok := h.membership(w, r, authz.ActionRead)
	if !ok {
		return
	}
	list, err := h.s.projects.Privileges(r.Context(), m, page)
	if err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewPrivilegeListResponse(list))
}

// addPrivilege grants an organization privilege — creating projects or
// identities there — or, with the projects target, a project document applied
// in every project the organization owns.
func (h *orgHandlers) addPrivilege(w http.ResponseWriter, r *http.Request) {
	var req api.PrivilegeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _, m, ok := h.membership(w, r, authz.ActionGrantPrivileges)
	if !ok {
		return
	}
	p, err := h.s.projects.GrantPrivilege(r.Context(), c, m, projects.PrivilegeInput{
		Target: deref(req.Target), Slug: deref(req.Slug), Permissions: req.Permissions,
		IsTemporary: deref(req.IsTemporary), TemporaryMode: deref(req.TemporaryMode), TemporaryRange: deref(req.TemporaryRange),
	})
	if err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewPrivilegeResponse(p))
}

func (h *orgHandlers) patchPrivilege(w http.ResponseWriter, r *http.Request) {
	var req api.PrivilegeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _, m, ok := h.membership(w, r, authz.ActionGrantPrivileges)
	if !ok {
		return
	}
	if req.Target == nil && req.Slug == nil && req.Permissions == nil && req.IsTemporary == nil && req.TemporaryMode == nil && req.TemporaryRange == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	p, err := h.s.projects.PatchPrivilege(r.Context(), c, m, chi.URLParam(r, "slug"), privilegePatch(req))
	if err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewPrivilegeResponse(p))
}

func (h *orgHandlers) deletePrivilege(w http.ResponseWriter, r *http.Request) {
	c, _, m, ok := h.membership(w, r, authz.ActionGrantPrivileges)
	if !ok {
		return
	}
	if err := h.s.projects.RevokePrivilege(r.Context(), c, m, chi.URLParam(r, "slug")); err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listRoles answers with the organization's three roles, then its custom
// roles by slug, one paged sequence.
func (h *orgHandlers) listRoles(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	_, a, ok := h.access(w, r)
	if !ok || !h.asks(w, r, a, authz.SubjectRole, authz.ActionRead) {
		return
	}
	list, err := h.s.projects.OrganizationRoles(r.Context(), a.Organization.Ref(), r.URL.Query().Get("search"), page)
	if err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewRoleListResponse(list))
}

func (h *orgHandlers) getRole(w http.ResponseWriter, r *http.Request) {
	_, a, ok := h.access(w, r)
	if !ok || !h.asks(w, r, a, authz.SubjectRole, authz.ActionRead) {
		return
	}
	role, err := h.s.projects.OrganizationRole(r.Context(), a.Organization.Ref(), chi.URLParam(r, "slug"))
	if err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewRoleResponse(role))
}

// createRole writes a custom role of the organization in the project grammar,
// usable in its memberships' project roles and in every project it owns.
func (h *orgHandlers) createRole(w http.ResponseWriter, r *http.Request) {
	var req api.RoleRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, ok := h.access(w, r)
	if !ok || !h.asks(w, r, a, authz.SubjectRole, authz.ActionCreate) {
		return
	}
	if req.Hidden != nil {
		httpx.Fail(w, http.StatusBadRequest, auth.ErrFieldNotSupported.With(map[string]any{"field": "hidden"}))
		return
	}
	if req.Name == nil {
		httpx.Fail(w, http.StatusBadRequest, model.ErrNameEmpty)
		return
	}
	role, err := h.s.projects.CreateOrganizationRole(r.Context(), c, a.Organization.Ref(), projects.RoleInput{
		Slug: deref(req.Slug), Name: *req.Name, Description: deref(req.Description), Permissions: req.Permissions,
	})
	if err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewRoleResponse(role))
}

// patchRole changes a custom role of the organization. Its three roles are
// read-only and none can be hidden.
func (h *orgHandlers) patchRole(w http.ResponseWriter, r *http.Request) {
	var req api.RoleRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, ok := h.access(w, r)
	if !ok || !h.asks(w, r, a, authz.SubjectRole, authz.ActionEdit) {
		return
	}
	if req.Hidden != nil {
		httpx.Fail(w, http.StatusBadRequest, auth.ErrFieldNotSupported.With(map[string]any{"field": "hidden"}))
		return
	}
	if req.Slug == nil && req.Name == nil && req.Description == nil && req.Permissions == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	role, err := h.s.projects.PatchOrganizationRole(r.Context(), c, a.Organization.Ref(), chi.URLParam(r, "slug"), projects.RolePatch{
		Slug: req.Slug, Name: req.Name, Description: req.Description, Permissions: req.Permissions,
	})
	if err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewRoleResponse(role))
}

func (h *orgHandlers) deleteRole(w http.ResponseWriter, r *http.Request) {
	c, a, ok := h.access(w, r)
	if !ok || !h.asks(w, r, a, authz.SubjectRole, authz.ActionDelete) {
		return
	}
	if err := h.s.projects.DeleteOrganizationRole(r.Context(), c, a.Organization.Ref(), chi.URLParam(r, "slug")); err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// permissions answers with the caller's own resolved organization rules: what
// their organization roles and privileges allow there, and the roles.
func (h *orgHandlers) permissions(w http.ResponseWriter, r *http.Request) {
	_, a, ok := h.access(w, r)
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewOrganizationPermissionsResponse(a.Standing))
}

// checkPermissions answers why a principal can or cannot do something at the
// organization. It is a read about somebody else, so it needs member: read.
func (h *orgHandlers) checkPermissions(w http.ResponseWriter, r *http.Request) {
	var req api.CheckRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	_, a, ok := h.access(w, r)
	if !ok || !h.asks(w, r, a, authz.SubjectMember, authz.ActionRead) {
		return
	}
	decision, rules, err := h.s.projects.CheckOrganization(r.Context(), a.Organization.ID, projects.CheckInput{
		SubjectType: req.Subject.Type, SubjectID: req.Subject.ID, On: req.On, Action: req.Action,
		Environment: req.Environment, SecretPath: req.SecretPath, SecretName: req.SecretName,
	})
	if err != nil {
		h.s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewOrganizationCheckResponse(decision, rules))
}

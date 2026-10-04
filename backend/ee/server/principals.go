package server

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	eeorgs "github.com/hearthkey/hearthkey/backend/ee/organizations"
	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/organizations"
	"github.com/hearthkey/hearthkey/backend/internal/server"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// An organization's people, machine identities and groups are the instance's
// routes scoped to it: the organization is a filter on what they read and the
// owner of what they create. Each resolves the organization and the caller's
// standing there first — a stranger is told the organization does not exist,
// the door is asked — then asks the organization's permission for what it
// does, and then reads and writes through the open services, or hands the
// request to the open handler once it has settled that the {id} is the
// organization's own. An instance administrator uses them all without
// joining, because the instance's administrators manage every account; none
// of it reaches a secret.

// mountPrincipals mounts the scoped routes and the transfers.
func (h *handlers) mountPrincipals(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(requireUser)
		const users = "/organizations/{org}/users"
		r.Get(users, h.listUsers)
		r.Post(users, h.inviteUser)
		r.Get(users+"/{id}", h.getUser)
		r.Patch(users+"/{id}", h.patchUser)
		r.Delete(users+"/{id}", h.accountAction(authz.ActionDelete, func(o server.OpenHandlers) http.HandlerFunc { return o.DeleteUser }))
		r.Post(users+"/{id}:resend-invite", h.accountAction(authz.ActionEdit, func(o server.OpenHandlers) http.HandlerFunc { return o.ResendInvite }))
		r.Post(users+"/{id}:reset-password", h.accountAction(authz.ActionEdit, func(o server.OpenHandlers) http.HandlerFunc { return o.ResetPassword }))
		r.Post(users+"/{id}:reset-mfa", h.accountAction(authz.ActionEdit, func(o server.OpenHandlers) http.HandlerFunc { return o.ResetMFA }))

		const ids = "/organizations/{org}/identities"
		r.Get(ids, h.listIdentities)
		r.Post(ids, h.createIdentity)
		r.Get(ids+"/{id}", h.getIdentity)
		r.Patch(ids+"/{id}", h.patchIdentity)
		r.Post(ids+"/{id}/rotate", h.rotateIdentity)
		r.Delete(ids+"/{id}", h.deleteIdentity)

		const groups = "/organizations/{org}/groups"
		r.Get(groups, h.listGroups)
		r.Post(groups, h.createGroup)
		r.Get(groups+"/{id}", h.groupAction(authz.ActionRead, func(o server.OpenHandlers) http.HandlerFunc { return o.GetGroup }))
		r.Patch(groups+"/{id}", h.groupAction(authz.ActionEdit, func(o server.OpenHandlers) http.HandlerFunc { return o.PatchGroup }))
		r.Delete(groups+"/{id}", h.groupAction(authz.ActionDelete, func(o server.OpenHandlers) http.HandlerFunc { return o.DeleteGroup }))
		r.Get(groups+"/{id}/members", h.groupAction(authz.ActionRead, func(o server.OpenHandlers) http.HandlerFunc { return o.ListGroupMembers }))
		r.Post(groups+"/{id}/members", h.groupAction(authz.ActionEdit, func(o server.OpenHandlers) http.HandlerFunc { return o.AddGroupMember }))
		r.Delete(groups+"/{id}/members/{memberId}", h.groupAction(authz.ActionEdit, func(o server.OpenHandlers) http.HandlerFunc { return o.RemoveGroupMember }))

		// Moving a principal between the instance and an organization is an
		// instance administrator's alone.
		r.Post("/users/{id}:transfer", h.transferUser)
		r.Post("/identities/{id}:transfer", h.transferIdentity)
		r.Post("/groups/{id}:transfer", h.transferGroup)
	})
}

// scoped resolves the organization, its door and the caller's standing, and
// asks for subject: action there. An instance administrator holds every one.
func (h *handlers) scoped(w http.ResponseWriter, r *http.Request, subject authz.Subject, action authz.Action) (auth.Caller, eeorgs.Access, bool) {
	c, a, ok := h.access(w, r)
	if !ok {
		return auth.Caller{}, eeorgs.Access{}, false
	}
	if !a.InstanceAdmin && h.fail(w, r, a.Standing.Require(subject, action)) {
		return auth.Caller{}, eeorgs.Access{}, false
	}
	return c, a, true
}

// growing refuses a write that grows an organization while the licence does
// not let organizations grow.
func (h *handlers) growing(w http.ResponseWriter) bool {
	if !h.lic.OrganizationsEnabled() {
		httpx.Fail(w, http.StatusForbidden, organizations.LicenseRequired())
		return false
	}
	return true
}

// fullView says whether the caller sees what only an organization's
// administrators and the instance's do of its people: when they last signed
// in, when an invitation runs out, their groups and what they may create.
func fullView(a eeorgs.Access) bool {
	return a.InstanceAdmin || a.Standing.Allowed(authz.SubjectMember, authz.ActionEdit)
}

// pathID reads {id}, answering notFound for anything that is not a UUID.
func pathID(w http.ResponseWriter, r *http.Request, notFound error) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, notFound)
		return uuid.Nil, false
	}
	return id, true
}

func (h *handlers) listUsers(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	_, a, ok := h.scoped(w, r, authz.SubjectMember, authz.ActionRead)
	if !ok {
		return
	}
	q := r.URL.Query()
	f := store.OrganizationUserFilter{Status: model.UserStatus(q.Get("status")), Search: q.Get("search")}
	if ext := q.Get("external"); ext != "" {
		v, err := strconv.ParseBool(ext)
		if err != nil {
			httpx.Fail(w, http.StatusBadRequest, auth.ErrSettingInvalid.With(map[string]any{"setting": "external"}))
			return
		}
		f.External = &v
	}
	list, err := h.host.Users().ListOrganization(r.Context(), a.Organization.ID, f, page)
	if err != nil {
		if errors.Is(err, auth.ErrUserStatusInvalid) {
			httpx.Fail(w, http.StatusBadRequest, err)
			return
		}
		h.host.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewOrganizationUserListResponse(list, fullView(a)))
}

// inviteUser invites a person the organization will own, with their home
// membership carrying orgRole. Everything POST /users checks is checked, and
// the groups and projects it names are held to the organization by the same
// confinement every membership is.
func (h *handlers) inviteUser(w http.ResponseWriter, r *http.Request) {
	var req api.InviteOrganizationUserRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	_, a, ok := h.scoped(w, r, authz.SubjectMember, authz.ActionCreate)
	if !ok || !h.growing(w) {
		return
	}
	if req.InstanceRole != nil {
		httpx.Fail(w, http.StatusBadRequest, auth.ErrFieldNotSupported.With(map[string]any{"field": "instanceRole"}))
		return
	}
	ref := a.Organization.Ref()
	user, link, ok := h.host.InviteUser(w, r, auth.InviteInput{
		Email: req.Email, Organization: &ref, OrganizationRole: req.OrgRole, Groups: req.Groups, SendMail: req.SendMail,
	}, req.Projects)
	if !ok {
		return
	}
	got, err := h.host.Users().GetInOrganization(r.Context(), a.Organization.ID, user.ID)
	if h.host.UserError(w, r, err) {
		return
	}
	got.InviteExpiresAt = &link.ExpiresAt
	httpx.JSON(w, http.StatusCreated, api.NewOrganizationInviteResponse(got, link))
}

func (h *handlers) getUser(w http.ResponseWriter, r *http.Request) {
	_, a, ok := h.scoped(w, r, authz.SubjectMember, authz.ActionRead)
	if !ok {
		return
	}
	id, ok := pathID(w, r, auth.ErrUserNotFound)
	if !ok {
		return
	}
	got, err := h.host.Users().GetInOrganization(r.Context(), a.Organization.ID, id)
	if h.host.UserError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewOrganizationUserResponse(got, fullView(a)))
}

// ownAccount loads one of the organization's people for an account action
// and refuses an external member's: their account is the instance's, and only
// its administrators change it.
func (h *handlers) ownAccount(w http.ResponseWriter, r *http.Request, a eeorgs.Access, action authz.Action) (uuid.UUID, bool) {
	id, ok := pathID(w, r, auth.ErrUserNotFound)
	if !ok {
		return uuid.Nil, false
	}
	target, err := h.host.Users().GetInOrganization(r.Context(), a.Organization.ID, id)
	if h.host.UserError(w, r, err) {
		return uuid.Nil, false
	}
	if target.External && !a.InstanceAdmin {
		h.fail(w, r, authz.Denied(authz.SubjectMember, action))
		return uuid.Nil, false
	}
	return id, true
}

func (h *handlers) patchUser(w http.ResponseWriter, r *http.Request) {
	var req api.PatchUserRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, ok := h.scoped(w, r, authz.SubjectMember, authz.ActionEdit)
	if !ok {
		return
	}
	if req.InstanceRole != nil {
		httpx.Fail(w, http.StatusBadRequest, auth.ErrFieldNotSupported.With(map[string]any{"field": "instanceRole"}))
		return
	}
	if req.Status == nil && req.FirstName == nil && req.LastName == nil && req.Email == nil {
		httpx.Fail(w, http.StatusBadRequest, server.ErrNothingToChange)
		return
	}
	id, ok := h.ownAccount(w, r, a, authz.ActionEdit)
	if !ok {
		return
	}
	if _, err := h.host.Users().Patch(r.Context(), c, id, auth.UserPatch{
		Status: req.Status, FirstName: req.FirstName, LastName: req.LastName, Email: req.Email,
	}); h.host.UserError(w, r, err) {
		return
	}
	got, err := h.host.Users().GetInOrganization(r.Context(), a.Organization.ID, id)
	if h.host.UserError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewOrganizationUserResponse(got, true))
}

// accountAction is an account action on one of the organization's own
// people — delete, a fresh invitation, a reset link, a two-step reset —
// answered by the open handler once the person is settled as the
// organization's.
func (h *handlers) accountAction(action authz.Action, pick func(server.OpenHandlers) http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, a, ok := h.scoped(w, r, authz.SubjectMember, action)
		if !ok {
			return
		}
		if _, ok := h.ownAccount(w, r, a, action); !ok {
			return
		}
		pick(h.host.OpenHandlers())(w, r)
	}
}

// The identities an organization owns are managed by whoever made each one,
// and by whoever holds the organization's identity permission for what they
// are doing; the open identity service's filter answers both, narrowed to the
// organization. An identity outside it is identity_not_found.

func (h *handlers) listIdentities(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	list, err := h.host.Identities().ListIdentities(r.Context(), c, r.URL.Query().Get("search"), store.OwnedBy(a.Organization.ID), page)
	if h.host.IdentityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewIdentityListResponse(list))
}

func (h *handlers) createIdentity(w http.ResponseWriter, r *http.Request) {
	var req api.IdentityRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, ok := h.scoped(w, r, authz.SubjectIdentity, authz.ActionCreate)
	if !ok || !h.growing(w) {
		return
	}
	ref := a.Organization.Ref()
	i, secret, err := h.host.Identities().CreateIdentity(r.Context(), c, req.Name, &ref)
	if h.host.IdentityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewIdentityCreatedResponse(i, secret))
}

func (h *handlers) getIdentity(w http.ResponseWriter, r *http.Request) {
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, auth.ErrIdentityNotFound)
	if !ok {
		return
	}
	i, err := h.host.Identities().GetIdentity(r.Context(), c, id, store.OwnedBy(a.Organization.ID))
	if h.host.IdentityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewIdentityResponse(i))
}

func (h *handlers) patchIdentity(w http.ResponseWriter, r *http.Request) {
	var req api.PatchIdentityRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, auth.ErrIdentityNotFound)
	if !ok {
		return
	}
	if req.Name == nil {
		httpx.Fail(w, http.StatusBadRequest, server.ErrNothingToChange)
		return
	}
	i, err := h.host.Identities().UpdateIdentity(r.Context(), c, id, store.OwnedBy(a.Organization.ID), req.Name)
	if h.host.IdentityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewIdentityResponse(i))
}

func (h *handlers) rotateIdentity(w http.ResponseWriter, r *http.Request) {
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, auth.ErrIdentityNotFound)
	if !ok {
		return
	}
	i, secret, err := h.host.Identities().RotateIdentitySecret(r.Context(), c, id, store.OwnedBy(a.Organization.ID))
	if h.host.IdentityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewIdentityCreatedResponse(i, secret))
}

func (h *handlers) deleteIdentity(w http.ResponseWriter, r *http.Request) {
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, auth.ErrIdentityNotFound)
	if !ok {
		return
	}
	if h.host.IdentityError(w, r, h.host.Identities().DeleteIdentity(r.Context(), c, id, store.OwnedBy(a.Organization.ID))) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listGroups(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	_, a, ok := h.scoped(w, r, authz.SubjectGroups, authz.ActionRead)
	if !ok {
		return
	}
	list, err := h.host.Users().Groups(r.Context(), store.GroupFilter{Search: r.URL.Query().Get("search"), Owner: store.OwnedBy(a.Organization.ID)}, page)
	if h.host.GroupError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewGroupListResponse(list))
}

// createGroup makes a group the organization owns. It holds nothing on the
// instance, so an instance role is principal_out_of_scope.
func (h *handlers) createGroup(w http.ResponseWriter, r *http.Request) {
	var req api.GroupRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, ok := h.scoped(w, r, authz.SubjectGroups, authz.ActionCreate)
	if !ok || !h.growing(w) {
		return
	}
	ref := a.Organization.Ref()
	group, err := h.host.Users().CreateGroup(r.Context(), c, auth.GroupInput{
		Name: req.Name, Slug: req.Slug, Description: req.Description, InstanceRole: req.InstanceRole, Organization: &ref,
	})
	if h.host.GroupError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewGroupResponse(group))
}

// groupAction is a read or a write on one of the organization's groups,
// answered by the open handler once the group is settled as the
// organization's: one it does not own is group_not_found.
func (h *handlers) groupAction(action authz.Action, pick func(server.OpenHandlers) http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, a, ok := h.scoped(w, r, authz.SubjectGroups, action)
		if !ok {
			return
		}
		id, ok := pathID(w, r, auth.ErrGroupNotFound)
		if !ok {
			return
		}
		group, err := h.host.Users().Group(r.Context(), id)
		if h.host.GroupError(w, r, err) {
			return
		}
		if group.OrganizationID == nil || *group.OrganizationID != a.Organization.ID {
			httpx.Fail(w, http.StatusNotFound, auth.ErrGroupNotFound)
			return
		}
		pick(h.host.OpenHandlers())(w, r)
	}
}

// Transfers move a principal between the instance and an organization. They
// are an instance administrator's alone; anybody else is refused as the
// instance's people, identity and group routes refuse them.

// transferBody reads {organizationId}: the organization to move into, or null
// for out to the instance. A body that names neither changes nothing.
func (h *handlers) transferBody(w http.ResponseWriter, r *http.Request, subject authz.Subject) (auth.Caller, *uuid.UUID, bool) {
	var req api.TransferRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return auth.Caller{}, nil, false
	}
	c, _ := auth.CallerFrom(r.Context())
	admin, err := h.host.IsInstanceAdmin(r)
	if err != nil {
		h.host.InternalError(w, r, err)
		return auth.Caller{}, nil, false
	}
	if !admin {
		h.fail(w, r, authz.Denied(subject, authz.ActionEdit))
		return auth.Caller{}, nil, false
	}
	if !req.OrganizationID.Set {
		httpx.Fail(w, http.StatusBadRequest, server.ErrNothingToChange)
		return auth.Caller{}, nil, false
	}
	if req.OrganizationID.Value == nil {
		return c, nil, true
	}
	id, err := uuid.Parse(*req.OrganizationID.Value)
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, organizations.ErrNotFound)
		return auth.Caller{}, nil, false
	}
	return c, &id, true
}

// transferError writes the answer for a refused transfer and reports whether
// it wrote one.
func (h *handlers) transferError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, store.ErrUnchanged):
		httpx.Fail(w, http.StatusBadRequest, server.ErrNothingToChange)
	case errors.Is(err, organizations.ErrPrincipalHasOutsideAccess), errors.Is(err, organizations.ErrExternalMembersNotAllowed):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, organizations.ErrPrincipalOutOfScope):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		h.fail(w, r, err)
	}
	return true
}

func (h *handlers) transferUser(w http.ResponseWriter, r *http.Request) {
	c, to, ok := h.transferBody(w, r, authz.SubjectMember)
	if !ok {
		return
	}
	id, ok := pathID(w, r, auth.ErrUserNotFound)
	if !ok {
		return
	}
	user, err := h.host.Users().Get(r.Context(), id)
	if h.host.UserError(w, r, err) {
		return
	}
	subject := model.PrincipalSubject(model.Principal{Type: model.PrincipalUser, ID: id})
	if h.transferError(w, r, h.orgs.Transfer(r.Context(), c, subject, user.OrganizationID, to)) {
		return
	}
	user, err = h.host.Users().Get(r.Context(), id)
	if h.host.UserError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewAdminUserResponse(user))
}

func (h *handlers) transferIdentity(w http.ResponseWriter, r *http.Request) {
	c, to, ok := h.transferBody(w, r, authz.SubjectIdentity)
	if !ok {
		return
	}
	id, ok := pathID(w, r, auth.ErrIdentityNotFound)
	if !ok {
		return
	}
	i, err := h.host.Identities().GetIdentity(r.Context(), c, id, store.OwnerFilter{})
	if h.host.IdentityError(w, r, err) {
		return
	}
	subject := model.PrincipalSubject(model.Principal{Type: model.PrincipalIdentity, ID: id})
	if h.transferError(w, r, h.orgs.Transfer(r.Context(), c, subject, i.OrganizationID, to)) {
		return
	}
	i, err = h.host.Identities().GetIdentity(r.Context(), c, id, store.OwnerFilter{})
	if h.host.IdentityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewIdentityResponse(i))
}

func (h *handlers) transferGroup(w http.ResponseWriter, r *http.Request) {
	c, to, ok := h.transferBody(w, r, authz.SubjectGroups)
	if !ok {
		return
	}
	id, ok := pathID(w, r, auth.ErrGroupNotFound)
	if !ok {
		return
	}
	group, err := h.host.Users().Group(r.Context(), id)
	if h.host.GroupError(w, r, err) {
		return
	}
	if h.transferError(w, r, h.orgs.Transfer(r.Context(), c, model.GroupSubject(id), group.OrganizationID, to)) {
		return
	}
	group, err = h.host.Users().Group(r.Context(), id)
	if h.host.GroupError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewGroupResponse(group))
}

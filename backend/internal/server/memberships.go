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
	"github.com/hearthkey/hearthkey-backend/internal/license"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/organizations"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// Who may reach a project. A membership is about one kind of principal, and
// which permission the route asks for follows from that kind: member for a
// person, identity for a machine, groups for a group. Changing the roles on
// one changes what somebody else may do, so it asks for grant-privileges as
// well, which only an administrator holds by default.

// membershipSubject is the subject of a membership route: which kind of
// principal it is about, and therefore which permission it asks for.
type membershipSubject struct {
	kind    string
	subject authz.Subject
}

// membershipSubjects are the three kinds, in the order a listing returns them.
var membershipSubjects = []membershipSubject{
	{string(model.PrincipalUser), authz.SubjectMember},
	{string(model.PrincipalIdentity), authz.SubjectIdentity},
	{projects.SubjectGroup, authz.SubjectGroups},
}

// SubjectFor returns the permission subject that governs one kind of
// principal — member for a person, identity for a machine, groups for a group,
// at a project and at an organization alike — and whether this server knows
// the kind at all.
func SubjectFor(kind string) (authz.Subject, bool) {
	return subjectFor(kind)
}

// subjectFor is SubjectFor.
func subjectFor(kind string) (authz.Subject, bool) {
	for _, s := range membershipSubjects {
		if s.kind == kind {
			return s.subject, true
		}
	}
	return "", false
}

// listMemberships answers with the memberships of the kinds asked for that
// the caller may read. With no ?type= it is every kind they may read, which
// is how a client asks for "everybody who can reach this project". ?search=
// narrows by the principal's name and ?role= by a role slug held directly or
// through a group; a slug nobody holds is an empty page, not an error.
func (s *Server) listMemberships(w http.ResponseWriter, r *http.Request) {
	perm, ok := s.authorize(w, r)
	if !ok {
		return
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	kind := r.URL.Query().Get("type")
	if kind != "" {
		if _, known := subjectFor(kind); !known {
			httpx.Fail(w, http.StatusBadRequest, auth.ErrFieldNotSupported.With(map[string]any{"field": "type"}))
			return
		}
	}
	// Reading a kind of membership is a permission of its own, so a listing
	// asks for each kind it would return and refuses only when the caller may
	// read none of them.
	filter := store.MembershipFilter{Search: r.URL.Query().Get("search"), Role: r.URL.Query().Get("role")}
	allowed := false
	for _, sub := range membershipSubjects {
		if kind != "" && kind != sub.kind {
			continue
		}
		if !perm.may(sub.subject, authz.ActionRead) {
			continue
		}
		allowed = true
		switch sub.kind {
		case string(model.PrincipalUser):
			filter.Users = true
		case string(model.PrincipalIdentity):
			filter.Identities = true
		case projects.SubjectGroup:
			filter.Groups = true
		}
	}
	if !allowed {
		subject := authz.SubjectMember
		if kind != "" {
			subject, _ = subjectFor(kind)
		}
		s.denied(w, r, perm, subject, authz.ActionRead)
		return
	}
	list, err := s.projects.Memberships(r.Context(), perm.project.ID, filter, page)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewMembershipListResponse(list))
}

// getMembership answers with one membership. Reading it is the permission of
// the kind of principal it is about, so a membership the caller may not read
// is one that is not there.
func (s *Server) getMembership(w http.ResponseWriter, r *http.Request) {
	_, m, ok := s.membership(w, r, authz.ActionRead)
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewMembershipResponse(m))
}

// addMembership gives a principal access to the project. It needs create on
// the kind of principal and grant-privileges as well, because the request
// names the roles they arrive with, and handing out a role is what
// grant-privileges is.
func (s *Server) addMembership(w http.ResponseWriter, r *http.Request) {
	var req api.MembershipRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	perm, ok := s.authorize(w, r)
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
		if !perm.may(subject, action) {
			s.denied(w, r, perm, subject, action)
			return
		}
	}
	if req.ProjectRoles != nil {
		// Project roles are what an organization's membership applies in its
		// projects; a project's own membership holds roles.
		httpx.Fail(w, http.StatusBadRequest, auth.ErrFieldNotSupported.With(map[string]any{"field": "projectRoles"}))
		return
	}
	if len(req.Roles) == 0 {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	m, err := s.projects.AddMembership(r.Context(), perm.caller, perm.project.ID, projects.MembershipInput{
		SubjectType: req.Subject.Type, SubjectID: req.Subject.ID, Roles: RoleInputs(req.Roles),
	})
	if err != nil {
		s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewMembershipResponse(m))
}

// patchMembership replaces the roles a membership carries. It is a grant,
// whichever way the set moves, so it asks for grant-privileges.
func (s *Server) patchMembership(w http.ResponseWriter, r *http.Request) {
	var req api.PatchMembershipRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	perm, m, ok := s.membership(w, r, authz.ActionGrantPrivileges)
	if !ok {
		return
	}
	if req.ProjectRoles != nil {
		httpx.Fail(w, http.StatusBadRequest, auth.ErrFieldNotSupported.With(map[string]any{"field": "projectRoles"}))
		return
	}
	if len(req.Roles) == 0 {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	updated, err := s.projects.SetMembershipRoles(r.Context(), perm.caller, perm.project.ID, m.ID, RoleInputs(req.Roles))
	if err != nil {
		s.membershipError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewMembershipResponse(updated))
}

// deleteMembership takes a principal's access away. It takes effect on their
// next request.
func (s *Server) deleteMembership(w http.ResponseWriter, r *http.Request) {
	perm, m, ok := s.membership(w, r, authz.ActionDelete)
	if !ok {
		return
	}
	if err := s.projects.RemoveMembership(r.Context(), perm.caller, perm.project.ID, m.ID); err != nil {
		s.membershipError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// membership resolves the membership in the path and asks for one action on
// the kind of principal it is about. A membership the caller may not even read
// is one that is not there, so nobody learns who is in a project by asking for
// ids. One the project inherits from its organization can be read here and is
// changed only there, so any other action on it is membership_inherited.
func (s *Server) membership(w http.ResponseWriter, r *http.Request, action authz.Action) (permission, projects.Membership, bool) {
	perm, ok := s.authorize(w, r)
	if !ok {
		return permission{}, projects.Membership{}, false
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, projects.ErrMembershipNotFound)
		return permission{}, projects.Membership{}, false
	}
	m, err := s.projects.Membership(r.Context(), perm.project.ID, id)
	if err != nil {
		s.membershipError(w, r, err)
		return permission{}, projects.Membership{}, false
	}
	subject, known := subjectFor(m.Subject().Kind)
	if !known {
		s.internalError(w, r, errors.New("membership of an unknown kind of principal"))
		return permission{}, projects.Membership{}, false
	}
	if !perm.may(subject, authz.ActionRead) {
		httpx.Fail(w, http.StatusNotFound, projects.ErrMembershipNotFound)
		return permission{}, projects.Membership{}, false
	}
	if m.Inherited && action != authz.ActionRead {
		httpx.Fail(w, http.StatusConflict, projects.Inherited(m))
		return permission{}, projects.Membership{}, false
	}
	if !perm.may(subject, action) {
		s.denied(w, r, perm, subject, action)
		return permission{}, projects.Membership{}, false
	}
	return perm, m, true
}

// RoleInputs turns the roles a request asks for into what the service reads.
// A nil list stays nil, which is how an absent set is told from an empty one.
func RoleInputs(roles []api.RoleAssignmentRequest) []projects.RoleAssignmentInput {
	if roles == nil {
		return nil
	}
	out := make([]projects.RoleAssignmentInput, 0, len(roles))
	for _, r := range roles {
		out = append(out, projects.RoleAssignmentInput{
			Role: r.Role, CustomRoleID: r.CustomRoleID,
			IsTemporary: deref(r.IsTemporary), TemporaryMode: deref(r.TemporaryMode), TemporaryRange: deref(r.TemporaryRange),
		})
	}
	return out
}

// membershipError writes the response for a membership failure. Every caller
// has already decided that there is one, unlike the project and user handlers
// where the same switch also answers the happy path.
func (s *Server) membershipError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case err == nil:
		return
	case errors.Is(err, projects.ErrMembershipNotFound), errors.Is(err, auth.ErrUserNotFound),
		errors.Is(err, auth.ErrIdentityNotFound), errors.Is(err, auth.ErrGroupNotFound),
		errors.Is(err, authz.ErrRoleNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, projects.ErrMembershipExists), errors.Is(err, auth.ErrLastAdmin),
		errors.Is(err, model.ErrExternalMembersNotAllowed), errors.Is(err, projects.ErrMembershipInherited):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, auth.ErrFieldNotSupported), errors.Is(err, model.ErrPrincipalOutOfScope),
		errors.Is(err, auth.ErrSettingInvalid):
		httpx.Fail(w, http.StatusBadRequest, err)
	case errors.Is(err, authz.ErrPermissionDenied), errors.Is(err, license.ErrRequired):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, projects.ErrProjectNotFound), errors.Is(err, organizations.ErrNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	default:
		// A role or a temporary range the body named is answered where those
		// codes live, which is also where a validation failure ends up.
		s.roleError(w, r, err)
	}
}

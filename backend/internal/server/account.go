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
	"github.com/hearthkey/hearthkey/backend/internal/projects"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// getAccount answers with the caller's own record and what they can reach.
func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	account, err := s.users.Account(r.Context(), c)
	if s.userError(w, r, err) {
		return
	}
	mine, roles, ok := s.accountProjects(w, r, c)
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewAccountResponse(account, mine, roles))
}

// accountProjects reads the projects the caller belongs to and the roles they
// hold in each, which is the read-only half of the account page.
func (s *Server) accountProjects(w http.ResponseWriter, r *http.Request, c auth.Caller) ([]projects.Project, map[uuid.UUID]authz.Standing, bool) {
	all, err := s.projects.List(r.Context(), store.ProjectFilter{MemberOf: &c.Principal}, httpx.Page{Limit: httpx.MaxLimit})
	if err != nil {
		s.internalError(w, r, err)
		return nil, nil, false
	}
	mine := all.Rows
	ids := make([]uuid.UUID, 0, len(mine))
	for _, p := range mine {
		ids = append(ids, p.ID)
	}
	roles, err := s.projects.RolesOf(r.Context(), c.Principal, ids)
	if err != nil {
		s.internalError(w, r, err)
		return nil, nil, false
	}
	return mine, roles, true
}

// patchAccount changes the caller's names, display name or language. An
// empty display name or locale clears it.
func (s *Server) patchAccount(w http.ResponseWriter, r *http.Request) {
	var req api.PatchAccountRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if req.FirstName == nil && req.LastName == nil && req.DisplayName == nil && req.Locale == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	account, err := s.users.UpdateAccount(r.Context(), c, auth.AccountPatch{
		FirstName: req.FirstName, LastName: req.LastName, DisplayName: req.DisplayName, Locale: req.Locale,
	})
	if s.userError(w, r, err) {
		return
	}
	mine, roles, ok := s.accountProjects(w, r, c)
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewAccountResponse(account, mine, roles))
}

// startEmailChange sends a confirmation link to a new address and a notice to
// the old one. 409 mail_not_configured where there is no relay: an
// administrator changes the address instead.
func (s *Server) startEmailChange(w http.ResponseWriter, r *http.Request) {
	var req api.EmailChangeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	pending, err := s.users.StartEmailChange(r.Context(), c, req.NewEmail, req.CurrentPassword, s.clientAddr(r))
	var limited *auth.RateLimitedError
	switch {
	case errors.As(err, &limited):
		rateLimited(w, retryAfterSeconds(limited.RetryAfter))
	case errors.Is(err, auth.ErrInvalidCredentials):
		httpx.Fail(w, http.StatusUnauthorized, errCurrentPasswordWrong)
	case err != nil:
		s.userError(w, r, err)
	default:
		httpx.JSON(w, http.StatusAccepted, api.NewPendingEmailChangeResponse(pending))
	}
}

// confirmEmailChange spends the link. The token in the body is the whole
// credential, as it is for an invitation or a reset, so the route is outside
// requireAuth: the person may be reading the message anywhere.
func (s *Server) confirmEmailChange(w http.ResponseWriter, r *http.Request) {
	var req api.ConfirmEmailChangeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if s.userError(w, r, s.users.ConfirmEmailChange(r.Context(), req.Token)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cancelEmailChange withdraws an outstanding request. Having none answers the
// same way, so the control can always be offered.
func (s *Server) cancelEmailChange(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	if s.userError(w, r, s.users.CancelEmailChange(r.Context(), c)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listSessions answers with every live session of the caller.
func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	list, err := s.users.Sessions(r.Context(), c)
	if s.userError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewSessionListResponse(list))
}

// revokeSession signs one session out. Revoking the calling one clears the
// cookie it arrived on, so the browser is not left holding a dead session.
func (s *Server) revokeSession(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		// An id that is not a UUID is the same answer as one that is not
		// theirs: nobody learns which sessions exist.
		httpx.Fail(w, http.StatusNotFound, auth.ErrSessionNotFound)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if s.userError(w, r, s.users.RevokeSession(r.Context(), c, id)) {
		return
	}
	if id == c.Token.ID && authenticatedByCookie(r.Context()) {
		clearSessionCookie(w, r)
	}
	w.WriteHeader(http.StatusNoContent)
}

// revokeOtherSessions signs out everywhere else, keeping this session.
func (s *Server) revokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	revoked, err := s.users.RevokeOtherSessions(r.Context(), c)
	if s.userError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.RevokedSessionsResponse{Revoked: revoked})
}

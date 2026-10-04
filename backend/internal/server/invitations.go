package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// getInvitation describes a link. It needs no session: the token is the
// credential.
func (s *Server) getInvitation(w http.ResponseWriter, r *http.Request) {
	inv, err := s.users.Invitation(r.Context(), chi.URLParam(r, "token"))
	// Describing a link neither spends it nor issues one, so only a link
	// that will not resolve is worth a count here.
	s.countInvitationSpent("", err)
	if s.userError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewInvitationResponse(inv))
}

// acceptInvitation spends a link: names, a first password, and a session, so
// the person lands signed in rather than at the login page. It answers a login
// result, because an instance that requires a second step asks this account
// for one too, before there is a session.
func (s *Server) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var req api.AcceptInvitationRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.users.Accept(r.Context(), chi.URLParam(r, "token"), req.FirstName, req.LastName, req.Password, s.origin(r))
	s.countInvitationSpent(linkAccepted, err)
	if s.userError(w, r, err) {
		return
	}
	s.respondLogin(w, r, res, req.Cookie)
}

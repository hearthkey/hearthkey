package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

// InvitationResponse is what an invitation link tells whoever opens it. It
// carries nothing else about the account, and every link that will not
// resolve answers invitation_invalid instead, whatever the reason.
type InvitationResponse struct {
	Email         string     `json:"email"`
	InvitedByName string     `json:"invitedByName"`
	ExpiresAt     httpx.Time `json:"expiresAt"`
}

type acceptInvitationRequest struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Password  string `json:"password"`
	// Cookie asks for the session as an http-only cookie instead of a token.
	Cookie bool `json:"cookie"`
}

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
	httpx.JSON(w, http.StatusOK, InvitationResponse{
		Email: inv.Email, InvitedByName: inv.InvitedByName, ExpiresAt: httpx.NewTime(inv.ExpiresAt),
	})
}

// acceptInvitation spends a link: names, a first password, and a session, so
// the person lands signed in rather than at the login page. It answers a login
// result, because an instance that requires a second step asks this account
// for one too, before there is a session.
func (s *Server) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var req acceptInvitationRequest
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

package server

import (
	"net/http"

	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type resetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"newPassword"`
}

// forgotPassword always answers 202 with an empty object, whatever the
// address was: whether an account exists is not something an anonymous
// caller may learn, from the body or from how long the answer took. A
// message goes out only to an active user on an install with mail
// configured, and it leaves on its own goroutine so the answer never waits
// on a relay.
func (s *Server) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	// Counted whoever was asked about, because this route does not know
	// either: an outcome that depended on the answer would be the oracle
	// the body and the timing are careful not to be.
	s.recordResetLink(linkRequested)
	if s.userError(w, r, s.users.Forgot(r.Context(), req.Email, s.clientAddr(r))) {
		return
	}
	httpx.JSON(w, http.StatusAccepted, struct{}{})
}

// resetPassword spends a reset link: it sets the password, revokes every
// session the account had, and mails the address a notice.
func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	err := s.users.ResetPassword(r.Context(), req.Token, req.NewPassword)
	s.countResetSpent(err)
	if s.userError(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

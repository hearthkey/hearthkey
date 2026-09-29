package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

// pendingLoginsRetryAfter is how many seconds a caller is asked to wait when
// too many logins are already pending.
const pendingLoginsRetryAfter = 60

func cliLoginID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	return id, err == nil
}

// clientAddr is the address a request came from, resolved through the
// trusted proxies from configuration. It keys the login failure limits and
// is shown to the person approving a CLI login as provenance.
func (s *Server) clientAddr(r *http.Request) string {
	return httpx.ClientAddr(r, s.cfg.TrustedProxies)
}

// origin is what a session records about the request that asked for it: the
// client address and the user agent. Every login path passes it, so a person
// can recognise their own sessions in the list on their account page.
func (s *Server) origin(r *http.Request) auth.Origin {
	return auth.Origin{Addr: s.clientAddr(r), UserAgent: r.UserAgent()}
}

func (s *Server) startCLILogin(w http.ResponseWriter, r *http.Request) {
	var req api.StartCLILoginRequest
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &req); err != nil {
			httpx.Fail(w, http.StatusBadRequest, err)
			return
		}
	}
	start, err := s.auth.StartCLILogin(r.Context(), req.Label, s.clientAddr(r))
	switch {
	case errors.Is(err, auth.ErrCLILoginUnavailable):
		unavailable(w, "keys")
	case errors.Is(err, auth.ErrTooManyCLILogins):
		rateLimited(w, pendingLoginsRetryAfter)
	case err != nil:
		s.internalError(w, r, err)
	default:
		httpx.JSON(w, http.StatusCreated, api.NewCLILoginStartResponse(start))
	}
}

func (s *Server) getCLILogin(w http.ResponseWriter, r *http.Request) {
	id, ok := cliLoginID(r)
	if !ok {
		httpx.Fail(w, http.StatusNotFound, errLoginRequestNotFound)
		return
	}
	row, err := s.auth.GetCLILogin(r.Context(), id)
	switch {
	case errors.Is(err, auth.ErrCLILoginNotFound):
		httpx.Fail(w, http.StatusNotFound, errLoginRequestNotFound)
	case errors.Is(err, auth.ErrCLILoginExpired):
		httpx.Fail(w, http.StatusNotFound, errLoginRequestExpired)
	case err != nil:
		s.internalError(w, r, err)
	default:
		httpx.JSON(w, http.StatusOK, api.NewCLILoginResponse(row, s.clientAddr(r)))
	}
}

func (s *Server) approveCLILogin(w http.ResponseWriter, r *http.Request) {
	id, ok := cliLoginID(r)
	if !ok {
		httpx.Fail(w, http.StatusNotFound, errLoginRequestNotFound)
		return
	}
	var req api.ApproveCLILoginRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	err := s.auth.ApproveCLILogin(r.Context(), c, id, req.UserCode, s.origin(r))
	switch {
	case errors.Is(err, auth.ErrCLILoginNotFound):
		httpx.Fail(w, http.StatusNotFound, errLoginRequestNotFound)
	case errors.Is(err, auth.ErrCLILoginExpired):
		httpx.Fail(w, http.StatusNotFound, errLoginRequestExpired)
	case errors.Is(err, auth.ErrCLILoginNotPending):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, auth.ErrCLILoginCodeMismatch):
		httpx.Fail(w, http.StatusBadRequest, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		// The CLI collects its session by polling; the browser never sees it.
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) denyCLILogin(w http.ResponseWriter, r *http.Request) {
	id, ok := cliLoginID(r)
	if !ok {
		httpx.Fail(w, http.StatusNotFound, errLoginRequestNotFound)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	err := s.auth.DenyCLILogin(r.Context(), c, id)
	switch {
	case errors.Is(err, auth.ErrCLILoginNotFound):
		httpx.Fail(w, http.StatusNotFound, errLoginRequestNotFound)
	case errors.Is(err, auth.ErrCLILoginExpired):
		httpx.Fail(w, http.StatusNotFound, errLoginRequestExpired)
	case errors.Is(err, auth.ErrCLILoginNotPending):
		httpx.Fail(w, http.StatusConflict, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) pollCLILogin(w http.ResponseWriter, r *http.Request) {
	id, ok := cliLoginID(r)
	if !ok {
		httpx.Fail(w, http.StatusNotFound, errLoginRequestNotFound)
		return
	}
	var req api.PollCLILoginRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.auth.PollCLILogin(r.Context(), id, req.Secret)
	switch {
	case errors.Is(err, auth.ErrCLILoginNotFound):
		httpx.Fail(w, http.StatusNotFound, errLoginRequestNotFound)
	case err != nil:
		s.internalError(w, r, err)
	default:
		httpx.JSON(w, http.StatusOK, api.NewCLILoginPollResponse(res))
	}
}

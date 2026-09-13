package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// pendingLoginsRetryAfter is how many seconds a caller is asked to wait when
// too many logins are already pending.
const pendingLoginsRetryAfter = 60

// CLILoginStartResponse is returned by POST /auth/cli. The CLI keeps the
// secret; the id goes into the URL it shows the user.
type CLILoginStartResponse struct {
	ID           string     `json:"id"`
	Secret       string     `json:"secret"`
	ExpiresAt    httpx.Time `json:"expiresAt"`
	PollInterval int        `json:"pollInterval"`
}

// CLILoginResponse describes a pending login to the web UI.
type CLILoginResponse struct {
	ID        string               `json:"id"`
	Label     string               `json:"label"`
	Status    model.CLILoginStatus `json:"status"`
	CreatedAt httpx.Time           `json:"createdAt"`
	ExpiresAt httpx.Time           `json:"expiresAt"`
}

// CLILoginPollResponse is returned by POST /auth/cli/{id}/poll. Token,
// ExpiresAt and User are present only when Status is approved.
type CLILoginPollResponse struct {
	Status    string        `json:"status"`
	Token     string        `json:"token,omitempty"`
	ExpiresAt *httpx.Time   `json:"expiresAt,omitempty"`
	User      *UserResponse `json:"user,omitempty"`
}

type startCLILoginRequest struct {
	Label string `json:"label"`
}

type pollCLILoginRequest struct {
	Secret string `json:"secret"`
}

func cliLoginID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	return id, err == nil
}

func (s *Server) startCLILogin(w http.ResponseWriter, r *http.Request) {
	var req startCLILoginRequest
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &req); err != nil {
			httpx.Fail(w, http.StatusBadRequest, err)
			return
		}
	}
	start, err := s.auth.StartCLILogin(r.Context(), req.Label)
	switch {
	case errors.Is(err, auth.ErrCLILoginUnavailable):
		unavailable(w, "keys")
	case errors.Is(err, auth.ErrTooManyCLILogins):
		rateLimited(w, pendingLoginsRetryAfter)
	case err != nil:
		s.internalError(w, r, err)
	default:
		httpx.JSON(w, http.StatusCreated, CLILoginStartResponse{
			ID: start.ID.String(), Secret: start.Secret, ExpiresAt: httpx.NewTime(start.ExpiresAt), PollInterval: start.PollInterval,
		})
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
		httpx.JSON(w, http.StatusOK, CLILoginResponse{
			ID: row.ID.String(), Label: row.Label, Status: row.Status,
			CreatedAt: httpx.NewTime(row.CreatedAt), ExpiresAt: httpx.NewTime(row.ExpiresAt),
		})
	}
}

func (s *Server) approveCLILogin(w http.ResponseWriter, r *http.Request) {
	id, ok := cliLoginID(r)
	if !ok {
		httpx.Fail(w, http.StatusNotFound, errLoginRequestNotFound)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	sess, err := s.auth.ApproveCLILogin(r.Context(), c, id)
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
		httpx.JSON(w, http.StatusOK, newSessionResponse(*c.User, sess))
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
	var req pollCLILoginRequest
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
	case res.Status == string(model.CLILoginApproved):
		exp := httpx.NewTime(res.Session.ExpiresAt)
		user := newUserResponse(res.User)
		httpx.JSON(w, http.StatusOK, CLILoginPollResponse{Status: res.Status, Token: res.Session.Token, ExpiresAt: &exp, User: &user})
	default:
		httpx.JSON(w, http.StatusOK, CLILoginPollResponse{Status: res.Status})
	}
}

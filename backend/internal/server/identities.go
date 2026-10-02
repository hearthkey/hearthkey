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
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// identityLogin exchanges a client id and secret for a one-hour token.
func (s *Server) identityLogin(w http.ResponseWriter, r *http.Request) {
	var req api.IdentityLoginRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	_, sess, err := s.auth.IdentityLogin(r.Context(), req.ClientID, req.ClientSecret, s.origin(r))
	var limited *auth.RateLimitedError
	switch {
	case errors.As(err, &limited):
		rateLimited(w, retryAfterSeconds(limited.RetryAfter))
	case errors.Is(err, auth.ErrInvalidCredentials):
		httpx.Fail(w, http.StatusUnauthorized, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		httpx.JSON(w, http.StatusOK, api.NewIdentityLoginResponse(sess))
	}
}

// listIdentities answers with one page of the identities the caller manages,
// in name order, narrowed by ?search= over the name.
func (s *Server) listIdentities(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	list, err := s.auth.ListIdentities(r.Context(), c, r.URL.Query().Get("search"), page)
	if s.identityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewIdentityListResponse(list))
}

func (s *Server) createIdentity(w http.ResponseWriter, r *http.Request) {
	var req api.IdentityRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	i, secret, err := s.auth.CreateIdentity(r.Context(), c, req.Name)
	if s.identityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusCreated, api.NewIdentityCreatedResponse(i, secret))
}

// identityID parses the {id} route parameter. A malformed id is a 404 like
// an unknown one, so the two are indistinguishable.
func identityID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, auth.ErrIdentityNotFound)
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) getIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := identityID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	i, err := s.auth.GetIdentity(r.Context(), c, id)
	if s.identityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewIdentityResponse(i))
}

func (s *Server) patchIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := identityID(w, r)
	if !ok {
		return
	}
	var req api.PatchIdentityRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if req.Name == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	i, err := s.auth.UpdateIdentity(r.Context(), c, id, req.Name)
	if s.identityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewIdentityResponse(i))
}

func (s *Server) rotateIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := identityID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	i, secret, err := s.auth.RotateIdentitySecret(r.Context(), c, id)
	if s.identityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewIdentityCreatedResponse(i, secret))
}

func (s *Server) deleteIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := identityID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if err := s.auth.DeleteIdentity(r.Context(), c, id); s.identityError(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// identityError writes the response for an identity service error and
// reports whether it did. A nil error writes nothing.
func (s *Server) identityError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrIdentityNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, auth.ErrIdentityNameTaken):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, auth.ErrForbidden), errors.Is(err, authz.ErrPermissionDenied):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, model.ErrIdentityNameEmpty), errors.Is(err, model.ErrIdentityNameTooLong), errors.Is(err, model.ErrIdentityNameInvalid):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		s.internalError(w, r, err)
	}
	return true
}

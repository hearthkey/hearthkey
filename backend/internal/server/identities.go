package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// IdentityResponse is a machine identity as the API returns it. The client
// secret is never part of it; see IdentityCreatedResponse.
type IdentityResponse struct {
	ID            string              `json:"id"`
	Name          string              `json:"name"`
	ClientID      string              `json:"clientId"`
	AllowPatterns model.AllowPatterns `json:"allowPatterns"`
	LastLoginAt   *httpx.Time         `json:"lastLoginAt"`
	CreatedAt     httpx.Time          `json:"createdAt"`
	UpdatedAt     httpx.Time          `json:"updatedAt"`
}

func newIdentityResponse(i model.Identity) IdentityResponse {
	patterns := i.AllowPatterns
	if patterns == nil {
		patterns = model.AllowPatterns{}
	}
	return IdentityResponse{
		ID:            i.ID.String(),
		Name:          i.Name,
		ClientID:      i.ClientID.String(),
		AllowPatterns: patterns,
		LastLoginAt:   httpx.NewTimePtr(i.LastLoginAt),
		CreatedAt:     httpx.NewTime(i.CreatedAt),
		UpdatedAt:     httpx.NewTime(i.UpdatedAt),
	}
}

// IdentityCreatedResponse is returned by create and rotate: the identity plus
// its client secret, the only time the secret is available in clear.
type IdentityCreatedResponse struct {
	IdentityResponse
	ClientSecret string `json:"clientSecret"`
}

// IdentityListResponse is returned by GET /identities.
type IdentityListResponse struct {
	Identities []IdentityResponse `json:"identities"`
}

// IdentityLoginResponse carries the fields Infisical's universal auth returns
// so a client written for one works against the other. ExpiresIn and
// AccessTokenMaxTTL are seconds; identity tokens are not extended, so they
// are equal.
type IdentityLoginResponse struct {
	AccessToken       string `json:"accessToken"`
	ExpiresIn         int    `json:"expiresIn"`
	AccessTokenMaxTTL int    `json:"accessTokenMaxTTL"`
	TokenType         string `json:"tokenType"`
}

type identityLoginRequest struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

type createIdentityRequest struct {
	Name          string              `json:"name"`
	AllowPatterns model.AllowPatterns `json:"allowPatterns"`
}

type patchIdentityRequest struct {
	Name          *string              `json:"name"`
	AllowPatterns *model.AllowPatterns `json:"allowPatterns"`
}

// identityLogin exchanges a client id and secret for a one-hour token.
func (s *Server) identityLogin(w http.ResponseWriter, r *http.Request) {
	var req identityLoginRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.BadRequest(w, err)
		return
	}
	_, sess, err := s.auth.IdentityLogin(r.Context(), req.ClientID, req.ClientSecret)
	var limited *auth.RateLimitedError
	switch {
	case errors.As(err, &limited):
		w.Header().Set("Retry-After", strconv.Itoa(int(limited.RetryAfter.Round(time.Second)/time.Second)+1))
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", limited.Error())
	case errors.Is(err, auth.ErrInvalidCredentials):
		httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "client id or client secret is incorrect")
	case err != nil:
		s.internalError(w, r, err)
	default:
		ttl := int(auth.IdentityTokenTTL / time.Second)
		httpx.JSON(w, http.StatusOK, IdentityLoginResponse{AccessToken: sess.Token, ExpiresIn: ttl, AccessTokenMaxTTL: ttl, TokenType: "Bearer"})
	}
}

func (s *Server) listIdentities(w http.ResponseWriter, r *http.Request) {
	list, err := s.auth.ListIdentities(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	res := IdentityListResponse{Identities: make([]IdentityResponse, 0, len(list))}
	for _, i := range list {
		res.Identities = append(res.Identities, newIdentityResponse(i))
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (s *Server) createIdentity(w http.ResponseWriter, r *http.Request) {
	var req createIdentityRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.BadRequest(w, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	i, secret, err := s.auth.CreateIdentity(r.Context(), c, req.Name, req.AllowPatterns)
	if s.identityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusCreated, IdentityCreatedResponse{IdentityResponse: newIdentityResponse(i), ClientSecret: secret})
}

// identityID parses the {id} route parameter. A malformed id is a 404 like
// an unknown one, so the two are indistinguishable.
func identityID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "no such identity")
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) getIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := identityID(w, r)
	if !ok {
		return
	}
	i, err := s.auth.GetIdentity(r.Context(), id)
	if s.identityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, newIdentityResponse(i))
}

func (s *Server) patchIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := identityID(w, r)
	if !ok {
		return
	}
	var req patchIdentityRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.BadRequest(w, err)
		return
	}
	if req.Name == nil && req.AllowPatterns == nil {
		httpx.BadRequest(w, errors.New("nothing to change: give name and/or allowPatterns"))
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	i, err := s.auth.UpdateIdentity(r.Context(), c, id, req.Name, req.AllowPatterns)
	if s.identityError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, newIdentityResponse(i))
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
	httpx.JSON(w, http.StatusOK, IdentityCreatedResponse{IdentityResponse: newIdentityResponse(i), ClientSecret: secret})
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
		httpx.Error(w, http.StatusNotFound, "not_found", "no such identity")
	case errors.Is(err, auth.ErrIdentityNameTaken):
		httpx.Error(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, auth.ErrForbidden):
		httpx.Error(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, model.ErrIdentityNameEmpty), errors.Is(err, model.ErrIdentityNameTooLong), errors.Is(err, model.ErrIdentityNameInvalid),
		errors.Is(err, model.ErrPatternInvalid), errors.Is(err, model.ErrKeyEmpty), errors.Is(err, model.ErrKeyTooLong):
		httpx.BadRequest(w, err)
	default:
		s.internalError(w, r, err)
	}
	return true
}

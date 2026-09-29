package api

import (
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// IdentityResponse is a machine identity as the API returns it. The client
// secret is never part of it; see IdentityCreatedResponse.
type IdentityResponse struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	ClientID    string      `json:"clientId"`
	LastLoginAt *httpx.Time `json:"lastLoginAt"`
	CreatedAt   httpx.Time  `json:"createdAt"`
	UpdatedAt   httpx.Time  `json:"updatedAt"`
}

// NewIdentityResponse renders a machine identity, never its secret.
func NewIdentityResponse(i model.Identity) IdentityResponse {
	return IdentityResponse{
		ID:          i.ID.String(),
		Name:        i.Name,
		ClientID:    i.ClientID.String(),
		LastLoginAt: httpx.NewTimePtr(i.LastLoginAt),
		CreatedAt:   httpx.NewTime(i.CreatedAt),
		UpdatedAt:   httpx.NewTime(i.UpdatedAt),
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
	httpx.PageInfo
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

// IdentityLoginRequest is the body of POST /auth/identity/login.
type IdentityLoginRequest struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

// IdentityRequest is the body of POST /identities.
type IdentityRequest struct {
	Name string `json:"name"`
}

// PatchIdentityRequest is the body of PATCH /identities/{id}; an absent
// field is left alone.
type PatchIdentityRequest struct {
	Name *string `json:"name"`
}

// NewIdentityCreatedResponse renders an identity with the client secret that
// was just made for it.
func NewIdentityCreatedResponse(i model.Identity, secret string) IdentityCreatedResponse {
	return IdentityCreatedResponse{IdentityResponse: NewIdentityResponse(i), ClientSecret: secret}
}

// NewIdentityListResponse renders one page of identities.
func NewIdentityListResponse(list httpx.Listing[model.Identity]) IdentityListResponse {
	res := IdentityListResponse{Identities: make([]IdentityResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, i := range list.Rows {
		res.Identities = append(res.Identities, NewIdentityResponse(i))
	}
	return res
}

// NewIdentityLoginResponse renders the session an identity login issued, in
// universal auth's shape. The token is never extended, so its lifetime and
// its maximum are the same number of seconds.
func NewIdentityLoginResponse(sess auth.Session) IdentityLoginResponse {
	ttl := int(auth.IdentityTokenTTL / time.Second)
	return IdentityLoginResponse{AccessToken: sess.Token, ExpiresIn: ttl, AccessTokenMaxTTL: ttl, TokenType: "Bearer"}
}

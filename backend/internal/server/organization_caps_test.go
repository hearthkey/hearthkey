package server_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// issuedFor reads how long a token was issued for.
func (e *env) issuedFor(token string) time.Duration {
	e.t.Helper()
	var seconds float64
	if err := e.db.QueryRow(context.Background(),
		"SELECT EXTRACT(EPOCH FROM expires_at - created_at) FROM access_tokens WHERE token_hash = $1", auth.HashToken(token)).Scan(&seconds); err != nil {
		e.t.Fatal(err)
	}
	return time.Duration(seconds * float64(time.Second))
}

// An organization's session and token caps: its own people's sessions and
// its own identities' tokens are issued with the shorter lifetimes and judged
// by them everywhere; anybody's session or token older than its caps is turned
// away at its door, naming it, and nowhere else, until they sign in again.
// Shortening a cap is never refused, and a cap above the instance's is.
func TestOrganizationSessionAndTokenCaps(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	acme := e.organization(admin.Token, "acme")
	e.project(admin.Token, "web", &acme.ID)
	e.project(admin.Token, "homelab", nil)
	e.addMember(admin.Token, "web", grace.ID, "viewer")
	e.addMember(admin.Token, "homelab", grace.ID, "viewer")

	var bad httpx.ErrorResponse
	e.want(e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{"sessionMaxLifetime": 30*24*3600 + 1}, &bad),
		&bad, http.StatusBadRequest, "policy_exceeds_instance")
	if bad.Error.Params["setting"] != "sessionMaxLifetime" || bad.Error.Params["max"] != float64(30*24*3600) {
		t.Fatalf("params: %+v", bad.Error.Params)
	}
	e.want(e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{"identityTokenTtl": 3601}, &bad),
		&bad, http.StatusBadRequest, "policy_exceeds_instance")

	// The administrator's own session is an hour old; shortening the cap
	// below that is not refused, and the door then turns the session away.
	e.age(admin.Token, time.Hour, 0)
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{
		"sessionIdleTimeout": 600, "sessionMaxLifetime": 1800, "identityTokenTtl": 300,
	}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("shorten: %d", res.StatusCode)
	}
	e.want(e.call(http.MethodGet, "/api/v1/organizations/acme", admin.Token, nil, &bad), &bad, http.StatusForbidden, "organization_session_expired")
	if bad.Error.Params["organizationId"] != acme.ID || bad.Error.Params["organizationSlug"] != "acme" || bad.Error.Params["organizationName"] != "acme" {
		t.Fatalf("params: %+v", bad.Error.Params)
	}
	admin.Token = e.signIn(admin.Email)

	// Acme's own person: issued with the shorter lifetime, and gone everywhere
	// once idle past it.
	wile := e.ownedPerson(admin.Token, "wile@acme.example")
	if got := e.issuedFor(wile.Token); got.Round(time.Second) != 600*time.Second {
		t.Fatalf("an owned person's session was issued for %s", got)
	}
	if res := e.call(http.MethodGet, "/api/v1/auth/me", wile.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("fresh: %d", res.StatusCode)
	}
	e.age(wile.Token, 20*time.Minute, 11*time.Minute)
	e.want(e.call(http.MethodGet, "/api/v1/auth/me", wile.Token, nil, &bad), &bad, http.StatusUnauthorized, "unauthorized")
	wile.Token = e.signIn(wile.Email)
	e.age(wile.Token, 31*time.Minute, 0)
	e.want(e.call(http.MethodGet, "/api/v1/auth/me", wile.Token, nil, &bad), &bad, http.StatusUnauthorized, "unauthorized")

	// Acme's own identity: issued for five minutes, and refused once older.
	bot, botToken := e.identity(admin.Token, "deployer")
	if got := e.issuedFor(botToken); got.Round(time.Second) != 300*time.Second {
		t.Fatalf("an owned identity's token was issued for %s", got)
	}
	var login struct {
		ExpiresIn int `json:"expiresIn"`
	}
	e.call(http.MethodPost, "/api/v1/auth/identity/login", "", map[string]any{"clientId": bot.ClientID, "clientSecret": bot.ClientSecret}, &login)
	if login.ExpiresIn != 300 {
		t.Fatalf("expiresIn: %d", login.ExpiresIn)
	}

	// An external member's three-day-old session: refused at Acme's door,
	// with Acme named, and nowhere else; signing in again fixes it.
	e.age(grace.Token, 72*time.Hour, 0)
	e.want(e.call(http.MethodGet, "/api/v1/projects/web/environments", grace.Token, nil, &bad), &bad, http.StatusForbidden, "organization_session_expired")
	for _, path := range []string{"/api/v1/projects/homelab/environments", "/api/v1/auth/me", "/api/v1/projects"} {
		if res := e.call(http.MethodGet, path, grace.Token, nil, nil); res.StatusCode != http.StatusOK {
			t.Fatalf("%s elsewhere: %d", path, res.StatusCode)
		}
	}
	grace.Token = e.signIn(grace.Email)
	if res := e.call(http.MethodGet, "/api/v1/projects/web/environments", grace.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("signed in again: %d", res.StatusCode)
	}
	if got := e.issuedFor(grace.Token); got.Round(time.Second) != auth.SessionTTL {
		t.Fatalf("an external member's session was issued for %s", got)
	}

	// An instance-level identity's token older than Acme's cap: refused at
	// Acme's door, and nowhere else.
	var outsider struct {
		ID           string `json:"id"`
		ClientID     string `json:"clientId"`
		ClientSecret string `json:"clientSecret"`
	}
	if res := e.call(http.MethodPost, "/api/v1/identities", admin.Token, map[string]any{"name": "outsider"}, &outsider); res.StatusCode != http.StatusCreated {
		t.Fatalf("instance identity: %d", res.StatusCode)
	}
	e.addIdentity(admin.Token, "web", outsider.ID, "viewer")
	e.addIdentity(admin.Token, "homelab", outsider.ID, "viewer")
	var out struct {
		AccessToken string `json:"accessToken"`
	}
	e.call(http.MethodPost, "/api/v1/auth/identity/login", "", map[string]any{"clientId": outsider.ClientID, "clientSecret": outsider.ClientSecret}, &out)
	if got := e.issuedFor(out.AccessToken); got.Round(time.Second) != auth.IdentityTokenTTL {
		t.Fatalf("an instance-level identity's token was issued for %s", got)
	}
	e.age(out.AccessToken, 10*time.Minute, 0)
	e.want(e.call(http.MethodGet, "/api/v1/projects/web/environments", out.AccessToken, nil, &bad), &bad, http.StatusForbidden, "organization_token_expired")
	if res := e.call(http.MethodGet, "/api/v1/projects/homelab/environments", out.AccessToken, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("an old token elsewhere: %d", res.StatusCode)
	}

	// With organizations off, every cap still holds.
	e.setOrganizations(false)
	e.age(grace.Token, 72*time.Hour, 0)
	e.want(e.call(http.MethodGet, "/api/v1/projects/web/environments", grace.Token, nil, &bad), &bad, http.StatusForbidden, "organization_session_expired")
	e.want(e.call(http.MethodGet, "/api/v1/projects/web/environments", out.AccessToken, nil, &bad), &bad, http.StatusForbidden, "organization_token_expired")
}

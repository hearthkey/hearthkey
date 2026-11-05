package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/webauthntest"
)

// webauthnOrigin is where the test server says it is reached, and so what a
// credential registered against it is bound to.
const webauthnOrigin = "https://hearthkey.example"

// newPasskeyServer is a server that can host passkeys: one with a public URL
// a browser would run the ceremony at.
func newPasskeyServer(t *testing.T) *dbServer {
	t.Helper()
	return newDBServerWith(t, config.Config{PublicURL: webauthnOrigin})
}

// creationOptions and assertionOptions are the two options shapes as a client
// reads them: the library's own serialisation, which is what
// parseCreationOptionsFromJSON() and parseRequestOptionsFromJSON() take.
type creationOptions struct {
	PublicKey protocol.PublicKeyCredentialCreationOptions `json:"publicKey"`
}

type assertionOptions struct {
	ChallengeID string                                     `json:"challengeId"`
	PublicKey   protocol.PublicKeyCredentialRequestOptions `json:"publicKey"`
}

func (o creationOptions) creation() *protocol.CredentialCreation {
	return &protocol.CredentialCreation{Response: o.PublicKey}
}

func (o assertionOptions) assertion() *protocol.CredentialAssertion {
	return &protocol.CredentialAssertion{Response: o.PublicKey}
}

// registerPasskey runs both halves of a registration over the API.
func (s *dbServer) registerPasskey(a *webauthntest.Authenticator, token, name string) ([]byte, api.PasskeyRegisteredResponse) {
	s.t.Helper()
	var options creationOptions
	if res := s.call(http.MethodPost, "/api/v1/account/passkeys/options", token, nil, &options); res.StatusCode != http.StatusOK {
		s.t.Fatalf("begin registration: %d", res.StatusCode)
	}
	credID, response := a.Register(s.t, options.creation(), webauthntest.Ceremony{})
	var out api.PasskeyRegisteredResponse
	res := s.call(http.MethodPost, "/api/v1/account/passkeys", token,
		map[string]any{"credential": json.RawMessage(response), "name": name}, &out)
	if res.StatusCode != http.StatusOK {
		s.t.Fatalf("finish registration: %d", res.StatusCode)
	}
	return credID, out
}

// stepUpWithPasskey re-proves a session with an assertion, which is the other
// way to satisfy what a sensitive change asks for.
func (s *dbServer) stepUpWithPasskey(a *webauthntest.Authenticator, token string, credID []byte) {
	s.t.Helper()
	var options assertionOptions
	if res := s.call(http.MethodPost, "/api/v1/auth/step-up/passkey/options", token, nil, &options); res.StatusCode != http.StatusOK {
		s.t.Fatalf("step-up options: %d", res.StatusCode)
	}
	var out api.SteppedUpResponse
	res := s.call(http.MethodPost, "/api/v1/auth/step-up/passkey", token,
		map[string]any{"credential": json.RawMessage(a.Assert(s.t, options.assertion(), credID, webauthntest.Ceremony{}))}, &out)
	if res.StatusCode != http.StatusOK {
		s.t.Fatalf("step up with a passkey: %d", res.StatusCode)
	}
}

// The whole of a passkey over the wire: registered from the account page,
// used as the second step of a sign-in, used to step the session up, and
// removed, which turns two-step verification off again.
func TestPasskeyRoutesOverTheAPI(t *testing.T) {
	t.Parallel()
	s := newPasskeyServer(t)
	admin := s.setup()
	a := webauthntest.New(webauthnOrigin)

	var status api.MFAStatusResponse
	s.call(http.MethodGet, "/api/v1/account/mfa", admin.Token, nil, &status)
	if !status.PasskeysAvailable || status.Enabled || len(status.Passkeys) != 0 {
		t.Fatalf("before: %+v", status)
	}

	credID, registered := s.registerPasskey(a, admin.Token, "ThinkPad")
	if registered.Passkey.Name != "ThinkPad" || !registered.Passkey.Synced || registered.Passkey.LastUsedAt != nil {
		t.Fatalf("registered %+v", registered.Passkey)
	}
	// The first factor of any kind hands over the ten recovery codes, once.
	if len(registered.RecoveryCodes) != auth.RecoveryCodeCount {
		t.Fatalf("%d recovery codes", len(registered.RecoveryCodes))
	}

	var list api.PasskeyListResponse
	if res := s.call(http.MethodGet, "/api/v1/account/passkeys", admin.Token, nil, &list); res.StatusCode != http.StatusOK || len(list.Passkeys) != 1 {
		t.Fatalf("list: %d %+v", res.StatusCode, list)
	}
	// Renaming is cosmetic, so it takes no step-up.
	var renamed api.PasskeyResponse
	res := s.call(http.MethodPatch, "/api/v1/account/passkeys/"+registered.Passkey.ID, admin.Token,
		map[string]any{"name": "Work laptop"}, &renamed)
	if res.StatusCode != http.StatusOK || renamed.Name != "Work laptop" {
		t.Fatalf("rename: %d %+v", res.StatusCode, renamed)
	}

	// Signing in is now two steps, and the passkey is one of the ways.
	var first loginResult
	s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "admin@example.com", "password": "password1"}, &first)
	if !first.MFARequired || !slices.Contains(first.Methods, "passkey") || first.Token != "" {
		t.Fatalf("password step: %+v", first)
	}
	var options assertionOptions
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/passkey/options", "",
		map[string]any{"mfaToken": first.MFAToken}, &options)
	if res.StatusCode != http.StatusOK || len(options.PublicKey.AllowedCredentials) != 1 {
		t.Fatalf("assertion options: %d %+v", res.StatusCode, options.PublicKey)
	}
	if options.PublicKey.RelyingPartyID != "hearthkey.example" {
		t.Fatalf("relying party %q", options.PublicKey.RelyingPartyID)
	}
	var second api.SessionResponse
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/passkey", "", map[string]any{
		"mfaToken":   first.MFAToken,
		"credential": json.RawMessage(a.Assert(t, options.assertion(), credID, webauthntest.Ceremony{})),
	}, &second)
	if res.StatusCode != http.StatusOK || second.Token == "" {
		t.Fatalf("second step: %d %+v", res.StatusCode, second)
	}

	// Stepping the new session up with the same passkey. Signing in is not a
	// step-up, so a change made straight afterwards still asks once.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodDelete, "/api/v1/account/passkeys/"+registered.Passkey.ID, second.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "step_up_required")
	if methods, _ := bad.Error.Params["methods"].([]any); len(methods) != 2 || methods[0] != "passkey" {
		t.Fatalf("step-up methods %+v", bad.Error.Params)
	}
	s.stepUpWithPasskey(a, second.Token, credID)

	// An id that is nobody's, and one that is not a UUID, answer alike.
	for _, id := range []string{uuid.New().String(), "not-a-uuid"} {
		res = s.call(http.MethodDelete, "/api/v1/account/passkeys/"+id, second.Token, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "passkey_not_found")
	}

	// Removing the last factor turns two-step verification off and takes the
	// recovery codes with it.
	if res = s.call(http.MethodDelete, "/api/v1/account/passkeys/"+registered.Passkey.ID, second.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	s.call(http.MethodGet, "/api/v1/account/mfa", second.Token, nil, &status)
	if status.Enabled || len(status.Passkeys) != 0 || status.RecoveryCodesRemaining != 0 {
		t.Fatalf("after: %+v", status)
	}
	var plain loginResult
	s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "admin@example.com", "password": "password1"}, &plain)
	if plain.MFARequired || plain.Token == "" {
		t.Fatalf("login after the last factor: %+v", plain)
	}
}

// A passkey as the whole sign-in: no email and no password.
func TestPasskeyFirstSignInOverTheAPI(t *testing.T) {
	t.Parallel()
	s := newPasskeyServer(t)
	admin := s.setup()
	a := webauthntest.New(webauthnOrigin)
	credID, _ := s.registerPasskey(a, admin.Token, "ThinkPad")

	var options assertionOptions
	res := s.call(http.MethodPost, "/api/v1/auth/passkey/options", "", map[string]any{}, &options)
	if res.StatusCode != http.StatusOK || options.ChallengeID == "" {
		t.Fatalf("options: %d %+v", res.StatusCode, options)
	}
	// Nobody is named, and user verification is what makes the one credential
	// two factors.
	if len(options.PublicKey.AllowedCredentials) != 0 || options.PublicKey.UserVerification != protocol.VerificationRequired {
		t.Fatalf("options %+v", options.PublicKey)
	}
	// The challenge id authenticates nothing: presented as a bearer token it
	// is unauthorized like any other string.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/auth/me", options.ChallengeID, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")

	body := map[string]any{
		"challengeId": options.ChallengeID,
		"credential":  json.RawMessage(a.Assert(t, options.assertion(), credID, webauthntest.Ceremony{})),
		"cookie":      true,
	}
	var session api.SessionResponse
	res = s.call(http.MethodPost, "/api/v1/auth/passkey", "", body, &session)
	if res.StatusCode != http.StatusOK || session.Token != "" {
		t.Fatalf("sign-in: %d %+v", res.StatusCode, session)
	}
	// With cookie: true the session is the cookie and never the body.
	if len(res.Cookies()) != 1 || res.Cookies()[0].Value == "" || !res.Cookies()[0].HttpOnly {
		t.Fatalf("cookies %+v", res.Cookies())
	}

	// The challenge is single use: the same id will not do it twice.
	res = s.call(http.MethodPost, "/api/v1/auth/passkey", "", body, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "mfa_token_invalid")

	// And an assertion collected somewhere else is refused, whatever else it
	// carries: that binding is the whole of why a passkey cannot be phished.
	res = s.call(http.MethodPost, "/api/v1/auth/passkey/options", "", map[string]any{}, &options)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("options: %d", res.StatusCode)
	}
	phish := a.Assert(t, options.assertion(), credID, webauthntest.Ceremony{Origin: "https://phish.example"})
	res = s.call(http.MethodPost, "/api/v1/auth/passkey", "",
		map[string]any{"challengeId": options.ChallengeID, "credential": json.RawMessage(phish)}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "passkey_assertion_failed")
}

// With no origin to bind a credential to, the routes say so rather than
// registering passkeys that could never be used.
func TestPasskeyRoutesWithoutAPublicURL(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup()

	var st api.StatusResponse
	s.call(http.MethodGet, "/api/v1/status", "", nil, &st)
	if st.PasskeysAvailable {
		t.Fatal("passkeysAvailable with no public URL")
	}
	var mfa api.MFAStatusResponse
	s.call(http.MethodGet, "/api/v1/account/mfa", admin.Token, nil, &mfa)
	if mfa.PasskeysAvailable || mfa.Passkeys == nil {
		t.Fatalf("account mfa %+v", mfa)
	}

	var bad httpx.ErrorResponse
	for _, tc := range []struct {
		method, path string
		token        string
	}{
		{http.MethodGet, "/api/v1/account/passkeys", admin.Token},
		{http.MethodPost, "/api/v1/account/passkeys/options", admin.Token},
		{http.MethodPost, "/api/v1/account/passkeys", admin.Token},
		{http.MethodPatch, "/api/v1/account/passkeys/" + uuid.New().String(), admin.Token},
		{http.MethodDelete, "/api/v1/account/passkeys/" + uuid.New().String(), admin.Token},
		{http.MethodPost, "/api/v1/auth/mfa/passkey/options", ""},
		{http.MethodPost, "/api/v1/auth/mfa/passkey", ""},
		{http.MethodPost, "/api/v1/auth/passkey/options", ""},
		{http.MethodPost, "/api/v1/auth/passkey", ""},
		{http.MethodPost, "/api/v1/auth/step-up/passkey/options", admin.Token},
		{http.MethodPost, "/api/v1/auth/step-up/passkey", admin.Token},
	} {
		res := s.call(tc.method, tc.path, tc.token, map[string]any{"name": "x"}, &bad)
		if res.StatusCode != http.StatusConflict || bad.Error.Code != "passkeys_unavailable" {
			t.Errorf("%s %s: %d %q", tc.method, tc.path, res.StatusCode, bad.Error.Code)
		}
	}
	// The authenticator app is unaffected: it needs no origin.
	s.enrolTOTP(admin.Token)
	s.call(http.MethodGet, "/api/v1/account/mfa", admin.Token, nil, &mfa)
	if !mfa.Enabled || mfa.TOTP == nil {
		t.Fatalf("authenticator %+v", mfa)
	}
}

// Registering a passkey is a change to what signs this account in, so it
// needs the session to have re-proved itself for anyone who already has a
// factor.
func TestPasskeyRegistrationNeedsStepUp(t *testing.T) {
	t.Parallel()
	s := newPasskeyServer(t)
	admin := s.setup()
	secret, _ := s.enrolTOTP(admin.Token)

	var bad httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/account/passkeys/options", admin.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "step_up_required")
	// The refusal names the password and, with an authenticator enrolled,
	// says a code goes with it. No passkey is registered, so it names none.
	if methods, _ := bad.Error.Params["methods"].([]any); len(methods) != 1 || methods[0] != "password" {
		t.Fatalf("methods %+v", bad.Error.Params)
	}
	if required, _ := bad.Error.Params["totpRequired"].(bool); !required {
		t.Fatalf("totpRequired %+v", bad.Error.Params)
	}

	s.stepUp(admin.Token, "password1", secret)
	a := webauthntest.New(webauthnOrigin)
	credID, registered := s.registerPasskey(a, admin.Token, "ThinkPad")
	// The authenticator was the first factor, so this one issues no codes.
	if registered.RecoveryCodes != nil {
		t.Fatalf("a second factor reissued recovery codes: %v", registered.RecoveryCodes)
	}
	// Removing it leaves the authenticator, so the recovery codes stay. The
	// passkey is a way to step up now, and the authenticator code is not:
	// one is accepted once inside its own thirty seconds.
	s.stepUpWithPasskey(a, admin.Token, credID)
	if res = s.call(http.MethodDelete, "/api/v1/account/passkeys/"+registered.Passkey.ID, admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	var status api.MFAStatusResponse
	s.call(http.MethodGet, "/api/v1/account/mfa", admin.Token, nil, &status)
	if !status.Enabled || status.RecoveryCodesRemaining != auth.RecoveryCodeCount {
		t.Fatalf("after removing one of two factors: %+v", status)
	}
}

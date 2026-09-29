package api

import (
	"encoding/json"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// PasskeyCredentialRequest is what a browser sends back from either ceremony:
// the WebAuthn JSON, passed through untouched because the library parses it,
// not this package.
type PasskeyCredentialRequest struct {
	Credential json.RawMessage `json:"credential"`
	// Name is what to call the credential; registration only.
	Name string `json:"name"`
	// ChallengeID names the ceremony of a passkey-first sign-in, which has no
	// person to key on.
	ChallengeID string `json:"challengeId"`
	// MFAToken carries the half-finished sign-in of a second step.
	MFAToken string `json:"mfaToken"`
	// Cookie asks for the session as an http-only cookie instead of a token.
	Cookie bool `json:"cookie"`
}

// PasskeyLoginOptionsResponse starts a sign-in with no password and no email.
// The id is how the finishing request names this ceremony; it is not a
// credential and grants nothing.
type PasskeyLoginOptionsResponse struct {
	ChallengeID string `json:"challengeId"`
	PublicKey   any    `json:"publicKey"`
}

// PasskeyRegisteredResponse is the answer to a finished registration. The ten
// recovery codes come with it exactly once, when this was the person's first
// factor of any kind; otherwise the field is null.
type PasskeyRegisteredResponse struct {
	Passkey       PasskeyResponse `json:"passkey"`
	RecoveryCodes []string        `json:"recoveryCodes"`
}

// PasskeyListResponse lists what the caller registered.
type PasskeyListResponse struct {
	Passkeys []PasskeyResponse `json:"passkeys"`
}

// RenamePasskeyRequest is the body of PATCH /account/passkeys/{id}.
type RenamePasskeyRequest struct {
	Name string `json:"name"`
}

// NewPasskeyListResponse renders the caller's own credentials.
func NewPasskeyListResponse(rows []model.UserPasskey) PasskeyListResponse {
	return PasskeyListResponse{Passkeys: NewPasskeyResponses(rows)}
}

// NewPasskeyRegisteredResponse renders a finished registration and the
// recovery codes it earned, nil when it earned none.
func NewPasskeyRegisteredResponse(row model.UserPasskey, codes []string) PasskeyRegisteredResponse {
	return PasskeyRegisteredResponse{Passkey: NewPasskeyResponse(row), RecoveryCodes: codes}
}

// NewPasskeyLoginOptionsResponse renders the start of a passkey-first
// sign-in: the handle of the ceremony and the options for the browser.
func NewPasskeyLoginOptionsResponse(id uuid.UUID, assertion *protocol.CredentialAssertion) PasskeyLoginOptionsResponse {
	return PasskeyLoginOptionsResponse{ChallengeID: id.String(), PublicKey: assertion.Response}
}

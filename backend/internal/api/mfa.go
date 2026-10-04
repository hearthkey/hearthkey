package api

import (
	"encoding/json"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// MFAChallengeResponse is the answer to a password step that left a second
// one to do: no cookie, no token, and nothing the bearer middleware resolves.
type MFAChallengeResponse struct {
	MFARequired bool     `json:"mfaRequired"`
	MFAToken    string   `json:"mfaToken"`
	Methods     []string `json:"methods"`
	ExpiresIn   int      `json:"expiresIn"`
}

// MFAEnrollmentResponse is the answer to a password step by somebody the
// instance policy applies to who has no factor: the same shape, with the token
// that only the four enrolment routes accept. There is no session until they
// have set one up.
type MFAEnrollmentResponse struct {
	MFAEnrollmentRequired bool     `json:"mfaEnrollmentRequired"`
	MFAToken              string   `json:"mfaToken"`
	Methods               []string `json:"methods"`
	ExpiresIn             int      `json:"expiresIn"`
}

// EnrolledResponse is a session issued by finishing enrolment, with the ten
// recovery codes the first factor earns, shown once.
type EnrolledResponse struct {
	SessionResponse
	RecoveryCodes []string `json:"recoveryCodes"`
}

// SecondStepResponse is a session issued by the second step. RecoveryCodes
// Remaining is set only by the recovery route, so a client can warn.
type SecondStepResponse struct {
	SessionResponse
	RecoveryCodesRemaining *int `json:"recoveryCodesRemaining,omitempty"`
}

// SecondStepRequest is the body of the second-step routes under
// /auth/mfa: the token the password step returned and the proof.
type SecondStepRequest struct {
	MFAToken string `json:"mfaToken"`
	Code     string `json:"code"`
	// Credential is the WebAuthn assertion, for the passkey second step. It
	// is passed through untouched: the library parses it, not the handler.
	Credential json.RawMessage `json:"credential"`
	// Cookie asks for the session as an http-only cookie instead of a token.
	Cookie bool `json:"cookie"`
}

// MFAStatusResponse is returned by GET /account/mfa.
type MFAStatusResponse struct {
	Enabled bool `json:"enabled"`
	// RequiredByPolicy says a level requires a second step of this person —
	// the instance, or an organization they hold a membership of — so the last
	// factor cannot be removed. PasskeysAvailable says
	// whether this server can register and verify one at all.
	RequiredByPolicy  bool              `json:"requiredByPolicy"`
	PasskeysAvailable bool              `json:"passkeysAvailable"`
	TOTP              *TOTPInfoResponse `json:"totp"`
	// Passkeys is what the caller registered; the field is always present.
	// It is listed even where passkeys are unavailable, so somebody looking
	// at a moved install sees which credentials were orphaned.
	Passkeys               []PasskeyResponse `json:"passkeys"`
	RecoveryCodesRemaining int               `json:"recoveryCodesRemaining"`
}

// TOTPInfoResponse describes a confirmed authenticator. It is null while
// there is none, and an unfinished set-up is not one.
type TOTPInfoResponse struct {
	ConfirmedAt *httpx.Time `json:"confirmedAt"`
	LastUsedAt  *httpx.Time `json:"lastUsedAt"`
}

// PasskeyResponse is one registered credential as a person sees it. Nothing
// here is the credential: the id is this server's row id, and "synced" is the
// backup state the authenticator reported, which is what lets the UI say
// "synced" against "this device only".
type PasskeyResponse struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Synced     bool        `json:"synced"`
	CreatedAt  httpx.Time  `json:"createdAt"`
	LastUsedAt *httpx.Time `json:"lastUsedAt"`
}

// NewPasskeyResponse describes one stored credential.
func NewPasskeyResponse(p model.UserPasskey) PasskeyResponse {
	return PasskeyResponse{
		ID: p.ID.String(), Name: p.Name, Synced: p.Synced(),
		CreatedAt: httpx.NewTime(p.CreatedAt), LastUsedAt: httpx.NewTimePtr(p.LastUsedAt),
	}
}

// NewPasskeyResponses describes a whole list, never null.
func NewPasskeyResponses(rows []model.UserPasskey) []PasskeyResponse {
	out := make([]PasskeyResponse, 0, len(rows))
	for _, row := range rows {
		out = append(out, NewPasskeyResponse(row))
	}
	return out
}

// TOTPSetupResponse is the secret an authenticator is enrolled with, returned
// exactly once. The browser draws the QR code from the URI itself.
type TOTPSetupResponse struct {
	Secret     string `json:"secret"`
	OtpauthURI string `json:"otpauthUri"`
}

// RecoveryCodesResponse carries the ten codes, shown once. It is null on a
// confirmation that issued none, because the person already holds a set.
type RecoveryCodesResponse struct {
	RecoveryCodes []string `json:"recoveryCodes"`
}

// ConfirmTOTPRequest is the body that turns a pending authenticator on, at
// enrolment or from the account.
type ConfirmTOTPRequest struct {
	Code string `json:"code"`
}

// SteppedUpResponse is returned by POST /auth/step-up.
type SteppedUpResponse struct {
	SteppedUpUntil httpx.Time `json:"steppedUpUntil"`
}

// StepUpRequest is the body of POST /auth/step-up.
type StepUpRequest struct {
	Password string `json:"password"`
	// Code is an authenticator code, required when one is enrolled.
	Code string `json:"code"`
}

// NewMFAChallengeResponse renders a password step that left a second one to
// do.
func NewMFAChallengeResponse(res auth.LoginResult) MFAChallengeResponse {
	return MFAChallengeResponse{MFARequired: true, MFAToken: res.MFAToken, Methods: res.Methods, ExpiresIn: res.ExpiresIn}
}

// NewMFAEnrollmentResponse renders a password step that must enrol a factor
// before there is a session.
func NewMFAEnrollmentResponse(res auth.LoginResult) MFAEnrollmentResponse {
	return MFAEnrollmentResponse{
		MFAEnrollmentRequired: true, MFAToken: res.MFAToken, Methods: res.Methods, ExpiresIn: res.ExpiresIn,
	}
}

// NewSecondStepResponse renders the session a second step issued. The
// recovery route sets RecoveryCodesRemaining itself.
func NewSecondStepResponse(res auth.LoginResult) SecondStepResponse {
	return SecondStepResponse{SessionResponse: NewSessionResponse(res.User, res.Session)}
}

// NewEnrolledResponse renders the session a finished enrolment issued, with
// the recovery codes it earned.
func NewEnrolledResponse(res auth.LoginResult, codes []string) EnrolledResponse {
	return EnrolledResponse{SessionResponse: NewSessionResponse(res.User, res.Session), RecoveryCodes: codes}
}

// NewMFAStatusResponse renders what the caller has set up.
func NewMFAStatusResponse(status auth.MFAStatus) MFAStatusResponse {
	res := MFAStatusResponse{
		Enabled:                status.Enabled,
		RequiredByPolicy:       status.RequiredByPolicy,
		PasskeysAvailable:      status.PasskeysAvailable,
		Passkeys:               NewPasskeyResponses(status.Passkeys),
		RecoveryCodesRemaining: status.RecoveryCodesRemaining,
	}
	if status.TOTP != nil {
		res.TOTP = &TOTPInfoResponse{
			ConfirmedAt: httpx.NewTimePtr(status.TOTP.ConfirmedAt),
			LastUsedAt:  httpx.NewTimePtr(status.TOTP.LastUsedAt),
		}
	}
	return res
}

// NewTOTPSetupResponse renders the secret an authenticator is enrolled with.
func NewTOTPSetupResponse(setup auth.TOTPSetup) TOTPSetupResponse {
	return TOTPSetupResponse{Secret: setup.Secret, OtpauthURI: setup.OtpauthURI}
}

// NewSteppedUpResponse renders the moment a step-up runs out.
func NewSteppedUpResponse(until time.Time) SteppedUpResponse {
	return SteppedUpResponse{SteppedUpUntil: httpx.NewTime(until)}
}

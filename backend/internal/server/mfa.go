package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// The second step of a sign-in, and what a person sets up to have one. The
// first step is in auth.go: it answers with a challenge and no session at all,
// and these routes are what turns that challenge into one.

// MFAMetrics counts one second-step attempt by method ("otp", "recovery",
// "passkey") and outcome ("accepted", or the code that refused it).
// internal/metrics implements it; a server built without metrics counts
// nothing. Neither label carries a person.
type MFAMetrics interface {
	RecordMFAAttempt(method, outcome string)
}

// recordMFAAttempt counts one attempt, naming the code that refused it so a
// dashboard can tell a wrong code from a burnt challenge. The outcome is a
// registered error code or "accepted", never anything from a request.
func (s *Server) recordMFAAttempt(method string, err error) {
	if s.metrics == nil {
		return
	}
	s.metrics.RecordMFAAttempt(method, attemptOutcome(err))
}

// attemptOutcome names what happened to one attempt, from the fixed
// vocabulary of registered codes.
func attemptOutcome(err error) string {
	var coded *apierr.Error
	var limited *auth.RateLimitedError
	switch {
	case err == nil:
		return "accepted"
	case errors.As(err, &limited):
		return errRateLimited.Code
	case errors.As(err, &coded):
		return coded.Code
	}
	return httpx.ErrInternal.Code
}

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
	api.SessionResponse
	RecoveryCodes []string `json:"recoveryCodes"`
}

// SecondStepResponse is a session issued by the second step. RecoveryCodes
// Remaining is set only by the recovery route, so a client can warn.
type SecondStepResponse struct {
	api.SessionResponse
	RecoveryCodesRemaining *int `json:"recoveryCodesRemaining,omitempty"`
}

type secondStepRequest struct {
	MFAToken string `json:"mfaToken"`
	Code     string `json:"code"`
	// Credential is the WebAuthn assertion, for the passkey second step. It
	// is passed through untouched: the library parses it, not this package.
	Credential json.RawMessage `json:"credential"`
	// Cookie asks for the session as an http-only cookie instead of a token.
	Cookie bool `json:"cookie"`
}

// respondLogin answers a login result: a session, the challenge the second
// step needs, or the one enrolment needs. It is the one place the three shapes
// of P2 §6 are written.
func (s *Server) respondLogin(w http.ResponseWriter, r *http.Request, res auth.LoginResult, cookie bool) {
	switch {
	case res.MFARequired:
		httpx.JSON(w, http.StatusOK, MFAChallengeResponse{
			MFARequired: true, MFAToken: res.MFAToken, Methods: res.Methods, ExpiresIn: res.ExpiresIn,
		})
	case res.MFAEnrollmentRequired:
		httpx.JSON(w, http.StatusOK, MFAEnrollmentResponse{
			MFAEnrollmentRequired: true, MFAToken: res.MFAToken, Methods: res.Methods, ExpiresIn: res.ExpiresIn,
		})
	default:
		s.respondSession(w, r, http.StatusOK, res.User, res.Session, cookie)
	}
}

// completeTOTP finishes a sign-in with an authenticator code.
func (s *Server) completeTOTP(w http.ResponseWriter, r *http.Request) {
	s.secondStep(w, r, "otp", func(req secondStepRequest) (auth.LoginResult, error) {
		return s.auth.CompleteTOTP(r.Context(), req.MFAToken, req.Code, s.origin(r))
	})
}

// completeRecovery finishes a sign-in with one of the recovery codes and says
// how many are left.
func (s *Server) completeRecovery(w http.ResponseWriter, r *http.Request) {
	s.secondStep(w, r, "recovery", func(req secondStepRequest) (auth.LoginResult, error) {
		return s.auth.CompleteRecovery(r.Context(), req.MFAToken, req.Code, s.origin(r))
	})
}

// secondStep is the body both second-step routes share: decode, run, count
// the attempt, and answer with the session the first step withheld.
func (s *Server) secondStep(w http.ResponseWriter, r *http.Request, method string, run func(secondStepRequest) (auth.LoginResult, error)) {
	var req secondStepRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	res, err := run(req)
	s.recordMFAAttempt(method, err)
	if s.mfaError(w, r, err) {
		return
	}
	out := SecondStepResponse{SessionResponse: api.NewSessionResponse(res.User, res.Session)}
	if method == "recovery" {
		left := res.RecoveryCodesRemaining
		out.RecoveryCodesRemaining = &left
	}
	if req.Cookie {
		setSessionCookie(w, r, res.Session.Token)
		out.Token = ""
		if !requestIsTLS(r) {
			s.log.Warn("session cookie issued without Secure because the request came over plain HTTP; put TLS in front", "remote", r.RemoteAddr)
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

// The four enrolment routes. They are unauthenticated by design, exactly as
// the second-step routes are: the mfa_enroll challenge in the body is the
// whole credential, it resolves on no other route, it is single use, it
// expires and it counts its attempts, and no session exists until one of the
// two finishing routes issues it.

// beginEnrolTOTP returns the secret somebody sets an authenticator up with
// inside the login flow.
func (s *Server) beginEnrolTOTP(w http.ResponseWriter, r *http.Request) {
	var req secondStepRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	setup, err := s.auth.BeginEnrolTOTP(r.Context(), req.MFAToken)
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, TOTPSetupResponse{Secret: setup.Secret, OtpauthURI: setup.OtpauthURI})
}

// confirmEnrolTOTP turns that authenticator on and answers with the session
// the password step withheld, and the recovery codes.
func (s *Server) confirmEnrolTOTP(w http.ResponseWriter, r *http.Request) {
	s.enrolment(w, r, "otp", func(req secondStepRequest) (auth.LoginResult, []string, error) {
		return s.auth.CompleteEnrolTOTP(r.Context(), req.MFAToken, req.Code, s.origin(r))
	})
}

// beginEnrolPasskey returns the creation options for registering a passkey
// inside the login flow.
func (s *Server) beginEnrolPasskey(w http.ResponseWriter, r *http.Request) {
	var req passkeyCredentialRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	creation, err := s.auth.BeginEnrolPasskey(r.Context(), req.MFAToken)
	if s.mfaError(w, r, err) {
		return
	}
	// The library's own type already serialises as {"publicKey": {…}}.
	httpx.JSON(w, http.StatusOK, creation)
}

// completeEnrolPasskey stores that credential and answers with the session
// and the recovery codes.
func (s *Server) completeEnrolPasskey(w http.ResponseWriter, r *http.Request) {
	var req passkeyCredentialRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	res, codes, err := s.auth.CompleteEnrolPasskey(r.Context(), req.MFAToken, req.Credential, req.Name, s.origin(r))
	s.recordMFAAttempt("passkey", err)
	if s.mfaError(w, r, err) {
		return
	}
	s.respondEnrolled(w, r, res, codes, req.Cookie)
}

// enrolment is the body the two finishing routes share: decode, run, count the
// attempt, and answer with the session and the codes.
func (s *Server) enrolment(w http.ResponseWriter, r *http.Request, method string, run func(secondStepRequest) (auth.LoginResult, []string, error)) {
	var req secondStepRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	res, codes, err := run(req)
	s.recordMFAAttempt(method, err)
	if s.mfaError(w, r, err) {
		return
	}
	s.respondEnrolled(w, r, res, codes, req.Cookie)
}

// respondEnrolled answers a finished enrolment: the session, as a cookie where
// the client asked for one, and the codes shown exactly once.
func (s *Server) respondEnrolled(w http.ResponseWriter, r *http.Request, res auth.LoginResult, codes []string, cookie bool) {
	out := EnrolledResponse{SessionResponse: api.NewSessionResponse(res.User, res.Session), RecoveryCodes: codes}
	if cookie {
		setSessionCookie(w, r, res.Session.Token)
		out.Token = ""
		if !requestIsTLS(r) {
			s.log.Warn("session cookie issued without Secure because the request came over plain HTTP; put TLS in front", "remote", r.RemoteAddr)
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

// MFAStatusResponse is returned by GET /account/mfa.
type MFAStatusResponse struct {
	Enabled bool `json:"enabled"`
	// RequiredByPolicy says the instance requires a second step of this
	// person, so the last factor cannot be removed. PasskeysAvailable says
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

// newPasskeyResponse describes one stored credential.
func newPasskeyResponse(p model.UserPasskey) PasskeyResponse {
	return PasskeyResponse{
		ID: p.ID.String(), Name: p.Name, Synced: p.Synced(),
		CreatedAt: httpx.NewTime(p.CreatedAt), LastUsedAt: httpx.NewTimePtr(p.LastUsedAt),
	}
}

// newPasskeyResponses describes a whole list, never null.
func newPasskeyResponses(rows []model.UserPasskey) []PasskeyResponse {
	out := make([]PasskeyResponse, 0, len(rows))
	for _, row := range rows {
		out = append(out, newPasskeyResponse(row))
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

type confirmTOTPRequest struct {
	Code string `json:"code"`
}

// getMFA answers with what the caller has set up.
func (s *Server) getMFA(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	status, err := s.auth.MFAStatus(r.Context(), c)
	if s.mfaError(w, r, err) {
		return
	}
	res := MFAStatusResponse{
		Enabled:                status.Enabled,
		RequiredByPolicy:       status.RequiredByPolicy,
		PasskeysAvailable:      status.PasskeysAvailable,
		Passkeys:               newPasskeyResponses(status.Passkeys),
		RecoveryCodesRemaining: status.RecoveryCodesRemaining,
	}
	if status.TOTP != nil {
		res.TOTP = &TOTPInfoResponse{
			ConfirmedAt: httpx.NewTimePtr(status.TOTP.ConfirmedAt),
			LastUsedAt:  httpx.NewTimePtr(status.TOTP.LastUsedAt),
		}
	}
	httpx.JSON(w, http.StatusOK, res)
}

// beginTOTP creates an unconfirmed secret and returns it once.
func (s *Server) beginTOTP(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	setup, err := s.auth.BeginTOTP(r.Context(), c)
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, TOTPSetupResponse{Secret: setup.Secret, OtpauthURI: setup.OtpauthURI})
}

// confirmTOTP turns a pending authenticator on. When it is the person's first
// factor the ten recovery codes come back with it, shown once.
func (s *Server) confirmTOTP(w http.ResponseWriter, r *http.Request) {
	var req confirmTOTPRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	codes, err := s.auth.ConfirmTOTP(r.Context(), c, req.Code, s.clientAddr(r))
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, RecoveryCodesResponse{RecoveryCodes: codes})
}

// deleteTOTP removes the authenticator, and with it the recovery codes, which
// are the way back to a factor rather than a factor of their own. Having none
// answers the same way, so the control is safe to repeat.
func (s *Server) deleteTOTP(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	if s.mfaError(w, r, s.auth.DeleteTOTP(r.Context(), c)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// regenerateRecoveryCodes replaces all ten and returns them once.
func (s *Server) regenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	codes, err := s.auth.RegenerateRecoveryCodes(r.Context(), c)
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, RecoveryCodesResponse{RecoveryCodes: codes})
}

// SteppedUpResponse is returned by POST /auth/step-up.
type SteppedUpResponse struct {
	SteppedUpUntil httpx.Time `json:"steppedUpUntil"`
}

type stepUpRequest struct {
	Password string `json:"password"`
	// Code is an authenticator code, required when one is enrolled.
	Code string `json:"code"`
}

// stepUp re-proves the session for the next ten minutes.
func (s *Server) stepUp(w http.ResponseWriter, r *http.Request) {
	var req stepUpRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	until, err := s.auth.DoStepUp(r.Context(), c, req.Password, req.Code, s.clientAddr(r))
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		httpx.Fail(w, http.StatusUnauthorized, errCurrentPasswordWrong)
	case err != nil:
		s.mfaError(w, r, err)
	default:
		httpx.JSON(w, http.StatusOK, SteppedUpResponse{SteppedUpUntil: httpx.NewTime(until)})
	}
}

// requireStepUp guards the changes that must not be possible on a borrowed
// unlocked laptop: a factor added or removed, recovery codes regenerated, the
// password or the address changed. A person with no factor passes straight
// through, because the current password those routes already take is the most
// they could be asked for.
func (s *Server) requireStepUp(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := auth.CallerFrom(r.Context())
		if !ok || c.User == nil {
			httpx.Fail(w, http.StatusForbidden, auth.ErrForbidden)
			return
		}
		state, err := s.auth.StepUp(r.Context(), c)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if !state.Satisfied {
			httpx.Fail(w, http.StatusForbidden, state.Refusal())
			return
		}
		next.ServeHTTP(w, r)
	})
}

// mfaError writes the response for a second-step or account-factor error and
// reports whether it did. A nil error writes nothing.
func (s *Server) mfaError(w http.ResponseWriter, r *http.Request, err error) bool {
	var limited *auth.RateLimitedError
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrMFATokenInvalid), errors.Is(err, auth.ErrMFACodeInvalid),
		errors.Is(err, auth.ErrRecoveryCodeInvalid), errors.Is(err, auth.ErrPasskeyAssertionFailed),
		errors.Is(err, auth.ErrPasskeyRegistrationFailed), isNameError(err):
		httpx.Fail(w, http.StatusBadRequest, err)
	case errors.Is(err, auth.ErrPasskeyNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, auth.ErrMFAMethodUnavailable), errors.Is(err, auth.ErrTOTPNotPending),
		errors.Is(err, auth.ErrTOTPAlreadyEnabled), errors.Is(err, auth.ErrPasskeysUnavailable),
		errors.Is(err, auth.ErrMFARequiredByPolicy):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, auth.ErrStepUpRequired):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, auth.ErrForbidden):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.As(err, &limited):
		rateLimited(w, retryAfterSeconds(limited.RetryAfter))
	default:
		s.internalError(w, r, err)
	}
	return true
}

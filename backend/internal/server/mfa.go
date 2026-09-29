package server

import (
	"errors"
	"net/http"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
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

// respondLogin answers a login result: a session, the challenge the second
// step needs, or the one enrolment needs. It is the one place the three shapes
// of P2 §6 are written.
func (s *Server) respondLogin(w http.ResponseWriter, r *http.Request, res auth.LoginResult, cookie bool) {
	switch {
	case res.MFARequired:
		httpx.JSON(w, http.StatusOK, api.NewMFAChallengeResponse(res))
	case res.MFAEnrollmentRequired:
		httpx.JSON(w, http.StatusOK, api.NewMFAEnrollmentResponse(res))
	default:
		s.respondSession(w, r, http.StatusOK, res.User, res.Session, cookie)
	}
}

// completeTOTP finishes a sign-in with an authenticator code.
func (s *Server) completeTOTP(w http.ResponseWriter, r *http.Request) {
	s.secondStep(w, r, "otp", func(req api.SecondStepRequest) (auth.LoginResult, error) {
		return s.auth.CompleteTOTP(r.Context(), req.MFAToken, req.Code, s.origin(r))
	})
}

// completeRecovery finishes a sign-in with one of the recovery codes and says
// how many are left.
func (s *Server) completeRecovery(w http.ResponseWriter, r *http.Request) {
	s.secondStep(w, r, "recovery", func(req api.SecondStepRequest) (auth.LoginResult, error) {
		return s.auth.CompleteRecovery(r.Context(), req.MFAToken, req.Code, s.origin(r))
	})
}

// secondStep is the body both second-step routes share: decode, run, count
// the attempt, and answer with the session the first step withheld.
func (s *Server) secondStep(w http.ResponseWriter, r *http.Request, method string, run func(api.SecondStepRequest) (auth.LoginResult, error)) {
	var req api.SecondStepRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	res, err := run(req)
	s.recordMFAAttempt(method, err)
	if s.mfaError(w, r, err) {
		return
	}
	out := api.NewSecondStepResponse(res)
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
	var req api.SecondStepRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	setup, err := s.auth.BeginEnrolTOTP(r.Context(), req.MFAToken)
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewTOTPSetupResponse(setup))
}

// confirmEnrolTOTP turns that authenticator on and answers with the session
// the password step withheld, and the recovery codes.
func (s *Server) confirmEnrolTOTP(w http.ResponseWriter, r *http.Request) {
	s.enrolment(w, r, "otp", func(req api.SecondStepRequest) (auth.LoginResult, []string, error) {
		return s.auth.CompleteEnrolTOTP(r.Context(), req.MFAToken, req.Code, s.origin(r))
	})
}

// beginEnrolPasskey returns the creation options for registering a passkey
// inside the login flow.
func (s *Server) beginEnrolPasskey(w http.ResponseWriter, r *http.Request) {
	var req api.PasskeyCredentialRequest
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
	var req api.PasskeyCredentialRequest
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
func (s *Server) enrolment(w http.ResponseWriter, r *http.Request, method string, run func(api.SecondStepRequest) (auth.LoginResult, []string, error)) {
	var req api.SecondStepRequest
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
	out := api.NewEnrolledResponse(res, codes)
	if cookie {
		setSessionCookie(w, r, res.Session.Token)
		out.Token = ""
		if !requestIsTLS(r) {
			s.log.Warn("session cookie issued without Secure because the request came over plain HTTP; put TLS in front", "remote", r.RemoteAddr)
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

// getMFA answers with what the caller has set up.
func (s *Server) getMFA(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	status, err := s.auth.MFAStatus(r.Context(), c)
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewMFAStatusResponse(status))
}

// beginTOTP creates an unconfirmed secret and returns it once.
func (s *Server) beginTOTP(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	setup, err := s.auth.BeginTOTP(r.Context(), c)
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewTOTPSetupResponse(setup))
}

// confirmTOTP turns a pending authenticator on. When it is the person's first
// factor the ten recovery codes come back with it, shown once.
func (s *Server) confirmTOTP(w http.ResponseWriter, r *http.Request) {
	var req api.ConfirmTOTPRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	codes, err := s.auth.ConfirmTOTP(r.Context(), c, req.Code, s.clientAddr(r))
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.RecoveryCodesResponse{RecoveryCodes: codes})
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
	httpx.JSON(w, http.StatusOK, api.RecoveryCodesResponse{RecoveryCodes: codes})
}

// stepUp re-proves the session for the next ten minutes.
func (s *Server) stepUp(w http.ResponseWriter, r *http.Request) {
	var req api.StepUpRequest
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
		httpx.JSON(w, http.StatusOK, api.NewSteppedUpResponse(until))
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

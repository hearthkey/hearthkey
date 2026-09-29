package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

// Passkeys, the three ways round. Registering one is the account's business
// and sits behind a session and a step-up; the other two are halves of a
// sign-in and sit behind nothing but the ceremony itself.
//
// The four routes under /auth are unauthenticated by design. What protects
// them is the challenge: the authenticator signs a value this server chose,
// bound to this server's relying-party id and collected at one of its
// origins, and the row that holds it is single use, expires, counts its
// attempts and lives in auth_challenges where nothing resolves it as a
// session. The challenge id a passkey-first sign-in carries back is a lookup
// handle and authenticates nothing; presented as a bearer token it is
// unauthorized like any other string.
//
// Every options and every finish route answers passkeys_unavailable on a
// server with no public HTTPS origin, because a credential bound to an origin
// a browser will not treat as secure could never be used.

// passkeyCredentialRequest is what a browser sends back from either ceremony:
// the WebAuthn JSON, passed through untouched because the library parses it,
// not this package.
type passkeyCredentialRequest struct {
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

// listPasskeys answers with the caller's own credentials.
func (s *Server) listPasskeys(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	rows, err := s.auth.Passkeys(r.Context(), c)
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, PasskeyListResponse{Passkeys: newPasskeyResponses(rows)})
}

// beginPasskeyRegistration returns the creation options a browser hands to an
// authenticator.
func (s *Server) beginPasskeyRegistration(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	creation, err := s.auth.BeginPasskeyRegistration(r.Context(), c)
	if s.mfaError(w, r, err) {
		return
	}
	// The library's own type already serialises as {"publicKey": {…}}, which
	// is the shape parseCreationOptionsFromJSON() expects.
	httpx.JSON(w, http.StatusOK, creation)
}

// finishPasskeyRegistration verifies the attestation and stores it.
func (s *Server) finishPasskeyRegistration(w http.ResponseWriter, r *http.Request) {
	var req passkeyCredentialRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	row, codes, err := s.auth.FinishPasskeyRegistration(r.Context(), c, req.Credential, req.Name)
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, PasskeyRegisteredResponse{Passkey: newPasskeyResponse(row), RecoveryCodes: codes})
}

// renamePasskey changes what one of the caller's own passkeys is called.
func (s *Server) renamePasskey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	id, ok := passkeyID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	row, err := s.auth.RenamePasskey(r.Context(), c, id, req.Name)
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, newPasskeyResponse(row))
}

// deletePasskey removes one. Losing the last factor turns two-step
// verification off and takes the recovery codes with it.
func (s *Server) deletePasskey(w http.ResponseWriter, r *http.Request) {
	id, ok := passkeyID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if s.mfaError(w, r, s.auth.DeletePasskey(r.Context(), c, id)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// passkeyID reads the id from the path. One that is not a UUID is the same
// answer as one belonging to somebody else, so nobody learns what exists.
func passkeyID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, auth.ErrPasskeyNotFound)
		return uuid.Nil, false
	}
	return id, true
}

// beginPasskeyMFA returns the assertion options for the second step of a
// sign-in that is already half done.
func (s *Server) beginPasskeyMFA(w http.ResponseWriter, r *http.Request) {
	var req passkeyCredentialRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	assertion, err := s.auth.BeginPasskeyMFA(r.Context(), req.MFAToken)
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, assertion)
}

// completePasskeyMFA finishes that sign-in.
func (s *Server) completePasskeyMFA(w http.ResponseWriter, r *http.Request) {
	s.passkeySignIn(w, r, func(req passkeyCredentialRequest) (auth.LoginResult, error) {
		return s.auth.CompletePasskeyMFA(r.Context(), req.MFAToken, req.Credential, s.origin(r))
	})
}

// beginPasskeyLogin starts a sign-in with no password and no email: an empty
// credential list, so the browser offers whatever discoverable credential it
// holds for this relying party.
func (s *Server) beginPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	id, assertion, err := s.auth.BeginPasskeyLogin(r.Context())
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, PasskeyLoginOptionsResponse{ChallengeID: id.String(), PublicKey: assertion.Response})
}

// completePasskeyLogin finishes it: the assertion names the person, and the
// session it mints records that a passkey was the whole of it.
func (s *Server) completePasskeyLogin(w http.ResponseWriter, r *http.Request) {
	s.passkeySignIn(w, r, func(req passkeyCredentialRequest) (auth.LoginResult, error) {
		// An id that is not a UUID names no challenge, which is the same
		// answer as one that has expired or was never issued. It is left to
		// the service to say so, rather than answered here, so that a server
		// that cannot use passkeys at all still says that first.
		id, err := uuid.Parse(req.ChallengeID)
		if err != nil {
			id = uuid.Nil
		}
		return s.auth.CompletePasskeyLogin(r.Context(), id, req.Credential, s.origin(r))
	})
}

// passkeySignIn is the body the two passkey sign-in routes share: decode, run,
// count the attempt, and answer with a session.
func (s *Server) passkeySignIn(w http.ResponseWriter, r *http.Request, run func(passkeyCredentialRequest) (auth.LoginResult, error)) {
	var req passkeyCredentialRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	res, err := run(req)
	s.recordMFAAttempt("passkey", err)
	if s.mfaError(w, r, err) {
		return
	}
	out := SecondStepResponse{SessionResponse: api.NewSessionResponse(res.User, res.Session)}
	if req.Cookie {
		setSessionCookie(w, r, res.Session.Token)
		out.Token = ""
		if !requestIsTLS(r) {
			s.log.Warn("session cookie issued without Secure because the request came over plain HTTP; put TLS in front", "remote", r.RemoteAddr)
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

// beginPasskeyStepUp returns the assertion options for re-proving this
// session with a passkey.
func (s *Server) beginPasskeyStepUp(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	assertion, err := s.auth.BeginPasskeyStepUp(r.Context(), c)
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, assertion)
}

// completePasskeyStepUp re-proves the session for the next ten minutes.
func (s *Server) completePasskeyStepUp(w http.ResponseWriter, r *http.Request) {
	var req passkeyCredentialRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	until, err := s.auth.CompletePasskeyStepUp(r.Context(), c, req.Credential, s.clientAddr(r))
	if s.mfaError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, SteppedUpResponse{SteppedUpUntil: httpx.NewTime(until)})
}

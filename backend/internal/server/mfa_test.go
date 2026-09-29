package server

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238's PRF, recomputed here the way a phone would
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

// base32NoPad is how an otpauth secret is written: RFC 4648 base32, upper
// case, unpadded. The test computes codes from it the way a phone would.
var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// totpCodeAt is RFC 6238 computed here rather than borrowed from the auth
// package, so these tests check what a real authenticator app would send
// rather than what the server believes about its own arithmetic.
func totpCodeAt(secret []byte, at time.Time) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(at.Unix()/int64(auth.TOTPPeriod/time.Second))) //nolint:gosec // a step is never negative
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1000000)
}

// loginResult is the union of the shapes POST /auth/login may answer with, so
// a test can tell them apart the way a client does.
type loginResult struct {
	Token       string `json:"token"`
	MFARequired bool   `json:"mfaRequired"`
	// MFAEnrollmentRequired is the third shape: the policy applies and this
	// person has no factor, so they set one up before there is a session.
	MFAEnrollmentRequired bool     `json:"mfaEnrollmentRequired"`
	MFAToken              string   `json:"mfaToken"`
	Methods               []string `json:"methods"`
	ExpiresIn             int      `json:"expiresIn"`
}

// enrolTOTP sets an authenticator up over the API and returns its secret and
// the recovery codes it was issued.
func (s *dbServer) enrolTOTP(token string) ([]byte, []string) {
	s.t.Helper()
	var setup api.TOTPSetupResponse
	if res := s.call(http.MethodPost, "/api/v1/account/mfa/totp", token, nil, &setup); res.StatusCode != http.StatusOK {
		s.t.Fatalf("begin totp: %d", res.StatusCode)
	}
	secret, err := base32NoPad.DecodeString(setup.Secret)
	if err != nil {
		s.t.Fatal(err)
	}
	var codes api.RecoveryCodesResponse
	res := s.call(http.MethodPost, "/api/v1/account/mfa/totp:confirm", token,
		map[string]any{"code": totpCodeAt(secret, time.Now())}, &codes)
	if res.StatusCode != http.StatusOK || len(codes.RecoveryCodes) != auth.RecoveryCodeCount {
		s.t.Fatalf("confirm totp: %d %+v", res.StatusCode, codes)
	}
	return secret, codes.RecoveryCodes
}

// stepUp re-proves a session for the next ten minutes. secret is nil for
// somebody with no authenticator, whose password is the whole of it.
func (s *dbServer) stepUp(token, password string, secret []byte) {
	s.t.Helper()
	body := map[string]any{"password": password}
	if secret != nil {
		// A step later than the one the last accepted code belonged to: a code
		// is accepted once inside its own thirty seconds.
		body["code"] = totpCodeAt(secret, time.Now().Add(auth.TOTPPeriod))
	}
	var out api.SteppedUpResponse
	if res := s.call(http.MethodPost, "/api/v1/auth/step-up", token, body, &out); res.StatusCode != http.StatusOK {
		s.t.Fatalf("step up: %d", res.StatusCode)
	}
}

// The whole two-step sign-in over the wire: the password step returns the
// challenge shape and no session at all, the second step returns the session,
// and the shapes are the ones P2 §6 fixes.
func TestTwoStepLoginOverTheAPI(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup()
	secret, codes := s.enrolTOTP(admin.Token)

	var first loginResult
	res := s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "admin@example.com", "password": "password1", "cookie": true}, &first)
	if res.StatusCode != http.StatusOK || !first.MFARequired || first.Token != "" {
		t.Fatalf("password step: %d %+v", res.StatusCode, first)
	}
	// No cookie and no token: nothing a client holds after this step will
	// authenticate anything.
	if len(res.Cookies()) != 0 {
		t.Fatalf("the password step set %d cookies", len(res.Cookies()))
	}
	if first.ExpiresIn != int(auth.MFAChallengeTTL/time.Second) || len(first.Methods) != 2 {
		t.Fatalf("challenge %+v", first)
	}
	// And the challenge token is not a bearer token.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/auth/me", first.MFAToken, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")

	// A wrong code says how many attempts are left.
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/totp", "",
		map[string]any{"mfaToken": first.MFAToken, "code": "000000"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "mfa_code_invalid")
	if left, ok := bad.Error.Params["attemptsLeft"].(float64); !ok || int(left) != auth.MFAMaxAttempts-1 {
		t.Fatalf("attemptsLeft %v", bad.Error.Params)
	}

	var second api.SecondStepResponse
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/totp", "",
		map[string]any{"mfaToken": first.MFAToken, "code": totpCodeAt(secret, time.Now().Add(auth.TOTPPeriod))}, &second)
	if res.StatusCode != http.StatusOK || second.Token == "" || second.RecoveryCodesRemaining != nil {
		t.Fatalf("second step: %d %+v", res.StatusCode, second)
	}
	// The session says how it was made, on /auth/me and in the session list.
	var me api.MeResponse
	s.call(http.MethodGet, "/api/v1/auth/me", second.Token, nil, &me)
	if len(me.AuthMethods) != 2 {
		t.Fatalf("auth methods %v", me.AuthMethods)
	}

	// A recovery code works once and says how many are left.
	var third loginResult
	s.call(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"email": "admin@example.com", "password": "password1"}, &third)
	var recovered api.SecondStepResponse
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/recovery", "",
		map[string]any{"mfaToken": third.MFAToken, "code": codes[0]}, &recovered)
	if res.StatusCode != http.StatusOK || recovered.Token == "" {
		t.Fatalf("recovery step: %d %+v", res.StatusCode, recovered)
	}
	if recovered.RecoveryCodesRemaining == nil || *recovered.RecoveryCodesRemaining != auth.RecoveryCodeCount-1 {
		t.Fatalf("remaining %v", recovered.RecoveryCodesRemaining)
	}
	// A spent code is refused.
	var fourth loginResult
	s.call(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"email": "admin@example.com", "password": "password1"}, &fourth)
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/recovery", "",
		map[string]any{"mfaToken": fourth.MFAToken, "code": codes[0]}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "recovery_code_invalid")
}

// The account page's view of what is set up, and the routes that change it.
func TestAccountMFARoutes(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup()

	var status api.MFAStatusResponse
	res := s.call(http.MethodGet, "/api/v1/account/mfa", admin.Token, nil, &status)
	if res.StatusCode != http.StatusOK || status.Enabled || status.TOTP != nil || status.RecoveryCodesRemaining != 0 {
		t.Fatalf("before: %d %+v", res.StatusCode, status)
	}
	if status.Passkeys == nil || status.RequiredByPolicy || status.PasskeysAvailable {
		t.Fatalf("before: %+v", status)
	}

	// Confirming without a set-up says so.
	var bad httpx.ErrorResponse
	res = s.call(http.MethodPost, "/api/v1/account/mfa/totp:confirm", admin.Token, map[string]any{"code": "000000"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "totp_not_pending")

	secret, _ := s.enrolTOTP(admin.Token)
	// Every change to a factor now needs the session to have re-proved itself.
	res = s.call(http.MethodPost, "/api/v1/account/mfa/recovery-codes:regenerate", admin.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "step_up_required")
	s.stepUp(admin.Token, "password1", secret)

	s.call(http.MethodGet, "/api/v1/account/mfa", admin.Token, nil, &status)
	if !status.Enabled || status.TOTP == nil || status.TOTP.ConfirmedAt == nil || status.RecoveryCodesRemaining != auth.RecoveryCodeCount {
		t.Fatalf("after: %+v", status)
	}
	// A second set-up is refused while one is running.
	res = s.call(http.MethodPost, "/api/v1/account/mfa/totp", admin.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "totp_already_enabled")

	// An administrator's own view of a person carries what they have set up.
	var user api.AdminUserResponse
	s.call(http.MethodGet, "/api/v1/users/"+admin.User.ID, admin.Token, nil, &user)
	if !user.MFA.TOTP || user.MFA.Passkeys != 0 {
		t.Fatalf("admin view %+v", user.MFA)
	}

	// Regenerating replaces all ten.
	var codes api.RecoveryCodesResponse
	res = s.call(http.MethodPost, "/api/v1/account/mfa/recovery-codes:regenerate", admin.Token, nil, &codes)
	if res.StatusCode != http.StatusOK || len(codes.RecoveryCodes) != auth.RecoveryCodeCount {
		t.Fatalf("regenerate: %d %+v", res.StatusCode, codes)
	}

	// Removing the authenticator takes the codes with it, and repeating it is
	// not an error.
	for range 2 {
		if res := s.call(http.MethodDelete, "/api/v1/account/mfa/totp", admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
			t.Fatalf("delete: %d", res.StatusCode)
		}
	}
	s.call(http.MethodGet, "/api/v1/account/mfa", admin.Token, nil, &status)
	if status.Enabled || status.RecoveryCodesRemaining != 0 {
		t.Fatalf("after removal: %+v", status)
	}
}

// A sensitive change needs the session to have re-proved itself, for anyone
// who has a factor; step-up is what does it, and it lasts ten minutes.
func TestStepUpGuardsSensitiveChanges(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup()

	// With no factor there is nothing more to prove, so the password change
	// goes through on the current password alone.
	res := s.call(http.MethodPut, "/api/v1/auth/password", admin.Token,
		map[string]any{"currentPassword": "password1", "newPassword": "password2"}, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("password change with no factor: %d", res.StatusCode)
	}
	secret, _ := s.enrolTOTP(admin.Token)

	var bad httpx.ErrorResponse
	res = s.call(http.MethodPut, "/api/v1/auth/password", admin.Token,
		map[string]any{"currentPassword": "password2", "newPassword": "password3"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "step_up_required")
	methods, ok := bad.Error.Params["methods"].([]any)
	if !ok || len(methods) != 1 || methods[0] != "password" {
		t.Fatalf("methods %v", bad.Error.Params)
	}
	if required, ok := bad.Error.Params["totpRequired"].(bool); !ok || !required {
		t.Fatalf("totpRequired %v", bad.Error.Params)
	}
	// So does asking for a new address, and so does touching a factor.
	res = s.call(http.MethodPost, "/api/v1/account/email", admin.Token,
		map[string]any{"newEmail": "new@example.com", "currentPassword": "password2"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "step_up_required")
	res = s.call(http.MethodDelete, "/api/v1/account/mfa/totp", admin.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "step_up_required")

	// The password alone is not enough once an authenticator is enrolled.
	res = s.call(http.MethodPost, "/api/v1/auth/step-up", admin.Token, map[string]any{"password": "password2"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "mfa_code_invalid")
	res = s.call(http.MethodPost, "/api/v1/auth/step-up", admin.Token,
		map[string]any{"password": "wrong", "code": totpCodeAt(secret, time.Now())}, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "current_password_incorrect")

	var stepped api.SteppedUpResponse
	res = s.call(http.MethodPost, "/api/v1/auth/step-up", admin.Token,
		map[string]any{"password": "password2", "code": totpCodeAt(secret, time.Now().Add(auth.TOTPPeriod))}, &stepped)
	if res.StatusCode != http.StatusOK || stepped.SteppedUpUntil.Time().Before(time.Now()) {
		t.Fatalf("step up: %d %+v", res.StatusCode, stepped)
	}

	// And now the change goes through on the same session.
	res = s.call(http.MethodPut, "/api/v1/auth/password", admin.Token,
		map[string]any{"currentPassword": "password2", "newPassword": "password3"}, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("password change after stepping up: %d", res.StatusCode)
	}
}

// signInWithTOTP signs the instance's administrator in again and completes the
// second step, returning a session whose mfa_at is set. The code is taken from
// the step after now, because the one the enrolment spent cannot be used again
// inside its own thirty seconds.
func (s *dbServer) signInWithTOTP(password string, secret []byte) string {
	s.t.Helper()
	var first loginResult
	res := s.call(http.MethodPost, "/api/v1/auth/login", "",
		map[string]any{"email": "admin@example.com", "password": password}, &first)
	if res.StatusCode != http.StatusOK || !first.MFARequired || first.MFAToken == "" {
		s.t.Fatalf("password step: %d %+v", res.StatusCode, first)
	}
	var second api.SecondStepResponse
	res = s.call(http.MethodPost, "/api/v1/auth/mfa/totp", "",
		map[string]any{"mfaToken": first.MFAToken, "code": totpCodeAt(secret, time.Now().Add(auth.TOTPPeriod))}, &second)
	if res.StatusCode != http.StatusOK || second.Token == "" {
		s.t.Fatalf("second step: %d %+v", res.StatusCode, second)
	}
	return second.Token
}

// A project may require that the people who open it signed in with a second
// step: the same person is refused with mfa_required_for_project on a
// password-only session and let in once they have taken one, a stranger is
// still told there is no such project, and a machine identity is unaffected.
func TestAProjectThatRequiresASecondStep(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup()
	s.project(admin.Token, "homelab")
	identityID, identityToken := s.identity(admin.Token)
	s.addMemberOfKind(admin.Token, "homelab", "identity", identityID, "member")
	_, stranger := s.member(admin.Token)

	// Turning it on takes a session that has taken a second step, since a
	// password-only one would lock itself out; the administrator enrols an
	// authenticator and signs in with it, keeping the password-only session.
	secret, _ := s.enrolTOTP(admin.Token)
	stepped := s.signInWithTOTP("password1", secret)
	var patched api.ProjectResponse
	res := s.call(http.MethodPatch, "/api/v1/projects/homelab", stepped, map[string]any{"enforceMfa": true}, &patched)
	if res.StatusCode != http.StatusOK || !patched.EnforceMFA || patched.MFARequired {
		t.Fatalf("enforceMfa: %d %+v", res.StatusCode, patched)
	}

	// From here that session is refused, on the project and on everything
	// below it, and told why rather than told the project is not there.
	var bad httpx.ErrorResponse
	for _, path := range []string{
		"/api/v1/projects/homelab",
		"/api/v1/projects/homelab/permissions",
		"/api/v1/projects/homelab/environments",
		"/api/v1/projects/homelab/memberships",
		homelabFolders,
		"/api/v1/projects/homelab/environments/dev/secrets",
	} {
		res := s.call(http.MethodGet, path, admin.Token, nil, &bad)
		if res.StatusCode != http.StatusForbidden || bad.Error.Code != "mfa_required_for_project" {
			t.Errorf("%s: %d %q, want 403 mfa_required_for_project", path, res.StatusCode, bad.Error.Code)
		}
	}
	// A stranger learns nothing, least of all that the project exists.
	res = s.call(http.MethodGet, "/api/v1/projects/homelab", stranger, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")

	// The project is still listed, carrying the flag that explains the
	// refusal, so a client can say what to do about it.
	var list api.ProjectListResponse
	s.call(http.MethodGet, "/api/v1/projects", admin.Token, nil, &list)
	if len(list.Projects) != 1 || !list.Projects[0].EnforceMFA || !list.Projects[0].MFARequired {
		t.Fatalf("listing: %+v", list)
	}

	// A machine identity is exempt: its credential is already a secret
	// exchanged for a short-lived token, and it has no second step to take.
	var seen api.ProjectResponse
	res = s.call(http.MethodGet, "/api/v1/projects/homelab", identityToken, nil, &seen)
	if res.StatusCode != http.StatusOK || !seen.EnforceMFA || seen.MFARequired {
		t.Fatalf("identity: %d %+v", res.StatusCode, seen)
	}
	res = s.call(http.MethodGet, "/api/v1/projects/homelab/environments/dev/secrets", identityToken, nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("identity below the environment: %d", res.StatusCode)
	}

	// The way in is the second step itself: the same person, signed in with an
	// authenticator, is a member.
	res = s.call(http.MethodGet, "/api/v1/projects/homelab", stepped, nil, &seen)
	if res.StatusCode != http.StatusOK || !seen.EnforceMFA || seen.MFARequired {
		t.Fatalf("after the second step: %d %+v", res.StatusCode, seen)
	}
	res = s.call(http.MethodGet, "/api/v1/projects/homelab/environments/dev/secrets", stepped, nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("below the environment after the second step: %d", res.StatusCode)
	}

	// And turning it off again lets the password-only session back in, because
	// the requirement is asked on every request and nothing is cached.
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", stepped, map[string]any{"enforceMfa": false}, &patched)
	if res.StatusCode != http.StatusOK || patched.EnforceMFA || patched.MFARequired {
		t.Fatalf("enforceMfa off: %d %+v", res.StatusCode, patched)
	}
	if res := s.call(http.MethodGet, "/api/v1/projects/homelab", admin.Token, nil, &seen); res.StatusCode != http.StatusOK {
		t.Fatalf("the password-only session after it was turned off: %d", res.StatusCode)
	}
}

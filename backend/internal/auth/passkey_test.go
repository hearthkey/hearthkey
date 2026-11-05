package auth

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/webauthntest"
)

// registerPasskey runs both halves of a registration for c and returns the
// credential id the authenticator kept and the row the server stored.
func registerPasskey(t *testing.T, f *usersFixture, a *webauthntest.Authenticator, c Caller, name string) ([]byte, model.UserPasskey, []string) {
	t.Helper()
	ctx := context.Background()
	creation, err := f.auth.BeginPasskeyRegistration(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	credID, response := a.Register(t, creation, webauthntest.Ceremony{})
	row, codes, err := f.auth.FinishPasskeyRegistration(ctx, c, response, name)
	if err != nil {
		t.Fatal(err)
	}
	return credID, row, codes
}

// Where passkeys are available: WebAuthn binds a credential to an origin, so
// there has to be one a browser would run the ceremony at.
func TestRelyingPartyNeedsASecureOrigin(t *testing.T) {
	for _, tc := range []struct {
		publicURL, webURL string
		wantID            string
		wantOrigins       []string
	}{
		{publicURL: "", wantID: ""},
		{publicURL: "http://hearthkey.example", wantID: ""},
		{publicURL: "http://192.168.1.10:8080", wantID: ""},
		{publicURL: "not a url at all", wantID: ""},
		{publicURL: "https://hearthkey.example", wantID: "hearthkey.example",
			wantOrigins: []string{"https://hearthkey.example"}},
		{publicURL: "https://hearthkey.example:8443/hk", wantID: "hearthkey.example",
			wantOrigins: []string{"https://hearthkey.example:8443"}},
		// A developer on localhost is a secure context, http or not.
		{publicURL: "http://localhost:8080", wantID: "localhost",
			wantOrigins: []string{"http://localhost:8080"}},
		// The web UI may be served somewhere else; both origins are allowed
		// and the relying-party id stays the public URL's host.
		{publicURL: "https://api.hearthkey.example", webURL: "https://app.hearthkey.example",
			wantID:      "api.hearthkey.example",
			wantOrigins: []string{"https://api.hearthkey.example", "https://app.hearthkey.example"}},
		// The same origin twice is listed once.
		{publicURL: "https://hearthkey.example", webURL: "https://hearthkey.example/ui",
			wantID: "hearthkey.example", wantOrigins: []string{"https://hearthkey.example"}},
	} {
		rp := NewRelyingParty(tc.publicURL, tc.webURL)
		if rp.ID != tc.wantID {
			t.Errorf("NewRelyingParty(%q, %q).ID = %q, want %q", tc.publicURL, tc.webURL, rp.ID, tc.wantID)
			continue
		}
		if rp.Available() != (tc.wantID != "") {
			t.Errorf("NewRelyingParty(%q, %q).Available() = %v", tc.publicURL, tc.webURL, rp.Available())
		}
		if !slices.Equal(rp.Origins, tc.wantOrigins) {
			t.Errorf("NewRelyingParty(%q, %q).Origins = %v, want %v", tc.publicURL, tc.webURL, rp.Origins, tc.wantOrigins)
		}
	}
}

// With no origin to bind to, every passkey route says so rather than
// registering credentials that could never be used.
func TestPasskeysUnavailable(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	passkeysOff(f.auth)
	ctx := context.Background()
	c := f.admin

	if f.auth.PasskeysAvailable() {
		t.Fatal("passkeys are available with no relying party")
	}
	status, err := f.auth.MFAStatus(ctx, c)
	if err != nil || status.PasskeysAvailable {
		t.Fatalf("status %+v %v", status, err)
	}
	for name, err := range map[string]error{
		"list":           second(f.auth.Passkeys(ctx, c)),
		"register":       second(f.auth.BeginPasskeyRegistration(ctx, c)),
		"finish":         third(f.auth.FinishPasskeyRegistration(ctx, c, nil, "x")),
		"rename":         second(f.auth.RenamePasskey(ctx, c, uuid.New(), "x")),
		"delete":         f.auth.DeletePasskey(ctx, c, uuid.New()),
		"mfa options":    second(f.auth.BeginPasskeyMFA(ctx, "hkm_x")),
		"mfa":            second(f.auth.CompletePasskeyMFA(ctx, "hkm_x", nil, testOrigin)),
		"login options":  third(f.auth.BeginPasskeyLogin(ctx)),
		"login":          second(f.auth.CompletePasskeyLogin(ctx, uuid.New(), nil, testOrigin)),
		"step-up option": second(f.auth.BeginPasskeyStepUp(ctx, c)),
		"step-up":        second(f.auth.CompletePasskeyStepUp(ctx, c, nil, testAddr)),
	} {
		if !errors.Is(err, ErrPasskeysUnavailable) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// second and third drop the values of a multi-value call and keep the error,
// so a table can name a dozen entry points on one line each.
func second[T any](_ T, err error) error        { return err }
func third[A, B any](_ A, _ B, err error) error { return err }

// The round trip: register a passkey, and then sign in with it as the second
// step after a password.
func TestPasskeyRegisterAndSecondStep(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	c := f.admin
	a := webauthntest.New(testPublicURL)

	creation, err := f.auth.BeginPasskeyRegistration(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	// What the browser is told to ask for: this server's relying party, the
	// user's id as the handle, a discoverable credential, user verification,
	// and no attestation.
	if creation.Response.RelyingParty.ID != "hearthkey.example" || creation.Response.RelyingParty.Name != "Hearthkey" {
		t.Fatalf("relying party %+v", creation.Response.RelyingParty)
	}
	if handle, ok := creation.Response.User.ID.(protocol.URLEncodedBase64); !ok || uuid.UUID(handle) != c.User.ID {
		t.Fatalf("user handle %v", creation.Response.User.ID)
	}
	if creation.Response.Attestation != protocol.PreferNoAttestation {
		t.Fatalf("attestation %q", creation.Response.Attestation)
	}
	sel := creation.Response.AuthenticatorSelection
	if sel.ResidentKey != protocol.ResidentKeyRequirementRequired || sel.UserVerification != protocol.VerificationRequired {
		t.Fatalf("authenticator selection %+v", sel)
	}

	credID, response := a.Register(t, creation, webauthntest.Ceremony{})
	row, codes, err := f.auth.FinishPasskeyRegistration(ctx, c, response, "  ThinkPad  ")
	if err != nil {
		t.Fatal(err)
	}
	if row.Name != "ThinkPad" || !row.Synced() || row.LastUsedAt != nil {
		t.Fatalf("row %+v", row)
	}
	// A first factor of any kind issues the ten recovery codes, once.
	if len(codes) != RecoveryCodeCount {
		t.Fatalf("%d recovery codes", len(codes))
	}
	if got := f.actions(); !slicesContain(got, audit.AccountPasskeyAdded) {
		t.Fatalf("audit %v", got)
	}
	// Nothing secret is stored: the row holds a public key and no private one.
	stored, err := f.st.GetPasskeyByCredentialID(ctx, credID)
	if err != nil || stored.ID != row.ID || stored.UserID != c.User.ID {
		t.Fatalf("stored %+v %v", stored, err)
	}

	status, err := f.auth.MFAStatus(ctx, c)
	if err != nil || !status.Enabled || !status.PasskeysAvailable || len(status.Passkeys) != 1 {
		t.Fatalf("status %+v %v", status, err)
	}

	// The password step now withholds the session and offers the passkey.
	res, err := f.auth.Login(ctx, "admin@example.com", "password1", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if !res.MFARequired || !slices.Contains(res.Methods, "passkey") || res.Session.Token != "" {
		t.Fatalf("login %+v", res)
	}
	assertion, err := f.auth.BeginPasskeyMFA(ctx, res.MFAToken)
	if err != nil {
		t.Fatal(err)
	}
	// The second step names the person's own credentials, because it knows
	// who is signing in.
	if len(assertion.Response.AllowedCredentials) != 1 {
		t.Fatalf("allowed credentials %+v", assertion.Response.AllowedCredentials)
	}
	if assertion.Response.UserVerification != protocol.VerificationRequired {
		t.Fatalf("user verification %q", assertion.Response.UserVerification)
	}
	done, err := f.auth.CompletePasskeyMFA(ctx, res.MFAToken, a.Assert(t, assertion, credID, webauthntest.Ceremony{}), testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if !done.Session.AuthMethods.Has(model.AuthPasskey) || !done.Session.AuthMethods.Has(model.AuthPassword) {
		t.Fatalf("auth methods %v", done.Session.AuthMethods)
	}
	if done.Session.MFAAt == nil {
		t.Fatal("the session records no second step")
	}
	// The use is recorded and the counter moved forward.
	used, err := f.st.GetPasskeyByCredentialID(ctx, credID)
	if err != nil || used.LastUsedAt == nil || used.SignCount != 1 {
		t.Fatalf("after use %+v %v", used, err)
	}

	// The challenge is spent: the same token will not do it twice.
	assertion2, err := f.auth.BeginPasskeyMFA(ctx, res.MFAToken)
	if !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("spent challenge: %+v %v", assertion2, err)
	}

	// A second passkey issues no more recovery codes: the person has a set.
	_, _, more := registerPasskey(t, f, a, c, "YubiKey")
	if more != nil {
		t.Fatalf("a second factor reissued recovery codes: %v", more)
	}
	list, err := f.auth.Passkeys(ctx, c)
	if err != nil || len(list) != 2 {
		t.Fatalf("list %+v %v", list, err)
	}
}

// The whole sign-in: no password, no email. The credential names the person.
func TestPasskeyFirstSignIn(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	a := webauthntest.New(testPublicURL)
	credID, _, _ := registerPasskey(t, f, a, f.admin, "ThinkPad")

	id, assertion, err := f.auth.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Nobody is named: the browser offers whatever discoverable credential it
	// holds for this relying party, and user verification is what makes the
	// one credential two factors.
	if len(assertion.Response.AllowedCredentials) != 0 {
		t.Fatalf("allowed credentials %+v", assertion.Response.AllowedCredentials)
	}
	if assertion.Response.UserVerification != protocol.VerificationRequired {
		t.Fatalf("user verification %q", assertion.Response.UserVerification)
	}
	ch, err := f.st.GetLiveAuthChallengeByID(ctx, id, model.ChallengePasskeyLogin, MFAMaxAttempts, f.at)
	if err != nil || ch.UserID != nil {
		t.Fatalf("challenge %+v %v", ch, err)
	}

	res, err := f.auth.CompletePasskeyLogin(ctx, id, a.Assert(t, assertion, credID, webauthntest.Ceremony{}), testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if res.User.ID != f.admin.User.ID || res.MFARequired {
		t.Fatalf("result %+v", res)
	}
	// A discoverable credential with user verification is possession plus a
	// biometric or a PIN, so the session says a second step was taken.
	if !slices.Equal(res.Session.AuthMethods, model.AuthMethods{model.AuthPasskey}) || res.Session.MFAAt == nil {
		t.Fatalf("session %+v", res.Session.AccessToken)
	}
	if _, err := f.auth.Authenticate(ctx, res.Session.Token); err != nil {
		t.Fatalf("the session does not authenticate: %v", err)
	}

	// The ceremony is single use.
	id2, assertion2, err := f.auth.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	replay := a.Assert(t, assertion2, credID, webauthntest.Ceremony{})
	if _, err := f.auth.CompletePasskeyLogin(ctx, id2, replay, testOrigin); err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.CompletePasskeyLogin(ctx, id2, replay, testOrigin); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("spent challenge: %v", err)
	}

	// The challenge id is a lookup handle and nothing else: presented as a
	// bearer token it is unauthorized, like any other string.
	if _, err := f.auth.Authenticate(ctx, id2.String()); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("challenge id as a bearer: %v", err)
	}

	// And it expires with the challenge.
	id3, assertion3, err := f.auth.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stale := a.Assert(t, assertion3, credID, webauthntest.Ceremony{})
	f.at = f.at.Add(MFAChallengeTTL + time.Second)
	if _, err := f.auth.CompletePasskeyLogin(ctx, id3, stale, testOrigin); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("expired challenge: %v", err)
	}
}

// Somebody who can no longer sign in cannot sign in with a passkey either,
// and the refusal says no more than a wrong assertion does.
func TestPasskeyFirstSignInRefusesDisabledAccounts(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	a := webauthntest.New(testPublicURL)
	credID, _, _ := registerPasskey(t, f, a, c, "ThinkPad")

	disabled := string(model.UserDisabled)
	if _, err := f.users.Patch(ctx, f.admin, c.User.ID, UserPatch{Status: &disabled}); err != nil {
		t.Fatal(err)
	}
	id, assertion, err := f.auth.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.auth.CompletePasskeyLogin(ctx, id, a.Assert(t, assertion, credID, webauthntest.Ceremony{}), testOrigin)
	if !errors.Is(err, ErrPasskeyAssertionFailed) {
		t.Fatalf("disabled account: %v", err)
	}
}

// What makes a passkey unphishable: the authenticator signs the origin the
// browser was really on, against the relying-party id the credential was made
// for. Neither may be somebody else's.
func TestPasskeyIsBoundToOriginAndRelyingParty(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	a := webauthntest.New(testPublicURL)
	credID, _, _ := registerPasskey(t, f, a, f.admin, "ThinkPad")

	stranger := uuid.New()
	for name, c := range map[string]webauthntest.Ceremony{
		"another origin":          {Origin: "https://phish.example"},
		"another relying party":   {RelyingPartyID: "phish.example"},
		"no user handle":          {OmitUserHandle: true},
		"another person's handle": {UserHandle: stranger[:]},
	} {
		id, assertion, err := f.auth.BeginPasskeyLogin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.auth.CompletePasskeyLogin(ctx, id, a.Assert(t, assertion, credID, c), testOrigin)
		if !errors.Is(err, ErrPasskeyAssertionFailed) {
			t.Errorf("%s: %v", name, err)
		}
	}

	// And a credential registered for another relying party is not registered
	// at all: the attestation says which site it was made for.
	creation, err := f.auth.BeginPasskeyRegistration(ctx, f.admin)
	if err != nil {
		t.Fatal(err)
	}
	_, response := a.Register(t, creation, webauthntest.Ceremony{RelyingPartyID: "phish.example", Origin: "https://phish.example"})
	if _, _, err := f.auth.FinishPasskeyRegistration(ctx, f.admin, response, "Phish"); !errors.Is(err, ErrPasskeyRegistrationFailed) {
		t.Fatalf("foreign registration: %v", err)
	}
}

// A counter that did not move forward is the specification's clone signal:
// at least two copies of the private key may exist, so the assertion is
// logged and refused rather than scored.
func TestPasskeySignCountRegressionIsRefused(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	a := webauthntest.New(testPublicURL)
	credID, _, _ := registerPasskey(t, f, a, f.admin, "ThinkPad")

	// One honest sign-in moves the counter to 1.
	id, assertion, err := f.auth.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.CompletePasskeyLogin(ctx, id, a.Assert(t, assertion, credID, webauthntest.Ceremony{}), testOrigin); err != nil {
		t.Fatal(err)
	}

	stuck := uint32(1)
	id, assertion, err = f.auth.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.auth.CompletePasskeyLogin(ctx, id, a.Assert(t, assertion, credID, webauthntest.Ceremony{SignCount: &stuck}), testOrigin)
	if !errors.Is(err, ErrPasskeyAssertionFailed) {
		t.Fatalf("a counter that stood still: %v", err)
	}
	row, err := f.st.GetPasskeyByCredentialID(ctx, credID)
	if err != nil || row.SignCount != 1 {
		t.Fatalf("counter moved on a refused assertion: %+v %v", row, err)
	}
}

// Stepping a session up with a passkey, which is the other way to satisfy
// what a sensitive change asks for.
func TestPasskeyStepUp(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	a := webauthntest.New(testPublicURL)
	credID, _, _ := registerPasskey(t, f, a, f.admin, "ThinkPad")

	// Sign in with the passkey, which is a whole sign-in. Signing in is not a
	// step-up, so this session starts unsatisfied: a change made straight
	// afterwards still asks once.
	id, options, err := f.auth.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.auth.CompletePasskeyLogin(ctx, id, a.Assert(t, options, credID, webauthntest.Ceremony{}), testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	c, err := f.auth.Authenticate(ctx, res.Session.Token)
	if err != nil {
		t.Fatal(err)
	}
	state, err := f.auth.StepUp(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if state.Satisfied || !slices.Equal(state.Methods, []string{"passkey", "password"}) || state.TOTPRequired {
		t.Fatalf("state %+v", state)
	}

	assertion, err := f.auth.BeginPasskeyStepUp(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(assertion.Response.AllowedCredentials) != 1 {
		t.Fatalf("allowed credentials %+v", assertion.Response.AllowedCredentials)
	}
	until, err := f.auth.CompletePasskeyStepUp(ctx, c, a.Assert(t, assertion, credID, webauthntest.Ceremony{}), testAddr)
	if err != nil {
		t.Fatal(err)
	}
	if until != f.at.Add(StepUpWindow) {
		t.Fatalf("stepped up until %s", until)
	}
	if got := f.actions(); !slicesContain(got, audit.AccountSteppedUp) {
		t.Fatalf("audit %v", got)
	}
	// The window is on the session row, so this device is satisfied and the
	// account is not: another session of the same person still has to ask.
	stepped, err := f.auth.Authenticate(ctx, res.Session.Token)
	if err != nil {
		t.Fatal(err)
	}
	if state, err = f.auth.StepUp(ctx, stepped); err != nil || !state.Satisfied {
		t.Fatalf("the stepped-up session is not satisfied: %+v %v", state, err)
	}
	if state, err = f.auth.StepUp(ctx, f.admin); err != nil || state.Satisfied {
		t.Fatalf("another session of the same person is stepped up: %+v %v", state, err)
	}

	// A wrong assertion costs an attempt and never steps the session up.
	assertion, err = f.auth.BeginPasskeyStepUp(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	wrong := a.Assert(t, assertion, credID, webauthntest.Ceremony{Origin: "https://phish.example"})
	if _, err := f.auth.CompletePasskeyStepUp(ctx, c, wrong, testAddr); !errors.Is(err, ErrPasskeyAssertionFailed) {
		t.Fatalf("wrong origin: %v", err)
	}
}

// Renaming and removing, and what removing the last factor takes with it.
func TestPasskeyRenameAndRemove(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	c := f.admin
	a := webauthntest.New(testPublicURL)
	_, row, codes := registerPasskey(t, f, a, c, "ThinkPad")
	if len(codes) != RecoveryCodeCount {
		t.Fatalf("%d recovery codes", len(codes))
	}

	renamed, err := f.auth.RenamePasskey(ctx, c, row.ID, " Work laptop ")
	if err != nil || renamed.Name != "Work laptop" {
		t.Fatalf("rename %+v %v", renamed, err)
	}
	// Somebody else's passkey, and one that does not exist, are one answer.
	if _, err := f.auth.RenamePasskey(ctx, c, uuid.New(), "x"); !errors.Is(err, ErrPasskeyNotFound) {
		t.Errorf("rename unknown: %v", err)
	}
	if err := f.auth.DeletePasskey(ctx, c, uuid.New()); !errors.Is(err, ErrPasskeyNotFound) {
		t.Errorf("delete unknown: %v", err)
	}

	// A second factor beside it: removing one is not removing the last.
	_, second, _ := registerPasskey(t, f, a, c, "YubiKey")
	if err := f.auth.DeletePasskey(ctx, c, second.ID); err != nil {
		t.Fatal(err)
	}
	left, err := f.st.CountRecoveryCodes(ctx, c.User.ID)
	if err != nil || left != RecoveryCodeCount {
		t.Fatalf("recovery codes after removing one of two: %d %v", left, err)
	}

	// Removing the last one turns two-step verification off and takes the
	// recovery codes with it: they are the way back to a factor, not one.
	if err := f.auth.DeletePasskey(ctx, c, row.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.actions(); !slicesContain(got, audit.AccountPasskeyRemoved) || !slicesContain(got, audit.AccountPasskeyRenamed) {
		t.Fatalf("audit %v", got)
	}
	status, err := f.auth.MFAStatus(ctx, c)
	if err != nil || status.Enabled || len(status.Passkeys) != 0 || status.RecoveryCodesRemaining != 0 {
		t.Fatalf("status %+v %v", status, err)
	}
	left, err = f.st.CountRecoveryCodes(ctx, c.User.ID)
	if err != nil || left != 0 {
		t.Fatalf("recovery codes after the last factor: %d %v", left, err)
	}
	// And the password alone signs in again.
	res, err := f.auth.Login(ctx, "admin@example.com", "password1", testOrigin)
	if err != nil || res.MFARequired {
		t.Fatalf("login %+v %v", res, err)
	}
}

// An authenticator that has one of the person's credentials still has to be
// offered one they hold: a passkey deleted here is refused there.
func TestPasskeyDeletedIsNoLongerAccepted(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	a := webauthntest.New(testPublicURL)
	credID, row, _ := registerPasskey(t, f, a, f.admin, "ThinkPad")
	if err := f.auth.DeletePasskey(ctx, f.admin, row.ID); err != nil {
		t.Fatal(err)
	}
	id, assertion, err := f.auth.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.auth.CompletePasskeyLogin(ctx, id, a.Assert(t, assertion, credID, webauthntest.Ceremony{}), testOrigin)
	if !errors.Is(err, ErrPasskeyAssertionFailed) {
		t.Fatalf("deleted credential: %v", err)
	}
	if _, err := f.st.GetPasskeyByCredentialID(ctx, credID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("row survived: %v", err)
	}
}

// A person's credentials go with them when the account is deleted, which
// anonymises the row rather than cascading.
func TestAnonymiseRemovesPasskeys(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	a := webauthntest.New(testPublicURL)
	credID, _, _ := registerPasskey(t, f, a, c, "ThinkPad")

	if err := f.users.Delete(ctx, f.admin, c.User.ID, c.User.Email); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.GetPasskeyByCredentialID(ctx, credID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a deleted person kept a credential: %v", err)
	}
}

package auth

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// enrol sets an authenticator up for c and confirms it, returning the raw
// secret so the test can compute codes, and the recovery codes it was issued.
func (f *usersFixture) enrol(t *testing.T, c Caller) ([]byte, []string) {
	t.Helper()
	ctx := context.Background()
	setup, err := f.auth.BeginTOTP(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := base32NoPad.DecodeString(setup.Secret)
	if err != nil {
		t.Fatal(err)
	}
	codes, err := f.auth.ConfirmTOTP(ctx, c, f.code(secret), testAddr)
	if err != nil {
		t.Fatal(err)
	}
	return secret, codes
}

// code is the authenticator code for the next time step. It moves the
// fixture's clock on first, because a code is accepted once in its own thirty
// seconds and a test that wants a working code wants a fresh one.
func (f *usersFixture) code(secret []byte) string {
	f.tick()
	return totpCode(secret, totpStep(f.at), TOTPDigits)
}

// attemptsLeft reads the params a wrong-code error carries.
func attemptsLeft(t *testing.T, err error) int {
	t.Helper()
	var coded *apierr.Error
	if !errors.As(err, &coded) {
		t.Fatalf("%v carries no code", err)
	}
	left, ok := coded.Params["attemptsLeft"].(int)
	if !ok {
		t.Fatalf("%v carries no attemptsLeft: %v", err, coded.Params)
	}
	return left
}

// Setting an authenticator up: the secret comes back once, is sealed in the
// database, and a current code turns it on and hands over the recovery codes.
func TestEnrolAuthenticator(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)

	setup, err := f.auth.BeginTOTP(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(setup.OtpauthURI, "otpauth://totp/Hearthkey:dana%40example.com?") {
		t.Fatalf("uri %q", setup.OtpauthURI)
	}
	secret, err := base32NoPad.DecodeString(setup.Secret)
	if err != nil {
		t.Fatal(err)
	}

	// A database dump alone yields no working secret: the row holds the
	// sealed blob and nothing that looks like the base32 string.
	row, err := f.st.GetUserTOTP(ctx, c.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Confirmed() {
		t.Fatal("an unconfirmed set-up is already a factor")
	}
	if bytes.Contains(row.SealedSecret, secret) || bytes.Contains(row.SealedSecret, []byte(setup.Secret)) {
		t.Fatal("the sealed secret contains the secret")
	}
	// It opens only under the right associated data, which binds it to the row.
	if _, err := f.ring.Open(totpAD(f.admin.User.ID), row.KMSKeyVersion, row.SealedSecret); err == nil {
		t.Fatal("the secret opened under another person's associated data")
	}

	// It is not a factor until a code confirms it, so login still gives a
	// session straight away.
	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil || res.MFARequired {
		t.Fatalf("login before confirming: %+v %v", res, err)
	}

	// A wrong code does not turn it on.
	if _, err := f.auth.ConfirmTOTP(ctx, c, "000000", testAddr); !errors.Is(err, ErrMFACodeInvalid) {
		t.Fatalf("wrong code: %v", err)
	}
	codes, err := f.auth.ConfirmTOTP(ctx, c, f.code(secret), testAddr)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != RecoveryCodeCount {
		t.Fatalf("%d recovery codes", len(codes))
	}
	if got := f.actions(); !slicesContain(got, audit.AccountTOTPEnabled) || !slicesContain(got, audit.AccountRecoveryCodesRegenerated) {
		t.Fatalf("audit %v", got)
	}

	// A second set-up is refused while one is running, and confirming again
	// says the same.
	if _, err := f.auth.BeginTOTP(ctx, c); !errors.Is(err, ErrTOTPAlreadyEnabled) {
		t.Fatalf("second set-up: %v", err)
	}
	if _, err := f.auth.ConfirmTOTP(ctx, c, f.code(secret), testAddr); !errors.Is(err, ErrTOTPAlreadyEnabled) {
		t.Fatalf("second confirmation: %v", err)
	}

	status, err := f.auth.MFAStatus(ctx, c)
	if err != nil || !status.Enabled || status.TOTP == nil || status.RecoveryCodesRemaining != RecoveryCodeCount {
		t.Fatalf("status %+v %v", status, err)
	}
}

// With a factor enrolled the password step hands over a challenge and no
// session at all, and the second step is what mints one.
func TestLoginBecomesTwoSteps(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	secret, _ := f.enrol(t, c)

	before, err := f.st.ListUserSessions(ctx, dana.ID, f.auth.now())
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if !res.MFARequired || res.Session.Token != "" || res.Session.ID != (model.AccessToken{}).ID {
		t.Fatalf("login result %+v", res)
	}
	if !strings.HasPrefix(res.MFAToken, "hkm_") {
		t.Fatalf("challenge token %q", res.MFAToken)
	}
	if strings.Join(res.Methods, ",") != "totp,recovery" || res.ExpiresIn != int(MFAChallengeTTL/time.Second) {
		t.Fatalf("methods %v expires %d", res.Methods, res.ExpiresIn)
	}
	after, err := f.st.ListUserSessions(ctx, dana.ID, f.auth.now())
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("the password step made %d sessions", len(after)-len(before))
	}

	// A challenge token is not a session, whatever a client does with it.
	if _, err := f.auth.Authenticate(ctx, res.MFAToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("challenge token as a bearer: %v", err)
	}

	done, err := f.auth.CompleteTOTP(ctx, res.MFAToken, f.code(secret), testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if done.Session.Token == "" || done.MFARequired {
		t.Fatalf("second step %+v", done)
	}
	methods := done.Session.AuthMethods
	if len(methods) != 2 || !methods.Has(model.AuthPassword) || !methods.Has(model.AuthTOTP) {
		t.Fatalf("session methods %v", methods)
	}
	if done.Session.MFAAt == nil {
		t.Fatal("the session does not say when the second step happened")
	}

	// The challenge is spent: the same token cannot mint a second session.
	if _, err := f.auth.CompleteTOTP(ctx, res.MFAToken, f.code(secret), testOrigin); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("reused challenge: %v", err)
	}
}

// A code accepted once is refused for the rest of its own thirty seconds.
func TestAuthenticatorCodeIsSingleUse(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	secret, _ := f.enrol(t, c)

	code := f.code(secret)
	first, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.CompleteTOTP(ctx, first.MFAToken, code, testOrigin); err != nil {
		t.Fatal(err)
	}
	second, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.CompleteTOTP(ctx, second.MFAToken, code, testOrigin); !errors.Is(err, ErrMFACodeInvalid) {
		t.Fatalf("the same code twice: %v", err)
	}
	// The next step's code works, so it is the step that was spent and not
	// the authenticator.
	if _, err := f.auth.CompleteTOTP(ctx, second.MFAToken, f.code(secret), testOrigin); err != nil {
		t.Fatalf("the next code: %v", err)
	}
}

// Five wrong codes burn the challenge, and the sixth request says so rather
// than letting the right code through.
func TestFiveWrongCodesBurnTheChallenge(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	secret, _ := f.enrol(t, c)

	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	for i := range MFAMaxAttempts {
		_, err := f.auth.CompleteTOTP(ctx, res.MFAToken, "000000", testOrigin)
		var limited *RateLimitedError
		if errors.As(err, &limited) {
			// The credential limiter slows a run of failures down; the
			// challenge budget is what this test is about, so keep going.
			continue
		}
		if !errors.Is(err, ErrMFACodeInvalid) {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
		if left := attemptsLeft(t, err); left != MFAMaxAttempts-i-1 {
			t.Fatalf("attempt %d left %d", i+1, left)
		}
	}
	if _, err := f.auth.CompleteTOTP(ctx, res.MFAToken, f.code(secret), testOrigin); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("the right code after five wrong ones: %v", err)
	}
	// Starting again from the password works: the account is not locked.
	again, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if again.MFAToken == res.MFAToken {
		t.Fatal("the burnt challenge came back")
	}
}

// A recovery code signs in once, and the answer says how many are left.
func TestRecoveryCodeSignsInOnce(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	_, codes := f.enrol(t, c)

	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	done, err := f.auth.CompleteRecovery(ctx, res.MFAToken, strings.ToUpper(codes[0]), testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if done.RecoveryCodesRemaining != RecoveryCodeCount-1 {
		t.Fatalf("%d codes left", done.RecoveryCodesRemaining)
	}
	if !done.Session.AuthMethods.Has(model.AuthRecovery) {
		t.Fatalf("session methods %v", done.Session.AuthMethods)
	}
	if !slicesContain(f.actions(), audit.AccountRecoveryCodeUsed) {
		t.Fatalf("audit %v", f.actions())
	}

	// The same code again is refused, and counts against the challenge.
	next, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.CompleteRecovery(ctx, next.MFAToken, codes[0], testOrigin); !errors.Is(err, ErrRecoveryCodeInvalid) {
		t.Fatalf("a spent code: %v", err)
	}

	// Regenerating replaces all ten: the ones that were shown stop working.
	fresh, err := f.auth.RegenerateRecoveryCodes(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(fresh) != RecoveryCodeCount {
		t.Fatalf("%d fresh codes", len(fresh))
	}
	status, err := f.auth.MFAStatus(ctx, c)
	if err != nil || status.RecoveryCodesRemaining != RecoveryCodeCount {
		t.Fatalf("status %+v %v", status, err)
	}
	third, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.CompleteRecovery(ctx, third.MFAToken, codes[1], testOrigin); !errors.Is(err, ErrRecoveryCodeInvalid) {
		t.Fatalf("a replaced code: %v", err)
	}
	if _, err := f.auth.CompleteRecovery(ctx, third.MFAToken, fresh[0], testOrigin); err != nil {
		t.Fatalf("a fresh code: %v", err)
	}
}

// Removing the authenticator turns two-step verification off and takes the
// recovery codes with it: they are the way back to a factor, not one.
func TestRemovingTheLastFactor(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	f.enrol(t, c)

	if err := f.auth.DeleteTOTP(ctx, c); err != nil {
		t.Fatal(err)
	}
	status, err := f.auth.MFAStatus(ctx, c)
	if err != nil || status.Enabled || status.TOTP != nil || status.RecoveryCodesRemaining != 0 {
		t.Fatalf("status %+v %v", status, err)
	}
	if !slicesContain(f.actions(), audit.AccountTOTPDisabled) {
		t.Fatalf("audit %v", f.actions())
	}
	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil || res.MFARequired || res.Session.Token == "" {
		t.Fatalf("login after removing the factor: %+v %v", res, err)
	}
	// Having none is not an error, so the control is safe to repeat.
	if err := f.auth.DeleteTOTP(ctx, c); err != nil {
		t.Fatalf("removing nothing: %v", err)
	}
	// And there is nothing to regenerate codes for.
	if _, err := f.auth.RegenerateRecoveryCodes(ctx, c); !errors.Is(err, ErrMFAMethodUnavailable) {
		t.Fatalf("regenerating with no factor: %v", err)
	}
}

// A password reset never removes a factor: if it did, the mailbox would be the
// only credential that mattered.
func TestPasswordResetKeepsTheFactor(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "smtp")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	secret, codes := f.enrol(t, c)

	link, err := f.users.IssueResetLink(ctx, f.admin, dana.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	token := link.URL[strings.LastIndex(link.URL, "/")+1:]
	if err := f.users.ResetPassword(ctx, token, "password3"); err != nil {
		t.Fatal(err)
	}

	// The new password still only gets as far as the second step.
	res, err := f.auth.Login(ctx, "dana@example.com", "password3", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if !res.MFARequired || res.Session.Token != "" {
		t.Fatalf("login after a reset: %+v", res)
	}
	status, err := f.auth.MFAStatus(ctx, c)
	if err != nil || !status.Enabled || status.RecoveryCodesRemaining != len(codes) {
		t.Fatalf("factors after a reset: %+v %v", status, err)
	}
	if _, err := f.auth.CompleteTOTP(ctx, res.MFAToken, f.code(secret), testOrigin); err != nil {
		t.Fatalf("second step after a reset: %v", err)
	}
}

// A challenge belongs to one person and one purpose, and a disabled account
// cannot finish one.
func TestChallengeRefusals(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	secret, _ := f.enrol(t, c)

	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "nonsense", "hkm_nonsense", "hki_" + strings.TrimPrefix(res.MFAToken, "hkm_")} {
		if _, err := f.auth.CompleteTOTP(ctx, bad, f.code(secret), testOrigin); !errors.Is(err, ErrMFATokenInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	// Disabling the account between the two steps ends the sign-in.
	disabled := "disabled"
	if _, err := f.users.Patch(ctx, f.admin, dana.ID, UserPatch{Status: &disabled}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.CompleteTOTP(ctx, res.MFAToken, f.code(secret), testOrigin); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("a disabled account finished a sign-in: %v", err)
	}
}

// Nobody can offer a second step they have not set up.
func TestSecondStepNeedsTheMethod(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	secret, codes := f.enrol(t, c)

	// Spend every recovery code, then ask for one.
	for _, code := range codes {
		if err := f.st.UseRecoveryCode(ctx, c.User.ID, HashRecoveryCode(code), f.auth.now()); err != nil {
			t.Fatal(err)
		}
	}
	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.Methods, ",") != "totp" {
		t.Fatalf("methods with no codes left: %v", res.Methods)
	}
	if _, err := f.auth.CompleteRecovery(ctx, res.MFAToken, codes[0], testOrigin); !errors.Is(err, ErrMFAMethodUnavailable) {
		t.Fatalf("recovery with none left: %v", err)
	}
	// The authenticator still works on the same challenge.
	if _, err := f.auth.CompleteTOTP(ctx, res.MFAToken, f.code(secret), testOrigin); err != nil {
		t.Fatal(err)
	}
}

// A CLI session approved from a browser inherits how that browser signed in,
// because nothing more is proved at the approval.
func TestCLISessionInheritsTheApproversMethods(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	secret, _ := f.enrol(t, c)

	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	done, err := f.auth.CompleteTOTP(ctx, res.MFAToken, f.code(secret), testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	approver, err := f.auth.Authenticate(ctx, done.Session.Token)
	if err != nil {
		t.Fatal(err)
	}
	start, err := f.auth.StartCLILogin(ctx, "dana@thinkpad", testAddr)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.auth.ApproveCLILogin(ctx, approver, start.ID, start.UserCode, testOrigin); err != nil {
		t.Fatal(err)
	}
	poll, err := f.auth.PollCLILogin(ctx, start.ID, start.Secret)
	if err != nil {
		t.Fatal(err)
	}
	tok := poll.Session.AccessToken
	if !tok.AuthMethods.Has(model.AuthTOTP) || !tok.AuthMethods.Has(model.AuthPassword) || tok.MFAAt == nil {
		t.Fatalf("cli session %+v", tok)
	}
}

// A CLI label is cut on a character boundary: a cut through a multi-byte
// character would leave bytes a text column cannot hold.
func TestCLILoginLabelIsCutOnACharacterBoundary(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	// The last character straddles the limit, so a byte cut would split it.
	label := strings.Repeat("a", maxCLILoginLabel-1) + "é" + "tail"
	start, err := f.auth.StartCLILogin(ctx, label, testAddr)
	if err != nil {
		t.Fatal(err)
	}
	row, err := f.st.GetCLILogin(ctx, start.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8Valid(row.Label) {
		t.Fatalf("label is not valid UTF-8: %q", row.Label)
	}
	if len(row.Label) != maxCLILoginLabel-1 {
		t.Fatalf("label kept %d bytes, want %d", len(row.Label), maxCLILoginLabel-1)
	}
}

func utf8Valid(s string) bool { return strings.ToValidUTF8(s, "\x00") == s }

// A session that has just signed in has not stepped up: signing in is not
// the same act as re-proving in front of a change.
func TestStepUpGuards(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	secret, _ := f.enrol(t, c)

	// Without a factor there is nothing more to prove than the current
	// password those routes already take.
	if st, err := f.auth.StepUp(ctx, f.admin); err != nil || !st.Satisfied {
		t.Fatalf("an admin with no factor: %+v %v", st, err)
	}

	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	done, err := f.auth.CompleteTOTP(ctx, res.MFAToken, f.code(secret), testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	signedIn, err := f.auth.Authenticate(ctx, done.Session.Token)
	if err != nil {
		t.Fatal(err)
	}
	st, err := f.auth.StepUp(ctx, signedIn)
	if err != nil {
		t.Fatal(err)
	}
	if st.Satisfied || !st.TOTPRequired || strings.Join(st.Methods, ",") != "password" {
		t.Fatalf("step-up state %+v", st)
	}
	var coded *apierr.Error
	if !errors.As(st.Refusal(), &coded) || coded.Code != "step_up_required" {
		t.Fatalf("refusal %v", st.Refusal())
	}

	// The password alone is not enough once an authenticator is enrolled.
	if _, err := f.auth.DoStepUp(ctx, signedIn, memberPassword, "", testAddr); !errors.Is(err, ErrMFACodeInvalid) {
		t.Fatalf("no code: %v", err)
	}
	if _, err := f.auth.DoStepUp(ctx, signedIn, "wrong", f.code(secret), testAddr); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	until, err := f.auth.DoStepUp(ctx, signedIn, memberPassword, f.code(secret), testAddr)
	if err != nil {
		t.Fatal(err)
	}
	if d := until.Sub(f.at); d != StepUpWindow {
		t.Fatalf("window %s", d)
	}
	if !slicesContain(f.actions(), audit.AccountSteppedUp) {
		t.Fatalf("audit %v", f.actions())
	}

	// The window is on the session row, so the caller has to be read again.
	stepped, err := f.auth.Authenticate(ctx, done.Session.Token)
	if err != nil {
		t.Fatal(err)
	}
	if st, err := f.auth.StepUp(ctx, stepped); err != nil || !st.Satisfied {
		t.Fatalf("after stepping up: %+v %v", st, err)
	}
	// And it runs out.
	f.at = f.at.Add(StepUpWindow + time.Minute)
	if st, err := f.auth.StepUp(ctx, stepped); err != nil || st.Satisfied {
		t.Fatalf("after the window: %+v %v", st, err)
	}
}

// Changing a password records it and tells the address, because a change
// nobody asked for is exactly what someone needs to hear about.
func TestChangePasswordRecordsAndNotifies(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "smtp")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)

	before := len(f.sender.messages())
	if err := f.auth.ChangePassword(ctx, c, memberPassword, "password9", testAddr); err != nil {
		t.Fatal(err)
	}
	if !slicesContain(f.actions(), audit.AccountPasswordChanged) {
		t.Fatalf("audit %v", f.actions())
	}
	msgs := f.sender.messages()
	if len(msgs) != before+1 || msgs[len(msgs)-1].To[0] != "dana@example.com" {
		t.Fatalf("messages %+v", msgs)
	}
	// The notice carries no link: it is a warning, not a way in.
	if strings.Contains(msgs[len(msgs)-1].Text, "http") {
		t.Fatalf("the notice carries a link: %q", msgs[len(msgs)-1].Text)
	}
}

// The challenge table is not the session table: a challenge cannot be
// resolved as one, and a session token is not a challenge.
func TestChallengesAreNotSessions(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	secret, _ := f.enrol(t, c)

	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.GetAccessTokenByHash(ctx, HashToken(res.MFAToken)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a challenge is in access_tokens: %v", err)
	}
	if _, _, err := f.auth.liveChallenge(ctx, c.Token.ID.String(), model.ChallengeMFALogin); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("a session id resolved as a challenge: %v", err)
	}
	if _, err := f.auth.CompleteTOTP(ctx, res.MFAToken, f.code(secret), testOrigin); err != nil {
		t.Fatal(err)
	}
}

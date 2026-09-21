package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// A second factor turns signing in into two steps. The password step goes
// through the same limits as before and answers with a challenge instead of a
// session; only the second step mints one, and it records what was proved.

var (
	// ErrTOTPAlreadyEnabled refuses setting an authenticator up for somebody
	// who already has one running: it is removed first, which needs a recent
	// re-proof of its own.
	ErrTOTPAlreadyEnabled = apierr.New("totp_already_enabled", "an authenticator app is already set up")
	// ErrTOTPNotPending answers a confirmation with no set-up waiting for it.
	ErrTOTPNotPending = apierr.New("totp_not_pending", "no authenticator app is waiting to be confirmed")
)

// totpAD binds a sealed authenticator secret to the person it belongs to, so
// a row copied onto another account cannot be opened.
func totpAD(userID uuid.UUID) string { return "hk:totp:" + userID.String() }

// Factors is what one person has set up, as the login and account paths read
// it together.
type Factors struct {
	// TOTP is the authenticator row, confirmed or not; nil when there is none.
	TOTP *model.UserTOTP
	// Passkeys counts the WebAuthn credentials this person registered.
	Passkeys int
	// PasskeysAvailable is whether this server can verify one at all. A
	// credential outlives the public URL it was bound to, so a person can
	// hold passkeys on a server that can no longer offer them.
	PasskeysAvailable bool
	// RecoveryCodesRemaining counts the codes that have not been spent.
	RecoveryCodesRemaining int
}

// Enabled reports whether this person signs in in two steps. A registered
// passkey counts whether or not this server can still verify one: the factor
// exists, and saying otherwise would turn two-step verification off for
// somebody who never removed anything.
func (f Factors) Enabled() bool {
	return (f.TOTP != nil && f.TOTP.Confirmed()) || f.Passkeys > 0
}

// UsablePasskey reports whether a passkey is a second step this person can
// actually take here and now.
func (f Factors) UsablePasskey() bool { return f.Passkeys > 0 && f.PasskeysAvailable }

// Methods is what the second step may be, in the order the design offers
// them. It is what the login result and the step-up refusal both name.
func (f Factors) Methods() []string {
	methods := make([]string, 0, 3)
	if f.UsablePasskey() {
		methods = append(methods, "passkey")
	}
	if f.TOTP != nil && f.TOTP.Confirmed() {
		methods = append(methods, "totp")
	}
	if f.RecoveryCodesRemaining > 0 {
		methods = append(methods, "recovery")
	}
	return methods
}

// factors reads what a person has set up.
func (s *Service) factors(ctx context.Context, userID uuid.UUID) (Factors, error) {
	f := Factors{PasskeysAvailable: s.rp.Available()}
	totp, err := s.st.GetUserTOTP(ctx, userID)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return Factors{}, fmt.Errorf("get authenticator: %w", err)
	default:
		f.TOTP = &totp
	}
	passkeys, err := s.st.CountPasskeys(ctx, userID)
	if err != nil {
		return Factors{}, fmt.Errorf("count passkeys: %w", err)
	}
	f.Passkeys = passkeys
	n, err := s.st.CountRecoveryCodes(ctx, userID)
	if err != nil {
		return Factors{}, fmt.Errorf("count recovery codes: %w", err)
	}
	f.RecoveryCodesRemaining = n
	return f, nil
}

// LoginResult is what the password step produced: a session, or the challenge
// that has to be completed before there is one. Exactly one of the two is
// filled in, which is the "login result" P2 names.
type LoginResult struct {
	User model.User
	// Session is the zero value while MFARequired.
	Session Session
	// MFARequired means this person has a confirmed second factor. No cookie
	// and no token exist yet: MFAToken is what the second step carries.
	MFARequired bool
	// MFAEnrollmentRequired means the instance policy applies to this person
	// and they have no factor at all, so they set one up before there is a
	// session. MFAToken is the mfa_enroll challenge the four enrolment routes
	// accept and nothing else does.
	MFAEnrollmentRequired bool
	MFAToken              string
	Methods               []string
	// ExpiresIn is how long the challenge lasts, in seconds.
	ExpiresIn int
	// RecoveryCodesRemaining is set by a sign-in that spent a recovery code,
	// so the answer can say how many are left.
	RecoveryCodesRemaining int
}

// challengeResult describes the challenge a first step left behind.
func challengeResult(user model.User, token string, methods []string) LoginResult {
	return LoginResult{
		User: user, MFARequired: true, MFAToken: token, Methods: methods,
		ExpiresIn: int(MFAChallengeTTL / time.Second),
	}
}

// enrolment is the answer to a correct password from somebody the instance
// policy applies to who has no factor: a challenge of purpose mfa_enroll, and
// no session at all. Turning enforcement on therefore locks nobody out — they
// set a factor up inside the sign-in and receive the session at the end of it.
func (s *Service) enrolment(ctx context.Context, user model.User, addr string) (LoginResult, error) {
	token, err := s.issueChallenge(ctx, user.ID, model.ChallengeMFAEnroll)
	if err != nil {
		return LoginResult{}, err
	}
	s.log.Info("login awaiting enrolment", "user", user.ID, "addr", addr)
	return LoginResult{
		User: user, MFAEnrollmentRequired: true, MFAToken: token, Methods: s.enrolmentMethods(),
		ExpiresIn: int(MFAChallengeTTL / time.Second),
	}, nil
}

// enrolmentMethods is what a factor may be set up as here and now, in the
// order the design offers them. Recovery codes are never among them: they are
// the way back to a factor rather than one.
func (s *Service) enrolmentMethods() []string {
	methods := make([]string, 0, 2)
	if s.rp.Available() {
		methods = append(methods, "passkey")
	}
	return append(methods, "totp")
}

// userCaller is a person as the helpers that record and issue for them take
// one, on the paths where no session exists yet. Enrolment inside the login
// flow is the whole of it: the challenge is the credential, and the session
// is what the enrolment produces.
func userCaller(user model.User) Caller {
	return Caller{Principal: model.Principal{Type: model.PrincipalUser, ID: user.ID}, User: &user}
}

// secondStep is what one of the routes that finish a sign-in has to do: check
// the credential it was given and say what the session should record. It runs
// inside the challenge's attempt budget and the credential limiter.
type secondStep struct {
	// method is "otp", "recovery" or "passkey", for the log.
	method model.AuthMethod
	// invalid is the code a wrong credential answers with.
	invalid *apierr.Error
	// verify reports whether the credential was right. It is what spends a
	// single-use credential, so that two requests cannot both win. It is
	// given the challenge as well as the person, because a passkey's
	// ceremony state lives on that row.
	verify func(ctx context.Context, ch model.AuthChallenge, user model.User, now time.Time) (bool, error)
}

// complete runs a second step against a challenge token of one purpose and,
// when it passes, spends the challenge and issues the session the first step
// withheld. Every failure counts against the challenge and against the
// credential limiter's backoff, so guessing a code is slowed exactly as
// guessing a password is. The purpose is what keeps the two kinds of token
// apart: an mfa_enroll token resolves on no mfa_login route, and the reverse.
func (s *Service) complete(ctx context.Context, mfaToken string, purpose model.ChallengePurpose, step secondStep, o Origin) (LoginResult, error) {
	ch, user, err := s.liveChallenge(ctx, mfaToken, purpose)
	if err != nil {
		return LoginResult{}, err
	}
	now := s.now()
	err = s.checkCredential(ctx, user.Email, o.Addr, func(ctx context.Context) (bool, error) {
		return step.verify(ctx, ch, user, now)
	})
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		s.log.Warn("second step failed", "user", user.ID, "method", step.method, "addr", o.Addr)
		return LoginResult{}, s.failChallenge(ctx, ch, step.invalid)
	case err != nil:
		return LoginResult{}, err
	}
	// The challenge is spent only once the credential has been accepted, so a
	// wrong code costs an attempt and a right one costs the whole challenge.
	if err := s.st.ConsumeAuthChallenge(ctx, ch.ID, now); err != nil {
		return LoginResult{}, ErrMFATokenInvalid
	}
	sess, err := s.issueSecondStep(ctx, user, step.method, o, now)
	if err != nil {
		return LoginResult{}, err
	}
	s.log.Info("login", "user", user.ID, "method", step.method, "addr", o.Addr)
	return LoginResult{User: user, Session: sess}, nil
}

// issueSecondStep mints the session a completed sign-in gets: the password
// plus whatever the second step proved, and the moment it was proved at.
func (s *Service) issueSecondStep(ctx context.Context, user model.User, method model.AuthMethod, o Origin, now time.Time) (Session, error) {
	sess, err := s.issueFrom(ctx, newToken{
		Principal:   model.Principal{Type: model.PrincipalUser, ID: user.ID},
		Kind:        model.TokenBrowser,
		Origin:      o,
		AuthMethods: model.AuthMethods{model.AuthPassword, method},
		MFAAt:       &now,
	}, now, now.Add(SessionTTL))
	if err != nil {
		return Session{}, err
	}
	if err := s.st.TouchUserLogin(ctx, user.ID, now); err != nil {
		return Session{}, fmt.Errorf("record login: %w", err)
	}
	return sess, nil
}

// CompleteTOTP finishes a sign-in with an authenticator code. The code's time
// step is recorded in the same statement that checks it, so a code accepted
// once is refused for the rest of its own window.
func (s *Service) CompleteTOTP(ctx context.Context, mfaToken, code string, o Origin) (LoginResult, error) {
	return s.complete(ctx, mfaToken, model.ChallengeMFALogin, secondStep{
		method: model.AuthTOTP, invalid: ErrMFACodeInvalid,
		verify: func(ctx context.Context, _ model.AuthChallenge, user model.User, now time.Time) (bool, error) {
			return s.checkTOTP(ctx, user.ID, code, now)
		},
	}, o)
}

// checkTOTP opens the person's sealed secret, checks the code against the
// steps around now, and spends the step it belonged to. It reports false for
// every wrong or replayed code and an error only for a real failure.
func (s *Service) checkTOTP(ctx context.Context, userID uuid.UUID, code string, now time.Time) (bool, error) {
	secret, row, err := s.openTOTP(ctx, userID)
	if err != nil {
		return false, err
	}
	if !row.Confirmed() {
		return false, ErrMFAMethodUnavailable
	}
	var after int64
	if row.LastUsedStep != nil {
		after = *row.LastUsedStep
	}
	step, ok := verifyTOTP(secret, code, now, after)
	if !ok {
		return false, nil
	}
	// The step moves forward in the statement that checks it, so two requests
	// presenting the same code cannot both be accepted.
	switch err := s.st.UseTOTPStep(ctx, userID, step, now); {
	case errors.Is(err, store.ErrNotFound):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("spend totp step: %w", err)
	}
	return true, nil
}

// openTOTP reads and unseals a person's authenticator secret.
func (s *Service) openTOTP(ctx context.Context, userID uuid.UUID) ([]byte, model.UserTOTP, error) {
	if s.ring == nil {
		return nil, model.UserTOTP{}, ErrMFAMethodUnavailable
	}
	row, err := s.st.GetUserTOTP(ctx, userID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, model.UserTOTP{}, ErrMFAMethodUnavailable
	case err != nil:
		return nil, model.UserTOTP{}, fmt.Errorf("get authenticator: %w", err)
	}
	secret, err := s.ring.Open(totpAD(userID), row.KMSKeyVersion, row.SealedSecret)
	if err != nil {
		return nil, model.UserTOTP{}, fmt.Errorf("open authenticator secret: %w", err)
	}
	return secret, row, nil
}

// CompleteRecovery finishes a sign-in with one of the recovery codes. The code
// is spent in the statement that checks it, so it works exactly once, and the
// answer says how many are left.
func (s *Service) CompleteRecovery(ctx context.Context, mfaToken, code string, o Origin) (LoginResult, error) {
	res, err := s.complete(ctx, mfaToken, model.ChallengeMFALogin, secondStep{
		method: model.AuthRecovery, invalid: ErrRecoveryCodeInvalid,
		verify: func(ctx context.Context, _ model.AuthChallenge, user model.User, now time.Time) (bool, error) {
			n, err := s.st.CountRecoveryCodes(ctx, user.ID)
			if err != nil {
				return false, fmt.Errorf("count recovery codes: %w", err)
			}
			if n == 0 {
				return false, ErrMFAMethodUnavailable
			}
			switch err := s.st.UseRecoveryCode(ctx, user.ID, HashRecoveryCode(code), now); {
			case errors.Is(err, store.ErrNotFound):
				return false, nil
			case err != nil:
				return false, fmt.Errorf("spend recovery code: %w", err)
			}
			return true, nil
		},
	}, o)
	if err != nil {
		return LoginResult{}, err
	}
	left, err := s.st.CountRecoveryCodes(ctx, res.User.ID)
	if err != nil {
		return LoginResult{}, fmt.Errorf("count recovery codes: %w", err)
	}
	res.RecoveryCodesRemaining = left
	s.record(ctx, model.Principal{Type: model.PrincipalUser, ID: res.User.ID}, res.User.Name(), audit.AccountRecoveryCodeUsed)
	s.log.Info("recovery code used", "user", res.User.ID, "remaining", left)
	return res, nil
}

// MFAStatus is what the account page shows about two-step verification.
type MFAStatus struct {
	Enabled bool
	// RequiredByPolicy says the instance policy applies to this person, so
	// the last factor cannot be removed and one is asked for at the next
	// sign-in without one.
	RequiredByPolicy bool
	// PasskeysAvailable says whether this server can register and verify a
	// passkey at all, which is what the page hides the controls on.
	PasskeysAvailable bool
	// TOTP is set only for a confirmed authenticator: an unfinished set-up is
	// not a factor and is not shown as one.
	TOTP *model.UserTOTP
	// Passkeys is what this person registered, oldest first. It is listed
	// whether or not this server can still verify one, so somebody looking at
	// a moved install sees the credentials that were orphaned.
	Passkeys               []model.UserPasskey
	RecoveryCodesRemaining int
}

// MFAStatus reports what the caller has set up.
func (s *Service) MFAStatus(ctx context.Context, c Caller) (MFAStatus, error) {
	if c.User == nil {
		return MFAStatus{}, ErrForbidden
	}
	f, err := s.factors(ctx, c.User.ID)
	if err != nil {
		return MFAStatus{}, err
	}
	required, err := s.mfaRequiredFor(ctx, c.User.ID)
	if err != nil {
		return MFAStatus{}, err
	}
	out := MFAStatus{
		Enabled: f.Enabled(), RequiredByPolicy: required, PasskeysAvailable: f.PasskeysAvailable,
		RecoveryCodesRemaining: f.RecoveryCodesRemaining,
		Passkeys:               []model.UserPasskey{},
	}
	if f.TOTP != nil && f.TOTP.Confirmed() {
		out.TOTP = f.TOTP
	}
	if f.Passkeys > 0 {
		rows, err := s.st.ListPasskeys(ctx, c.User.ID)
		if err != nil {
			return MFAStatus{}, fmt.Errorf("list passkeys: %w", err)
		}
		out.Passkeys = rows
	}
	return out, nil
}

// TOTPSetup is the secret an authenticator is enrolled with, returned exactly
// once. The browser draws the QR code from the URI itself, so the server never
// renders the secret into an image.
type TOTPSetup struct {
	Secret     string
	OtpauthURI string
}

// BeginTOTP creates an unconfirmed authenticator secret and returns it once.
// Nothing about the account changes until a correct code confirms it, and
// starting again replaces the pending secret.
func (s *Service) BeginTOTP(ctx context.Context, c Caller) (TOTPSetup, error) {
	if c.User == nil {
		return TOTPSetup{}, ErrForbidden
	}
	return s.startTOTP(ctx, *c.User)
}

// BeginEnrolTOTP is BeginTOTP inside the login flow, for somebody the policy
// applies to who has no factor yet. The mfa_enroll challenge is the whole
// credential and there is no session to read the person from; the challenge is
// not spent here, so a client that loses the secret may ask again.
func (s *Service) BeginEnrolTOTP(ctx context.Context, mfaToken string) (TOTPSetup, error) {
	_, user, err := s.liveChallenge(ctx, mfaToken, model.ChallengeMFAEnroll)
	if err != nil {
		return TOTPSetup{}, err
	}
	return s.startTOTP(ctx, user)
}

// startTOTP creates the unconfirmed secret and returns it once. Nothing about
// the account changes until a correct code confirms it.
func (s *Service) startTOTP(ctx context.Context, user model.User) (TOTPSetup, error) {
	if s.ring == nil {
		return TOTPSetup{}, ErrMFAMethodUnavailable
	}
	secret, err := newTOTPSecret()
	if err != nil {
		return TOTPSetup{}, err
	}
	sealed, keyVersion, err := s.ring.Seal(totpAD(user.ID), secret)
	if err != nil {
		return TOTPSetup{}, fmt.Errorf("seal authenticator secret: %w", err)
	}
	switch _, err := s.st.StartUserTOTP(ctx, store.NewUserTOTP{
		UserID: user.ID, SealedSecret: sealed, KMSKeyVersion: keyVersion,
	}); {
	case errors.Is(err, store.ErrConflict):
		return TOTPSetup{}, ErrTOTPAlreadyEnabled
	case err != nil:
		return TOTPSetup{}, fmt.Errorf("store authenticator: %w", err)
	}
	s.log.Info("authenticator set-up started", "user", user.ID)
	return TOTPSetup{Secret: encodeTOTPSecret(secret), OtpauthURI: otpauthURI(secret, user.Email)}, nil
}

// ConfirmTOTP turns a pending authenticator on with a current code. When it is
// the person's first factor, the ten recovery codes come back with it, shown
// once; when it is not, none are issued and the answer carries none.
func (s *Service) ConfirmTOTP(ctx context.Context, c Caller, code string, addr string) ([]string, error) {
	if c.User == nil {
		return nil, ErrForbidden
	}
	row, err := s.st.GetUserTOTP(ctx, c.User.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, ErrTOTPNotPending
	case err != nil:
		return nil, fmt.Errorf("get authenticator: %w", err)
	case row.Confirmed():
		return nil, ErrTOTPAlreadyEnabled
	case s.ring == nil:
		return nil, ErrMFAMethodUnavailable
	}
	now := s.now()
	// A wrong code here counts against the same limits a wrong password does,
	// so confirming is not a way around them.
	err = s.checkCredential(ctx, c.User.Email, addr, func(ctx context.Context) (bool, error) {
		return s.confirmTOTPCode(ctx, c.User.ID, code, now)
	})
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		return nil, ErrMFACodeInvalid
	case err != nil:
		return nil, err
	}
	s.record(ctx, c.Principal, c.Name(), audit.AccountTOTPEnabled)
	s.log.Info("authenticator enabled", "user", c.User.ID)

	// Recovery codes are issued when the first factor of any kind is
	// confirmed, and only then: a person who already holds a set keeps it.
	return s.firstRecoveryCodes(ctx, c)
}

// confirmTOTPCode checks one code against a pending authenticator and, when it
// is right, turns the authenticator on with the step that code belonged to, so
// the confirming code cannot be replayed either. It reports false for a wrong
// code and an error only for something the caller must be told about.
func (s *Service) confirmTOTPCode(ctx context.Context, userID uuid.UUID, code string, now time.Time) (bool, error) {
	row, err := s.st.GetUserTOTP(ctx, userID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return false, ErrTOTPNotPending
	case err != nil:
		return false, fmt.Errorf("get authenticator: %w", err)
	case row.Confirmed():
		return false, ErrTOTPAlreadyEnabled
	case s.ring == nil:
		return false, ErrMFAMethodUnavailable
	}
	secret, err := s.ring.Open(totpAD(userID), row.KMSKeyVersion, row.SealedSecret)
	if err != nil {
		return false, fmt.Errorf("open authenticator secret: %w", err)
	}
	step, ok := verifyTOTP(secret, code, now, 0)
	if !ok {
		return false, nil
	}
	switch err := s.st.ConfirmUserTOTP(ctx, userID, step, now); {
	case errors.Is(err, store.ErrNotFound):
		return false, ErrTOTPNotPending
	case err != nil:
		return false, fmt.Errorf("confirm authenticator: %w", err)
	}
	return true, nil
}

// CompleteEnrolTOTP finishes enrolment inside the login flow: the code
// confirms the authenticator, the challenge is spent, and the session the
// password step withheld is issued with the ten recovery codes the first
// factor earns. A wrong code costs one of the challenge's five attempts and
// goes through the credential limiter, exactly as it does at the second step.
func (s *Service) CompleteEnrolTOTP(ctx context.Context, mfaToken, code string, o Origin) (LoginResult, []string, error) {
	res, err := s.complete(ctx, mfaToken, model.ChallengeMFAEnroll, secondStep{
		method: model.AuthTOTP, invalid: ErrMFACodeInvalid,
		verify: func(ctx context.Context, _ model.AuthChallenge, user model.User, now time.Time) (bool, error) {
			return s.confirmTOTPCode(ctx, user.ID, code, now)
		},
	}, o)
	if err != nil {
		return LoginResult{}, nil, err
	}
	c := userCaller(res.User)
	s.record(ctx, c.Principal, c.Name(), audit.AccountTOTPEnabled)
	s.log.Info("authenticator enabled", "user", res.User.ID, "during", "login")
	codes, err := s.firstRecoveryCodes(ctx, c)
	if err != nil {
		return LoginResult{}, nil, err
	}
	return res, codes, nil
}

// firstRecoveryCodes issues the ten codes a first factor earns, and none for
// somebody who already holds a set, which is the rule everywhere a factor is
// added.
func (s *Service) firstRecoveryCodes(ctx context.Context, c Caller) ([]string, error) {
	n, err := s.st.CountRecoveryCodes(ctx, c.User.ID)
	if err != nil {
		return nil, fmt.Errorf("count recovery codes: %w", err)
	}
	if n > 0 {
		return nil, nil
	}
	return s.newRecoveryCodes(ctx, c)
}

// DeleteTOTP removes the authenticator. Removing the last factor turns
// two-step verification off, which takes the recovery codes with it: they are
// the way back to an account that has one, not a factor of their own. Having
// none is not an error, so the control is always safe to offer, and removing
// the last one is refused while the instance policy applies to this person.
func (s *Service) DeleteTOTP(ctx context.Context, c Caller) error {
	if c.User == nil {
		return ErrForbidden
	}
	f, err := s.factors(ctx, c.User.ID)
	if err != nil {
		return err
	}
	// Only a confirmed authenticator is a factor, so an unfinished set-up can
	// always be removed; a passkey left behind keeps the policy satisfied.
	if f.TOTP != nil && f.TOTP.Confirmed() {
		if err := s.refuseLastFactorRemoval(ctx, c.User.ID, f.Passkeys > 0); err != nil {
			return err
		}
	}
	had, err := s.st.DeleteUserTOTP(ctx, c.User.ID)
	if err != nil {
		return fmt.Errorf("delete authenticator: %w", err)
	}
	if !had {
		return nil
	}
	if err := s.dropLastFactor(ctx, c); err != nil {
		return err
	}
	s.record(ctx, c.Principal, c.Name(), audit.AccountTOTPDisabled)
	s.log.Info("authenticator removed", "user", c.User.ID)
	return nil
}

// dropLastFactor turns two-step verification off when what was just removed
// was the last factor. The recovery codes go with it, because they are the
// way back to a factor rather than a factor of their own, and so does any
// half-finished sign-in. A person who still holds another factor keeps both.
func (s *Service) dropLastFactor(ctx context.Context, c Caller) error {
	f, err := s.factors(ctx, c.User.ID)
	if err != nil {
		return err
	}
	if f.Enabled() {
		return nil
	}
	if err := s.st.DeleteRecoveryCodes(ctx, c.User.ID); err != nil {
		return fmt.Errorf("delete recovery codes: %w", err)
	}
	if err := s.st.DeleteUserAuthChallenges(ctx, c.User.ID); err != nil {
		return fmt.Errorf("delete challenges: %w", err)
	}
	s.log.Info("two-step verification turned off", "user", c.User.ID)
	return nil
}

// RegenerateRecoveryCodes replaces all ten and returns them once. Whatever the
// person held stops working, spent or not.
func (s *Service) RegenerateRecoveryCodes(ctx context.Context, c Caller) ([]string, error) {
	if c.User == nil {
		return nil, ErrForbidden
	}
	f, err := s.factors(ctx, c.User.ID)
	if err != nil {
		return nil, err
	}
	if !f.Enabled() {
		// Codes exist to recover a second factor; with none there is nothing
		// to recover, and a set nobody can use is worse than none.
		return nil, ErrMFAMethodUnavailable
	}
	return s.newRecoveryCodes(ctx, c)
}

// newRecoveryCodes draws a fresh set, stores their hashes and records the
// change. The codes themselves are returned to exactly one caller and never
// stored.
func (s *Service) newRecoveryCodes(ctx context.Context, c Caller) ([]string, error) {
	codes, err := NewRecoveryCodes()
	if err != nil {
		return nil, err
	}
	hashes := make([][]byte, 0, len(codes))
	for _, code := range codes {
		hashes = append(hashes, HashRecoveryCode(code))
	}
	if err := s.st.ReplaceRecoveryCodes(ctx, c.User.ID, hashes); err != nil {
		return nil, fmt.Errorf("store recovery codes: %w", err)
	}
	s.record(ctx, c.Principal, c.Name(), audit.AccountRecoveryCodesRegenerated)
	s.log.Info("recovery codes issued", "user", c.User.ID, "count", len(codes))
	return codes, nil
}

// record reports one change a person made to their own credentials: who did
// it and, as the target, who it was about, by id. Never an address.
func (s *Service) record(ctx context.Context, actor model.Principal, actorName, action string) {
	s.audit.Record(ctx, audit.Event{
		Action: action, Actor: actor, ActorName: actorName,
		Target: &model.Principal{Type: model.PrincipalUser, ID: actor.ID}, At: s.now(),
	})
}

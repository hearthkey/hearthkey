package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
)

// Step-up is what stops a borrowed unlocked laptop from quietly adding the
// borrower's factor. Adding or removing one, regenerating recovery codes, and
// changing the password or the address all require the session itself to have
// re-proved who is holding it within the last ten minutes. It is in addition
// to the current password those routes already take: a password typed into a
// form is not proof that the person who set it is at the keyboard now.
const (
	// StepUpWindow is how long a re-proof lasts.
	StepUpWindow = 10 * time.Minute
)

// ErrStepUpRequired refuses a sensitive change until the session re-proves
// itself. Its params name the methods that would do it and whether an
// authenticator code is part of them, so one dialog can ask for the right
// things and retry.
var ErrStepUpRequired = apierr.New("step_up_required", "this change needs your password again")

// StepUpState says whether the caller may make a sensitive change now and, if
// not, what would let them.
type StepUpState struct {
	// Satisfied is true when the session re-proved itself recently, and for
	// anyone with no second factor at all: there is nothing more to prove
	// than the current password those routes already ask for.
	Satisfied bool
	// Methods is what a re-proof takes: "passkey" when one is registered and
	// this server can verify it, then always "password".
	Methods []string
	// TOTPRequired says the password alone is not enough: this person has an
	// authenticator and a code goes with it.
	TOTPRequired bool
}

// Refusal is the error a guarded route answers with, params and all.
func (st StepUpState) Refusal() error {
	return ErrStepUpRequired.With(map[string]any{"methods": st.Methods, "totpRequired": st.TOTPRequired})
}

// StepUp reports whether the caller's session has re-proved itself recently.
// A person with no factor is always satisfied: the sensitive routes already
// take the current password, and there is nothing else they could be asked
// for.
func (s *Service) StepUp(ctx context.Context, c Caller) (StepUpState, error) {
	if c.User == nil {
		return StepUpState{}, ErrForbidden
	}
	f, err := s.factors(ctx, c.User.ID)
	if err != nil {
		return StepUpState{}, err
	}
	if !f.Enabled() {
		return StepUpState{Satisfied: true}, nil
	}
	st := StepUpState{Methods: make([]string, 0, 2), TOTPRequired: f.TOTP != nil && f.TOTP.Confirmed()}
	if f.UsablePasskey() {
		st.Methods = append(st.Methods, "passkey")
	}
	// The password is always one of the ways: every guarded route already
	// takes the current password, so there is nothing more to ask for.
	st.Methods = append(st.Methods, "password")
	if at := c.Token.SteppedUpAt; at != nil && s.now().Sub(*at) < StepUpWindow {
		st.Satisfied = true
	}
	return st, nil
}

// DoStepUp re-proves the session with the current password and, where an
// authenticator is enrolled, a current code. It records the moment on the
// session row, so the window belongs to this device and not to the account.
// A wrong password or a wrong code counts against the same limits a failed
// login does, under the caller's own address.
func (s *Service) DoStepUp(ctx context.Context, c Caller, password, code, addr string) (time.Time, error) {
	if c.User == nil || c.User.PasswordHash == nil {
		return time.Time{}, ErrForbidden
	}
	f, err := s.factors(ctx, c.User.ID)
	if err != nil {
		return time.Time{}, err
	}
	now := s.now()
	needCode := f.TOTP != nil && f.TOTP.Confirmed()
	// The password and the code are checked under one limiter slot, so a
	// wrong either way costs the same and neither can be guessed in parallel.
	passwordOK := false
	err = s.checkCredential(ctx, c.User.Email, addr, func(ctx context.Context) (bool, error) {
		ok, err := s.verifyPassword(ctx, *c.User.PasswordHash, password)
		if err != nil {
			return false, fmt.Errorf("verify password: %w", err)
		}
		if !ok {
			s.log.Warn("step-up refused on the password", "user", c.User.ID, "addr", addr)
			return false, nil
		}
		passwordOK = true
		if !needCode {
			return true, nil
		}
		ok, err = s.checkTOTP(ctx, c.User.ID, code, now)
		if err != nil {
			return false, err
		}
		if !ok {
			s.log.Warn("step-up refused on the code", "user", c.User.ID, "addr", addr)
		}
		return ok, nil
	})
	switch {
	case errors.Is(err, ErrInvalidCredentials) && passwordOK:
		// The password was right and the code was not: say which, rather than
		// letting the caller retype a password that was never the problem.
		return time.Time{}, ErrMFACodeInvalid
	case errors.Is(err, ErrInvalidCredentials):
		return time.Time{}, ErrInvalidCredentials
	case err != nil:
		return time.Time{}, err
	}
	if err := s.st.MarkAccessTokenSteppedUp(ctx, c.Token.ID, now); err != nil {
		return time.Time{}, fmt.Errorf("record step-up: %w", err)
	}
	s.record(ctx, c.Principal, c.Name(), audit.AccountSteppedUp)
	s.log.Info("session stepped up", "user", c.User.ID, "session", c.Token.ID)
	return now.Add(StepUpWindow), nil
}

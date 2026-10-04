package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/mail"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// The account is what a person does to themselves: their names and language,
// the address they sign in with, and the sessions they hold. It lives beside
// the lifecycle in Users because it turns on the same two things — the tokens
// a session is, and the single-use links that prove an address.

// EmailChangeTTL is how long the link confirming a new address lasts. The
// address is the login name, so the link is the proof that the person asking
// can read mail there.
const EmailChangeTTL = 24 * time.Hour

var (
	// ErrSessionNotFound answers a session id that is not a live session of
	// the caller's own: unknown, someone else's, already revoked or expired
	// alike, so nobody learns anything about another person's sessions.
	ErrSessionNotFound = apierr.New("session_not_found", "no such session")
	// ErrEmailChangeInvalid answers an email-change link that will not
	// resolve. Like the other link errors it never says why — used,
	// superseded, expired or never valid — and never confirms that an
	// account exists.
	ErrEmailChangeInvalid = apierr.New("email_change_invalid", "this email change link is no longer valid")
	// ErrMailNotConfigured refuses a flow that cannot work without a relay:
	// there is no way to prove a new address on an install with no mail, so
	// an administrator changes it instead (PATCH /users/{id}).
	ErrMailNotConfigured = apierr.New("mail_not_configured", "this server cannot send mail, so an address cannot be confirmed")
)

// Account is a person's own record as their account page reads it: the user
// row with the instance role beside it, the address they have asked to move to
// but not yet confirmed, and the organizations they hold a membership of.
type Account struct {
	UserDetails
	PendingEmail  *PendingEmail
	Organizations []OrganizationStanding
}

// OrganizationStanding is one organization a principal holds a membership of,
// their own or through a group: what they may do there, resolved, and whether
// it is the organization that owns them.
type OrganizationStanding struct {
	Organization model.OrganizationRef
	Resolution   authz.OrganizationResolution
	Owner        bool
}

// OrganizationStandings returns every live organization the principal holds a
// membership of, in slug order, with where they stand in each. owner is the
// organization that owns them, nil for an instance-level principal. Nothing
// here is cached, so a membership given or taken shows on the next call.
func (u *Users) OrganizationStandings(ctx context.Context, p model.Principal, owner *uuid.UUID) ([]OrganizationStanding, error) {
	orgs, err := u.st.MemberOrganizations(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("member organizations: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(orgs))
	for _, o := range orgs {
		ids = append(ids, o.ID)
	}
	standings, err := u.st.OrganizationStandings(ctx, p, ids, u.now())
	if err != nil {
		return nil, fmt.Errorf("organization standings: %w", err)
	}
	out := make([]OrganizationStanding, 0, len(orgs))
	for _, o := range orgs {
		out = append(out, OrganizationStanding{
			Organization: o,
			Resolution:   authz.OrganizationResolutionOf(standings[o.ID]),
			Owner:        owner != nil && *owner == o.ID,
		})
	}
	return out, nil
}

// PendingEmail is an address someone has asked to move to and has not
// confirmed yet. Until they do, nothing about their account has changed.
type PendingEmail struct {
	Email     string
	ExpiresAt time.Time
}

// AccountPatch changes the caller's own profile. A nil field is left alone;
// an empty display name or locale clears it, which is how a person goes back
// to being shown by their first and last name, or to the browser's language.
type AccountPatch struct {
	FirstName   *string
	LastName    *string
	DisplayName *string
	Locale      *string
}

// Account returns the caller's own record.
func (u *Users) Account(ctx context.Context, c Caller) (Account, error) {
	if c.User == nil {
		return Account{}, ErrForbidden
	}
	details, err := u.Get(ctx, c.User.ID)
	if err != nil {
		return Account{}, err
	}
	pending, err := u.pendingEmail(ctx, c.User.ID)
	if err != nil {
		return Account{}, err
	}
	orgs, err := u.OrganizationStandings(ctx, c.Principal, c.User.OrganizationID)
	if err != nil {
		return Account{}, err
	}
	return Account{UserDetails: details, PendingEmail: pending, Organizations: orgs}, nil
}

// UpdateAccount changes the caller's own names, display name and language.
// Everything is checked before anything is written, as a patch of someone
// else's account is, so a request that is going to be refused changes
// nothing at all.
func (u *Users) UpdateAccount(ctx context.Context, c Caller, in AccountPatch) (Account, error) {
	if c.User == nil {
		return Account{}, ErrForbidden
	}
	patch := store.UserPatch{}
	if in.FirstName != nil {
		name, err := model.NormalizeFirstName(*in.FirstName)
		if err != nil {
			return Account{}, err
		}
		patch.FirstName = &name
	}
	if in.LastName != nil {
		name, err := model.NormalizeLastName(*in.LastName)
		if err != nil {
			return Account{}, err
		}
		patch.LastName = &name
	}
	if in.DisplayName != nil {
		name, err := model.NormalizeDisplayName(*in.DisplayName)
		if err != nil {
			return Account{}, err
		}
		patch.DisplayName = &name
	}
	if in.Locale != nil {
		locale, err := model.NormalizeLocale(*in.Locale)
		if err != nil {
			return Account{}, err
		}
		patch.SetLocale = true
		if locale != "" {
			patch.Locale = &locale
		}
	}
	if patch != (store.UserPatch{}) {
		if _, err := u.st.UpdateUser(ctx, c.User.ID, patch); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return Account{}, ErrUserNotFound
			}
			return Account{}, fmt.Errorf("update account: %w", err)
		}
		u.record(ctx, c, audit.AccountProfileUpdated, *c.User)
		u.log.Info("account updated", "user", c.User.ID)
	}
	return u.Account(ctx, c)
}

// StartEmailChange asks to move the account to a new address. Nothing changes
// until the link that goes to that address is followed: the old one stays the
// login name, and gets a notice with no link in it so that a change nobody
// asked for is visible where it would be noticed.
//
// The current password is required and goes through the same limits as a
// password change, under the caller's own address, so this route is not a way
// around them.
func (u *Users) StartEmailChange(ctx context.Context, c Caller, newEmail, currentPassword, addr string) (PendingEmail, error) {
	if c.User == nil || c.User.PasswordHash == nil {
		return PendingEmail{}, ErrForbidden
	}
	// With no relay there is nothing to prove the address with, so the route
	// says so before it asks for anything.
	if !u.mail.Configured() {
		return PendingEmail{}, ErrMailNotConfigured
	}
	email, err := NormalizeEmail(newEmail)
	if err != nil {
		return PendingEmail{}, err
	}
	err = u.auth.checkCredential(ctx, c.User.Email, addr, func(ctx context.Context) (bool, error) {
		ok, err := u.auth.verifyPassword(ctx, *c.User.PasswordHash, currentPassword)
		if err != nil {
			return false, fmt.Errorf("verify password: %w", err)
		}
		if !ok {
			u.log.Warn("email change refused on the current password", "user", c.User.ID, "addr", addr)
		}
		return ok, nil
	})
	if err != nil {
		return PendingEmail{}, err
	}
	// Only after the password, so the route says nothing about which
	// addresses have an account to anyone who does not hold the credentials.
	switch _, err := u.st.GetUserByEmail(ctx, email); {
	case err == nil:
		return PendingEmail{}, ErrEmailTaken
	case !errors.Is(err, store.ErrNotFound):
		return PendingEmail{}, fmt.Errorf("look up address: %w", err)
	}

	token, expires, err := u.issueEmailChangeToken(ctx, c.User.ID, email)
	if err != nil {
		return PendingEmail{}, err
	}
	// The link goes to the address being proved; the notice, with no link,
	// to the one that would lose the account.
	u.mail.Send(ctx, mail.Recipient{Address: email, UserID: c.User.ID},
		mail.EmailConfirmParams{Link: u.links.EmailConfirm(token), ExpiresAt: expires})
	u.mail.Send(ctx, mail.Recipient{Address: c.User.Email, UserID: c.User.ID},
		mail.EmailChangeRequestedParams{NewEmail: email})
	u.record(ctx, c, audit.AccountEmailChangeRequested, *c.User)
	u.log.Info("email change requested", "user", c.User.ID)
	return PendingEmail{Email: email, ExpiresAt: expires}, nil
}

// ConfirmEmailChange spends the link: the address becomes the login name and
// every session of that person is revoked, because the credential they sign
// in with has changed. The link is the whole credential here, so there is no
// caller and nothing to keep — whoever confirms signs in again.
//
// Every reason the link will not resolve answers one code, as invitations and
// resets do.
func (u *Users) ConfirmEmailChange(ctx context.Context, token string) error {
	if _, err := u.liveToken(ctx, token, model.PurposeEmailChange, ErrEmailChangeInvalid); err != nil {
		return err
	}
	now := u.now()
	row, err := u.st.ConsumeActionToken(ctx, HashToken(token), model.PurposeEmailChange, now)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrEmailChangeInvalid
	case err != nil:
		return fmt.Errorf("consume email change: %w", err)
	case row.NewEmail == nil:
		return ErrEmailChangeInvalid
	}
	user, err := u.st.GetUser(ctx, row.UserID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrEmailChangeInvalid
	case err != nil:
		return fmt.Errorf("get user: %w", err)
	case !user.CanSignIn():
		// Disabled or anonymised since the change was asked for. The link
		// says as little about that as about anything else.
		return ErrEmailChangeInvalid
	}
	oldEmail := user.Email
	switch _, err := u.st.UpdateUser(ctx, user.ID, store.UserPatch{Email: row.NewEmail}); {
	case errors.Is(err, store.ErrConflict):
		// Somebody took the address between the request and the link.
		return ErrEmailTaken
	case errors.Is(err, store.ErrNotFound):
		return ErrEmailChangeInvalid
	case err != nil:
		return fmt.Errorf("update address: %w", err)
	}
	principal := model.Principal{Type: model.PrincipalUser, ID: user.ID}
	// The name they sign in with has changed, so every session goes, and the
	// half-finished sign-ins that were started under the old one with them.
	revoked, err := u.st.RevokeUserSessions(ctx, user.ID, now)
	if err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	u.audit.Record(ctx, audit.Event{
		Action: audit.AccountEmailChanged, Actor: principal, ActorName: user.Name(),
		Target: &principal, At: now,
	})
	// Both addresses are told: the new one that it now signs in, the old one
	// that it no longer does.
	u.mail.Send(ctx, mail.Recipient{Address: *row.NewEmail, UserID: user.ID}, mail.EmailChangedParams{NewEmail: *row.NewEmail})
	u.mail.Send(ctx, mail.Recipient{Address: oldEmail, UserID: user.ID}, mail.EmailChangedParams{NewEmail: *row.NewEmail})
	u.log.Info("email changed", "user", user.ID, "sessions_revoked", revoked)
	return nil
}

// CancelEmailChange withdraws an outstanding request, which voids the link.
// Having none is not an error: the answer is the same either way, so a
// client can always offer the cancel.
func (u *Users) CancelEmailChange(ctx context.Context, c Caller) error {
	if c.User == nil {
		return ErrForbidden
	}
	had, err := u.st.DeleteActionToken(ctx, c.User.ID, model.PurposeEmailChange)
	if err != nil {
		return fmt.Errorf("cancel email change: %w", err)
	}
	if had {
		u.log.Info("email change cancelled", "user", c.User.ID)
	}
	return nil
}

// issueEmailChangeToken makes the single-use link that confirms newEmail,
// voiding whatever one this person held before. The address it names lives on
// the token row, not on the user, so nothing about the account changes until
// the link is followed.
func (u *Users) issueEmailChangeToken(ctx context.Context, userID uuid.UUID, newEmail string) (string, time.Time, error) {
	token, hash, err := NewActionToken(model.PurposeEmailChange)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("generate token: %w", err)
	}
	expires := u.now().Add(EmailChangeTTL)
	if _, err := u.st.IssueActionToken(ctx, store.NewActionToken{
		UserID: userID, Purpose: model.PurposeEmailChange, TokenHash: hash, NewEmail: &newEmail, ExpiresAt: expires,
	}); err != nil {
		return "", time.Time{}, fmt.Errorf("store token: %w", err)
	}
	return token, expires, nil
}

// pendingEmail is the address this person is waiting to confirm, or nil.
func (u *Users) pendingEmail(ctx context.Context, id uuid.UUID) (*PendingEmail, error) {
	row, err := u.st.GetLiveActionTokenForUser(ctx, id, model.PurposeEmailChange, u.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("pending email: %w", err)
	case row.NewEmail == nil:
		return nil, nil
	}
	return &PendingEmail{Email: *row.NewEmail, ExpiresAt: row.ExpiresAt}, nil
}

// SessionInfo describes one live session to the person who holds it. Nothing
// here is derived from the token: only its SHA-256 is stored, and neither
// that nor the token ever leaves the server.
type SessionInfo struct {
	ID   uuid.UUID
	Kind model.TokenKind
	// Label is what a CLI login called itself; empty for a browser session.
	Label string
	// UserAgent and CreatedFrom are what the server saw at the login that
	// issued the session — for a CLI one, at the approval.
	UserAgent   string
	CreatedFrom string
	// AuthMethods is what the login that made this session proved.
	AuthMethods model.AuthMethods
	// Current marks the session this request came in on. It is the one
	// revoke-others keeps.
	Current    bool
	CreatedAt  time.Time
	LastUsedAt *time.Time
	ExpiresAt  time.Time
}

// Sessions lists the caller's live sessions, newest first.
//
// A CLI login nobody has approved yet is not among them: it belongs to nobody
// until it is approved — approving takes the user code the CLI printed, not
// ownership — so it is listed to nobody, and its id is known only from the
// link the CLI printed, which is where it is approved or denied.
func (u *Users) Sessions(ctx context.Context, c Caller) ([]SessionInfo, error) {
	if c.User == nil {
		return nil, ErrForbidden
	}
	now := u.now()
	tokens, err := u.st.ListUserSessions(ctx, c.User.ID, now)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	list := make([]SessionInfo, 0, len(tokens))
	for _, tok := range tokens {
		list = append(list, SessionInfo{
			ID: tok.ID, Kind: tok.Kind, Label: tok.Label,
			UserAgent: tok.UserAgent, CreatedFrom: tok.CreatedFrom,
			AuthMethods: tok.AuthMethods,
			Current:     tok.ID == c.Token.ID,
			CreatedAt:   tok.CreatedAt, LastUsedAt: tok.LastUsedAt, ExpiresAt: tok.ExpiresAt,
		})
	}
	return list, nil
}

// RevokeSession revokes one live session of the caller's own, the calling one
// included: signing yourself out of the device in front of you is the same
// act as signing out of any other. Anything that is not a live session of
// theirs answers ErrSessionNotFound.
func (u *Users) RevokeSession(ctx context.Context, c Caller, id uuid.UUID) error {
	if c.User == nil {
		return ErrForbidden
	}
	now := u.now()
	switch err := u.st.RevokeUserAccessToken(ctx, c.User.ID, id, now); {
	case errors.Is(err, store.ErrNotFound):
		return ErrSessionNotFound
	case err != nil:
		return fmt.Errorf("revoke session: %w", err)
	}
	u.record(ctx, c, audit.AccountSessionRevoked, *c.User)
	u.log.Info("session revoked", "user", c.User.ID, "session", id, "current", id == c.Token.ID)
	return nil
}

// RevokeOtherSessions revokes every session of the caller but the one the
// request came in on, and reports how many went. The calling session is kept
// whether or not the caller asked for that: it is the one they are using.
func (u *Users) RevokeOtherSessions(ctx context.Context, c Caller) (int64, error) {
	if c.User == nil {
		return 0, ErrForbidden
	}
	revoked, err := u.st.RevokePrincipalTokens(ctx, c.Principal, c.Token.ID, u.now())
	if err != nil {
		return 0, fmt.Errorf("revoke sessions: %w", err)
	}
	if revoked > 0 {
		u.record(ctx, c, audit.AccountSessionRevoked, *c.User)
	}
	u.log.Info("other sessions revoked", "user", c.User.ID, "sessions_revoked", revoked)
	return revoked, nil
}

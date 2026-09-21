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

// The account is what a person does to themselves: their names and language,
// the address they sign in with, and the sessions they hold. It lives beside
// the lifecycle in Users because it turns on the same two things — the tokens
// a session is, and the single-use links that prove an address.

var (
	// ErrSessionNotFound answers a session id that is not a live session of
	// the caller's own: unknown, someone else's, already revoked or expired
	// alike, so nobody learns anything about another person's sessions.
	ErrSessionNotFound = apierr.New("session_not_found", "no such session")
)

// Account is a person's own record as their account page reads it: the user
// row with the instance role beside it, and the address they have asked to
// move to but not yet confirmed. The groups and projects the page also shows
// arrive with groups and project memberships.
type Account struct {
	UserDetails
	PendingEmail *PendingEmail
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
	return Account{UserDetails: details, PendingEmail: pending}, nil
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
		u.record(ctx, c, audit.AccountProfileUpdated, c.User.ID)
		u.log.Info("account updated", "user", c.User.ID)
	}
	return u.Account(ctx, c)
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
	// Current marks the session this request came in on. It is the one
	// revoke-others keeps.
	Current bool
	// Pending marks a login the CLI has started that nobody has approved
	// yet. It is not a session: there is no token behind it, and it is denied
	// through the CLI login route rather than revoked.
	Pending    bool
	CreatedAt  time.Time
	LastUsedAt *time.Time
	ExpiresAt  time.Time
}

// Sessions lists the caller's live sessions, newest first, followed by the
// browser logins the CLI has started that are still waiting for a decision.
//
// A pending login belongs to nobody yet — approving one takes the user code
// the CLI printed, which is what ties it to the terminal that asked — so the
// pending rows are the instance's and everyone with a session sees the same
// ones. They carry no token, no secret and no user code, and denying one is
// what any signed-in person could already do with its id.
func (u *Users) Sessions(ctx context.Context, c Caller) ([]SessionInfo, error) {
	if c.User == nil {
		return nil, ErrForbidden
	}
	now := u.now()
	tokens, err := u.st.ListUserSessions(ctx, c.User.ID, now)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	pending, err := u.st.ListPendingCLILogins(ctx, now)
	if err != nil {
		return nil, fmt.Errorf("list pending cli logins: %w", err)
	}
	list := make([]SessionInfo, 0, len(tokens)+len(pending))
	for _, tok := range tokens {
		list = append(list, SessionInfo{
			ID: tok.ID, Kind: tok.Kind, Label: tok.Label,
			UserAgent: tok.UserAgent, CreatedFrom: tok.CreatedFrom,
			Current:   tok.ID == c.Token.ID,
			CreatedAt: tok.CreatedAt, LastUsedAt: tok.LastUsedAt, ExpiresAt: tok.ExpiresAt,
		})
	}
	for _, login := range pending {
		list = append(list, SessionInfo{
			ID: login.ID, Kind: model.TokenCLI, Label: login.Label,
			CreatedFrom: login.StartedFrom, Pending: true,
			CreatedAt: login.CreatedAt, ExpiresAt: login.ExpiresAt,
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
	u.record(ctx, c, audit.AccountSessionRevoked, c.User.ID)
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
		u.record(ctx, c, audit.AccountSessionRevoked, c.User.ID)
	}
	u.log.Info("other sessions revoked", "user", c.User.ID, "sessions_revoked", revoked)
	return revoked, nil
}

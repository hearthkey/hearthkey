// Package model holds the domain types that mirror the database schema in
// internal/db/migrations, plus the validation rules the schema cannot express
// on its own (key names, allow patterns, value size). Each concept has one
// type here, used by the store that reads and writes it, the services that
// work with it and the internal/api builders that render it; a service that
// serves more than the stored row embeds it rather than copying its fields.
//
// Nothing here is written to a client as it is: every response is a type in
// internal/api, so these types carry no JSON names. Two kinds of tag remain.
// Principal keeps its names, because a response names who wrote a secret with
// it whole and they are that part of the wire format. And the fields that must
// never leave the server (password and secret hashes, token hashes, wrapped
// keys, ciphertext and the rest of what a credential is made of) are tagged
// json:"-", so that a type marshalled by mistake still leaks none of them.
package model

import (
	"time"

	"github.com/google/uuid"
)

// PrincipalType names the kind of actor an access token or a secret version
// refers to. It is stored as text with a CHECK constraint so new kinds can be
// added without an enum migration.
type PrincipalType string

const (
	// PrincipalUser is a human account in the users table.
	PrincipalUser PrincipalType = "user"
	// PrincipalIdentity is a machine identity in the identities table.
	PrincipalIdentity PrincipalType = "identity"
)

// Valid reports whether t is one of the known principal types.
func (t PrincipalType) Valid() bool {
	switch t {
	case PrincipalUser, PrincipalIdentity:
		return true
	}
	return false
}

// Principal identifies an actor: who holds a token, or who wrote a version.
// Its tags are the shape internal/api writes it in (updatedBy, createdBy).
type Principal struct {
	Type PrincipalType `json:"type"`
	ID   uuid.UUID     `json:"id"`
}

// UserStatus is where a person stands in the account lifecycle. It is stored
// as text with a CHECK constraint, like the other small enumerations here.
type UserStatus string

const (
	// UserInvited has a row and access but has never signed in: no password
	// hash, and an invitation link outstanding.
	UserInvited UserStatus = "invited"
	// UserActive can sign in.
	UserActive UserStatus = "active"
	// UserDisabled is off: every token revoked, everything else left in
	// place so that enabling restores the person exactly as they were. A
	// deleted (anonymised) row is disabled too.
	UserDisabled UserStatus = "disabled"
)

// Valid reports whether s is one of the known statuses.
func (s UserStatus) Valid() bool {
	switch s {
	case UserInvited, UserActive, UserDisabled:
		return true
	}
	return false
}

// User is a human account. FirstName and LastName are required from the
// moment an invitation is accepted; DisplayName is empty unless something (a
// directory, later) set one, and Name is what to show.
type User struct {
	ID          uuid.UUID
	Email       string
	FirstName   string
	LastName    string
	DisplayName string
	// PasswordHash is an Argon2id encoded string with its parameters inline,
	// or nil for a user who has none: one still invited, or one anonymised by
	// a delete. Neither can sign in.
	PasswordHash *string `json:"-"`
	Status       UserStatus
	// Locale is the language the web UI shows this person, applied at login
	// on any browser; nil means they have chosen none and the browser
	// decides. See ValidateLocale.
	Locale *string
	// PasswordChangedAt is when the password was last set, nil for a row that
	// has none: one still invited, or one anonymised by a delete.
	PasswordChangedAt *time.Time `json:"-"`
	LastLoginAt       *time.Time
	// InvitedBy is the administrator who invited them, nil for the first user
	// and for anyone whose inviter has since been deleted.
	InvitedBy  *uuid.UUID `json:"-"`
	DisabledAt *time.Time `json:"-"`
	// PhotoVersion is read from user_photos beside the row, not stored on it:
	// the version string in this person's photoUrl, or nil when they have no
	// photo. Every user shape carries a photoUrl, so every query that reads a
	// user reads it (store.photoVersionExpr).
	PhotoVersion *string `json:"-"`
	// OrganizationID is the organization that owns the account, nil for an
	// instance-level one. It is set when the account is made and changed only
	// by a transfer.
	OrganizationID *uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// CanSignIn reports whether this row could authenticate at all: active, with
// a password to check. It is not the whole login check, only the part that
// does not depend on what was typed.
func (u User) CanSignIn() bool { return u.Status == UserActive && u.PasswordHash != nil }

// UserActionPurpose names what a single-use link does. The three purposes are
// the ones user_action_tokens allows.
type UserActionPurpose string

const (
	// PurposeInvite accepts an invitation: names and a first password.
	PurposeInvite UserActionPurpose = "invite"
	// PurposePasswordReset sets a new password.
	PurposePasswordReset UserActionPurpose = "password_reset"
	// PurposeEmailChange confirms a new address.
	PurposeEmailChange UserActionPurpose = "email_change"
)

// Valid reports whether p is one of the known purposes.
func (p UserActionPurpose) Valid() bool {
	switch p {
	case PurposeInvite, PurposePasswordReset, PurposeEmailChange:
		return true
	}
	return false
}

// UserActionToken is a single-use link. The token itself is never stored;
// TokenHash is its SHA-256. It deliberately lives outside access_tokens, so
// that a link that arrives by email cannot resolve to a session however the
// bearer middleware is later written.
type UserActionToken struct {
	ID        uuid.UUID         `json:"-"`
	UserID    uuid.UUID         `json:"-"`
	Purpose   UserActionPurpose `json:"-"`
	TokenHash []byte            `json:"-"`
	// NewEmail is the address being confirmed, on an email change only.
	NewEmail  *string    `json:"-"`
	ExpiresAt time.Time  `json:"-"`
	UsedAt    *time.Time `json:"-"`
	CreatedBy *uuid.UUID `json:"-"`
	CreatedAt time.Time  `json:"-"`
}

// Identity is a machine identity that logs in with a client id and secret.
type Identity struct {
	ID   uuid.UUID
	Name string
	// ClientID is a UUID because Infisical validates it as one.
	ClientID uuid.UUID
	// ClientSecretHash is the Argon2id hash of the current client secret.
	ClientSecretHash string `json:"-"`
	LastLoginAt      *time.Time
	// CreatedByID is the person who made it, who manages it beside the
	// instance administrators; nil for one made before that was recorded,
	// which the administrators alone manage.
	CreatedByID *uuid.UUID
	// OrganizationID is the organization that owns it, nil for an
	// instance-level one; set when it is made and changed only by a transfer.
	OrganizationID *uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// TokenKind says how a token came about, which is what the account page
// describes a session by. It is stored as text with a CHECK constraint, like
// the other small enumerations here.
type TokenKind string

const (
	// TokenBrowser is a session issued to a browser or another API client by
	// setup, login or accepting an invitation.
	TokenBrowser TokenKind = "browser"
	// TokenCLI is a session a browser approved for the CLI.
	TokenCLI TokenKind = "cli"
	// TokenIdentity is a machine identity's fixed-life token.
	TokenIdentity TokenKind = "identity"
)

// Valid reports whether k is one of the known kinds.
func (k TokenKind) Valid() bool {
	switch k {
	case TokenBrowser, TokenCLI, TokenIdentity:
		return true
	}
	return false
}

// MaxUserAgentLength is how much of a user agent a token row keeps; anything
// longer is truncated before the write, and the constraint agrees.
const MaxUserAgentLength = 256

// AuthMethod is one thing a session proved when it was made. A session carries
// the set of them, which is what a project requiring two steps asks about.
type AuthMethod string

const (
	// AuthPassword is a password, and a machine identity's client secret.
	AuthPassword AuthMethod = "pwd"
	// AuthTOTP is a code from an authenticator app.
	AuthTOTP AuthMethod = "otp"
	// AuthPasskey is a WebAuthn assertion.
	AuthPasskey AuthMethod = "passkey"
	// AuthRecovery is one of the single-use recovery codes.
	AuthRecovery AuthMethod = "recovery"
)

// Valid reports whether m is one of the known methods; the access_tokens
// constraint allows exactly these.
func (m AuthMethod) Valid() bool {
	switch m {
	case AuthPassword, AuthTOTP, AuthPasskey, AuthRecovery:
		return true
	}
	return false
}

// AuthMethods is the set a session carries, in the order they were proved.
type AuthMethods []AuthMethod

// Has reports whether the session proved m.
func (a AuthMethods) Has(m AuthMethod) bool {
	for _, got := range a {
		if got == m {
			return true
		}
	}
	return false
}

// Strings is the set as the wire and the database carry it.
func (a AuthMethods) Strings() []string {
	out := make([]string, 0, len(a))
	for _, m := range a {
		out = append(out, string(m))
	}
	return out
}

// AccessToken is a session (user) or machine token (identity). The bearer
// token itself is never stored; TokenHash is its SHA-256. Kind, Label,
// UserAgent and CreatedFrom describe the session to the person who owns it,
// so that a session list never has to show anything derived from the token.
type AccessToken struct {
	ID        uuid.UUID
	TokenHash []byte `json:"-"`
	Principal Principal
	Kind      TokenKind
	// Label is what a CLI login called itself, empty for anything else.
	Label string
	// UserAgent is what the login request presented, truncated to
	// MaxUserAgentLength; CreatedFrom is the address the server saw it from.
	UserAgent   string
	CreatedFrom string
	// AuthMethods is what the login that made this session proved; MFAAt is
	// when the second step of it happened, nil when there was none.
	AuthMethods AuthMethods
	MFAAt       *time.Time
	// SteppedUpAt is when the session last re-proved itself for a sensitive
	// change, nil when it never has.
	SteppedUpAt *time.Time
	ExpiresAt   time.Time
	LastUsedAt  *time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time
}

// Usable reports whether the token can authenticate a request at now.
func (t AccessToken) Usable(now time.Time) bool {
	return t.RevokedAt == nil && now.Before(t.ExpiresAt)
}

// KMSKey is a data key wrapped under the root key. Exactly one row is active.
type KMSKey struct {
	ID         uuid.UUID
	Version    int
	WrappedKey []byte `json:"-"`
	Active     bool
	CreatedAt  time.Time
}

// Secret is one key of one folder. Values live in SecretVersion; the project
// and the environment are reached through the folder.
type Secret struct {
	ID uuid.UUID
	// FolderID is the folder the secret lives in.
	FolderID uuid.UUID
	// Key is the last segment of the address and never contains "/".
	Key     string
	Comment string
	// CurrentVersion is 0 until the first value is written.
	CurrentVersion int
	DeletedAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// SecretVersion is one append-only value of a secret.
type SecretVersion struct {
	ID       uuid.UUID
	SecretID uuid.UUID
	Version  int
	// Ciphertext is nonce ‖ ciphertext ‖ tag under the data key named by
	// KMSKeyVersion, bound to SecretID and Version as associated data, so
	// the blob belongs to this row and to no other.
	Ciphertext    []byte `json:"-"`
	KMSKeyVersion int
	CreatedBy     Principal
	CreatedAt     time.Time
}

// CLILoginStatus is the state of a browser login started by the CLI.
type CLILoginStatus string

const (
	// CLILoginPending awaits a decision in the web UI.
	CLILoginPending CLILoginStatus = "pending"
	// CLILoginApproved has a session waiting for the CLI to claim.
	CLILoginApproved CLILoginStatus = "approved"
	// CLILoginDenied was refused in the web UI.
	CLILoginDenied CLILoginStatus = "denied"
)

// CLILogin is a pending browser login started by the CLI. The CLI holds the
// secret; only its SHA-256 is stored. UserCode is what the CLI prints and the
// approver types, the proof that the person approving can see the terminal
// that asked; it is not a secret from whoever started the request, so it is
// stored as is. StartedFrom is the address the start request came from, for
// the approval page to show. Once approved, SealedToken holds the CLI's
// session token under the data key until the CLI claims it.
type CLILogin struct {
	ID            uuid.UUID
	SecretHash    []byte `json:"-"`
	UserCode      string `json:"-"`
	Label         string
	StartedFrom   string
	Status        CLILoginStatus
	SealedToken   []byte     `json:"-"`
	KMSKeyVersion *int       `json:"-"`
	AccessTokenID *uuid.UUID `json:"-"`
	ApprovedBy    *uuid.UUID `json:"-"`
	CreatedAt     time.Time
	ExpiresAt     time.Time
}

// Expired reports whether the login can no longer be acted on at now.
func (l CLILogin) Expired(now time.Time) bool { return !now.Before(l.ExpiresAt) }

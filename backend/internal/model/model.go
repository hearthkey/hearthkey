// Package model holds the domain types that mirror the database schema in
// internal/db/migrations, plus the validation rules the schema cannot express
// on its own (key names, allow patterns, value size).
//
// JSON tags follow Infisical's camelCase convention so these types can be
// returned from the API directly where that is safe. Fields that must never
// leave the server (password and secret hashes, token hashes, wrapped keys,
// ciphertext) are excluded from JSON.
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
type Principal struct {
	Type PrincipalType `json:"type"`
	ID   uuid.UUID     `json:"id"`
}

// User is a human account. Only one exists in milestone 1. FirstName and
// LastName are required; DisplayName is empty unless something (a directory,
// later) set one, and Name is what to show.
type User struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	FirstName   string    `json:"firstName"`
	LastName    string    `json:"lastName"`
	DisplayName string    `json:"displayName"`
	// PasswordHash is an Argon2id encoded string with its parameters inline.
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Identity is a machine identity that logs in with a client id and secret.
type Identity struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// ClientID is a UUID because Infisical validates it as one.
	ClientID uuid.UUID `json:"clientId"`
	// ClientSecretHash is the Argon2id hash of the current client secret.
	ClientSecretHash string `json:"-"`
	// AllowPatterns are the key globs this identity may read.
	AllowPatterns AllowPatterns `json:"allowPatterns"`
	LastLoginAt   *time.Time    `json:"lastLoginAt"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedAt     time.Time     `json:"updatedAt"`
}

// AccessToken is a session (user) or machine token (identity). The bearer
// token itself is never stored; TokenHash is its SHA-256.
type AccessToken struct {
	ID         uuid.UUID  `json:"id"`
	TokenHash  []byte     `json:"-"`
	Principal  Principal  `json:"principal"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
}

// Usable reports whether the token can authenticate a request at now.
func (t AccessToken) Usable(now time.Time) bool {
	return t.RevokedAt == nil && now.Before(t.ExpiresAt)
}

// KMSKey is a data key wrapped under the root key. Exactly one row is active.
type KMSKey struct {
	ID         uuid.UUID `json:"id"`
	Version    int       `json:"version"`
	WrappedKey []byte    `json:"-"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Secret is one key of one folder. Values live in SecretVersion; the project
// and the environment are reached through the folder.
type Secret struct {
	ID uuid.UUID `json:"id"`
	// FolderID is the folder the secret lives in.
	FolderID uuid.UUID `json:"folderId"`
	// Key is the last segment of the address and never contains "/".
	Key     string `json:"key"`
	Comment string `json:"comment"`
	// CurrentVersion is 0 until the first value is written.
	CurrentVersion int        `json:"version"`
	DeletedAt      *time.Time `json:"deletedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

// SecretVersion is one append-only value of a secret.
type SecretVersion struct {
	ID       uuid.UUID `json:"id"`
	SecretID uuid.UUID `json:"secretId"`
	Version  int       `json:"version"`
	// Ciphertext is nonce ‖ ciphertext ‖ tag under the data key named by
	// KMSKeyVersion, with the secret's address as associated data until
	// TB-03 binds it to the row instead.
	Ciphertext    []byte    `json:"-"`
	KMSKeyVersion int       `json:"kmsKeyVersion"`
	CreatedBy     Principal `json:"createdBy"`
	CreatedAt     time.Time `json:"createdAt"`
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
	ID            uuid.UUID      `json:"id"`
	SecretHash    []byte         `json:"-"`
	UserCode      string         `json:"-"`
	Label         string         `json:"label"`
	StartedFrom   string         `json:"startedFrom"`
	Status        CLILoginStatus `json:"status"`
	SealedToken   []byte         `json:"-"`
	KMSKeyVersion *int           `json:"-"`
	AccessTokenID *uuid.UUID     `json:"-"`
	ApprovedBy    *uuid.UUID     `json:"-"`
	CreatedAt     time.Time      `json:"createdAt"`
	ExpiresAt     time.Time      `json:"expiresAt"`
}

// Expired reports whether the login can no longer be acted on at now.
func (l CLILogin) Expired(now time.Time) bool { return !now.Before(l.ExpiresAt) }

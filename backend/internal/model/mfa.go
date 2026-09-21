package model

import (
	"time"

	"github.com/google/uuid"
)

// ChallengePurpose names what the state between two steps of a sign-in is
// for. The five are exactly what the auth_challenges constraint allows.
type ChallengePurpose string

const (
	// ChallengeMFALogin is the second step after a correct password.
	ChallengeMFALogin ChallengePurpose = "mfa_login"
	// ChallengeMFAEnroll sets a factor up inside the login flow, under
	// enforcement.
	ChallengeMFAEnroll ChallengePurpose = "mfa_enroll"
	// ChallengePasskeyLogin is a passkey-first sign-in, where the challenge
	// names no user until the credential does.
	ChallengePasskeyLogin ChallengePurpose = "passkey_login"
	// ChallengePasskeyRegister is registering a passkey.
	ChallengePasskeyRegister ChallengePurpose = "passkey_register"
	// ChallengeStepUp is re-proving a session with a passkey.
	ChallengeStepUp ChallengePurpose = "step_up"
)

// Valid reports whether p is one of the known purposes.
func (p ChallengePurpose) Valid() bool {
	switch p {
	case ChallengeMFALogin, ChallengeMFAEnroll, ChallengePasskeyLogin, ChallengePasskeyRegister, ChallengeStepUp:
		return true
	}
	return false
}

// AuthChallenge is a sign-in that has got past its first step and not yet
// finished. The token itself is never stored; SecretHash is its SHA-256. It
// lives outside access_tokens on purpose: a half-finished login must not be
// resolvable as a session however the bearer middleware is later written.
type AuthChallenge struct {
	ID uuid.UUID `json:"-"`
	// UserID is nil only for a passkey-first sign-in, where the assertion is
	// what names the person.
	UserID     *uuid.UUID       `json:"-"`
	Purpose    ChallengePurpose `json:"-"`
	SecretHash []byte           `json:"-"`
	// WebauthnSession is the library's in-flight state for a passkey
	// challenge, nil for the password-and-code purposes.
	WebauthnSession []byte `json:"-"`
	// Attempts is how many wrong codes have been offered against it.
	Attempts  int        `json:"-"`
	ExpiresAt time.Time  `json:"-"`
	UsedAt    *time.Time `json:"-"`
	CreatedAt time.Time  `json:"-"`
}

// UserTOTP is a person's authenticator. SealedSecret is the shared secret
// under the data key, bound to the user id as associated data; the base32
// string it came from is shown once at set-up and never stored.
type UserTOTP struct {
	UserID        uuid.UUID `json:"-"`
	SealedSecret  []byte    `json:"-"`
	KMSKeyVersion int       `json:"-"`
	// ConfirmedAt is nil until the first correct code; an unconfirmed row is
	// ignored at login.
	ConfirmedAt *time.Time `json:"confirmedAt"`
	// LastUsedStep is the RFC 6238 time step the last accepted code belonged
	// to, so a code cannot be replayed inside its own window.
	LastUsedStep *int64     `json:"-"`
	LastUsedAt   *time.Time `json:"lastUsedAt"`
	CreatedAt    time.Time  `json:"-"`
}

// Confirmed reports whether this authenticator counts as a factor.
func (t UserTOTP) Confirmed() bool { return t.ConfirmedAt != nil }

// UserPasskey is one WebAuthn credential a person registered. Nothing here
// is secret: a public key, what the authenticator says about itself, and the
// counters the specification asks a relying party to keep. The user handle
// the authenticator holds is UserID's bytes, so no column repeats it.
type UserPasskey struct {
	ID           uuid.UUID `json:"-"`
	UserID       uuid.UUID `json:"-"`
	CredentialID []byte    `json:"-"`
	PublicKey    []byte    `json:"-"`
	// SignCount is the authenticator's own counter, which only ever moves
	// forward: a value that does not is the clone signal, and the assertion
	// carrying it is refused.
	SignCount int64  `json:"-"`
	AAGUID    []byte `json:"-"`
	// Transports is how the authenticator said it can be reached, which a
	// browser uses to offer the right prompt.
	Transports []string `json:"-"`
	// BackupEligible says the credential may be copied off the device;
	// BackupState says it currently is, which is what "synced" means to a
	// person reading their own list.
	BackupEligible bool       `json:"-"`
	BackupState    bool       `json:"-"`
	Name           string     `json:"name"`
	LastUsedAt     *time.Time `json:"lastUsedAt"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// Synced reports whether this credential is backed up somewhere beyond the
// device it was made on.
func (p UserPasskey) Synced() bool { return p.BackupState }

// RecoveryCode is one of the ten single-use codes. Only the SHA-256 is
// stored; the code itself is shown once.
type RecoveryCode struct {
	ID        uuid.UUID  `json:"-"`
	UserID    uuid.UUID  `json:"-"`
	CodeHash  []byte     `json:"-"`
	UsedAt    *time.Time `json:"-"`
	CreatedAt time.Time  `json:"-"`
}

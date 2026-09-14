package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/kms"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

const (
	// SessionTTL is how long a user session lives from its last use.
	SessionTTL = 12 * time.Hour
	// SessionMaxTTL caps how far use can extend a session past its creation.
	SessionMaxTTL = 30 * 24 * time.Hour
	// IdentityTokenTTL is the fixed life of a machine token; it is never extended.
	IdentityTokenTTL = time.Hour
	// touchInterval bounds how often a request writes last_used_at.
	touchInterval = time.Minute

	// MinPasswordLength applies to setup and password change.
	MinPasswordLength = 8
	maxPasswordBytes  = 1024
	maxEmailLength    = 254

	loginFailureLimit  = 5
	loginFailureWindow = time.Minute
)

var (
	// ErrSetupComplete means a user already exists, so setup is closed.
	ErrSetupComplete = apierr.New("setup_complete", "setup has already been completed")
	// ErrInvalidCredentials covers unknown principal and wrong secret alike.
	ErrInvalidCredentials = apierr.New("invalid_credentials", "the credentials are incorrect")
	// ErrUnauthenticated means the bearer token is missing, unknown, expired or revoked.
	ErrUnauthenticated = apierr.New("unauthorized", "a bearer token or session cookie is required, or the one given is invalid, expired or revoked")
	// ErrInvalidEmail is returned for an email that fails NormalizeEmail.
	ErrInvalidEmail = apierr.New("email_invalid", "invalid email address")
	// ErrWeakPassword is returned for a password outside the length bounds.
	ErrWeakPassword = apierr.New("password_weak", fmt.Sprintf("password must be %d to %d characters", MinPasswordLength, maxPasswordBytes)).
			With(map[string]any{"min": MinPasswordLength, "max": maxPasswordBytes})
)

// RateLimitedError says how long the caller must wait before another attempt.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("too many failed attempts; retry in %s", e.RetryAfter.Round(time.Second))
}

// Session is a freshly issued bearer token and its row.
type Session struct {
	Token string
	model.AccessToken
}

// Service implements setup, login, logout and password change over the store.
type Service struct {
	st  *store.Store
	log *slog.Logger
	// ring seals CLI login sessions; nil disables browser logins.
	ring    *kms.Ring
	params  Argon2Params
	limiter *failureLimiter
	// dummyHash is verified against when the email is unknown so that a
	// probe for valid emails costs the same as a wrong password.
	dummyHash string
	now       func() time.Time
}

// NewService builds a service with the production hash parameters. ring may
// be nil, which disables browser logins from the CLI.
func NewService(st *store.Store, ring *kms.Ring, log *slog.Logger) *Service {
	return newService(st, ring, log, DefaultArgon2Params)
}

func newService(st *store.Store, ring *kms.Ring, log *slog.Logger, params Argon2Params) *Service {
	dummy, err := HashPassword(uuid.NewString(), params)
	if err != nil {
		panic(err) // crypto/rand failing at start-up is not recoverable
	}
	return &Service{
		st:        st,
		log:       log,
		ring:      ring,
		params:    params,
		limiter:   newFailureLimiter(loginFailureLimit, loginFailureWindow),
		dummyHash: dummy,
		now:       time.Now,
	}
}

// NormalizeEmail lowercases and trims an address and checks its shape. The
// check is deliberately loose: one @ with something on each side and no
// whitespace. Deliverability is not the server's concern.
func NormalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	at := strings.IndexByte(email, '@')
	switch {
	case email == "", len(email) > maxEmailLength:
		return "", ErrInvalidEmail
	case at <= 0, at == len(email)-1, strings.IndexByte(email[at+1:], '@') >= 0:
		return "", ErrInvalidEmail
	case strings.ContainsAny(email, " \t\r\n"):
		return "", ErrInvalidEmail
	}
	return email, nil
}

// ValidatePassword enforces the length bounds.
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength || len(password) > maxPasswordBytes {
		return ErrWeakPassword
	}
	return nil
}

// SetupRequired reports whether no user exists yet.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	n, err := s.st.CountUsers(ctx)
	return n == 0, err
}

// Setup creates the admin user and logs them in. It returns ErrSetupComplete
// once any user exists. Both names are required; no display name is set.
func (s *Service) Setup(ctx context.Context, email, password, firstName, lastName string) (model.User, Session, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return model.User{}, Session{}, err
	}
	if err := ValidatePassword(password); err != nil {
		return model.User{}, Session{}, err
	}
	firstName, err = model.NormalizeFirstName(firstName)
	if err != nil {
		return model.User{}, Session{}, err
	}
	lastName, err = model.NormalizeLastName(lastName)
	if err != nil {
		return model.User{}, Session{}, err
	}
	hash, err := HashPassword(password, s.params)
	if err != nil {
		return model.User{}, Session{}, err
	}
	user, err := s.st.CreateFirstUser(ctx, email, hash, firstName, lastName)
	switch {
	case errors.Is(err, store.ErrConflict):
		return model.User{}, Session{}, ErrSetupComplete
	case err != nil:
		return model.User{}, Session{}, fmt.Errorf("create user: %w", err)
	}
	sess, err := s.issue(ctx, model.Principal{Type: model.PrincipalUser, ID: user.ID}, SessionTTL)
	if err != nil {
		return model.User{}, Session{}, err
	}
	s.log.Info("setup completed", "user", user.ID, "email", user.Email)
	return user, sess, nil
}

// Login verifies an email and password and issues a session. Unknown emails
// and wrong passwords are indistinguishable to the caller, in both the error
// and the time taken. After five failures for one email within a minute it
// returns a RateLimitedError without checking the password.
func (s *Service) Login(ctx context.Context, email, password string) (model.User, Session, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return model.User{}, Session{}, ErrInvalidCredentials
	}
	now := s.now()
	if blocked, wait := s.limiter.blocked(email, now); blocked {
		s.log.Warn("login rate limited", "email", email)
		return model.User{}, Session{}, &RateLimitedError{RetryAfter: wait}
	}

	user, err := s.st.GetUserByEmail(ctx, email)
	storedHash := user.PasswordHash
	known := true
	switch {
	case errors.Is(err, store.ErrNotFound):
		known = false
		storedHash = s.dummyHash
	case err != nil:
		return model.User{}, Session{}, fmt.Errorf("look up user: %w", err)
	}
	ok, err := VerifyPassword(storedHash, password)
	if err != nil {
		return model.User{}, Session{}, fmt.Errorf("verify password for %s: %w", email, err)
	}
	if !ok || !known {
		s.limiter.fail(email, now)
		s.log.Warn("login failed", "email", email)
		return model.User{}, Session{}, ErrInvalidCredentials
	}

	sess, err := s.issue(ctx, model.Principal{Type: model.PrincipalUser, ID: user.ID}, SessionTTL)
	if err != nil {
		return model.User{}, Session{}, err
	}
	s.limiter.reset(email)
	s.log.Info("login", "user", user.ID, "email", user.Email)
	return user, sess, nil
}

// issue creates a token row for p that lives ttl from now.
func (s *Service) issue(ctx context.Context, p model.Principal, ttl time.Duration) (Session, error) {
	now := s.now()
	return s.issueFrom(ctx, p, now, now.Add(ttl))
}

// issueFrom creates a token row for p whose absolute lifetime is counted from
// createdAt rather than from now, so a session issued on behalf of an
// existing one cannot outlive it.
func (s *Service) issueFrom(ctx context.Context, p model.Principal, createdAt, expiresAt time.Time) (Session, error) {
	token, hash, err := NewToken()
	if err != nil {
		return Session{}, fmt.Errorf("generate token: %w", err)
	}
	row, err := s.st.InsertAccessToken(ctx, hash, p, createdAt, expiresAt)
	if err != nil {
		return Session{}, fmt.Errorf("store token: %w", err)
	}
	return Session{Token: token, AccessToken: row}, nil
}

// Authenticate resolves a bearer token to its caller, refusing expired and
// revoked tokens. A user session is extended on use, up to SessionMaxTTL after
// it was created; identity tokens keep their fixed expiry.
func (s *Service) Authenticate(ctx context.Context, token string) (Caller, error) {
	if token == "" {
		return Caller{}, ErrUnauthenticated
	}
	tok, user, identity, err := s.st.GetCaller(ctx, HashToken(token))
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Caller{}, ErrUnauthenticated
	case err != nil:
		return Caller{}, fmt.Errorf("look up token: %w", err)
	}
	now := s.now()
	if !tok.Usable(now) {
		return Caller{}, ErrUnauthenticated
	}

	if tok.LastUsedAt == nil || now.Sub(*tok.LastUsedAt) >= touchInterval {
		expires := tok.ExpiresAt
		if tok.Principal.Type == model.PrincipalUser {
			expires = now.Add(SessionTTL)
			if latest := tok.CreatedAt.Add(SessionMaxTTL); expires.After(latest) {
				expires = latest
			}
		}
		if err := s.st.TouchAccessToken(ctx, tok.ID, now, expires); err != nil {
			return Caller{}, fmt.Errorf("touch token: %w", err)
		}
		tok.LastUsedAt, tok.ExpiresAt = &now, expires
	}
	return Caller{Token: tok, Principal: tok.Principal, User: user, Identity: identity}, nil
}

// Logout revokes the caller's own token.
func (s *Service) Logout(ctx context.Context, c Caller) error {
	if err := s.st.RevokeAccessToken(ctx, c.Token.ID, s.now()); err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	s.log.Info("logout", "principal", c.Principal.Type, "id", c.Principal.ID)
	return nil
}

// LogoutEverywhere revokes every live token of the caller's principal,
// including the calling one. It returns how many were revoked.
func (s *Service) LogoutEverywhere(ctx context.Context, c Caller) (int64, error) {
	revoked, err := s.st.RevokePrincipalTokens(ctx, c.Principal, uuid.Nil, s.now())
	if err != nil {
		return 0, fmt.Errorf("revoke tokens: %w", err)
	}
	s.log.Info("logout everywhere", "principal", c.Principal.Type, "id", c.Principal.ID, "tokens_revoked", revoked)
	return revoked, nil
}

// ChangePassword verifies the current password, stores the new one and
// revokes every other session of the user, keeping the calling one. Wrong
// current passwords share the login failure limit for the user's email.
func (s *Service) ChangePassword(ctx context.Context, c Caller, current, next string) error {
	if c.User == nil {
		return ErrUnauthenticated
	}
	if err := ValidatePassword(next); err != nil {
		return err
	}
	// The current password is a credential check like Login, so a wrong guess
	// counts against the same per-email budget: a hijacked session cannot
	// brute-force its way to a password change.
	now := s.now()
	if blocked, wait := s.limiter.blocked(c.User.Email, now); blocked {
		s.log.Warn("password change rate limited", "user", c.User.ID)
		return &RateLimitedError{RetryAfter: wait}
	}
	ok, err := VerifyPassword(c.User.PasswordHash, current)
	if err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		s.limiter.fail(c.User.Email, now)
		s.log.Warn("password change failed", "user", c.User.ID)
		return ErrInvalidCredentials
	}
	s.limiter.reset(c.User.Email)
	hash, err := HashPassword(next, s.params)
	if err != nil {
		return err
	}
	if err := s.st.UpdateUserPassword(ctx, c.User.ID, hash); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	revoked, err := s.st.RevokePrincipalTokens(ctx, c.Principal, c.Token.ID, s.now())
	if err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	s.log.Info("password changed", "user", c.User.ID, "sessions_revoked", revoked)
	return nil
}

package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/kms"
	"github.com/hearthkey/hearthkey/backend/internal/mail"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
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
)

var (
	// ErrSetupComplete means a user already exists, so setup is closed.
	ErrSetupComplete = apierr.New("setup_complete", "setup has already been completed")
	// ErrSetupTokenInvalid covers a missing and a wrong setup token alike, on
	// a server that requires one. It carries no params: a caller learns
	// nothing from it but that this instance cannot be claimed without it.
	ErrSetupTokenInvalid = apierr.New("setup_token_invalid", "the setup token is missing or incorrect")
	// ErrInvalidCredentials covers unknown principal and wrong secret alike.
	ErrInvalidCredentials = apierr.New("invalid_credentials", "the credentials are incorrect")
	// ErrUnauthenticated means the bearer token is missing, unknown, expired or revoked.
	ErrUnauthenticated = apierr.New("unauthorized", "a bearer token or session cookie is required, or the one given is invalid, expired or revoked")
	// ErrInvalidEmail is returned for an email that fails NormalizeEmail.
	ErrInvalidEmail = apierr.New("email_invalid", "invalid email address")
	// ErrWeakPassword is returned for a password outside the length bounds.
	ErrWeakPassword = apierr.New("password_weak", fmt.Sprintf("password must be %d to %d characters", MinPasswordLength, maxPasswordBytes)).
			With(map[string]any{"min": MinPasswordLength, "max": maxPasswordBytes})
	// ErrAccountDisabled is returned to a disabled user who typed the right
	// password. It is answered only then, so it is never an oracle for which
	// addresses have an account.
	ErrAccountDisabled = apierr.New("account_disabled", "this account is disabled")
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

// maxOriginAddr bounds what a token row keeps of a client address, as
// cli_logins already bounds the one it shows an approver.
const maxOriginAddr = 64

// Origin is where a request came from, as the session it issues records it:
// the client address (Server.clientAddr, which also keys the failure limits)
// and the user agent the request presented. Both are shown back to the person
// on their own account page and nowhere else.
type Origin struct {
	Addr      string
	UserAgent string
}

// truncate cuts the two fields to what the columns hold, so a client cannot
// push arbitrary length into a row it can create without signing in.
func (o Origin) truncate() Origin {
	o.Addr = clampText(o.Addr, maxOriginAddr)
	o.UserAgent = clampText(o.UserAgent, model.MaxUserAgentLength)
	return o
}

// clampText cuts s to at most limit bytes and drops whatever is not valid
// UTF-8, the rune a cut split included: a user agent is whatever bytes a
// client chose to send, and a text column takes only valid UTF-8.
func clampText(s string, limit int) string {
	if len(s) > limit {
		s = s[:limit]
	}
	return strings.ToValidUTF8(s, "")
}

// Service implements setup, login, logout and password change over the store.
type Service struct {
	st  *store.Store
	log *slog.Logger
	// ring seals CLI login sessions and authenticator secrets; nil disables
	// browser logins and two-step verification.
	ring *kms.Ring
	// audit records the changes this service makes to a person's credentials,
	// and mail tells them about the ones they would want to hear about.
	// Neither is ever formatted here: they are the sink and the mailer the
	// server was built with.
	audit  audit.Sink
	mail   *mail.Mailer
	params Argon2Params
	// rp is what a passkey is bound to, and wa the library that verifies one.
	// Both are empty on a server with no public HTTPS origin, where passkeys
	// are off and every route that needs one says so.
	rp RelyingParty
	wa *webauthn.WebAuthn
	// keyPolicy checks allow patterns the way secret writes are checked.
	keyPolicy model.KeyPolicy
	// setupToken is what Setup asks for before it will create the first user.
	// Empty leaves setup open to whoever reaches the server first, which is
	// the default; config.Config.SetupToken decides which it is.
	setupToken string
	// addrLimiter blocks an address that keeps failing, on any credential;
	// credLimiter serialises and slows attempts on one credential. See limiter.go.
	addrLimiter *failureLimiter
	credLimiter *backoffLimiter
	// hashSlots bounds concurrent Argon2 work across the process, so no
	// spread of addresses and credentials can exhaust CPU and memory.
	hashSlots chan struct{}
	// dummyHash is verified against when the email is unknown so that a
	// probe for valid emails costs the same as a wrong password.
	dummyHash string
	// organizations is what organizations ask of a person at sign-in; until
	// UseOrganizations wires the organization layer in, nothing is asked.
	organizations OrganizationPolicy
	// door is each organization's policy at its door, asked before an
	// identity it owns is managed through the instance's identity routes.
	door authz.Door
	now  func() time.Time
}

// hashWait is how long a request waits for a hash slot before it is told to
// retry; it is a queue for bursts, not a place to sit through an attack.
const hashWait = 5 * time.Second

// NewService builds a service with the production hash parameters. ring may
// be nil, which disables browser logins from the CLI and two-step
// verification; sink and mailer may be nil, which sends both to the log. The
// zero RelyingParty turns passkeys off, which is what a server with no public
// HTTPS origin has. An empty setupToken leaves setup open to the first caller.
func NewService(st *store.Store, ring *kms.Ring, sink audit.Sink, mailer *mail.Mailer, log *slog.Logger, policy model.KeyPolicy, rp RelyingParty, setupToken string) *Service {
	return newService(st, ring, sink, mailer, log, DefaultArgon2Params, policy, rp, setupToken)
}

func newService(st *store.Store, ring *kms.Ring, sink audit.Sink, mailer *mail.Mailer, log *slog.Logger, params Argon2Params, policy model.KeyPolicy, rp RelyingParty, setupToken string) *Service {
	if policy == nil {
		policy = model.DefaultKeyPolicy()
	}
	if sink == nil {
		sink = audit.NewLogSink(log)
	}
	if mailer == nil {
		mailer = mail.NewMailer(mail.NewLogSender(log), sink, log)
	}
	dummy, err := HashPassword(uuid.NewString(), params)
	if err != nil {
		panic(err) // crypto/rand failing at start-up is not recoverable
	}
	wa, err := newWebAuthn(rp)
	if err != nil {
		// A relying party the library refuses is a misconfiguration, not a
		// reason to refuse to start: passkeys are off and the rest runs.
		log.Error("passkeys are off: the relying party is not usable", "rp_id", rp.ID, "err", err)
		rp, wa = RelyingParty{}, nil
	}
	return &Service{
		st:            st,
		log:           log,
		ring:          ring,
		audit:         sink,
		mail:          mailer,
		params:        params,
		keyPolicy:     policy,
		setupToken:    setupToken,
		rp:            rp,
		wa:            wa,
		addrLimiter:   newFailureLimiter(addressFailureLimit, addressFailureWindow),
		credLimiter:   newBackoffLimiter(loginFailureLimit, loginFailureWindow, backoffMax, backoffMaxWaiters),
		hashSlots:     make(chan struct{}, runtime.GOMAXPROCS(0)),
		dummyHash:     dummy,
		organizations: noOrganizations{},
		door:          authz.OpenDoor{},
		now:           time.Now,
	}
}

// Tuning makes the deliberately slow parts of checking a credential fast. It
// exists for tests that drive the whole server through its HTTP handler; the
// server itself never sets one.
type Tuning struct {
	// CheapHashes hashes new passwords and client secrets with the cheap
	// parameters this package's own tests use. Stored hashes carry their
	// parameters, so they verify either way.
	CheapHashes bool
	// Sleep replaces waiting out a credential's backoff delay. The delay is
	// still computed and still reported to the caller.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Tune applies t. Call it before the service handles anything.
func (s *Service) Tune(t Tuning) {
	if t.CheapHashes {
		dummy, err := HashPassword(uuid.NewString(), testArgon2Params)
		if err != nil {
			panic(err)
		}
		s.params, s.dummyHash = testArgon2Params, dummy
	}
	if t.Sleep != nil {
		s.credLimiter.sleep = t.Sleep
	}
}

// hashSlot takes one of the process-wide Argon2 slots, waiting at most
// hashWait for one to free up.
func (s *Service) hashSlot(ctx context.Context) (release func(), err error) {
	timer := time.NewTimer(hashWait)
	defer timer.Stop()
	select {
	case s.hashSlots <- struct{}{}:
		return func() { <-s.hashSlots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, &RateLimitedError{RetryAfter: time.Second}
	}
}

// hashPassword is HashPassword under a hash slot.
func (s *Service) hashPassword(ctx context.Context, password string) (string, error) {
	release, err := s.hashSlot(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return HashPassword(password, s.params)
}

// verifyPassword is VerifyPassword under a hash slot.
func (s *Service) verifyPassword(ctx context.Context, hash, password string) (bool, error) {
	release, err := s.hashSlot(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return VerifyPassword(hash, password)
}

// checkCredential runs the address and credential limits around verify,
// which checks one credential and reports whether it matched. key is the
// credential's limiter key and addr the client address. A blocked address
// is refused before verify runs. A wrong credential past its free failures
// answers with a RateLimitedError naming the delay the next attempt pays,
// so that clients back off; a right one always succeeds.
func (s *Service) checkCredential(ctx context.Context, key, addr string, verify func(ctx context.Context) (bool, error)) error {
	if blocked, wait := s.addrLimiter.blocked(addr, s.now()); blocked {
		s.log.Warn("address over failure budget", "addr", addr)
		return &RateLimitedError{RetryAfter: wait}
	}
	release, err := s.credLimiter.acquire(ctx, key, s.now)
	if err != nil {
		return err
	}
	defer release()
	ok, err := verify(ctx)
	if err != nil {
		return err
	}
	if !ok {
		now := s.now()
		s.addrLimiter.fail(addr, now)
		if over, next := s.credLimiter.fail(key, now); over {
			return &RateLimitedError{RetryAfter: next}
		}
		return ErrInvalidCredentials
	}
	s.credLimiter.reset(key)
	return nil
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

// SetupTokenRequired reports whether Setup will ask for a setup token. The
// status route answers with it, so a client knows to ask for one before it
// collects a password nobody can use.
func (s *Service) SetupTokenRequired() bool { return s.setupToken != "" }

// checkSetupToken compares an offered token with the one this server was
// built with, in constant time and through the same limiters a password goes
// through: a guesser is slowed on the token and cut off by address, and a
// correct token is never refused. A server that asks for none accepts any.
func (s *Service) checkSetupToken(ctx context.Context, offered string, o Origin) error {
	if s.setupToken == "" {
		return nil
	}
	err := s.checkCredential(ctx, "setup", o.Addr, func(context.Context) (bool, error) {
		return subtle.ConstantTimeCompare([]byte(offered), []byte(s.setupToken)) == 1, nil
	})
	if errors.Is(err, ErrInvalidCredentials) {
		return ErrSetupTokenInvalid
	}
	return err
}

// Setup creates the first user, as an instance administrator, and logs them
// in. It returns ErrSetupComplete once any user exists. Both names are
// required; no display name is set. o describes the request for the session
// list, as it does at every other login path.
//
// The setup token is checked before anything else is even parsed, so a server
// that asks for one does no work at all for a caller who has not got it. A
// wrong token is answered the same way after setup is complete as before it,
// which tells a stranger nothing the status route does not already say.
func (s *Service) Setup(ctx context.Context, email, password, firstName, lastName, setupToken string, o Origin) (model.User, Session, error) {
	if err := s.checkSetupToken(ctx, setupToken, o); err != nil {
		return model.User{}, Session{}, err
	}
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
	hash, err := s.hashPassword(ctx, password)
	if err != nil {
		return model.User{}, Session{}, err
	}
	user, err := s.st.CreateFirstUser(ctx, email, hash, firstName, lastName, string(authz.InstanceAdmin))
	switch {
	case errors.Is(err, store.ErrConflict):
		return model.User{}, Session{}, ErrSetupComplete
	case err != nil:
		return model.User{}, Session{}, fmt.Errorf("create user: %w", err)
	}
	sess, err := s.issue(ctx, model.Principal{Type: model.PrincipalUser, ID: user.ID}, model.TokenBrowser, o, SessionTTL)
	if err != nil {
		return model.User{}, Session{}, err
	}
	s.log.Info("setup completed", "user", user.ID, "email", user.Email)
	return user, sess, nil
}

// Login verifies an email and password and, for a person with no second
// factor, issues the session. Unknown emails and wrong passwords are
// indistinguishable to the caller, in both the error and the time taken, and
// so is an account that has no password yet. o.Addr is the client address, for
// the failure limits: an address over its budget is refused, and a credential
// past its free failures is slowed down, but a correct password is never
// refused. The session records o, so the person can recognise it in their own
// session list.
//
// A person who has a confirmed factor gets a challenge instead and no session
// at all: no cookie, no token, nothing the bearer middleware will resolve. The
// password step has still gone through the limiter, so a wrong password and a
// right one with a second step pending are alike in timing up to here.
//
// A person with no factor at all whom the instance policy applies to gets a
// challenge too, of purpose mfa_enroll: they set a factor up inside the
// sign-in and receive the session at the end of it, so turning enforcement on
// locks nobody out.
//
// A disabled account answers ErrAccountDisabled, and only after the right
// password, so the code says nothing to anyone who does not already hold the
// credentials.
func (s *Service) Login(ctx context.Context, email, password string, o Origin) (LoginResult, error) {
	addr := o.Addr
	email, err := NormalizeEmail(email)
	if err != nil {
		s.addrLimiter.fail(addr, s.now())
		return LoginResult{}, ErrInvalidCredentials
	}

	var user model.User
	err = s.checkCredential(ctx, email, addr, func(ctx context.Context) (bool, error) {
		u, err := s.st.GetUserByEmail(ctx, email)
		storedHash, known := s.dummyHash, true
		switch {
		case errors.Is(err, store.ErrNotFound):
			known = false
		case err != nil:
			return false, fmt.Errorf("look up user: %w", err)
		case u.PasswordHash != nil:
			storedHash = *u.PasswordHash
		default:
			// Invited or anonymised: there is nothing to check against, so
			// the attempt costs a hash and fails like a wrong password.
			known = false
		}
		ok, err := s.verifyPassword(ctx, storedHash, password)
		if err != nil {
			return false, fmt.Errorf("verify password for %s: %w", email, err)
		}
		if !ok || !known {
			s.log.Warn("login failed", "email", email, "addr", addr)
			return false, nil
		}
		user = u
		return true, nil
	})
	if err != nil {
		return LoginResult{}, err
	}
	if user.Status != model.UserActive {
		s.log.Warn("login refused for a disabled account", "user", user.ID, "addr", addr)
		return LoginResult{}, ErrAccountDisabled
	}

	factors, err := s.factors(ctx, user.ID)
	if err != nil {
		return LoginResult{}, err
	}
	if factors.Enabled() {
		token, err := s.issueChallenge(ctx, user.ID, model.ChallengeMFALogin)
		if err != nil {
			return LoginResult{}, err
		}
		s.log.Info("login awaiting a second step", "user", user.ID, "addr", addr)
		return challengeResult(user, token, factors.Methods()), nil
	}
	// No factor at all: the instance policy decides whether this person signs
	// in now or sets one up first. Either way no session exists yet.
	required, err := s.mfaRequiredFor(ctx, user.ID)
	if err != nil {
		return LoginResult{}, err
	}
	if required {
		return s.enrolment(ctx, user, addr)
	}

	now := s.now()
	sess, err := s.issue(ctx, model.Principal{Type: model.PrincipalUser, ID: user.ID}, model.TokenBrowser, o, SessionTTL)
	if err != nil {
		return LoginResult{}, err
	}
	if err := s.st.TouchUserLogin(ctx, user.ID, now); err != nil {
		return LoginResult{}, fmt.Errorf("record login: %w", err)
	}
	user.LastLoginAt = &now
	s.log.Info("login", "user", user.ID, "email", user.Email, "addr", addr)
	return LoginResult{User: user, Session: sess}, nil
}

// issue creates a token row for p that lives ttl from now, describing it by
// the request that asked for it. It is the one-step path: a password, or a
// machine identity's client secret, and nothing else proved.
func (s *Service) issue(ctx context.Context, p model.Principal, kind model.TokenKind, o Origin, ttl time.Duration) (Session, error) {
	now := s.now()
	return s.issueFrom(ctx, newToken{
		Principal: p, Kind: kind, Origin: o, AuthMethods: model.AuthMethods{model.AuthPassword},
	}, now, now.Add(ttl))
}

// newToken is what a login path knows about the session it is issuing: who it
// is for, how it came about, where the request came from, and what it proved.
// Label is set only for a CLI session, from the login request the browser
// approved, and AuthMethods and MFAAt are inherited from the approving session
// there rather than proved again.
type newToken struct {
	Principal   model.Principal
	Kind        model.TokenKind
	Label       string
	Origin      Origin
	AuthMethods model.AuthMethods
	MFAAt       *time.Time
}

// issueFrom creates a token row whose absolute lifetime is counted from
// createdAt rather than from now, so a session issued on behalf of an
// existing one cannot outlive it. A principal an organization owns is issued
// it with that organization's shorter lifetimes, whatever the login path
// asked for.
func (s *Service) issueFrom(ctx context.Context, in newToken, createdAt, expiresAt time.Time) (Session, error) {
	limits, err := s.lifetimesOf(ctx, in.Principal)
	if err != nil {
		return Session{}, err
	}
	expiresAt = limits.issueExpiry(in.Kind, createdAt, s.now(), expiresAt)
	token, hash, err := NewToken()
	if err != nil {
		return Session{}, fmt.Errorf("generate token: %w", err)
	}
	origin := in.Origin.truncate()
	row, err := s.st.InsertAccessToken(ctx, store.NewAccessToken{
		TokenHash: hash, Principal: in.Principal, Kind: in.Kind, Label: in.Label,
		UserAgent: origin.UserAgent, CreatedFrom: origin.Addr,
		AuthMethods: in.AuthMethods, MFAAt: in.MFAAt,
		CreatedAt: createdAt, ExpiresAt: expiresAt,
	})
	if err != nil {
		return Session{}, fmt.Errorf("store token: %w", err)
	}
	return Session{Token: token, AccessToken: row}, nil
}

// Authenticate resolves a bearer token to its caller, refusing expired and
// revoked tokens. A user session is extended on use, up to SessionMaxTTL after
// it was created; identity tokens keep their fixed expiry. A principal an
// organization owns is judged by that organization's shorter lifetimes, read
// now, so a policy shortened since the session was issued holds at once.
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
	// Disabling revokes every token in the same transaction; this is the
	// second lock on the same door, so that a token issued in the moment
	// around a disable cannot outlive it.
	if user != nil && user.Status != model.UserActive {
		return Caller{}, ErrUnauthenticated
	}
	limits := instanceLifetimes()
	if (user != nil && user.OrganizationID != nil) || (identity != nil && identity.OrganizationID != nil) {
		if limits, err = s.lifetimesOf(ctx, tok.Principal); err != nil {
			return Caller{}, err
		}
		if !limits.allows(tok, now) {
			return Caller{}, ErrUnauthenticated
		}
	}

	if tok.LastUsedAt == nil || now.Sub(*tok.LastUsedAt) >= touchInterval {
		expires := tok.ExpiresAt
		if tok.Principal.Type == model.PrincipalUser {
			expires = limits.sessionExpiry(tok.CreatedAt, now)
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
// including the calling one, and takes their half-finished sign-ins with them
// in the same transaction, as every other path that revokes the lot does. It
// returns how many were revoked.
func (s *Service) LogoutEverywhere(ctx context.Context, c Caller) (int64, error) {
	revoked, err := s.st.RevokeAllPrincipalTokens(ctx, c.Principal, s.now())
	if err != nil {
		return 0, fmt.Errorf("revoke tokens: %w", err)
	}
	s.log.Info("logout everywhere", "principal", c.Principal.Type, "id", c.Principal.ID, "tokens_revoked", revoked)
	return revoked, nil
}

// ChangePassword verifies the current password, stores the new one and
// revokes every other session of the user, keeping the calling one. Storing
// it deletes any outstanding reset link (store.UpdateUserPassword), so a link
// mailed before the change cannot undo it. A wrong
// current password counts against the same limits as a failed login, under
// the user's email and the client address addr.
//
// It records account.password_changed and tells the address, because a
// password change nobody asked for is exactly what someone needs to hear
// about; the notice carries no link, so it cannot itself be a way in.
func (s *Service) ChangePassword(ctx context.Context, c Caller, current, next, addr string) error {
	if c.User == nil || c.User.PasswordHash == nil {
		return ErrUnauthenticated
	}
	if err := ValidatePassword(next); err != nil {
		return err
	}
	err := s.checkCredential(ctx, c.User.Email, addr, func(ctx context.Context) (bool, error) {
		ok, err := s.verifyPassword(ctx, *c.User.PasswordHash, current)
		if err != nil {
			return false, fmt.Errorf("verify password: %w", err)
		}
		if !ok {
			s.log.Warn("password change failed", "user", c.User.ID, "addr", addr)
		}
		return ok, nil
	})
	if err != nil {
		return err
	}
	hash, err := s.hashPassword(ctx, next)
	if err != nil {
		return err
	}
	if err := s.st.UpdateUserPassword(ctx, c.User.ID, hash, s.now()); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	revoked, err := s.st.RevokePrincipalTokens(ctx, c.Principal, c.Token.ID, s.now())
	if err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	s.record(ctx, c.Principal, c.Name(), audit.AccountPasswordChanged)
	s.mail.Send(ctx, mail.Recipient{Address: c.User.Email, UserID: c.User.ID}, mail.PasswordChangedParams{})
	s.log.Info("password changed", "user", c.User.ID, "sessions_revoked", revoked)
	return nil
}

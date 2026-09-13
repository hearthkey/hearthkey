package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

const (
	// CLILoginTTL is how long a browser login started by the CLI stays open.
	CLILoginTTL = 10 * time.Minute
	// CLILoginPollInterval is how often the CLI should poll, in seconds.
	CLILoginPollInterval = 2
	// maxPendingCLILogins bounds what an unauthenticated caller can create.
	maxPendingCLILogins = 100
	maxCLILoginLabel    = 128
)

var (
	// ErrCLILoginNotFound covers a missing or wrong-secret login. It carries
	// no code of its own: the handler names the failure for its route.
	ErrCLILoginNotFound = errors.New("cli login not found")
	// ErrCLILoginExpired is a login past its expiry that the sweeper has not
	// yet removed. Uncoded for the same reason as ErrCLILoginNotFound.
	ErrCLILoginExpired = errors.New("cli login expired")
	// ErrCLILoginNotPending means the login was already decided.
	ErrCLILoginNotPending = apierr.New("already_decided", "this login request has already been decided")
	// ErrCLILoginUnavailable means the server has no data key to seal tokens
	// with; the handler answers with the same code as any other missing
	// dependency.
	ErrCLILoginUnavailable = errors.New("cli login unavailable")
	// ErrTooManyCLILogins caps pending logins so the table cannot be flooded;
	// the handler answers with the shared rate-limit code.
	ErrTooManyCLILogins = errors.New("too many pending cli logins")
)

// CLILoginStart is what the CLI receives when it opens a browser login.
type CLILoginStart struct {
	ID           uuid.UUID
	Secret       string
	ExpiresAt    time.Time
	PollInterval int
}

// CLILoginPoll is the CLI's view of its login. Session and User are set only
// when Status is approved, and only on the poll that claims the token.
type CLILoginPoll struct {
	Status  string
	Session Session
	User    model.User
}

// StartCLILogin creates a pending login the CLI can point a browser at. The
// secret is the CLI's proof of ownership when it polls; the id alone is
// enough for the web UI to show and approve the request.
func (s *Service) StartCLILogin(ctx context.Context, label string) (CLILoginStart, error) {
	if s.ring == nil {
		return CLILoginStart{}, ErrCLILoginUnavailable
	}
	if len(label) > maxCLILoginLabel {
		label = label[:maxCLILoginLabel]
	}
	now := s.now()
	if err := s.sweepCLILogins(ctx, now); err != nil {
		return CLILoginStart{}, err
	}
	pending, err := s.st.CountPendingCLILogins(ctx)
	if err != nil {
		return CLILoginStart{}, fmt.Errorf("count cli logins: %w", err)
	}
	if pending >= maxPendingCLILogins {
		return CLILoginStart{}, ErrTooManyCLILogins
	}
	secret, hash, err := NewToken()
	if err != nil {
		return CLILoginStart{}, fmt.Errorf("generate secret: %w", err)
	}
	row, err := s.st.CreateCLILogin(ctx, hash, label, now.Add(CLILoginTTL))
	if err != nil {
		return CLILoginStart{}, fmt.Errorf("create cli login: %w", err)
	}
	s.log.Info("cli login started", "id", row.ID, "label", label)
	return CLILoginStart{ID: row.ID, Secret: secret, ExpiresAt: row.ExpiresAt, PollInterval: CLILoginPollInterval}, nil
}

// sweepCLILogins deletes expired rows and revokes any session that was
// approved but never claimed.
func (s *Service) sweepCLILogins(ctx context.Context, now time.Time) error {
	tokenIDs, err := s.st.DeleteExpiredCLILogins(ctx, now)
	if err != nil {
		return fmt.Errorf("sweep cli logins: %w", err)
	}
	for _, id := range tokenIDs {
		if err := s.st.RevokeAccessToken(ctx, id, now); err != nil {
			return fmt.Errorf("revoke unclaimed cli session: %w", err)
		}
		s.log.Info("revoked unclaimed cli session", "token", id)
	}
	return nil
}

// GetCLILogin returns a pending login for the web UI to display.
func (s *Service) GetCLILogin(ctx context.Context, id uuid.UUID) (model.CLILogin, error) {
	row, err := s.st.GetCLILogin(ctx, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.CLILogin{}, ErrCLILoginNotFound
	case err != nil:
		return model.CLILogin{}, fmt.Errorf("get cli login: %w", err)
	case row.Expired(s.now()):
		return model.CLILogin{}, ErrCLILoginExpired
	}
	return row, nil
}

// ApproveCLILogin issues a session for the approving user, seals its token
// for the CLI to poll, and returns it so the browser can also hand it to the
// CLI directly. Only a user may approve, and only once.
func (s *Service) ApproveCLILogin(ctx context.Context, c Caller, id uuid.UUID) (Session, error) {
	if c.User == nil {
		return Session{}, ErrUnauthenticated
	}
	row, err := s.GetCLILogin(ctx, id)
	if err != nil {
		return Session{}, err
	}
	if row.Status != model.CLILoginPending {
		return Session{}, ErrCLILoginNotPending
	}
	sess, err := s.issue(ctx, c.Principal, SessionTTL)
	if err != nil {
		return Session{}, err
	}
	sealed, keyVersion, err := s.ring.SealSecret(cliLoginAD(id), []byte(sess.Token))
	if err != nil {
		return Session{}, fmt.Errorf("seal cli session: %w", err)
	}
	if _, err := s.st.ApproveCLILogin(ctx, id, sealed, keyVersion, sess.ID, c.User.ID); err != nil {
		// Someone else decided first; the session we made must not linger.
		_ = s.st.RevokeAccessToken(ctx, sess.ID, s.now())
		if errors.Is(err, store.ErrConflict) {
			return Session{}, ErrCLILoginNotPending
		}
		return Session{}, fmt.Errorf("approve cli login: %w", err)
	}
	s.log.Info("cli login approved", "id", id, "user", c.User.ID, "label", row.Label)
	return sess, nil
}

// DenyCLILogin refuses a pending login.
func (s *Service) DenyCLILogin(ctx context.Context, c Caller, id uuid.UUID) error {
	if c.User == nil {
		return ErrUnauthenticated
	}
	if _, err := s.GetCLILogin(ctx, id); err != nil {
		return err
	}
	err := s.st.DenyCLILogin(ctx, id)
	switch {
	case errors.Is(err, store.ErrConflict):
		return ErrCLILoginNotPending
	case err != nil:
		return fmt.Errorf("deny cli login: %w", err)
	}
	s.log.Info("cli login denied", "id", id, "user", c.User.ID)
	return nil
}

// PollCLILogin is called by the CLI with its secret. An approved login hands
// over the session exactly once and deletes the row; denied and expired
// logins report their state and are deleted too.
func (s *Service) PollCLILogin(ctx context.Context, id uuid.UUID, secret string) (CLILoginPoll, error) {
	row, err := s.st.GetCLILogin(ctx, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return CLILoginPoll{}, ErrCLILoginNotFound
	case err != nil:
		return CLILoginPoll{}, fmt.Errorf("get cli login: %w", err)
	}
	if subtle.ConstantTimeCompare(row.SecretHash, HashToken(secret)) != 1 {
		return CLILoginPoll{}, ErrCLILoginNotFound
	}
	now := s.now()
	switch {
	case row.Expired(now):
		if row.AccessTokenID != nil {
			_ = s.st.RevokeAccessToken(ctx, *row.AccessTokenID, now)
		}
		_ = s.st.DeleteCLILogin(ctx, id)
		return CLILoginPoll{Status: "expired"}, nil
	case row.Status == model.CLILoginDenied:
		_ = s.st.DeleteCLILogin(ctx, id)
		return CLILoginPoll{Status: string(model.CLILoginDenied)}, nil
	case row.Status == model.CLILoginPending:
		return CLILoginPoll{Status: string(model.CLILoginPending)}, nil
	}

	token, err := s.ring.OpenSecret(cliLoginAD(id), *row.KMSKeyVersion, row.SealedToken)
	if err != nil {
		return CLILoginPoll{}, fmt.Errorf("open cli session: %w", err)
	}
	tok, err := s.st.GetAccessTokenByHash(ctx, HashToken(string(token)))
	if err != nil {
		return CLILoginPoll{}, fmt.Errorf("load cli session: %w", err)
	}
	user, err := s.st.GetUser(ctx, tok.Principal.ID)
	if err != nil {
		return CLILoginPoll{}, fmt.Errorf("load cli user: %w", err)
	}
	if err := s.st.DeleteCLILogin(ctx, id); err != nil {
		return CLILoginPoll{}, fmt.Errorf("claim cli login: %w", err)
	}
	s.log.Info("cli login claimed", "id", id, "user", user.ID)
	return CLILoginPoll{Status: string(model.CLILoginApproved), Session: Session{Token: string(token), AccessToken: tok}, User: user}, nil
}

// cliLoginAD binds a sealed CLI session to its login row.
func cliLoginAD(id uuid.UUID) string { return "cli-login/" + id.String() }

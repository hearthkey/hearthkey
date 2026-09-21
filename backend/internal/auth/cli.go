package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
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
	maxCLILoginAddr     = 64
	// userCodeAlphabet is the consonants a user code is drawn from: no vowels,
	// so it never spells a word, and no digits or lookalike pairs, so it reads
	// the same in every font. userCodeLength letters are shown as two groups
	// of four, XXXX-XXXX.
	userCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ"
	userCodeLength   = 8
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
	// ErrCLILoginCodeMismatch means the approver typed a code that is not the
	// one the CLI printed for this request, so nothing binds them to the
	// terminal that asked.
	ErrCLILoginCodeMismatch = apierr.New("user_code_mismatch", "the code does not match this login request")
	// ErrCLILoginUnavailable means the server has no data key to seal tokens
	// with; the handler answers with the same code as any other missing
	// dependency.
	ErrCLILoginUnavailable = errors.New("cli login unavailable")
	// ErrTooManyCLILogins caps pending logins so the table cannot be flooded;
	// the handler answers with the shared rate-limit code.
	ErrTooManyCLILogins = errors.New("too many pending cli logins")
)

// CLILoginStart is what the CLI receives when it opens a browser login. The
// secret is its proof of ownership when it polls; the user code is what it
// prints for the person to type into the approval page, and is never part of
// the link, so a link on its own approves nothing.
type CLILoginStart struct {
	ID           uuid.UUID
	Secret       string
	UserCode     string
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
// id is enough for the web UI to show the request; approving it takes the
// user code as well. label is whatever the caller says about itself and
// startedFrom is the address the server saw the request come from; both are
// shown to the approver, only the second is server-observed.
func (s *Service) StartCLILogin(ctx context.Context, label, startedFrom string) (CLILoginStart, error) {
	if s.ring == nil {
		return CLILoginStart{}, ErrCLILoginUnavailable
	}
	// Both are whatever bytes a caller sent, so they are cut on a character
	// boundary and anything that is not valid UTF-8 goes: a text column takes
	// only valid UTF-8, and a cut through a multi-byte character would leave
	// none.
	label = clampText(label, maxCLILoginLabel)
	startedFrom = clampText(startedFrom, maxCLILoginAddr)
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
	code, err := newUserCode()
	if err != nil {
		return CLILoginStart{}, fmt.Errorf("generate user code: %w", err)
	}
	row, err := s.st.CreateCLILogin(ctx, hash, code, label, startedFrom, now.Add(CLILoginTTL))
	if err != nil {
		return CLILoginStart{}, fmt.Errorf("create cli login: %w", err)
	}
	s.log.Info("cli login started", "id", row.ID, "from", startedFrom)
	return CLILoginStart{ID: row.ID, Secret: secret, UserCode: row.UserCode, ExpiresAt: row.ExpiresAt, PollInterval: CLILoginPollInterval}, nil
}

// newUserCode draws userCodeLength letters from userCodeAlphabet without
// modulo bias and groups them for reading.
func newUserCode() (string, error) {
	const limit = 256 - 256%len(userCodeAlphabet)
	out := make([]byte, 0, userCodeLength+1)
	buf := make([]byte, userCodeLength*2)
	for len(out) < userCodeLength+1 {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) >= limit {
				continue
			}
			if len(out) == userCodeLength/2 {
				out = append(out, '-')
			}
			out = append(out, userCodeAlphabet[int(b)%len(userCodeAlphabet)])
			if len(out) == userCodeLength+1 {
				break
			}
		}
	}
	return string(out), nil
}

// normalizeUserCode reduces what a person typed to the letters of a code:
// case, spaces and hyphens are forgiven, anything else is kept so that it
// fails to match.
func normalizeUserCode(typed string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ' || r == '-':
			return -1
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		}
		return r
	}, typed)
}

// userCodeMatches compares a typed code with the one on the row.
func userCodeMatches(row model.CLILogin, typed string) bool {
	want := []byte(normalizeUserCode(row.UserCode))
	got := []byte(normalizeUserCode(typed))
	return len(want) == userCodeLength && subtle.ConstantTimeCompare(want, got) == 1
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

// ApproveCLILogin issues a session for the approving user and seals its
// token for the CLI to poll; the token never goes back to the browser. The
// typed user code must be the one the CLI printed, which is what ties the
// approval to the terminal that asked rather than to a link. The session's
// absolute lifetime is counted from the approver's own login, so approving
// cannot mint a session that outlives it. Only a user may approve, and only
// once.
//
// The session it creates is a CLI one: it takes its label from the login
// request the CLI started, and o — the browser doing the approving — as where
// it came from, which is what the session list shows beside that label. It
// also inherits how the approving session signed in, because the terminal is
// approved by a browser that already proved whatever this instance asks for,
// and nothing more is proved here.
func (s *Service) ApproveCLILogin(ctx context.Context, c Caller, id uuid.UUID, userCode string, o Origin) error {
	if c.User == nil {
		return ErrUnauthenticated
	}
	row, err := s.GetCLILogin(ctx, id)
	if err != nil {
		return err
	}
	if row.Status != model.CLILoginPending {
		return ErrCLILoginNotPending
	}
	if !userCodeMatches(row, userCode) {
		s.log.Info("cli login code mismatch", "id", id, "user", c.User.ID)
		return ErrCLILoginCodeMismatch
	}
	now := s.now()
	createdAt := c.Token.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	expires := now.Add(SessionTTL)
	if latest := createdAt.Add(SessionMaxTTL); expires.After(latest) {
		expires = latest
	}
	sess, err := s.issueFrom(ctx, newToken{
		Principal: c.Principal, Kind: model.TokenCLI, Label: row.Label, Origin: o,
		AuthMethods: c.Token.AuthMethods, MFAAt: c.Token.MFAAt,
	}, createdAt, expires)
	if err != nil {
		return err
	}
	sealed, keyVersion, err := s.ring.Seal(cliLoginAD(id), []byte(sess.Token))
	if err != nil {
		return fmt.Errorf("seal cli session: %w", err)
	}
	if _, err := s.st.ApproveCLILogin(ctx, id, sealed, keyVersion, sess.ID, c.User.ID); err != nil {
		// Someone else decided first; the session we made must not linger.
		_ = s.st.RevokeAccessToken(ctx, sess.ID, now)
		if errors.Is(err, store.ErrConflict) {
			return ErrCLILoginNotPending
		}
		return fmt.Errorf("approve cli login: %w", err)
	}
	s.log.Info("cli login approved", "id", id, "user", c.User.ID, "from", row.StartedFrom)
	return nil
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

	token, err := s.ring.Open(cliLoginAD(id), *row.KMSKeyVersion, row.SealedToken)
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

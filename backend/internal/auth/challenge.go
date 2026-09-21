package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// A challenge is the state between the first and the second step of a sign-in.
// It lives in auth_challenges, never in access_tokens, for the reason a
// single-use link lives in user_action_tokens: a half-finished login must not
// be resolvable as a session, however the bearer middleware is later written.
// Presenting one as a bearer token is therefore unauthorized, like any other
// string that is not a session.
const (
	// MFAChallengeTTL is how long the second step stays open.
	MFAChallengeTTL = 5 * time.Minute
	// MFAMaxAttempts is how many wrong codes a challenge survives. The fifth
	// burns it and the person starts again from the password.
	MFAMaxAttempts = 5
	// mfaChallengePrefix makes a challenge token recognisable in a log line
	// and lets a route refuse one meant for something else before any query.
	mfaChallengePrefix = "hkm_"
	// challengeTokenBytes is the entropy in a challenge token, a bearer
	// token's.
	challengeTokenBytes = 32
)

var (
	// ErrMFATokenInvalid answers a challenge token that will not resolve. Like
	// the single-use link errors it never says why — unknown, spent, expired,
	// or burnt by five wrong codes — so nothing is learned from which.
	ErrMFATokenInvalid = apierr.New("mfa_token_invalid", "this sign-in is no longer valid; start again from the password")
	// ErrMFACodeInvalid answers a wrong authenticator code. Its params carry
	// attemptsLeft, so a client can say how many tries remain.
	ErrMFACodeInvalid = apierr.New("mfa_code_invalid", "that code is not correct")
	// ErrRecoveryCodeInvalid answers a recovery code that is unknown or
	// already spent; it carries attemptsLeft for the same reason.
	ErrRecoveryCodeInvalid = apierr.New("recovery_code_invalid", "that recovery code is not correct")
	// ErrMFAMethodUnavailable answers a second step the person has not set up:
	// an authenticator code with no authenticator, a recovery code with none
	// left.
	ErrMFAMethodUnavailable = apierr.New("mfa_method_unavailable", "that second step is not available on this account")
)

// NewChallengeToken returns a fresh challenge token and the SHA-256 stored for
// it: the prefix, then 32 random bytes in unpadded base64url. Only the hash
// ever reaches the database.
func NewChallengeToken() (token string, hash []byte, err error) {
	raw := make([]byte, challengeTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	token = mfaChallengePrefix + base64.RawURLEncoding.EncodeToString(raw)
	return token, HashToken(token), nil
}

// issueChallenge stores a challenge for a person and a purpose, voiding
// whatever one they held for the same purpose. How long it lasts is
// MFAChallengeTTL, which is what the answer reports as expiresIn.
func (s *Service) issueChallenge(ctx context.Context, userID uuid.UUID, purpose model.ChallengePurpose) (string, error) {
	token, hash, err := NewChallengeToken()
	if err != nil {
		return "", fmt.Errorf("generate challenge token: %w", err)
	}
	if _, err := s.st.CreateAuthChallenge(ctx, store.NewAuthChallenge{
		UserID: &userID, Purpose: purpose, SecretHash: hash, ExpiresAt: s.now().Add(MFAChallengeTTL),
	}); err != nil {
		return "", fmt.Errorf("store challenge: %w", err)
	}
	return token, nil
}

// liveChallenge resolves a presented token without spending it, and loads the
// person it belongs to. Every reason it will not resolve answers
// ErrMFATokenInvalid, and so does a person who can no longer sign in.
func (s *Service) liveChallenge(ctx context.Context, token string, purpose model.ChallengePurpose) (model.AuthChallenge, model.User, error) {
	if !strings.HasPrefix(token, mfaChallengePrefix) {
		return model.AuthChallenge{}, model.User{}, ErrMFATokenInvalid
	}
	ch, err := s.st.GetLiveAuthChallenge(ctx, HashToken(token), purpose, MFAMaxAttempts, s.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.AuthChallenge{}, model.User{}, ErrMFATokenInvalid
	case err != nil:
		return model.AuthChallenge{}, model.User{}, fmt.Errorf("get challenge: %w", err)
	case ch.UserID == nil:
		return model.AuthChallenge{}, model.User{}, ErrMFATokenInvalid
	}
	user, err := s.st.GetUser(ctx, *ch.UserID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.AuthChallenge{}, model.User{}, ErrMFATokenInvalid
	case err != nil:
		return model.AuthChallenge{}, model.User{}, fmt.Errorf("get user: %w", err)
	case !user.CanSignIn():
		// Disabled or anonymised between the two steps. The second step says
		// as little about that as the first would have.
		return model.AuthChallenge{}, model.User{}, ErrMFATokenInvalid
	}
	return ch, user, nil
}

// failChallenge counts one wrong code and returns the error to answer with,
// naming how many attempts are left. The fifth failure leaves none, which
// burns the challenge: the next request, right code or not, is
// ErrMFATokenInvalid.
func (s *Service) failChallenge(ctx context.Context, ch model.AuthChallenge, invalid *apierr.Error) error {
	left, err := s.st.FailAuthChallenge(ctx, ch.ID, MFAMaxAttempts)
	if err != nil {
		return fmt.Errorf("count challenge attempt: %w", err)
	}
	return invalid.With(map[string]any{"attemptsLeft": left})
}

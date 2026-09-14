package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
)

func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	st := store.New(testdb.Open(t))
	return newService(st, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), testArgon2Params), st
}

func TestSetupOnce(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	required, err := svc.SetupRequired(ctx)
	if err != nil || !required {
		t.Fatalf("SetupRequired = %v, %v", required, err)
	}
	user, sess, err := svc.Setup(ctx, " Admin@Example.com ", "password1", " Ada ", " Lovelace ")
	if err != nil {
		t.Fatal(err)
	}
	if user.Email != "admin@example.com" || user.FirstName != "Ada" || user.LastName != "Lovelace" || user.DisplayName != "" || user.Name() != "Ada Lovelace" {
		t.Fatalf("user %+v", user)
	}
	if sess.Token == "" || sess.Principal != (model.Principal{Type: model.PrincipalUser, ID: user.ID}) {
		t.Fatalf("session %+v", sess)
	}
	if ttl := time.Until(sess.ExpiresAt); ttl < SessionTTL-time.Minute || ttl > SessionTTL {
		t.Fatalf("session ttl %s", ttl)
	}
	if _, _, err := svc.Setup(ctx, "second@example.com", "password1", "Ada", "Lovelace"); !errors.Is(err, ErrSetupComplete) {
		t.Fatalf("second setup: %v", err)
	}
	if required, _ := svc.SetupRequired(ctx); required {
		t.Fatal("setup still required")
	}
	if _, err := svc.Authenticate(ctx, sess.Token); err != nil {
		t.Fatalf("setup token does not authenticate: %v", err)
	}
}

func TestSetupValidates(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "bad", "password1", "Ada", "Lovelace"); !errors.Is(err, ErrInvalidEmail) {
		t.Errorf("email: %v", err)
	}
	if _, _, err := svc.Setup(ctx, "a@b", "short", "Ada", "Lovelace"); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("password: %v", err)
	}
	if required, _ := svc.SetupRequired(ctx); !required {
		t.Fatal("a rejected setup created a user")
	}
}

func TestLogin(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace"); err != nil {
		t.Fatal(err)
	}

	user, sess, err := svc.Login(ctx, "ADMIN@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.Authenticate(ctx, sess.Token)
	if err != nil {
		t.Fatal(err)
	}
	if c.User == nil || c.User.ID != user.ID || !c.IsUser() || c.Name() != "Ada Lovelace" {
		t.Fatalf("caller %+v", c)
	}

	for _, tc := range []struct{ email, password string }{
		{"admin@example.com", "password2"},
		{"nobody@example.com", "password1"},
		{"not-an-email", "password1"},
	} {
		if _, _, err := svc.Login(ctx, tc.email, tc.password); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("login %q/%q: %v", tc.email, tc.password, err)
		}
	}
}

// An unknown email must cost as much as a wrong password, or the difference
// reveals which emails exist. Both paths run Argon2id once.
func TestLoginUnknownEmailTakesAsLongAsWrongPassword(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace"); err != nil {
		t.Fatal(err)
	}
	// Bypass the rate limit: this test is about the hashing cost.
	svc.limiter = newFailureLimiter(1000, time.Minute)

	timeLogin := func(email string) time.Duration {
		samples := make([]time.Duration, 9)
		for i := range samples {
			start := time.Now()
			_, _, _ = svc.Login(ctx, email, "wrong-password")
			samples[i] = time.Since(start)
		}
		slices.Sort(samples)
		return samples[len(samples)/2]
	}
	wrong := timeLogin("admin@example.com")
	unknown := timeLogin("nobody@example.com")
	if unknown < wrong/4 {
		t.Fatalf("unknown email %s is much faster than wrong password %s", unknown, wrong)
	}
}

func TestLoginRateLimit(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	svc.now = func() time.Time { return now }

	for range loginFailureLimit {
		if _, _, err := svc.Login(ctx, "admin@example.com", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}
	var limited *RateLimitedError
	_, _, err := svc.Login(ctx, "admin@example.com", "password1")
	if !errors.As(err, &limited) || limited.RetryAfter <= 0 || limited.RetryAfter > loginFailureWindow {
		t.Fatalf("sixth attempt: %v", err)
	}
	// Other emails are unaffected; the block lifts after the window.
	if _, _, err := svc.Login(ctx, "other@example.com", "x"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("other email: %v", err)
	}
	now = now.Add(loginFailureWindow + time.Second)
	if _, _, err := svc.Login(ctx, "admin@example.com", "password1"); err != nil {
		t.Fatalf("after window: %v", err)
	}
	// A success clears the counter.
	if blocked, _ := svc.limiter.blocked("admin@example.com", now); blocked {
		t.Fatal("still counted after success")
	}
}

// A wrong current password counts against the same limit as a failed login,
// so a stolen session gets five guesses a minute, not unlimited ones.
func TestChangePasswordRateLimit(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	svc.now = func() time.Time { return now }
	_, sess, err := svc.Login(ctx, "admin@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.Authenticate(ctx, sess.Token)
	if err != nil {
		t.Fatal(err)
	}

	for range loginFailureLimit {
		if err := svc.ChangePassword(ctx, c, "wrong", "password2"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}
	var limited *RateLimitedError
	err = svc.ChangePassword(ctx, c, "password1", "password2")
	if !errors.As(err, &limited) || limited.RetryAfter <= 0 || limited.RetryAfter > loginFailureWindow {
		t.Fatalf("sixth attempt: %v", err)
	}
	// The budget is shared with login, in both directions.
	if _, _, err := svc.Login(ctx, "admin@example.com", "password1"); !errors.As(err, &limited) {
		t.Fatalf("login after password-change failures: %v", err)
	}
	if _, err := svc.Authenticate(ctx, sess.Token); err != nil {
		t.Fatalf("session revoked by a blocked attempt: %v", err)
	}
	now = now.Add(loginFailureWindow + time.Second)
	if err := svc.ChangePassword(ctx, c, "password1", "password2"); err != nil {
		t.Fatalf("after window: %v", err)
	}
	if blocked, _ := svc.limiter.blocked("admin@example.com", now); blocked {
		t.Fatal("still counted after success")
	}
}

func TestAuthenticateRejectsBadTokens(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	user, sess, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace")
	if err != nil {
		t.Fatal(err)
	}
	principal := model.Principal{Type: model.PrincipalUser, ID: user.ID}

	if _, err := svc.Authenticate(ctx, ""); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("empty: %v", err)
	}
	if _, err := svc.Authenticate(ctx, "not-a-token"); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("unknown: %v", err)
	}

	expiredTok, expiredHash, _ := NewToken()
	if _, err := st.InsertAccessToken(ctx, expiredHash, principal, time.Now(), time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, expiredTok); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("expired: %v", err)
	}

	orphanTok, orphanHash, _ := NewToken()
	if _, err := st.InsertAccessToken(ctx, orphanHash, model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()}, time.Now(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, orphanTok); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("orphan: %v", err)
	}

	c, err := svc.Authenticate(ctx, sess.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Logout(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, sess.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("revoked: %v", err)
	}
}

func TestAuthenticateExtendsSessions(t *testing.T) {
	svc, st := newTestService(t)
	ctx := context.Background()
	user, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace")
	if err != nil {
		t.Fatal(err)
	}
	principal := model.Principal{Type: model.PrincipalUser, ID: user.ID}
	base := time.Now().Truncate(time.Millisecond)
	svc.now = func() time.Time { return base }

	tok, hash, _ := NewToken()
	row, err := st.InsertAccessToken(ctx, hash, principal, base, base.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	c, err := svc.Authenticate(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Token.ExpiresAt.Equal(base.Add(SessionTTL)) || c.Token.LastUsedAt == nil {
		t.Fatalf("not extended: %+v", c.Token)
	}
	stored, _ := st.GetAccessTokenByHash(ctx, hash)
	if !stored.ExpiresAt.Equal(base.Add(SessionTTL)) {
		t.Fatalf("stored expiry %s", stored.ExpiresAt)
	}

	// Within touchInterval nothing is written again.
	svc.now = func() time.Time { return base.Add(10 * time.Second) }
	if _, err := svc.Authenticate(ctx, tok); err != nil {
		t.Fatal(err)
	}
	again, _ := st.GetAccessTokenByHash(ctx, hash)
	if !again.LastUsedAt.Equal(*stored.LastUsedAt) {
		t.Fatal("touched inside the interval")
	}

	// Extension never passes SessionMaxTTL after creation.
	late := row.CreatedAt.Add(SessionMaxTTL - time.Hour)
	svc.now = func() time.Time { return late }
	if err := st.TouchAccessToken(ctx, row.ID, late.Add(-2*time.Minute), late.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	c, err = svc.Authenticate(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Token.ExpiresAt.Equal(row.CreatedAt.Add(SessionMaxTTL)) {
		t.Fatalf("capped expiry %s, want %s", c.Token.ExpiresAt, row.CreatedAt.Add(SessionMaxTTL))
	}
}

func TestChangePassword(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace"); err != nil {
		t.Fatal(err)
	}
	_, keep, err := svc.Login(ctx, "admin@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	_, other, err := svc.Login(ctx, "admin@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.Authenticate(ctx, keep.Token)
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.ChangePassword(ctx, c, "wrong", "password2"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("wrong current: %v", err)
	}
	if err := svc.ChangePassword(ctx, c, "password1", "short"); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("weak new: %v", err)
	}
	if err := svc.ChangePassword(ctx, c, "password1", "password2"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, keep.Token); err != nil {
		t.Errorf("calling session revoked: %v", err)
	}
	if _, err := svc.Authenticate(ctx, other.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("other session survived: %v", err)
	}
	if _, _, err := svc.Login(ctx, "admin@example.com", "password1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("old password still works: %v", err)
	}
	if _, _, err := svc.Login(ctx, "admin@example.com", "password2"); err != nil {
		t.Errorf("new password: %v", err)
	}
}

package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/kms"
	"github.com/hearthkey/hearthkey/backend/internal/mail"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

// testAddr is the client address tests log in from unless they say otherwise.
const testAddr = "203.0.113.1"

// testOrigin is that address with the user agent a test client presents.
var testOrigin = Origin{Addr: testAddr, UserAgent: "hk-test/1.0"}

// newTestService builds a service over a fresh database whose credential
// backoff records its delays instead of sleeping; see delays. It has no key
// ring and no recording sink, which is what most tests need.
func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	st := store.New(testdb.Open(t))
	return newTestServiceOver(t, st, nil, nil, nil), st
}

// testRelyingParty is what passkeys are bound to in tests: an HTTPS origin,
// which is the only kind a browser would run the ceremony at. A test about a
// server that cannot host passkeys turns them off with passkeysOff.
var testRelyingParty = NewRelyingParty(testPublicURL, "")

// testPublicURL is the public URL the test relying party is derived from.
const testPublicURL = "https://hearthkey.example"

// passkeysOff is the service as a deployment with no public HTTPS origin has
// it: no relying party, so every passkey route answers passkeys_unavailable.
func passkeysOff(svc *Service) { svc.rp, svc.wa = RelyingParty{}, nil }

// newTestServiceOver is newTestService over an existing store, with the
// seams a test may want to look at: a key ring for the things that are
// sealed, and the sink and mailer the service reports its own changes
// through. A nil field takes the package default.
func newTestServiceOver(t *testing.T, st *store.Store, ring *kms.Ring, sink audit.Sink, mailer *mail.Mailer) *Service {
	t.Helper()
	svc := newService(st, ring, sink, mailer, slog.New(slog.NewTextHandler(io.Discard, nil)), testArgon2Params, nil, testRelyingParty, "")
	svc.credLimiter.sleep = func(_ context.Context, d time.Duration) error {
		recordedDelays.Lock()
		defer recordedDelays.Unlock()
		recordedDelays.m[svc] = append(recordedDelays.m[svc], d)
		return nil
	}
	return svc
}

var recordedDelays = struct {
	sync.Mutex
	m map[*Service][]time.Duration
}{m: map[*Service][]time.Duration{}}

// delays returns the backoff delays svc has recorded so far, oldest first.
func delays(svc *Service) []time.Duration {
	recordedDelays.Lock()
	defer recordedDelays.Unlock()
	return slices.Clone(recordedDelays.m[svc])
}

func TestSetupOnce(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()

	required, err := svc.SetupRequired(ctx)
	if err != nil || !required {
		t.Fatalf("SetupRequired = %v, %v", required, err)
	}
	user, sess, err := svc.Setup(ctx, " Admin@Example.com ", "password1", " Ada ", " Lovelace ", "", testOrigin)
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
	if _, _, err := svc.Setup(ctx, "second@example.com", "password1", "Ada", "Lovelace", "", testOrigin); !errors.Is(err, ErrSetupComplete) {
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
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "bad", "password1", "Ada", "Lovelace", "", testOrigin); !errors.Is(err, ErrInvalidEmail) {
		t.Errorf("email: %v", err)
	}
	if _, _, err := svc.Setup(ctx, "a@b", "short", "Ada", "Lovelace", "", testOrigin); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("password: %v", err)
	}
	if required, _ := svc.SetupRequired(ctx); !required {
		t.Fatal("a rejected setup created a user")
	}
}

// A server that asks for a setup token must not create the first user for
// anybody who has not got it, and must not be picky about the one it has.
func TestSetupTokenGuardsTheFirstAccount(t *testing.T) {
	t.Parallel()
	const known = "hks_the-token"
	svc, _ := newTestService(t)
	svc.setupToken = known
	ctx := context.Background()

	if !svc.SetupTokenRequired() {
		t.Fatal("SetupTokenRequired = false")
	}
	for _, offered := range []string{"", "hks_wrong", known + "x", strings.ToUpper(known)} {
		_, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", offered, testOrigin)
		if !errors.Is(err, ErrSetupTokenInvalid) {
			t.Fatalf("setup with %q: %v", offered, err)
		}
	}
	if required, _ := svc.SetupRequired(ctx); !required {
		t.Fatal("a refused setup created a user")
	}
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", known, testOrigin); err != nil {
		t.Fatalf("setup with the right token: %v", err)
	}
	// Setup is closed by the user that now exists, not by the token.
	if _, _, err := svc.Setup(ctx, "second@example.com", "password1", "Ada", "Lovelace", known, testOrigin); !errors.Is(err, ErrSetupComplete) {
		t.Fatalf("second setup: %v", err)
	}
}

// Guessing the token is limited the way guessing a password is: the address
// budget cuts a guesser off rather than letting them try the space.
func TestSetupTokenGuessingIsLimited(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	svc.setupToken = "hks_the-token"
	ctx := context.Background()

	var limited *RateLimitedError
	for i := 0; i < addressFailureLimit+1; i++ {
		_, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "hks_wrong", testOrigin)
		if errors.As(err, &limited) {
			return
		}
		if !errors.Is(err, ErrSetupTokenInvalid) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	t.Fatalf("%d wrong tokens from one address were never limited", addressFailureLimit+1)
}

// The default is an open setup, and a client that sends a token to a server
// that asks for none is not refused for it.
func TestSetupWithoutATokenIgnoresOne(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()
	if svc.SetupTokenRequired() {
		t.Fatal("SetupTokenRequired = true with no token configured")
	}
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "hks_unasked-for", testOrigin); err != nil {
		t.Fatal(err)
	}
}

func TestLogin(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin); err != nil {
		t.Fatal(err)
	}

	res, err := svc.Login(ctx, "ADMIN@example.com", "password1", Origin{Addr: testAddr})
	if err != nil {
		t.Fatal(err)
	}
	user, sess := res.User, res.Session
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
		if _, err := svc.Login(ctx, tc.email, tc.password, Origin{Addr: testAddr}); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("login %q/%q: %v", tc.email, tc.password, err)
		}
	}
}

// An unknown email must cost as much as a wrong password, or the difference
// reveals which emails exist. Both paths run Argon2id once.
func TestLoginUnknownEmailTakesAsLongAsWrongPassword(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin); err != nil {
		t.Fatal(err)
	}
	// Stay under the free failures: this test is about the hashing cost.
	svc.credLimiter.free = 1000

	timeLogin := func(email string) time.Duration {
		samples := make([]time.Duration, 9)
		for i := range samples {
			start := time.Now()
			_, _ = svc.Login(ctx, email, "wrong-password", Origin{Addr: testAddr})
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

// Past five failures a credential is slowed down, never locked: the wrong
// password answers 429 with the next delay, the right one gets in.
func TestLoginBackoff(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	svc.now = func() time.Time { return now }

	for range loginFailureLimit {
		if _, err := svc.Login(ctx, "admin@example.com", "wrong", Origin{Addr: testAddr}); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}
	if d := delays(svc); len(d) != 0 {
		t.Fatalf("free failures were delayed: %v", d)
	}
	var limited *RateLimitedError
	_, err := svc.Login(ctx, "admin@example.com", "wrong", Origin{Addr: testAddr})
	if !errors.As(err, &limited) || limited.RetryAfter != 2*backoffBase {
		t.Fatalf("sixth wrong attempt: %v", err)
	}
	if d := delays(svc); len(d) != 1 || d[0] != backoffBase {
		t.Fatalf("sixth attempt delays %v, want [%s]", d, backoffBase)
	}
	// Other emails and addresses are unaffected.
	if _, err := svc.Login(ctx, "other@example.com", "x", Origin{Addr: "198.51.100.9"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("other email: %v", err)
	}
	// The right password is delayed once and then succeeds, and the counter clears.
	if _, err := svc.Login(ctx, "admin@example.com", "password1", Origin{Addr: testAddr}); err != nil {
		t.Fatalf("correct password under backoff: %v", err)
	}
	if d := delays(svc); len(d) != 2 || d[1] != 2*backoffBase {
		t.Fatalf("delays %v, want a %s wait before the success", d, 2*backoffBase)
	}
	if _, err := svc.Login(ctx, "admin@example.com", "wrong", Origin{Addr: testAddr}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("after success: %v", err)
	}
	if d := delays(svc); len(d) != 2 {
		t.Fatalf("still delayed after success: %v", d)
	}
}

// The delay keeps doubling to the cap while failures stay in the window,
// and unknown emails count exactly like real ones.
func TestLoginBackoffSchedule(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()
	now := time.Now()
	svc.now = func() time.Time { return now }
	for range loginFailureLimit + 8 {
		_, _ = svc.Login(ctx, "nobody@example.com", "wrong", Origin{Addr: testAddr})
	}
	want := []time.Duration{1, 2, 4, 8, 16, 30, 30, 30}
	for i := range want {
		want[i] *= time.Second
	}
	if got := delays(svc); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("delays %v, want %v", got, want)
	}
	// Failures age out of the window and the delay drops with them.
	now = now.Add(loginFailureWindow + time.Second)
	if _, err := svc.Login(ctx, "nobody@example.com", "wrong", Origin{Addr: testAddr}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("after window: %v", err)
	}
	if got := delays(svc); len(got) != len(want) {
		t.Fatalf("delayed after the window: %v", got)
	}
}

// An address that keeps failing, on any credential, is refused before the
// password is looked at; other addresses and the credentials it tried are
// unaffected.
func TestLoginAddressBudget(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	svc.now = func() time.Time { return now }
	for i := range addressFailureLimit {
		if _, err := svc.Login(ctx, fmt.Sprintf("user%d@example.com", i), "wrong", Origin{Addr: testAddr}); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}
	var limited *RateLimitedError
	_, err := svc.Login(ctx, "admin@example.com", "password1", Origin{Addr: testAddr})
	if !errors.As(err, &limited) || limited.RetryAfter <= 0 || limited.RetryAfter > addressFailureWindow {
		t.Fatalf("blocked address: %v", err)
	}
	if _, ok := svc.credLimiter.keys["admin@example.com"]; ok {
		t.Fatal("a refused attempt reached the credential limiter")
	}
	if _, err := svc.Login(ctx, "admin@example.com", "password1", Origin{Addr: "198.51.100.9"}); err != nil {
		t.Fatalf("other address: %v", err)
	}
	now = now.Add(addressFailureWindow + time.Second)
	if _, err := svc.Login(ctx, "admin@example.com", "password1", Origin{Addr: testAddr}); err != nil {
		t.Fatalf("after window: %v", err)
	}
}

// Argon2 work is bounded process-wide; a request that cannot get a slot in
// time is told to retry rather than queued indefinitely.
func TestHashSlotsBounded(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin); err != nil {
		t.Fatal(err)
	}
	svc.hashSlots = make(chan struct{}, 1)
	svc.hashSlots <- struct{}{} // every slot busy
	ctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := svc.Login(ctx, "admin@example.com", "password1", Origin{Addr: testAddr}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("with every slot busy: %v", err)
	}
	<-svc.hashSlots
	if _, err := svc.Login(context.Background(), "admin@example.com", "password1", Origin{Addr: testAddr}); err != nil {
		t.Fatalf("with a slot free: %v", err)
	}
}

// A wrong current password counts against the same limits as a failed
// login, so a stolen session guesses no faster than an anonymous one, and
// the right current password always goes through.
func TestChangePasswordBackoff(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	svc.now = func() time.Time { return now }
	res, err := svc.Login(ctx, "admin@example.com", "password1", Origin{Addr: testAddr})
	if err != nil {
		t.Fatal(err)
	}
	sess := res.Session
	c, err := svc.Authenticate(ctx, sess.Token)
	if err != nil {
		t.Fatal(err)
	}

	for range loginFailureLimit {
		if err := svc.ChangePassword(ctx, c, "wrong", "password2", testAddr); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}
	var limited *RateLimitedError
	if err := svc.ChangePassword(ctx, c, "wrong", "password2", testAddr); !errors.As(err, &limited) {
		t.Fatalf("sixth wrong attempt: %v", err)
	}
	// The budget is the login budget.
	if _, err := svc.Login(ctx, "admin@example.com", "wrong", Origin{Addr: testAddr}); !errors.As(err, &limited) {
		t.Fatalf("login after password-change failures: %v", err)
	}
	if _, err := svc.Authenticate(ctx, sess.Token); err != nil {
		t.Fatalf("session revoked by a failed attempt: %v", err)
	}
	if err := svc.ChangePassword(ctx, c, "password1", "password2", testAddr); err != nil {
		t.Fatalf("right current password under backoff: %v", err)
	}
	if d := delays(svc); len(d) != 3 || d[2] != 4*backoffBase {
		t.Fatalf("delays %v", d)
	}
	if _, err := svc.Login(ctx, "admin@example.com", "password2", Origin{Addr: testAddr}); err != nil {
		t.Fatalf("new password: %v", err)
	}
}

func TestAuthenticateRejectsBadTokens(t *testing.T) {
	t.Parallel()
	svc, st := newTestService(t)
	ctx := context.Background()
	user, sess, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin)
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
	if _, err := st.InsertAccessToken(ctx, store.NewAccessToken{TokenHash: expiredHash, Principal: principal,
		Kind: model.TokenBrowser, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(-time.Second)}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, expiredTok); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("expired: %v", err)
	}

	orphanTok, orphanHash, _ := NewToken()
	if _, err := st.InsertAccessToken(ctx, store.NewAccessToken{TokenHash: orphanHash,
		Principal: model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()}, Kind: model.TokenIdentity,
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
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
	t.Parallel()
	svc, st := newTestService(t)
	ctx := context.Background()
	user, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	principal := model.Principal{Type: model.PrincipalUser, ID: user.ID}
	base := time.Now().Truncate(time.Millisecond)
	svc.now = func() time.Time { return base }

	tok, hash, _ := NewToken()
	row, err := st.InsertAccessToken(ctx, store.NewAccessToken{TokenHash: hash, Principal: principal,
		Kind: model.TokenBrowser, CreatedAt: base, ExpiresAt: base.Add(time.Minute)})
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
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, _, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin); err != nil {
		t.Fatal(err)
	}
	first, err := svc.Login(ctx, "admin@example.com", "password1", Origin{Addr: testAddr})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Login(ctx, "admin@example.com", "password1", Origin{Addr: testAddr})
	if err != nil {
		t.Fatal(err)
	}
	keep, other := first.Session, second.Session
	c, err := svc.Authenticate(ctx, keep.Token)
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.ChangePassword(ctx, c, "wrong", "password2", testAddr); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("wrong current: %v", err)
	}
	if err := svc.ChangePassword(ctx, c, "password1", "short", testAddr); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("weak new: %v", err)
	}
	if err := svc.ChangePassword(ctx, c, "password1", "password2", testAddr); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, keep.Token); err != nil {
		t.Errorf("calling session revoked: %v", err)
	}
	if _, err := svc.Authenticate(ctx, other.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("other session survived: %v", err)
	}
	if _, err := svc.Login(ctx, "admin@example.com", "password1", Origin{Addr: testAddr}); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("old password still works: %v", err)
	}
	if _, err := svc.Login(ctx, "admin@example.com", "password2", Origin{Addr: testAddr}); err != nil {
		t.Errorf("new password: %v", err)
	}
}

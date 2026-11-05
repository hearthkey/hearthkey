package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/crypto"
	"github.com/hearthkey/hearthkey/backend/internal/kms"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

func newCLITestService(t *testing.T) (*Service, *store.Store, Caller) {
	t.Helper()
	ctx := context.Background()
	st := store.New(testdb.Open(t))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	root, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	ring, err := kms.Load(ctx, st, root, log)
	if err != nil {
		t.Fatal(err)
	}
	svc := newService(st, ring, nil, nil, log, testArgon2Params, nil, testRelyingParty, "")
	user, sess, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.Authenticate(ctx, sess.Token)
	if err != nil {
		t.Fatal(err)
	}
	_ = user
	return svc, st, c
}

func TestCLILoginApproveAndPoll(t *testing.T) {
	t.Parallel()
	svc, st, admin := newCLITestService(t)
	ctx := context.Background()

	start, err := svc.StartCLILogin(ctx, "alice@laptop", "192.0.2.10")
	if err != nil {
		t.Fatal(err)
	}
	if start.Secret == "" || start.PollInterval != CLILoginPollInterval || time.Until(start.ExpiresAt) > CLILoginTTL {
		t.Fatalf("start %+v", start)
	}
	if len(start.UserCode) != userCodeLength+1 || start.UserCode[4] != '-' || strings.Trim(start.UserCode, userCodeAlphabet+"-") != "" {
		t.Fatalf("user code %q", start.UserCode)
	}

	row, err := svc.GetCLILogin(ctx, start.ID)
	if err != nil || row.Status != model.CLILoginPending || row.Label != "alice@laptop" || row.StartedFrom != "192.0.2.10" || row.UserCode != start.UserCode {
		t.Fatalf("get: %+v %v", row, err)
	}

	poll, err := svc.PollCLILogin(ctx, start.ID, start.Secret)
	if err != nil || poll.Status != "pending" || poll.Session.Token != "" {
		t.Fatalf("poll pending: %+v %v", poll, err)
	}
	if _, err := svc.PollCLILogin(ctx, start.ID, "wrong-secret"); !errors.Is(err, ErrCLILoginNotFound) {
		t.Fatalf("wrong secret: %v", err)
	}
	if _, err := svc.PollCLILogin(ctx, uuid.New(), start.Secret); !errors.Is(err, ErrCLILoginNotFound) {
		t.Fatalf("unknown id: %v", err)
	}

	// A link alone approves nothing: the code the CLI printed is required.
	for _, wrong := range []string{"", "BBBB-BBBB", start.UserCode[:8], start.UserCode + "B"} {
		if err := svc.ApproveCLILogin(ctx, admin, start.ID, wrong, testOrigin); !errors.Is(err, ErrCLILoginCodeMismatch) {
			t.Fatalf("approve with code %q: %v", wrong, err)
		}
	}
	poll, err = svc.PollCLILogin(ctx, start.ID, start.Secret)
	if err != nil || poll.Status != "pending" {
		t.Fatalf("still pending after wrong codes: %+v %v", poll, err)
	}
	// Case, spaces and the hyphen are forgiven.
	typed := " " + strings.ToLower(strings.ReplaceAll(start.UserCode, "-", " ")) + " "
	if err := svc.ApproveCLILogin(ctx, admin, start.ID, typed, testOrigin); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if err := svc.ApproveCLILogin(ctx, admin, start.ID, start.UserCode, testOrigin); !errors.Is(err, ErrCLILoginNotPending) {
		t.Fatalf("second approve: %v", err)
	}
	if err := svc.DenyCLILogin(ctx, admin, start.ID); !errors.Is(err, ErrCLILoginNotPending) {
		t.Fatalf("deny after approve: %v", err)
	}

	poll, err = svc.PollCLILogin(ctx, start.ID, start.Secret)
	if err != nil || poll.Status != "approved" || poll.Session.Token == "" || poll.User.Email != "admin@example.com" {
		t.Fatalf("poll approved: %+v %v", poll, err)
	}
	// The session is real, separate from the approver's, and its absolute
	// lifetime is counted from the approver's login.
	c, err := svc.Authenticate(ctx, poll.Session.Token)
	if err != nil || c.User == nil || c.User.Email != "admin@example.com" || c.Token.ID == admin.Token.ID {
		t.Fatalf("cli session: %+v %v", c, err)
	}
	if !c.Token.CreatedAt.Equal(admin.Token.CreatedAt) {
		t.Fatalf("cli session created %v, approver's login %v", c.Token.CreatedAt, admin.Token.CreatedAt)
	}
	// Claimed once: the row is gone.
	if _, err := svc.PollCLILogin(ctx, start.ID, start.Secret); !errors.Is(err, ErrCLILoginNotFound) {
		t.Fatalf("second claim: %v", err)
	}
	if _, err := st.GetCLILogin(ctx, start.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("row remains: %v", err)
	}
}

func TestCLILoginDeny(t *testing.T) {
	t.Parallel()
	svc, _, admin := newCLITestService(t)
	ctx := context.Background()
	start, err := svc.StartCLILogin(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DenyCLILogin(ctx, admin, start.ID); err != nil {
		t.Fatal(err)
	}
	poll, err := svc.PollCLILogin(ctx, start.ID, start.Secret)
	if err != nil || poll.Status != "denied" {
		t.Fatalf("poll denied: %+v %v", poll, err)
	}
	if _, err := svc.PollCLILogin(ctx, start.ID, start.Secret); !errors.Is(err, ErrCLILoginNotFound) {
		t.Fatalf("after denied: %v", err)
	}
	identity := Caller{Principal: model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()}}
	start, _ = svc.StartCLILogin(ctx, "", "")
	if err := svc.ApproveCLILogin(ctx, identity, start.ID, start.UserCode, testOrigin); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("identity approve: %v", err)
	}
}

// Approving from an old session cannot mint one that outlives it: the
// 30-day cap is counted from the approver's login, not from the approval.
func TestCLILoginSessionInheritsLifetime(t *testing.T) {
	t.Parallel()
	svc, _, admin := newCLITestService(t)
	ctx := context.Background()
	base := time.Now().Truncate(time.Millisecond)
	svc.now = func() time.Time { return base }

	old := admin
	old.Token.CreatedAt = base.Add(-SessionMaxTTL + 4*time.Hour)
	start, err := svc.StartCLILogin(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ApproveCLILogin(ctx, old, start.ID, start.UserCode, testOrigin); err != nil {
		t.Fatal(err)
	}
	poll, err := svc.PollCLILogin(ctx, start.ID, start.Secret)
	if err != nil || poll.Status != "approved" {
		t.Fatalf("poll: %+v %v", poll, err)
	}
	tok := poll.Session.AccessToken
	if !tok.CreatedAt.Equal(old.Token.CreatedAt) {
		t.Fatalf("created %v, want %v", tok.CreatedAt, old.Token.CreatedAt)
	}
	if want := base.Add(4 * time.Hour); !tok.ExpiresAt.Equal(want) {
		t.Fatalf("expires %v, want %v (capped), not %v", tok.ExpiresAt, want, base.Add(SessionTTL))
	}
}

func TestCLILoginExpiry(t *testing.T) {
	t.Parallel()
	svc, st, admin := newCLITestService(t)
	ctx := context.Background()
	base := time.Now()
	svc.now = func() time.Time { return base }

	unclaimed, err := svc.StartCLILogin(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ApproveCLILogin(ctx, admin, unclaimed.ID, unclaimed.UserCode, testOrigin); err != nil {
		t.Fatal(err)
	}
	if live, err := st.CountLiveTokens(ctx, base); err != nil || live[model.PrincipalUser] != 2 {
		t.Fatalf("live user tokens before sweep: %v %v", live, err)
	}
	pending, err := svc.StartCLILogin(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}

	svc.now = func() time.Time { return base.Add(CLILoginTTL + time.Second) }
	if _, err := svc.GetCLILogin(ctx, pending.ID); !errors.Is(err, ErrCLILoginExpired) {
		t.Fatalf("expired get: %v", err)
	}
	if err := svc.ApproveCLILogin(ctx, admin, pending.ID, pending.UserCode, testOrigin); !errors.Is(err, ErrCLILoginExpired) {
		t.Fatalf("expired approve: %v", err)
	}
	poll, err := svc.PollCLILogin(ctx, pending.ID, pending.Secret)
	if err != nil || poll.Status != "expired" {
		t.Fatalf("expired poll: %+v %v", poll, err)
	}

	// A new start sweeps the expired approved row and revokes its session.
	if _, err := svc.StartCLILogin(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetCLILogin(ctx, unclaimed.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expired row survived sweep: %v", err)
	}
	if live, err := st.CountLiveTokens(ctx, svc.now()); err != nil || live[model.PrincipalUser] != 1 {
		t.Fatalf("unclaimed session still live after sweep: %v %v", live, err)
	}
}

func TestCLILoginLimits(t *testing.T) {
	t.Parallel()
	svc, _, _ := newCLITestService(t)
	ctx := context.Background()
	start, err := svc.StartCLILogin(ctx, strings.Repeat("x", 500), strings.Repeat("y", 500))
	if err != nil {
		t.Fatal(err)
	}
	if row, _ := svc.GetCLILogin(ctx, start.ID); len(row.Label) != maxCLILoginLabel || len(row.StartedFrom) != maxCLILoginAddr {
		t.Fatalf("label length %d, address length %d", len(row.Label), len(row.StartedFrom))
	}
	for range maxPendingCLILogins - 1 {
		if _, err := svc.StartCLILogin(ctx, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.StartCLILogin(ctx, "", ""); !errors.Is(err, ErrTooManyCLILogins) {
		t.Fatalf("over the cap: %v", err)
	}
}

func TestCLILoginNeedsRing(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	if _, err := svc.StartCLILogin(context.Background(), "", ""); !errors.Is(err, ErrCLILoginUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestUserCodes(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		code, err := newUserCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != userCodeLength+1 || code[4] != '-' || strings.Trim(code, userCodeAlphabet+"-") != "" {
			t.Fatalf("code %q", code)
		}
		seen[code] = true
	}
	if len(seen) < 199 {
		t.Fatalf("only %d distinct codes in 200", len(seen))
	}
	row := model.CLILogin{UserCode: "BCDF-GHJK"}
	for typed, ok := range map[string]bool{
		"BCDF-GHJK": true, "bcdfghjk": true, " bcdf ghjk ": true, "BCDF-GHJX": false, "BCDF-GHJ": false, "": false, "BCDF-GHJK-B": false,
	} {
		if got := userCodeMatches(row, typed); got != ok {
			t.Errorf("%q matches = %v, want %v", typed, got, ok)
		}
	}
	if userCodeMatches(model.CLILogin{}, "") {
		t.Error("a row without a code must never match")
	}
}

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

	"github.com/hearthkey/hearthkey-backend/internal/crypto"
	"github.com/hearthkey/hearthkey-backend/internal/kms"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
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
	svc := newService(st, ring, log, testArgon2Params)
	user, sess, err := svc.Setup(ctx, "admin@example.com", "password1", "Admin")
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
	svc, st, admin := newCLITestService(t)
	ctx := context.Background()

	start, err := svc.StartCLILogin(ctx, "alice@laptop")
	if err != nil {
		t.Fatal(err)
	}
	if start.Secret == "" || start.PollInterval != CLILoginPollInterval || time.Until(start.ExpiresAt) > CLILoginTTL {
		t.Fatalf("start %+v", start)
	}

	row, err := svc.GetCLILogin(ctx, start.ID)
	if err != nil || row.Status != model.CLILoginPending || row.Label != "alice@laptop" {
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

	sess, err := svc.ApproveCLILogin(ctx, admin, start.ID)
	if err != nil || sess.Token == "" || sess.Principal != admin.Principal {
		t.Fatalf("approve: %+v %v", sess, err)
	}
	if _, err := svc.ApproveCLILogin(ctx, admin, start.ID); !errors.Is(err, ErrCLILoginNotPending) {
		t.Fatalf("second approve: %v", err)
	}
	if err := svc.DenyCLILogin(ctx, admin, start.ID); !errors.Is(err, ErrCLILoginNotPending) {
		t.Fatalf("deny after approve: %v", err)
	}

	poll, err = svc.PollCLILogin(ctx, start.ID, start.Secret)
	if err != nil || poll.Status != "approved" || poll.Session.Token != sess.Token || poll.User.Email != "admin@example.com" {
		t.Fatalf("poll approved: %+v %v", poll, err)
	}
	// The session is real and separate from the approver's.
	c, err := svc.Authenticate(ctx, poll.Session.Token)
	if err != nil || c.User == nil || c.User.Email != "admin@example.com" || c.Token.ID == admin.Token.ID {
		t.Fatalf("cli session: %+v %v", c, err)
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
	svc, _, admin := newCLITestService(t)
	ctx := context.Background()
	start, err := svc.StartCLILogin(ctx, "")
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
	start, _ = svc.StartCLILogin(ctx, "")
	if _, err := svc.ApproveCLILogin(ctx, identity, start.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("identity approve: %v", err)
	}
}

func TestCLILoginExpiry(t *testing.T) {
	svc, st, admin := newCLITestService(t)
	ctx := context.Background()
	base := time.Now()
	svc.now = func() time.Time { return base }

	unclaimed, err := svc.StartCLILogin(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	sess, err := svc.ApproveCLILogin(ctx, admin, unclaimed.ID)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := svc.StartCLILogin(ctx, "")
	if err != nil {
		t.Fatal(err)
	}

	svc.now = func() time.Time { return base.Add(CLILoginTTL + time.Second) }
	if _, err := svc.GetCLILogin(ctx, pending.ID); !errors.Is(err, ErrCLILoginNotFound) {
		t.Fatalf("expired get: %v", err)
	}
	if _, err := svc.ApproveCLILogin(ctx, admin, pending.ID); !errors.Is(err, ErrCLILoginNotFound) {
		t.Fatalf("expired approve: %v", err)
	}
	poll, err := svc.PollCLILogin(ctx, pending.ID, pending.Secret)
	if err != nil || poll.Status != "expired" {
		t.Fatalf("expired poll: %+v %v", poll, err)
	}

	// A new start sweeps the expired approved row and revokes its session.
	if _, err := svc.StartCLILogin(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetCLILogin(ctx, unclaimed.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expired row survived sweep: %v", err)
	}
	if _, err := svc.Authenticate(ctx, sess.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("unclaimed session still valid: %v", err)
	}
}

func TestCLILoginLimits(t *testing.T) {
	svc, _, _ := newCLITestService(t)
	ctx := context.Background()
	start, err := svc.StartCLILogin(ctx, strings.Repeat("x", 500))
	if err != nil {
		t.Fatal(err)
	}
	if row, _ := svc.GetCLILogin(ctx, start.ID); len(row.Label) != maxCLILoginLabel {
		t.Fatalf("label length %d", len(row.Label))
	}
	for range maxPendingCLILogins - 1 {
		if _, err := svc.StartCLILogin(ctx, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.StartCLILogin(ctx, ""); !errors.Is(err, ErrTooManyCLILogins) {
		t.Fatalf("over the cap: %v", err)
	}
}

func TestCLILoginNeedsRing(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.StartCLILogin(context.Background(), ""); !errors.Is(err, ErrCLILoginUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

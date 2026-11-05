package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// memberPassword is the password f.accept gives the member these tests use.
const memberPassword = "password2"

// memberCaller signs the invited member in and returns them as a Caller, so
// these tests act as somebody other than the administrator the fixture starts
// with. The password is the one f.accept set.
func (f *usersFixture) memberCaller(t *testing.T) Caller {
	t.Helper()
	ctx := context.Background()
	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	user := res.User
	return Caller{Token: res.Session.AccessToken, Principal: model.Principal{Type: model.PrincipalUser, ID: user.ID}, User: &user}
}

// The whole path of a change of address: asked for with the current password,
// confirmed at the new address, and nothing at all until then.
func TestEmailChange(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "smtp")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)

	pending, err := f.users.StartEmailChange(ctx, c, " Dana@NewDomain.example ", memberPassword, testAddr)
	if err != nil {
		t.Fatal(err)
	}
	if pending.Email != "dana@newdomain.example" {
		t.Fatalf("pending %+v", pending)
	}
	if ttl := time.Until(pending.ExpiresAt); ttl < EmailChangeTTL-time.Minute || ttl > EmailChangeTTL {
		t.Fatalf("expiry %s", ttl)
	}

	// The link goes to the address being proved; the old one gets a notice
	// and never a link.
	// The invitation was the first message; these are the next two.
	msgs := f.sender.messages()
	if len(msgs) != 3 || msgs[1].To[0] != "dana@newdomain.example" || msgs[2].To[0] != "dana@example.com" {
		t.Fatalf("messages %+v", msgs)
	}
	if !strings.Contains(msgs[1].Text, "/account/email/confirm/hke_") {
		t.Fatalf("confirmation has no link: %q", msgs[1].Text)
	}
	if strings.Contains(msgs[2].Text, "http") {
		t.Fatalf("the notice to the old address carries a link: %q", msgs[2].Text)
	}
	token := tokenIn(t, msgs[1].Text, "hke_")

	// Until the link is followed nothing has changed: the old address still
	// signs in, the new one does not, and the account says what is pending.
	account, err := f.users.Account(ctx, c)
	if err != nil || account.Email != "dana@example.com" || account.PendingEmail == nil ||
		account.PendingEmail.Email != "dana@newdomain.example" {
		t.Fatalf("account %+v %v", account, err)
	}
	if _, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin); err != nil {
		t.Fatalf("old address before confirming: %v", err)
	}
	if _, err := f.auth.Login(ctx, "dana@newdomain.example", memberPassword, testOrigin); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("new address before confirming: %v", err)
	}

	if err := f.users.ConfirmEmailChange(ctx, token); err != nil {
		t.Fatal(err)
	}
	// The sessions held before the change are gone, this one included: the
	// credential they sign in with has changed.
	sessions, err := f.st.ListUserSessions(ctx, dana.ID, f.users.now())
	if err != nil || len(sessions) != 0 {
		t.Fatalf("%d sessions survived the change (%v)", len(sessions), err)
	}
	if _, err := f.auth.Login(ctx, "dana@newdomain.example", memberPassword, testOrigin); err != nil {
		t.Fatalf("new address after confirming: %v", err)
	}
	if _, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old address after confirming: %v", err)
	}
	// Both addresses are told: the new one that it now signs in, the old one
	// that it no longer does.
	msgs = f.sender.messages()
	if len(msgs) != 5 || msgs[3].To[0] != "dana@newdomain.example" || msgs[4].To[0] != "dana@example.com" {
		t.Fatalf("messages after confirming %+v", msgs)
	}
	// The link is spent, and says as little the second time as any other.
	if err := f.users.ConfirmEmailChange(ctx, token); !errors.Is(err, ErrEmailChangeInvalid) {
		t.Fatalf("second confirm: %v", err)
	}
	if !slicesContain(f.actions(), audit.AccountEmailChangeRequested) || !slicesContain(f.actions(), audit.AccountEmailChanged) {
		t.Fatalf("audit %v", f.actions())
	}
}

// What the route refuses, and what it says when it does.
func TestEmailChangeRefusals(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "smtp")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)

	if _, err := f.users.StartEmailChange(ctx, c, "new@example.com", "wrong", testAddr); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := f.users.StartEmailChange(ctx, c, "not-an-address", memberPassword, testAddr); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("bad address: %v", err)
	}
	// An address somebody already has, their own included.
	for _, taken := range []string{"admin@example.com", "dana@example.com"} {
		if _, err := f.users.StartEmailChange(ctx, c, taken, memberPassword, testAddr); !errors.Is(err, ErrEmailTaken) {
			t.Fatalf("taken %q: %v", taken, err)
		}
	}
	// Nothing was sent by any of that, and nothing is pending.
	if msgs := f.sender.messages(); len(msgs) != 1 {
		t.Fatalf("messages %+v", msgs) // only the invitation
	}
	account, err := f.users.Account(ctx, c)
	if err != nil || account.PendingEmail != nil {
		t.Fatalf("pending after refusals: %+v %v", account.PendingEmail, err)
	}

	// A token of another kind, and nonsense, answer the one code.
	for _, token := range []string{"", "hke_nope", "hki_wrong-kind", "not-a-token"} {
		if err := f.users.ConfirmEmailChange(ctx, token); !errors.Is(err, ErrEmailChangeInvalid) {
			t.Fatalf("confirm %q: %v", token, err)
		}
	}
}

// Asking again replaces the outstanding request, and cancelling withdraws it.
func TestEmailChangeSupersededAndCancelled(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "smtp")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)

	if _, err := f.users.StartEmailChange(ctx, c, "first@example.com", memberPassword, testAddr); err != nil {
		t.Fatal(err)
	}
	first := tokenIn(t, f.sender.messages()[1].Text, "hke_")
	if _, err := f.users.StartEmailChange(ctx, c, "second@example.com", memberPassword, testAddr); err != nil {
		t.Fatal(err)
	}
	second := tokenIn(t, f.sender.messages()[3].Text, "hke_")
	if err := f.users.ConfirmEmailChange(ctx, first); !errors.Is(err, ErrEmailChangeInvalid) {
		t.Fatalf("superseded link still works: %v", err)
	}

	if err := f.users.CancelEmailChange(ctx, c); err != nil {
		t.Fatal(err)
	}
	if err := f.users.ConfirmEmailChange(ctx, second); !errors.Is(err, ErrEmailChangeInvalid) {
		t.Fatalf("cancelled link still works: %v", err)
	}
	account, err := f.users.Account(ctx, c)
	if err != nil || account.PendingEmail != nil || account.Email != "dana@example.com" {
		t.Fatalf("account %+v %v", account, err)
	}
	// Cancelling with nothing outstanding is not an error.
	if err := f.users.CancelEmailChange(ctx, c); err != nil {
		t.Fatalf("cancel with nothing pending: %v", err)
	}
}

// With no relay there is no way to prove an address, so the route says so
// instead of pretending to have sent something.
func TestEmailChangeNeedsMail(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)

	if _, err := f.users.StartEmailChange(ctx, c, "new@example.com", memberPassword, testAddr); !errors.Is(err, ErrMailNotConfigured) {
		t.Fatalf("no relay: %v", err)
	}
}

// tokenIn pulls a token with the given prefix out of a rendered message.
func tokenIn(t *testing.T, text, prefix string) string {
	t.Helper()
	i := strings.Index(text, prefix)
	if i < 0 {
		t.Fatalf("no %s token in %q", prefix, text)
	}
	token := text[i:]
	if j := strings.IndexAny(token, " \n\t"); j >= 0 {
		token = token[:j]
	}
	return token
}

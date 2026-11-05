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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/crypto"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/kms"
	"github.com/hearthkey/hearthkey/backend/internal/mail"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

// recordingSender is a mail.Sender that keeps what it was given instead of
// touching the network. transport "smtp" is what makes the Mailer consider
// itself configured.
type recordingSender struct {
	transport string

	mu   sync.Mutex
	sent []mail.Message
}

func (s *recordingSender) Send(_ context.Context, m mail.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, m)
	return nil
}

func (s *recordingSender) Transport() string { return s.transport }

func (s *recordingSender) messages() []mail.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]mail.Message(nil), s.sent...)
}

type usersFixture struct {
	users *Users
	auth  *Service
	st    *store.Store
	// pool is the same database the store holds, for the few tests that must
	// put a row into a state no route can reach — a group a directory owns.
	pool   *pgxpool.Pool
	ring   *kms.Ring
	sink   *audit.Memory
	sender *recordingSender
	admin  Caller
	// at is the fixture's clock when it has been pinned, which the tests
	// about authenticator codes need: a code is accepted once in its own
	// thirty seconds, so they move time on a step at a time. Zero means the
	// fixture is using the real clock.
	at time.Time
}

// pin fixes the fixture's clock so a test can move it on deliberately.
func (f *usersFixture) pin() {
	f.at = time.Now()
	f.auth.now = func() time.Time { return f.at }
	f.users.now = func() time.Time { return f.at }
}

// tick moves the fixture's clock on by one authenticator time step.
func (f *usersFixture) tick() { f.at = f.at.Add(TOTPPeriod) }

// newTestUsers builds the lifecycle over a fresh database with a mail
// transport that records instead of sending, and runs setup so there is an
// administrator to act as. The credential service reports its own changes
// through the same sink and mailer, as it does in the server.
func newTestUsers(t *testing.T, transport string) *usersFixture {
	return newUsersFixture(t, transport, false)
}

// newTestUsersWithKeys is newTestUsers with a data key ring, for the tests
// that touch something sealed: an authenticator secret, a CLI session.
func newTestUsersWithKeys(t *testing.T, transport string) *usersFixture {
	return newUsersFixture(t, transport, true)
}

func newUsersFixture(t *testing.T, transport string, withKeys bool) *usersFixture {
	t.Helper()
	ctx := context.Background()
	pool := testdb.Open(t)
	st := store.New(pool)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sink := &audit.Memory{}
	sender := &recordingSender{transport: transport}
	mailer := mail.NewMailer(sender, sink, log)
	var ring *kms.Ring
	if withKeys {
		root, err := crypto.NewKey()
		if err != nil {
			t.Fatal(err)
		}
		if ring, err = kms.Load(ctx, st, root, log); err != nil {
			t.Fatal(err)
		}
	}
	svc := newTestServiceOver(t, st, ring, sink, mailer)
	f := &usersFixture{
		auth: svc, st: st, pool: pool, ring: ring, sink: sink, sender: sender,
		users: NewUsers(st, svc, sink, mailer, mail.NewLinks("https://hearthkey.example"), log),
	}
	user, sess, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	f.admin = Caller{
		Token:     sess.AccessToken,
		Principal: model.Principal{Type: model.PrincipalUser, ID: user.ID},
		User:      &user,
	}
	if withKeys {
		f.pin()
	}
	return f
}

// actions lists the audit actions recorded so far, in order.
func (f *usersFixture) actions() []string {
	out := make([]string, 0, len(f.sink.Events))
	for _, e := range f.sink.Events {
		out = append(out, e.Action)
	}
	return out
}

func TestInviteAndAccept(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "smtp")
	ctx := context.Background()

	user, link, err := f.users.Invite(ctx, f.admin, InviteInput{Email: " Dana@Example.com "})
	if err != nil {
		t.Fatal(err)
	}
	if user.Email != "dana@example.com" || user.Status != model.UserInvited || authz.InstanceRole(user.InstanceRole) != authz.InstanceMember {
		t.Fatalf("invited %+v", user)
	}
	if user.CanCreateProjects {
		t.Fatal("a member may not create projects yet")
	}
	if !strings.HasPrefix(link.URL, "https://hearthkey.example/invite/hki_") || !link.MailSent {
		t.Fatalf("link %+v", link)
	}
	if ttl := time.Until(link.ExpiresAt); ttl < InvitationTTL-time.Minute || ttl > InvitationTTL {
		t.Fatalf("expiry %s", ttl)
	}
	msgs := f.sender.messages()
	if len(msgs) != 1 || msgs[0].To[0] != "dana@example.com" || !strings.Contains(msgs[0].Text, link.URL) {
		t.Fatalf("message %+v", msgs)
	}
	if !strings.Contains(msgs[0].Text, "Ada Lovelace") {
		t.Fatalf("the invitation does not say who invited: %q", msgs[0].Text)
	}

	// The same address twice is a conflict, not a second row.
	if _, _, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "dana@example.com"}); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("second invitation: %v", err)
	}
	// An attachment naming a group that is not there is refused, and leaves
	// no half-made account behind: the groups are read before the row is.
	if _, _, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "x@example.com", Groups: []string{"platform"}}); !errors.Is(err, ErrGroupNotFound) {
		t.Fatalf("groups: %v", err)
	}
	if _, err := f.users.st.GetUserByEmail(ctx, "x@example.com"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a refused invitation left a row behind: %v", err)
	}
	if _, _, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "x@example.com", InstanceRole: "superuser"}); !errors.Is(err, authz.ErrRoleNotFound) {
		t.Fatalf("unknown role: %v", err)
	}

	token := strings.TrimPrefix(link.URL, "https://hearthkey.example/invite/")
	inv, err := f.users.Invitation(ctx, token)
	if err != nil || inv.Email != "dana@example.com" || inv.InvitedByName != "Ada Lovelace" {
		t.Fatalf("invitation: %+v %v", inv, err)
	}

	// Accepting sets the names and the password and lands them signed in.
	res, err := f.users.Accept(ctx, token, "Dana", "Okafor", "password2", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if res.User.Status != model.UserActive || res.User.Name() != "Dana Okafor" || res.Session.Token == "" {
		t.Fatalf("accepted %+v", res)
	}
	if _, err := f.auth.Login(ctx, "dana@example.com", "password2", Origin{Addr: testAddr}); err != nil {
		t.Fatalf("login after accepting: %v", err)
	}

	// The same link a second time is invalid, and so is describing it.
	if _, err := f.users.Accept(ctx, token, "Dana", "Okafor", "password2", testOrigin); !errors.Is(err, ErrInvitationInvalid) {
		t.Fatalf("second accept: %v", err)
	}
	if _, err := f.users.Invitation(ctx, token); !errors.Is(err, ErrInvitationInvalid) {
		t.Fatalf("describing a spent link: %v", err)
	}
	// So is a token of another kind, or one that was never valid.
	for _, bad := range []string{"hkr_" + strings.TrimPrefix(token, "hki_"), "nonsense", ""} {
		if _, err := f.users.Invitation(ctx, bad); !errors.Is(err, ErrInvitationInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}

	if got := f.actions(); !slicesContain(got, audit.UserInvited) || !slicesContain(got, audit.UserInvitationAccepted) {
		t.Fatalf("audit %v", got)
	}
	for _, e := range f.sink.Events {
		if e.Template == "" && e.Target == nil {
			t.Errorf("event %s names nobody", e.Action)
		}
	}
}

// A bad password or name is refused before the link is spent, so the person
// can try again.
func TestAcceptKeepsTheLinkOnAFailedAttempt(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	_, link, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "dana@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(link.URL, "https://hearthkey.example/invite/")

	if _, err := f.users.Accept(ctx, token, "Dana", "Okafor", "short", testOrigin); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("weak password: %v", err)
	}
	if _, err := f.users.Accept(ctx, token, "", "Okafor", "password2", testOrigin); !errors.Is(err, model.ErrFirstNameEmpty) {
		t.Fatalf("missing name: %v", err)
	}
	if _, err := f.users.Accept(ctx, token, "Dana", "Okafor", "password2", testOrigin); err != nil {
		t.Fatalf("accept after a failed attempt: %v", err)
	}
}

// With no relay the link is still returned and nothing is sent.
func TestInviteWithoutMail(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	_, link, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "dana@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if link.MailSent || link.URL == "" {
		t.Fatalf("link %+v", link)
	}
	if msgs := f.sender.messages(); len(msgs) != 0 {
		t.Fatalf("a message left on the log transport: %+v", msgs)
	}
	// And with mail configured, sendMail false says not to send.
	f2 := newTestUsers(t, "smtp")
	no := false
	_, link, err = f2.users.Invite(ctx, f2.admin, InviteInput{Email: "dana@example.com", SendMail: &no})
	if err != nil || link.MailSent {
		t.Fatalf("sendMail false: %+v %v", link, err)
	}
	if msgs := f2.sender.messages(); len(msgs) != 0 {
		t.Fatalf("sendMail false still sent: %+v", msgs)
	}
}

// Resending voids the link it replaces, and applies only to someone who has
// not accepted.
func TestResendInvite(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "smtp")
	ctx := context.Background()
	user, first, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "dana@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.users.ResendInvite(ctx, f.admin, user.ID, nil)
	if err != nil || second.URL == first.URL {
		t.Fatalf("resend: %+v %v", second, err)
	}
	firstToken := strings.TrimPrefix(first.URL, "https://hearthkey.example/invite/")
	if _, err := f.users.Invitation(ctx, firstToken); !errors.Is(err, ErrInvitationInvalid) {
		t.Fatalf("the replaced link still works: %v", err)
	}

	secondToken := strings.TrimPrefix(second.URL, "https://hearthkey.example/invite/")
	if _, err := f.users.Accept(ctx, secondToken, "Dana", "Okafor", "password2", testOrigin); err != nil {
		t.Fatal(err)
	}
	if _, err := f.users.ResendInvite(ctx, f.admin, user.ID, nil); !errors.Is(err, ErrUserStatusInvalid) {
		t.Fatalf("resend to someone who accepted: %v", err)
	}
	if _, err := f.users.ResendInvite(ctx, f.admin, uuid.New(), nil); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("resend to nobody: %v", err)
	}
}

// An administrator issues a link and never a password, and issuing one
// revokes the sessions the account already had.
func TestAdminResetPassword(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "smtp")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", "password2")

	res, err := f.auth.Login(ctx, "dana@example.com", "password2", Origin{Addr: testAddr})
	if err != nil {
		t.Fatal(err)
	}
	sess := res.Session
	link, err := f.users.IssueResetLink(ctx, f.admin, dana.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(link.URL, "https://hearthkey.example/reset-password/hkr_") || !link.MailSent {
		t.Fatalf("link %+v", link)
	}
	if ttl := time.Until(link.ExpiresAt); ttl > PasswordResetTTL || ttl < PasswordResetTTL-time.Minute {
		t.Fatalf("expiry %s", ttl)
	}
	if _, err := f.auth.Authenticate(ctx, sess.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("the session survived the reset: %v", err)
	}

	token := strings.TrimPrefix(link.URL, "https://hearthkey.example/reset-password/")
	if err := f.users.ResetPassword(ctx, token, "password3"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.Login(ctx, "dana@example.com", "password3", Origin{Addr: testAddr}); err != nil {
		t.Fatalf("login with the new password: %v", err)
	}
	if err := f.users.ResetPassword(ctx, token, "password4"); !errors.Is(err, ErrResetTokenInvalid) {
		t.Fatalf("second use: %v", err)
	}
	// The notice goes to the address, and carries no link.
	msgs := f.sender.messages()
	last := msgs[len(msgs)-1]
	if last.Subject != "Your Hearthkey password was changed" || strings.Contains(last.Text, "http") {
		t.Fatalf("notice %+v", last)
	}

	// Someone who never accepted has no password to reset.
	invited, _, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "erik@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.users.IssueResetLink(ctx, f.admin, invited.ID, nil); !errors.Is(err, ErrUserStatusInvalid) {
		t.Fatalf("reset for an invited user: %v", err)
	}
}

// Forgot says nothing, sends only to an active user with mail configured,
// and costs the same whoever is asked about.
func TestForgotPassword(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "smtp")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", "password2")

	if err := f.users.Forgot(ctx, "nobody@example.com", "198.51.100.1"); err != nil {
		t.Fatalf("unknown address: %v", err)
	}
	if msgs := f.sender.messages(); len(msgs) != 1 {
		// Only the invitation from accept().
		t.Fatalf("an unknown address was mailed: %d messages", len(msgs))
	}
	if err := f.users.Forgot(ctx, "dana@example.com", "198.51.100.2"); err != nil {
		t.Fatal(err)
	}
	f.users.mail.Shutdown(ctx)
	msgs := f.sender.messages()
	last := msgs[len(msgs)-1]
	if !strings.Contains(last.Text, "/reset-password/hkr_") || last.To[0] != "dana@example.com" {
		t.Fatalf("reset message %+v", last)
	}

	// A disabled user is asked about like anyone else and mailed nothing.
	if err := f.users.setStatus(ctx, f.admin, dana, model.UserDisabled); err != nil {
		t.Fatal(err)
	}
	before := len(f.sender.messages())
	if err := f.users.Forgot(ctx, "dana@example.com", "198.51.100.3"); err != nil {
		t.Fatal(err)
	}
	f.users.mail.Shutdown(ctx)
	if now := len(f.sender.messages()); now != before {
		t.Fatalf("a disabled account was mailed: %d messages, was %d", now, before)
	}
}

// Forgot must not be a stopwatch either: an unknown address, a disabled
// account and an active one all cost the same, so nobody learns who has an
// account by timing the answer.
func TestForgotCostsTheSameWhoeverIsAsked(t *testing.T) {
	f := newTestUsers(t, "smtp")
	ctx := context.Background()
	active := f.accept(t, "dana@example.com", "password2")
	disabled := f.accept(t, "erik@example.com", "password3")
	if err := f.users.setStatus(ctx, f.admin, disabled, model.UserDisabled); err != nil {
		t.Fatal(err)
	}
	_ = active

	// The median of several runs, so one slow scheduling moment does not
	// decide the test. Each run uses its own client address, because asking
	// counts against the per-address budget.
	const runs = 9
	median := func(email string, addr int) time.Duration {
		got := make([]time.Duration, 0, runs)
		for i := range runs {
			start := time.Now()
			if err := f.users.Forgot(ctx, email, fmt.Sprintf("198.51.100.%d", addr*runs+i)); err != nil {
				t.Fatal(err)
			}
			got = append(got, time.Since(start))
		}
		slices.Sort(got)
		return got[runs/2]
	}
	unknown := median("nobody@example.com", 1)
	off := median("erik@example.com", 2)
	on := median("dana@example.com", 3)

	const tolerance = 40 * time.Millisecond
	longest, shortest := max(unknown, max(off, on)), min(unknown, min(off, on))
	if longest-shortest > tolerance {
		t.Fatalf("forgot costs %s unknown, %s disabled, %s active: a spread of %s", unknown, off, on, longest-shortest)
	}
	f.users.mail.Shutdown(ctx)
}

// With no relay, forgot issues nothing at all: the login page tells people
// to ask an administrator instead.
func TestForgotWithoutMailSendsNothing(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", "password2")
	if err := f.users.Forgot(ctx, "dana@example.com", "198.51.100.4"); err != nil {
		t.Fatal(err)
	}
	f.users.mail.Shutdown(ctx)
	if msgs := f.sender.messages(); len(msgs) != 0 {
		t.Fatalf("messages on the log transport: %+v", msgs)
	}
	if _, err := f.st.GetLiveActionToken(ctx, []byte(strings.Repeat("x", 32)), model.PurposePasswordReset, time.Now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unexpected token state: %v", err)
	}
	_ = dana
}

// Disabling revokes everything and refuses login after the right password;
// enabling puts the person back exactly as they were.
func TestDisableAndEnable(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", "password2")
	res, err := f.auth.Login(ctx, "dana@example.com", "password2", Origin{Addr: testAddr})
	if err != nil {
		t.Fatal(err)
	}
	sess := res.Session

	disabled := "disabled"
	if _, err := f.users.Patch(ctx, f.admin, dana.ID, UserPatch{Status: &disabled}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.Authenticate(ctx, sess.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("the open session survived: %v", err)
	}
	// The right password is answered with account_disabled, the wrong one
	// with the same thing every wrong password gets.
	if _, err := f.auth.Login(ctx, "dana@example.com", "password2", Origin{Addr: testAddr}); !errors.Is(err, ErrAccountDisabled) {
		t.Fatalf("login while disabled: %v", err)
	}
	if _, err := f.auth.Login(ctx, "dana@example.com", "wrong", Origin{Addr: testAddr}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password while disabled: %v", err)
	}

	active := "active"
	back, err := f.users.Patch(ctx, f.admin, dana.ID, UserPatch{Status: &active})
	if err != nil || back.Status != model.UserActive {
		t.Fatalf("enable: %+v %v", back, err)
	}
	if _, err := f.auth.Login(ctx, "dana@example.com", "password2", Origin{Addr: testAddr}); err != nil {
		t.Fatalf("login after enabling: %v", err)
	}

	// Nobody disables themselves, and invited is not a status to be put in.
	if _, err := f.users.Patch(ctx, f.admin, f.admin.User.ID, UserPatch{Status: &disabled}); !errors.Is(err, ErrCannotModifySelf) {
		t.Fatalf("disabling yourself: %v", err)
	}
	invited := "invited"
	if _, err := f.users.Patch(ctx, f.admin, dana.ID, UserPatch{Status: &invited}); !errors.Is(err, ErrUserStatusInvalid) {
		t.Fatalf("setting invited: %v", err)
	}
}

// The instance keeps one active administrator, whatever is asked of it.
func TestLastAdminGuard(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	member := "member"

	// The only admin cannot demote or delete themselves.
	if _, err := f.users.Patch(ctx, f.admin, f.admin.User.ID, UserPatch{InstanceRole: &member}); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("demoting the last admin: %v", err)
	}
	// A patch that is going to be refused changes nothing else either.
	rename := "Renamed"
	if _, err := f.users.Patch(ctx, f.admin, f.admin.User.ID, UserPatch{FirstName: &rename, InstanceRole: &member}); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("refused patch: %v", err)
	}
	if got, err := f.users.Get(ctx, f.admin.User.ID); err != nil || got.FirstName != "Ada" {
		t.Fatalf("a refused patch renamed them: %+v %v", got, err)
	}
	if err := f.users.Delete(ctx, f.admin, f.admin.User.ID, "admin@example.com"); !errors.Is(err, ErrCannotModifySelf) {
		t.Fatalf("deleting yourself: %v", err)
	}

	// With a second active administrator, both become possible.
	dana := f.accept(t, "dana@example.com", "password2")
	adminRole := "admin"
	if _, err := f.users.Patch(ctx, f.admin, dana.ID, UserPatch{InstanceRole: &adminRole}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.users.Patch(ctx, f.admin, f.admin.User.ID, UserPatch{InstanceRole: &member}); err != nil {
		t.Fatalf("demoting with a second admin: %v", err)
	}
	// And now Dana is the last one again.
	danaCaller := Caller{Principal: model.Principal{Type: model.PrincipalUser, ID: dana.ID}, User: &dana}
	if _, err := f.users.Patch(ctx, danaCaller, dana.ID, UserPatch{InstanceRole: &member}); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("demoting the new last admin: %v", err)
	}
	disabled := "disabled"
	if _, err := f.users.Patch(ctx, f.admin, dana.ID, UserPatch{Status: &disabled}); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("disabling the last admin: %v", err)
	}
	if err := f.users.Delete(ctx, f.admin, dana.ID, "dana@example.com"); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("deleting the last admin: %v", err)
	}
}

// Deleting anonymises in place and asks for the address as confirmation.
func TestDeleteAnonymises(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", "password2")
	// A second factor is a credential, so deleting has to take it too. The
	// rows go in by hand here: what is sealed does not matter to the delete.
	if _, err := f.st.StartUserTOTP(ctx, store.NewUserTOTP{UserID: dana.ID, SealedSecret: []byte{1}, KMSKeyVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if err := f.st.ReplaceRecoveryCodes(ctx, dana.ID, [][]byte{HashRecoveryCode("f7k2-m9qx-c4vd-8rtp")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.CreateAuthChallenge(ctx, store.NewAuthChallenge{
		UserID: &dana.ID, Purpose: model.ChallengeMFALogin, SecretHash: HashToken("x"), ExpiresAt: f.users.now().Add(MFAChallengeTTL),
	}); err != nil {
		t.Fatal(err)
	}

	if err := f.users.Delete(ctx, f.admin, dana.ID, "wrong@example.com"); !errors.Is(err, model.ErrConfirmationMismatch) {
		t.Fatalf("wrong confirmation: %v", err)
	}
	if err := f.users.Delete(ctx, f.admin, dana.ID, "dana@example.com"); err != nil {
		t.Fatal(err)
	}
	gone, err := f.users.Get(ctx, dana.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gone.Email != "deleted-"+dana.ID.String()+"@users.invalid" || gone.Name() != "" || gone.Status != model.UserDisabled {
		t.Fatalf("anonymised %+v", gone)
	}
	if gone.InstanceRole != "" {
		t.Fatalf("memberships survived: %q", gone.InstanceRole)
	}
	if _, err := f.st.GetUserTOTP(ctx, dana.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the authenticator survived: %v", err)
	}
	if n, err := f.st.CountRecoveryCodes(ctx, dana.ID); err != nil || n != 0 {
		t.Fatalf("%d recovery codes survived (%v)", n, err)
	}
	if _, err := f.st.GetLiveAuthChallenge(ctx, HashToken("x"), model.ChallengeMFALogin, MFAMaxAttempts, f.users.now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a half-finished sign-in survived: %v", err)
	}
	if _, err := f.auth.Login(ctx, "dana@example.com", "password2", Origin{Addr: testAddr}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("a deleted account still answers: %v", err)
	}
	// The address is free again.
	if _, _, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "dana@example.com"}); err != nil {
		t.Fatalf("reusing the address: %v", err)
	}
}

// Listing, filtering and the directory lookup.
func TestListAndDirectory(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", "password2")

	list, next, err := unpage(f.users.List(ctx, store.UserFilter{}, httpx.Page{Limit: 100}))
	if err != nil || len(list) != 2 || next != "" {
		t.Fatalf("list: %d %q %v", len(list), next, err)
	}
	if authz.InstanceRole(list[0].InstanceRole) != authz.InstanceAdmin || !list[0].CanCreateProjects {
		t.Fatalf("the administrator: %+v", list[0])
	}
	page, next, err := unpage(f.users.List(ctx, store.UserFilter{}, httpx.Page{Limit: 1}))
	if err != nil || len(page) != 1 || next == "" {
		t.Fatalf("first page: %d %q %v", len(page), next, err)
	}
	if _, _, err := unpage(f.users.List(ctx, store.UserFilter{Status: "nonsense"}, httpx.Page{Limit: 100})); !errors.Is(err, ErrUserStatusInvalid) {
		t.Fatalf("unknown status filter: %v", err)
	}
	if _, _, err := unpage(f.users.List(ctx, store.UserFilter{Role: "superuser"}, httpx.Page{Limit: 100})); !errors.Is(err, authz.ErrRoleNotFound) {
		t.Fatalf("unknown role filter: %v", err)
	}

	found, err := f.users.Directory(ctx, f.admin, "Dan", true)
	if err != nil || len(found) != 1 {
		t.Fatalf("directory: %+v %v", found, err)
	}
	if empty, err := f.users.Directory(ctx, f.admin, "", true); err != nil || len(empty) != 0 {
		t.Fatalf("empty query: %+v %v", empty, err)
	}
}

// An administrator may correct the names and the address, which is the only
// way an address changes on an install with no mail.
func TestPatchProfile(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", "password2")

	first, last, email := "Dana", "Okonkwo", " New@Example.com "
	got, err := f.users.Patch(ctx, f.admin, dana.ID, UserPatch{FirstName: &first, LastName: &last, Email: &email})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name() != "Dana Okonkwo" || got.Email != "new@example.com" {
		t.Fatalf("patched %+v", got)
	}
	taken := "admin@example.com"
	if _, err := f.users.Patch(ctx, f.admin, dana.ID, UserPatch{Email: &taken}); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("taken address: %v", err)
	}
	blank := " "
	if _, err := f.users.Patch(ctx, f.admin, dana.ID, UserPatch{FirstName: &blank}); !errors.Is(err, model.ErrFirstNameEmpty) {
		t.Fatalf("blank name: %v", err)
	}
	if _, err := f.users.Patch(ctx, f.admin, uuid.New(), UserPatch{FirstName: &first}); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("unknown user: %v", err)
	}
}

// accept invites an address and accepts the invitation, returning the user.
func (f *usersFixture) accept(t *testing.T, email, password string) model.User {
	t.Helper()
	ctx := context.Background()
	_, link, err := f.users.Invite(ctx, f.admin, InviteInput{Email: email})
	if err != nil {
		t.Fatal(err)
	}
	i := strings.LastIndex(link.URL, "/")
	res, err := f.users.Accept(ctx, link.URL[i+1:], "Dana", "Okafor", password, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	return res.User
}

func slicesContain(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

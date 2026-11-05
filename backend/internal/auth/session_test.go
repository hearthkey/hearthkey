package auth

import (
	"context"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// Every login path says how the session came about and where the request came
// from, because that is all the account page has to describe a session with:
// the token itself is never stored, only its hash.
func TestLoginPathsRecordKindAndOrigin(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()

	// Setup issued the administrator's own session.
	if tok := f.admin.Token; tok.Kind != model.TokenBrowser || tok.CreatedFrom != testAddr || tok.UserAgent != testOrigin.UserAgent {
		t.Fatalf("setup session %+v", tok)
	}

	browser := Origin{Addr: "198.51.100.7", UserAgent: "Mozilla/5.0 (X11; Linux x86_64)"}
	res, err := f.auth.Login(ctx, "admin@example.com", "password1", browser)
	if err != nil {
		t.Fatal(err)
	}
	sess := res.Session
	if sess.Kind != model.TokenBrowser || sess.CreatedFrom != browser.Addr || sess.UserAgent != browser.UserAgent || sess.Label != "" {
		t.Fatalf("login session %+v", sess.AccessToken)
	}

	// Accepting an invitation is a login path too.
	dana := f.accept(t, "dana@example.com", "password2")
	sessions, err := f.st.ListUserSessions(ctx, dana.ID, f.users.now())
	if err != nil || len(sessions) != 1 {
		t.Fatalf("accepted sessions %+v %v", sessions, err)
	}
	if sessions[0].Kind != model.TokenBrowser || sessions[0].CreatedFrom != testAddr {
		t.Fatalf("accepted session %+v", sessions[0])
	}

	// A user agent is whatever bytes a client sent: it is cut to what the
	// column holds and anything that is not valid UTF-8 goes.
	long := Origin{Addr: testAddr, UserAgent: strings.Repeat("u", model.MaxUserAgentLength+10) + "\xff"}
	res, err = f.auth.Login(ctx, "admin@example.com", "password1", long)
	if err != nil {
		t.Fatal(err)
	}
	sess = res.Session
	if len(sess.UserAgent) != model.MaxUserAgentLength {
		t.Fatalf("user agent kept %d characters", len(sess.UserAgent))
	}
}

// A session approved for the CLI is labelled with what the CLI called itself
// and described by the browser that approved it, which is what the account
// page shows beside that label.
func TestCLISessionTakesItsLabelFromTheLoginRequest(t *testing.T) {
	t.Parallel()
	svc, st, admin := newCLITestService(t)
	ctx := context.Background()

	start, err := svc.StartCLILogin(ctx, "erik@thinkpad", "192.0.2.10")
	if err != nil {
		t.Fatal(err)
	}
	approver := Origin{Addr: "10.0.0.23", UserAgent: "Mozilla/5.0 (Firefox)"}
	if err := svc.ApproveCLILogin(ctx, admin, start.ID, start.UserCode, approver); err != nil {
		t.Fatal(err)
	}
	poll, err := svc.PollCLILogin(ctx, start.ID, start.Secret)
	if err != nil || poll.Status != string(model.CLILoginApproved) {
		t.Fatalf("poll %+v %v", poll, err)
	}
	tok := poll.Session.AccessToken
	if tok.Kind != model.TokenCLI || tok.Label != "erik@thinkpad" {
		t.Fatalf("cli session %+v", tok)
	}
	if tok.CreatedFrom != approver.Addr || tok.UserAgent != approver.UserAgent {
		t.Fatalf("cli session origin %+v", tok)
	}
	// The approver's own session is untouched and still a browser one.
	sessions, err := st.ListUserSessions(ctx, admin.User.ID, admin.Token.CreatedAt)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, s := range sessions {
		kinds = append(kinds, string(s.Kind))
	}
	if len(sessions) != 2 || !slicesContain(kinds, string(model.TokenBrowser)) || !slicesContain(kinds, string(model.TokenCLI)) {
		t.Fatalf("sessions %v", kinds)
	}
}

// A machine token is an identity's, and says so.
func TestIdentityTokenKind(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()
	user, sess, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	admin := Caller{Token: sess.AccessToken, Principal: model.Principal{Type: model.PrincipalUser, ID: user.ID}, User: &user}
	ident, secret, err := svc.CreateIdentity(ctx, admin, "jellyfin", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, sess, err = svc.IdentityLogin(ctx, ident.ClientID.String(), secret, Origin{Addr: testAddr, UserAgent: "hk/1.0"})
	if err != nil {
		t.Fatal(err)
	}
	if sess.Kind != model.TokenIdentity || sess.CreatedFrom != testAddr || sess.UserAgent != "hk/1.0" {
		t.Fatalf("identity token %+v", sess.AccessToken)
	}
}

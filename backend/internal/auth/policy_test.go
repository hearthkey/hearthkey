package auth

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/webauthntest"
)

// requireMFALevel turns the instance policy on as an administrator would.
func (f *usersFixture) requireMFALevel(t *testing.T, level RequireMFA) {
	t.Helper()
	value := string(level)
	if _, err := f.users.UpdateInstanceSettings(context.Background(), f.admin, SettingsPatch{RequireMFA: &value}); err != nil {
		t.Fatal(err)
	}
}

// codeFor is the authenticator code for a secret the enrolment handed out.
func (f *usersFixture) codeFor(t *testing.T, secret string) string {
	t.Helper()
	raw, err := base32NoPad.DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return f.code(raw)
}

// errorCode is the registered code an error carries.
func errorCode(t *testing.T, err error) string {
	t.Helper()
	var coded *apierr.Error
	if !errors.As(err, &coded) {
		t.Fatalf("%v carries no code", err)
	}
	return coded.Code
}

// The settings: what a fresh instance answers, what a patch writes, and what
// it refuses.
func TestInstanceSettings(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()

	settings, err := f.users.InstanceSettings(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if settings.ID == uuid.Nil {
		t.Fatal("no instance id")
	}
	if settings.RequireMFA != MFAOff || len(settings.HiddenBuiltInRoles) != 0 {
		t.Fatalf("a fresh instance: %+v", settings)
	}
	// The administrator who set the instance up has no factor.
	if settings.UsersWithoutMFA != 1 {
		t.Fatalf("users without a factor: %d", settings.UsersWithoutMFA)
	}

	hidden := []string{"viewer"}
	level := string(MFAEveryone)
	settings, err = f.users.UpdateInstanceSettings(ctx, f.admin, SettingsPatch{RequireMFA: &level, HiddenBuiltInRoles: &hidden})
	if err != nil {
		t.Fatal(err)
	}
	if settings.RequireMFA != MFAEveryone || !slices.Equal(settings.HiddenBuiltInRoles, []string{"viewer"}) {
		t.Fatalf("after the patch: %+v", settings)
	}
	// It round-trips through the database, which is where it is read from.
	if again, err := f.users.InstanceSettings(ctx, ""); err != nil || again.RequireMFA != MFAEveryone ||
		!slices.Equal(again.HiddenBuiltInRoles, []string{"viewer"}) {
		t.Fatalf("read back: %+v %v", again, err)
	}
	raw, err := f.st.GetInstanceSetting(ctx, "hiddenBuiltInRoles")
	if err != nil || string(raw) != `["viewer"]` {
		t.Fatalf("stored as %q %v", raw, err)
	}

	// admin is named as such; anything else that is not a hideable role is a
	// value this setting does not have.
	for _, tc := range []struct {
		slugs []string
		code  string
	}{
		{[]string{"admin"}, "role_cannot_be_hidden"},
		{[]string{"viewer", "admin"}, "role_cannot_be_hidden"},
		{[]string{"nonsense"}, "setting_invalid"},
		{[]string{"custom"}, "setting_invalid"},
	} {
		slugs := tc.slugs
		_, err := f.users.UpdateInstanceSettings(ctx, f.admin, SettingsPatch{HiddenBuiltInRoles: &slugs})
		if got := errorCode(t, err); got != tc.code {
			t.Fatalf("%v: %s, want %s", tc.slugs, got, tc.code)
		}
	}
	// A refused patch changed nothing.
	if again, _ := f.users.InstanceSettings(ctx, ""); !slices.Equal(again.HiddenBuiltInRoles, []string{"viewer"}) {
		t.Fatalf("a refused patch wrote: %+v", again)
	}
	bad := "sometimes"
	if _, err := f.users.UpdateInstanceSettings(ctx, f.admin, SettingsPatch{RequireMFA: &bad}); errorCode(t, err) != "setting_invalid" {
		t.Fatalf("bad level: %v", err)
	}
	// Hiding nothing clears the list, which is how "none" is asked for.
	none := []string{}
	if settings, err = f.users.UpdateInstanceSettings(ctx, f.admin, SettingsPatch{HiddenBuiltInRoles: &none}); err != nil ||
		len(settings.HiddenBuiltInRoles) != 0 {
		t.Fatalf("cleared: %+v %v", settings, err)
	}
	if !slicesContain(f.actions(), audit.InstanceSettingUpdated) {
		t.Fatalf("no setting event: %v", f.actions())
	}
}

// usersWithoutMfa is scoped to the people a level of the policy would apply
// to, so a client can say what turning it on would mean.
func TestInstanceSettingsScopedCount(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)

	for _, tc := range []struct {
		scope string
		want  int
	}{
		{"", 2},
		{"everyone", 2},
		{"admins", 1},
		{"off", 0},
	} {
		settings, err := f.users.InstanceSettings(ctx, tc.scope)
		if err != nil || settings.UsersWithoutMFA != tc.want {
			t.Fatalf("for=%q: %d %v, want %d", tc.scope, settings.UsersWithoutMFA, err, tc.want)
		}
	}
	if _, err := f.users.InstanceSettings(ctx, "nobody"); errorCode(t, err) != "setting_invalid" {
		t.Fatalf("for=nobody: %v", err)
	}
}

// Turning enforcement on signs nobody out, and the next sign-in of somebody
// with no factor sets one up inside the login flow.
func TestEnrolmentInsideLogin(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	f.requireMFALevel(t, MFAEveryone)

	// Turning the policy on signs nobody out: the session they already hold
	// is untouched.
	if got, err := f.st.GetAccessTokenByHash(ctx, c.Token.TokenHash); err != nil || got.RevokedAt != nil {
		t.Fatalf("turning the policy on signed somebody out: %+v %v", got, err)
	}

	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if !res.MFAEnrollmentRequired || res.MFARequired || res.Session.Token != "" {
		t.Fatalf("login %+v", res)
	}
	// What may be set up here: a passkey first where this server can host
	// one, then an authenticator. Never a recovery code, which recovers a
	// factor rather than being one.
	if !slices.Equal(res.Methods, []string{"passkey", "totp"}) || res.ExpiresIn != 300 {
		t.Fatalf("methods %v, expiresIn %d", res.Methods, res.ExpiresIn)
	}
	// No session exists before enrolment finishes: the challenge token is not
	// a bearer token and resolves to nothing.
	if _, err := f.auth.Authenticate(ctx, res.MFAToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("the challenge token authenticated: %v", err)
	}

	setup, err := f.auth.BeginEnrolTOTP(ctx, res.MFAToken)
	if err != nil {
		t.Fatal(err)
	}
	// A wrong code costs an attempt and leaves them outside.
	_, _, err = f.auth.CompleteEnrolTOTP(ctx, res.MFAToken, "000000", testOrigin)
	if errorCode(t, err) != "mfa_code_invalid" || attemptsLeft(t, err) != MFAMaxAttempts-1 {
		t.Fatalf("wrong code: %v", err)
	}
	in, codes, err := f.auth.CompleteEnrolTOTP(ctx, res.MFAToken, f.codeFor(t, setup.Secret), testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if in.Session.Token == "" || len(codes) != RecoveryCodeCount {
		t.Fatalf("enrolled %+v, %d codes", in, len(codes))
	}
	if in.Session.MFAAt == nil || !slices.Equal(in.Session.AuthMethods.Strings(), []string{"pwd", "otp"}) {
		t.Fatalf("session %+v", in.Session.AccessToken)
	}
	if in.User.ID != dana.ID {
		t.Fatalf("enrolled as %v", in.User.ID)
	}
	// The challenge is single use: the same token cannot enrol again.
	if _, _, err := f.auth.CompleteEnrolTOTP(ctx, res.MFAToken, f.codeFor(t, setup.Secret), testOrigin); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("reused enrolment token: %v", err)
	}

	// From now on they sign in in two steps like anybody else.
	second, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil || !second.MFARequired || second.MFAEnrollmentRequired {
		t.Fatalf("second login: %+v %v", second, err)
	}
}

// The two kinds of challenge are not interchangeable, in either direction.
func TestEnrolTokenIsNotALoginToken(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	f.requireMFALevel(t, MFAEveryone)

	enrol, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil || !enrol.MFAEnrollmentRequired {
		t.Fatalf("login: %+v %v", enrol, err)
	}
	setup, err := f.auth.BeginEnrolTOTP(ctx, enrol.MFAToken)
	if err != nil {
		t.Fatal(err)
	}
	code := f.codeFor(t, setup.Secret)
	// An mfa_enroll token is refused by every second-step route.
	if _, err := f.auth.CompleteTOTP(ctx, enrol.MFAToken, code, testOrigin); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("enrol token on the totp route: %v", err)
	}
	if _, err := f.auth.CompleteRecovery(ctx, enrol.MFAToken, "whatever", testOrigin); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("enrol token on the recovery route: %v", err)
	}
	if _, _, err := f.auth.CompleteEnrolTOTP(ctx, enrol.MFAToken, code, testOrigin); err != nil {
		t.Fatal(err)
	}

	// And the reverse: a second-step token enrols nothing.
	login, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil || !login.MFARequired {
		t.Fatalf("login: %+v %v", login, err)
	}
	if _, err := f.auth.BeginEnrolTOTP(ctx, login.MFAToken); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("login token on the enrolment route: %v", err)
	}
	if _, _, err := f.auth.CompleteEnrolTOTP(ctx, login.MFAToken, "000000", testOrigin); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("login token on the enrolment confirmation: %v", err)
	}
	// Neither is a bearer token.
	for _, token := range []string{enrol.MFAToken, login.MFAToken} {
		if _, err := f.auth.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("challenge token as a bearer: %v", err)
		}
	}
}

// Enrolling with a passkey inside the login flow: the ceremony hangs off the
// sign-in's own challenge, and the session it ends with says a passkey was
// the second step.
func TestEnrolPasskeyInsideLogin(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	f.requireMFALevel(t, MFAEveryone)
	a := webauthntest.New(testPublicURL)

	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil || !res.MFAEnrollmentRequired {
		t.Fatalf("login: %+v %v", res, err)
	}
	creation, err := f.auth.BeginEnrolPasskey(ctx, res.MFAToken)
	if err != nil {
		t.Fatal(err)
	}
	_, response := a.Register(t, creation, webauthntest.Ceremony{})
	in, codes, err := f.auth.CompleteEnrolPasskey(ctx, res.MFAToken, response, "ThinkPad", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if in.Session.Token == "" || len(codes) != RecoveryCodeCount {
		t.Fatalf("enrolled %+v, %d codes", in, len(codes))
	}
	if in.Session.MFAAt == nil || !slices.Equal(in.Session.AuthMethods.Strings(), []string{"pwd", "passkey"}) {
		t.Fatalf("session %+v", in.Session.AccessToken)
	}
	// The credential is theirs and the next sign-in is a second step.
	second, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil || !second.MFARequired || !slices.Contains(second.Methods, "passkey") {
		t.Fatalf("second login: %+v %v", second, err)
	}
	// And the token that sign-in carries is a second-step token, which the
	// enrolment routes do not accept.
	if _, err := f.auth.BeginEnrolPasskey(ctx, second.MFAToken); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("a second-step token started an enrolment: %v", err)
	}
}

// An expired enrolment challenge resolves on nothing.
func TestEnrolmentChallengeExpires(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	f.requireMFALevel(t, MFAEveryone)

	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil || !res.MFAEnrollmentRequired {
		t.Fatalf("login: %+v %v", res, err)
	}
	f.at = f.at.Add(MFAChallengeTTL + TOTPPeriod)
	if _, err := f.auth.BeginEnrolTOTP(ctx, res.MFAToken); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("expired: %v", err)
	}
}

// With admins, a member with no factor signs in normally and an administrator
// is asked to enrol.
func TestPolicyForAdminsOnly(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	f.requireMFALevel(t, MFAAdmins)

	member, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if member.MFAEnrollmentRequired || member.Session.Token == "" {
		t.Fatalf("a member was asked to enrol: %+v", member)
	}
	admin, err := f.auth.Login(ctx, "admin@example.com", "password1", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if !admin.MFAEnrollmentRequired || admin.Session.Token != "" {
		t.Fatalf("an administrator was not: %+v", admin)
	}
}

// Accepting an invitation is a login path like any other: under enforcement
// the new account enrols before it has a session.
func TestInvitationAcceptUnderPolicy(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.requireMFALevel(t, MFAEveryone)

	_, link, err := f.users.Invite(ctx, f.admin, InviteInput{Email: "dana@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	i := strings.LastIndex(link.URL, "/")
	res, err := f.users.Accept(ctx, link.URL[i+1:], "Dana", "Okafor", memberPassword, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	if !res.MFAEnrollmentRequired || res.Session.Token != "" {
		t.Fatalf("accepted %+v", res)
	}
	setup, err := f.auth.BeginEnrolTOTP(ctx, res.MFAToken)
	if err != nil {
		t.Fatal(err)
	}
	in, codes, err := f.auth.CompleteEnrolTOTP(ctx, res.MFAToken, f.codeFor(t, setup.Secret), testOrigin)
	if err != nil || in.Session.Token == "" || len(codes) != RecoveryCodeCount {
		t.Fatalf("enrolled %+v %v", in, err)
	}
}

// Under enforcement the last factor cannot be taken away; with the policy off
// it can, and an unfinished set-up always can.
func TestRemovingTheLastFactorUnderPolicy(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	f.enrol(t, c)
	f.requireMFALevel(t, MFAEveryone)

	if err := f.auth.DeleteTOTP(ctx, c); !errors.Is(err, ErrMFARequiredByPolicy) {
		t.Fatalf("removed the last factor: %v", err)
	}
	// The policy applies to administrators only, so it no longer applies here.
	f.requireMFALevel(t, MFAAdmins)
	if err := f.auth.DeleteTOTP(ctx, c); err != nil {
		t.Fatal(err)
	}
	if status, err := f.auth.MFAStatus(ctx, c); err != nil || status.Enabled || status.RequiredByPolicy {
		t.Fatalf("status %+v %v", status, err)
	}
	// And it does apply to the administrator.
	if status, err := f.auth.MFAStatus(ctx, f.admin); err != nil || !status.RequiredByPolicy {
		t.Fatalf("the administrator's status %+v %v", status, err)
	}
	// An unconfirmed set-up is not a factor and is always removable.
	f.requireMFALevel(t, MFAEveryone)
	if _, err := f.auth.BeginTOTP(ctx, c); err != nil {
		t.Fatal(err)
	}
	if err := f.auth.DeleteTOTP(ctx, c); err != nil {
		t.Fatalf("an unconfirmed set-up: %v", err)
	}
}

// An administrator's reset: every factor gone, every session with it, the
// event recorded and the person told.
func TestResetMFA(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "smtp")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	f.enrol(t, c)
	f.requireMFALevel(t, MFAEveryone)

	if err := f.users.ResetMFA(ctx, f.admin, f.admin.User.ID); !errors.Is(err, ErrCannotModifySelf) {
		t.Fatalf("resetting your own: %v", err)
	}
	if err := f.users.ResetMFA(ctx, f.admin, uuid.New()); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("unknown user: %v", err)
	}
	if err := f.users.ResetMFA(ctx, f.admin, dana.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := f.st.GetAccessTokenByHash(ctx, c.Token.TokenHash); err != nil || got.RevokedAt == nil {
		t.Fatalf("the session survived: %+v %v", got, err)
	}
	status, err := f.auth.MFAStatus(ctx, c)
	if err != nil || status.Enabled || status.RecoveryCodesRemaining != 0 {
		t.Fatalf("factors left: %+v %v", status, err)
	}
	if !slicesContain(f.actions(), audit.UserMFAReset) {
		t.Fatalf("no reset event: %v", f.actions())
	}
	var notice bool
	for _, m := range f.sender.messages() {
		notice = notice || (slices.Contains(m.To, "dana@example.com") && strings.Contains(m.Subject, "Two-step"))
	}
	if !notice {
		t.Fatalf("no notice was sent: %+v", f.sender.messages())
	}

	// Under enforcement they enrol again at the next sign-in.
	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil || !res.MFAEnrollmentRequired {
		t.Fatalf("next login: %+v %v", res, err)
	}
}

// The server binary's own reset works on an address and records the server
// as the actor, for the administrator who cannot sign in to ask.
func TestResetMFAForEmail(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.enrol(t, f.admin)

	if _, err := f.users.ResetMFAFor(ctx, "nobody@example.com"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("unknown address: %v", err)
	}
	user, err := f.users.ResetMFAFor(ctx, " Admin@Example.com ")
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != f.admin.User.ID {
		t.Fatalf("reset %v", user.ID)
	}
	if status, err := f.auth.MFAStatus(ctx, f.admin); err != nil || status.Enabled {
		t.Fatalf("factors left: %+v %v", status, err)
	}
	var found bool
	for _, e := range f.sink.Events {
		if e.Action == audit.UserMFAReset {
			found = true
			if e.Actor.Type != audit.ActorServerCLI || e.Target == nil || e.Target.ID != user.ID {
				t.Fatalf("event %+v", e)
			}
		}
	}
	if !found {
		t.Fatalf("no reset event: %v", f.actions())
	}
}

// A password reset, an address change and a disable each take the person's
// half-finished sign-ins with the sessions they revoke.
func TestRevokingSessionsTakesTheChallenges(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	dana := f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)
	f.enrol(t, c)

	res, err := f.auth.Login(ctx, "dana@example.com", memberPassword, testOrigin)
	if err != nil || !res.MFARequired {
		t.Fatalf("login: %+v %v", res, err)
	}
	if _, err := f.users.IssueResetLink(ctx, f.admin, dana.ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.CompleteTOTP(ctx, res.MFAToken, "000000", testOrigin); !errors.Is(err, ErrMFATokenInvalid) {
		t.Fatalf("the half-finished sign-in survived the reset: %v", err)
	}
}

// requiredByPolicy on the account page follows the level and the person.
func TestMFAStatusRequiredByPolicy(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	f.accept(t, "dana@example.com", memberPassword)
	c := f.memberCaller(t)

	for _, tc := range []struct {
		level  RequireMFA
		member bool
		admin  bool
	}{
		{MFAOff, false, false},
		{MFAAdmins, false, true},
		{MFAEveryone, true, true},
	} {
		f.requireMFALevel(t, tc.level)
		member, err := f.auth.MFAStatus(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		admin, err := f.auth.MFAStatus(ctx, f.admin)
		if err != nil {
			t.Fatal(err)
		}
		if member.RequiredByPolicy != tc.member || admin.RequiredByPolicy != tc.admin {
			t.Fatalf("%s: member %v admin %v", tc.level, member.RequiredByPolicy, admin.RequiredByPolicy)
		}
	}
}

// A policy value nothing could have written through the API is an error
// rather than "off": a policy that is silently not applied is worse.
func TestUnreadablePolicyIsRefused(t *testing.T) {
	t.Parallel()
	f := newTestUsersWithKeys(t, "log")
	ctx := context.Background()
	if err := f.st.SetInstanceSetting(ctx, "requireMfa", []byte(`"sometimes"`)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.Login(ctx, "admin@example.com", "password1", testOrigin); err == nil {
		t.Fatal("a policy nobody can read was treated as off")
	}
	if _, err := f.users.InstanceSettings(ctx, ""); err == nil {
		t.Fatal("the settings read a level that is not one")
	}
}

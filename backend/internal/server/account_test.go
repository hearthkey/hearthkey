package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/mail"
)

// The account page's own record: the names and language a person changes
// about themselves, and what a display name does to how they are shown.
func TestAccountProfileAndLocale(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup()

	var acct api.AccountResponse
	res := s.call(http.MethodGet, "/api/v1/account", admin.Token, nil, &acct)
	if res.StatusCode != http.StatusOK || acct.User.Email != "admin@example.com" || deref(acct.User.InstanceRole) != "admin" {
		t.Fatalf("account: %d %+v", res.StatusCode, acct.User)
	}
	if acct.Locale != nil || acct.PendingEmail != nil || acct.PasswordChangedAt == nil {
		t.Fatalf("account %+v", acct)
	}
	if len(acct.Groups) != 0 || len(acct.Projects) != 0 {
		t.Fatalf("access %+v", acct)
	}

	res = s.call(http.MethodPatch, "/api/v1/account", admin.Token,
		map[string]any{"firstName": " Ada ", "displayName": "Ada L.", "locale": "pt-BR"}, &acct)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("patch: %d", res.StatusCode)
	}
	if acct.User.FirstName != "Ada" || acct.User.DisplayName != "Ada L." || acct.User.Name != "Ada L." {
		t.Fatalf("patched %+v", acct.User)
	}
	if acct.Locale == nil || *acct.Locale != "pt-BR" {
		t.Fatalf("locale %+v", acct.Locale)
	}
	// The language follows the person, not the browser, so it is on /auth/me.
	var me api.MeResponse
	s.call(http.MethodGet, "/api/v1/auth/me", admin.Token, nil, &me)
	if me.Locale == nil || *me.Locale != "pt-BR" || deref(me.InstanceRole.Value) != "admin" || me.PhotoURL != nil {
		t.Fatalf("me %+v", me)
	}

	// An empty display name and an empty locale clear them.
	res = s.call(http.MethodPatch, "/api/v1/account", admin.Token, map[string]any{"displayName": "", "locale": ""}, &acct)
	if res.StatusCode != http.StatusOK || acct.User.DisplayName != "" || acct.User.Name != "Ada Lovelace" || acct.Locale != nil {
		t.Fatalf("cleared: %d %+v", res.StatusCode, acct)
	}

	var bad httpx.ErrorResponse
	for _, tc := range []struct {
		body map[string]any
		code string
	}{
		{map[string]any{}, "nothing_to_change"},
		{map[string]any{"firstName": " "}, "first_name_empty"},
		{map[string]any{"lastName": strings.Repeat("l", 65)}, "last_name_too_long"},
		{map[string]any{"displayName": strings.Repeat("d", 65)}, "display_name_too_long"},
		{map[string]any{"locale": "not a locale"}, "locale_invalid"},
		{map[string]any{"locale": "en_US"}, "locale_invalid"},
	} {
		res = s.call(http.MethodPatch, "/api/v1/account", admin.Token, tc.body, &bad)
		errorCode(t, res, &bad, http.StatusBadRequest, tc.code)
	}
	// A refused patch changed nothing.
	s.call(http.MethodGet, "/api/v1/account", admin.Token, nil, &acct)
	if acct.User.FirstName != "Ada" || acct.User.LastName != "Lovelace" || acct.Locale != nil {
		t.Fatalf("a refused patch wrote something: %+v", acct.User)
	}
}

// recordingSender keeps what it was handed instead of touching a relay, and
// calls itself SMTP, which is what makes the Mailer consider itself
// configured.
type recordingSender struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (s *recordingSender) Send(_ context.Context, m mail.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, m)
	return nil
}

func (s *recordingSender) Transport() string { return "smtp" }

func (s *recordingSender) messages() []mail.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]mail.Message(nil), s.sent...)
}

// newMailDBServer is newDBServer on an install that can send mail.
func newMailDBServer(t *testing.T) (*dbServer, *recordingSender) {
	t.Helper()
	sender := &recordingSender{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{PublicURL: "https://hearthkey.example"}
	return newDBServerOpts(t, cfg, Options{Mail: mail.NewMailer(sender, nil, log)}), sender
}

// The change-of-address routes over the wire: asked for with the current
// password, confirmed at the new address, withdrawn, and the old address
// signing in until the link is followed and not after.
func TestAccountEmailChangeRoutes(t *testing.T) {
	t.Parallel()
	s, sender := newMailDBServer(t)
	admin := s.setup()

	var bad httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/account/email", admin.Token,
		map[string]any{"newEmail": "new@example.com", "currentPassword": "wrong"}, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "current_password_incorrect")

	var pending api.PendingEmailChangeResponse
	res = s.call(http.MethodPost, "/api/v1/account/email", admin.Token,
		map[string]any{"newEmail": "new@example.com", "currentPassword": "password1"}, &pending)
	if res.StatusCode != http.StatusAccepted || pending.PendingEmail.Email != "new@example.com" {
		t.Fatalf("start: %d %+v", res.StatusCode, pending)
	}
	// The account says what is outstanding, and the address is unchanged.
	var acct api.AccountResponse
	s.call(http.MethodGet, "/api/v1/account", admin.Token, nil, &acct)
	if acct.User.Email != "admin@example.com" || acct.PendingEmail == nil || acct.PendingEmail.Email != "new@example.com" {
		t.Fatalf("account %+v", acct)
	}
	// The old address still signs in while the change is only pending.
	if _, res := s.login("password1"); res.StatusCode != http.StatusOK {
		t.Fatalf("old address before confirming: %d", res.StatusCode)
	}

	// A link that will not resolve says only that.
	res = s.call(http.MethodPost, "/api/v1/account/email:confirm", "", map[string]any{"token": "hke_nope"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "email_change_invalid")

	// Withdrawing voids the link the message carried.
	token := tokenInMessage(t, sender.messages(), "hke_")
	res = s.call(http.MethodDelete, "/api/v1/account/email", admin.Token, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("cancel: %d", res.StatusCode)
	}
	s.call(http.MethodGet, "/api/v1/account", admin.Token, nil, &acct)
	if acct.PendingEmail != nil {
		t.Fatalf("still pending after the cancel: %+v", acct.PendingEmail)
	}
	res = s.call(http.MethodPost, "/api/v1/account/email:confirm", "", map[string]any{"token": token}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "email_change_invalid")
	// Cancelling again answers the same way, so the control can always be there.
	if res := s.call(http.MethodDelete, "/api/v1/account/email", admin.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("second cancel: %d", res.StatusCode)
	}

	// Asked for again and confirmed this time. The link needs no session of
	// its own: whoever opens the message may be signed in nowhere.
	res = s.call(http.MethodPost, "/api/v1/account/email", admin.Token,
		map[string]any{"newEmail": "new@example.com", "currentPassword": "password1"}, &pending)
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("second start: %d", res.StatusCode)
	}
	token = tokenInMessage(t, sender.messages(), "hke_")
	res = s.call(http.MethodPost, "/api/v1/account/email:confirm", "", map[string]any{"token": token}, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("confirm: %d", res.StatusCode)
	}
	// The address is the login name, so every session signs in again.
	res = s.call(http.MethodGet, "/api/v1/auth/me", admin.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	var sess api.SessionResponse
	res = s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "new@example.com", Password: "password1"}, &sess)
	if res.StatusCode != http.StatusOK || sess.User.Email != "new@example.com" {
		t.Fatalf("new address after confirming: %d %+v", res.StatusCode, sess.User)
	}
	if _, res := s.login("password1"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old address after confirming: %d", res.StatusCode)
	}
}

// tokenInMessage pulls the token with this prefix out of the last message
// that carries one.
func tokenInMessage(t *testing.T, msgs []mail.Message, prefix string) string {
	t.Helper()
	for i := len(msgs) - 1; i >= 0; i-- {
		if j := strings.Index(msgs[i].Text, prefix); j >= 0 {
			token := msgs[i].Text[j:]
			if k := strings.IndexAny(token, " \n\t"); k >= 0 {
				token = token[:k]
			}
			return token
		}
	}
	t.Fatalf("no %s token in %d messages", prefix, len(msgs))
	return ""
}

// With no SMTP host the field is read-only: there is no way to prove a new
// address, and an administrator changes it instead.
func TestAccountEmailChangeNeedsMail(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup()
	var bad httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/account/email", admin.Token,
		map[string]any{"newEmail": "new@example.com", "currentPassword": "password1"}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "mail_not_configured")
}

// sessionKeys is every key a session row may carry. The test below compares
// the JSON as it goes over the wire against this list, so a field that leaks
// something derived from the token — the token itself, or its hash — fails
// here rather than in someone's browser.
var sessionKeys = []string{
	"authMethods", "createdAt", "createdFrom", "current", "expiresAt",
	"id", "kind", "label", "lastUsedAt", "userAgent",
}

// sessionRows returns the sessions as raw JSON objects, so the test can look
// at the keys and not only at the fields this package happens to decode.
func (s *dbServer) sessionRows(token string) []map[string]any {
	s.t.Helper()
	var raw struct {
		Sessions []map[string]any `json:"sessions"`
	}
	res := s.call(http.MethodGet, "/api/v1/account/sessions", token, nil, &raw)
	if res.StatusCode != http.StatusOK {
		s.t.Fatalf("list sessions: status %d", res.StatusCode)
	}
	return raw.Sessions
}

// Two sessions, one revoked from the other: the revoked one stops working at
// once, revoke-others keeps the one it was asked from, and no row ever
// carries a token or a hash.
func TestAccountSessionsListAndRevoke(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	first := s.setup()
	second, res := s.login("password1")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("second login: %d", res.StatusCode)
	}

	rows := s.sessionRows(second.Token)
	if len(rows) != 2 {
		t.Fatalf("%d sessions, want 2", len(rows))
	}
	for _, row := range rows {
		got := make([]string, 0, len(row))
		for k := range row {
			got = append(got, k)
		}
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(sessionKeys, ",") {
			t.Fatalf("session keys %v, want %v", got, sessionKeys)
		}
	}

	var list api.SessionListResponse
	s.call(http.MethodGet, "/api/v1/account/sessions", second.Token, nil, &list)
	var current, other api.AccountSessionResponse
	for _, row := range list.Sessions {
		if row.Current {
			current = row
		} else {
			other = row
		}
	}
	if current.ID == "" || other.ID == "" || current.Kind != "browser" {
		t.Fatalf("sessions %+v", list.Sessions)
	}
	// The user agent and address of the login are what describes a session,
	// beside what that login proved: a password and, here, nothing else.
	if current.CreatedFrom == "" || strings.Join(current.AuthMethods, ",") != "pwd" || current.Label != "" {
		t.Fatalf("current session %+v", current)
	}

	// Revoking the other one is immediate: its next request is a 401.
	res = s.call(http.MethodDelete, "/api/v1/account/sessions/"+other.ID, second.Token, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke: %d", res.StatusCode)
	}
	var bad httpx.ErrorResponse
	res = s.call(http.MethodGet, "/api/v1/auth/me", first.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	if rows := s.sessionRows(second.Token); len(rows) != 1 {
		t.Fatalf("%d sessions after revoking one", len(rows))
	}

	// Revoking it again, and anything that is not a live session of this
	// user, answer the same code and say nothing about which it was.
	for _, id := range []string{other.ID, uuid.NewString(), "not-a-uuid"} {
		res = s.call(http.MethodDelete, "/api/v1/account/sessions/"+id, second.Token, nil, &bad)
		errorCode(t, res, &bad, http.StatusNotFound, "session_not_found")
	}

	// Signing out everywhere else keeps this session, whatever else goes.
	third, _ := s.login("password1")
	var revoked api.RevokedSessionsResponse
	res = s.call(http.MethodPost, "/api/v1/account/sessions:revoke-others", second.Token, nil, &revoked)
	if res.StatusCode != http.StatusOK || revoked.Revoked != 1 {
		t.Fatalf("revoke others: %d %+v", res.StatusCode, revoked)
	}
	res = s.call(http.MethodGet, "/api/v1/auth/me", third.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusUnauthorized, "unauthorized")
	if res := s.call(http.MethodGet, "/api/v1/auth/me", second.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("the calling session was revoked: %d", res.StatusCode)
	}
}

// One person's sessions are not another's: revoking by id answers the same
// not-found as an id that never existed.
func TestAccountSessionsAreNotAnotherPersonsBusiness(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup()
	_, danaToken := s.member(admin.Token)

	rows := s.sessionRows(danaToken)
	if len(rows) != 1 {
		t.Fatalf("dana sees %d sessions", len(rows))
	}
	var list api.SessionListResponse
	s.call(http.MethodGet, "/api/v1/account/sessions", admin.Token, nil, &list)
	if len(list.Sessions) != 1 {
		t.Fatalf("the administrator sees %d sessions", len(list.Sessions))
	}
	var bad httpx.ErrorResponse
	res := s.call(http.MethodDelete, "/api/v1/account/sessions/"+list.Sessions[0].ID, danaToken, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "session_not_found")
	if res := s.call(http.MethodGet, "/api/v1/auth/me", admin.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatal("someone else's revoke went through")
	}
}

// A CLI login waiting for a decision belongs to nobody, so it is listed to
// nobody: not to the instance's administrator, not to anyone else. It is not
// a session, so revoking its id says there is none, and it is denied by the id
// the CLI's link carries. Once approved it is a session of the approver's, and
// is listed as one.
func TestAccountSessionsNeverListPendingCLILogins(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup()
	_, member := s.member(admin.Token)

	start := func(label string) api.CLILoginStartResponse {
		t.Helper()
		var out api.CLILoginStartResponse
		if res := s.call(http.MethodPost, "/api/v1/auth/cli", "", map[string]any{"label": label}, &out); res.StatusCode != http.StatusCreated {
			t.Fatalf("start cli login: %d", res.StatusCode)
		}
		return out
	}
	denied, approved := start("erik@thinkpad"), start("dana@laptop")
	for name, token := range map[string]string{"admin": admin.Token, "member": member} {
		for _, row := range s.sessionRows(token) {
			if row["id"] == denied.ID || row["id"] == approved.ID {
				t.Fatalf("%s is shown a pending login: %+v", name, row)
			}
		}
	}

	// It is not a session: revoking it says so.
	var bad httpx.ErrorResponse
	res := s.call(http.MethodDelete, "/api/v1/account/sessions/"+denied.ID, admin.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "session_not_found")
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+denied.ID+"/deny", admin.Token, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("deny: %d", res.StatusCode)
	}

	// Approving it makes it the approver's session, and only theirs.
	res = s.call(http.MethodPost, "/api/v1/auth/cli/"+approved.ID+"/approve", member, map[string]any{"userCode": approved.UserCode}, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("approve: %d", res.StatusCode)
	}
	var cli map[string]any
	for _, row := range s.sessionRows(member) {
		if row["kind"] == "cli" {
			cli = row
		}
	}
	if cli == nil || cli["label"] != "dana@laptop" || cli["current"] != false {
		t.Fatalf("the approved login in the approver's list: %+v", s.sessionRows(member))
	}
	for _, row := range s.sessionRows(admin.Token) {
		if row["kind"] == "cli" {
			t.Fatalf("somebody else's approved login is listed: %+v", row)
		}
	}
}

// An identity has no account page: every route there is a user session's.
func TestAccountRoutesRefuseIdentities(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup()
	token := s.identityToken(admin.Token)

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/account"},
		{http.MethodPatch, "/api/v1/account"},
		{http.MethodGet, "/api/v1/account/sessions"},
		{http.MethodDelete, "/api/v1/account/sessions/" + uuid.NewString()},
		{http.MethodPost, "/api/v1/account/sessions:revoke-others"},
	} {
		var bad httpx.ErrorResponse
		res := s.call(tc.method, tc.path, token, nil, &bad)
		errorCode(t, res, &bad, http.StatusForbidden, "user_session_required")
	}
}

// identityToken creates an identity and logs it in, returning its token.
func (s *dbServer) identityToken(adminToken string) string {
	_, token := s.identity(adminToken)
	return token
}

// identity creates an identity and logs it in, returning its id and its
// token: the id is what a membership names.
func (s *dbServer) identity(adminToken string) (string, string) {
	s.t.Helper()
	var created struct {
		ID           string `json:"id"`
		ClientID     string `json:"clientId"`
		ClientSecret string `json:"clientSecret"`
	}
	res := s.call(http.MethodPost, "/api/v1/identities", adminToken, map[string]any{"name": "jellyfin"}, &created)
	if res.StatusCode != http.StatusCreated {
		s.t.Fatalf("create identity: %d", res.StatusCode)
	}
	var login struct {
		AccessToken string `json:"accessToken"`
	}
	body, _ := json.Marshal(map[string]any{"clientId": created.ClientID, "clientSecret": created.ClientSecret})
	res = s.call(http.MethodPost, "/api/v1/auth/identity/login", "", string(body), &login)
	if res.StatusCode != http.StatusOK || login.AccessToken == "" {
		s.t.Fatalf("identity login: %d", res.StatusCode)
	}
	return created.ID, login.AccessToken
}

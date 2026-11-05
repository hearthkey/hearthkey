package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/crypto"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/kms"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

type dbServer struct {
	*httptest.Server
	pool *pgxpool.Pool
	t    *testing.T
	// logs collects the server's log lines; handlers write from other goroutines.
	logs *syncBuffer
	// forwardedFor, when set, is sent as X-Forwarded-For on every call.
	forwardedFor string
}

// syncBuffer is a bytes.Buffer safe for the server goroutines and the test.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *syncBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

func newDBServer(t *testing.T) *dbServer {
	t.Helper()
	return newDBServerWith(t, config.Config{})
}

// newDBServerWith is newDBServer under a specific configuration.
func newDBServerWith(t *testing.T, cfg config.Config) *dbServer {
	t.Helper()
	return newDBServerOpts(t, cfg, Options{})
}

// newDBServerOpts is newDBServerWith plus the seams main wires: an audit
// sink, a mailer, request metrics.
func newDBServerOpts(t *testing.T, cfg config.Config, opts Options) *dbServer {
	t.Helper()
	pool := testdb.Open(t)
	logs := &syncBuffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	root, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	ring, err := kms.Load(context.Background(), store.New(pool), root, log)
	if err != nil {
		t.Fatal(err)
	}
	opts.AuthTuning = fastAuth()
	h := New(cfg, pool, ring, log, opts)
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return &dbServer{Server: ts, pool: pool, t: t, logs: logs}
}

// fastAuth is what every database-backed test server runs with: cheap
// password hashes, and backoff delays that are computed and reported but
// not slept, so a test of the limiter's answers does not sit out its delays.
func fastAuth() *auth.Tuning {
	return &auth.Tuning{CheapHashes: true, Sleep: func(context.Context, time.Duration) error { return nil }}
}

// call sends a JSON request and decodes the response into out when non-nil.
func (s *dbServer) call(method, path, token string, body any, out any) *http.Response {
	s.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if str, ok := body.(string); ok {
			buf.WriteString(str)
		} else if err := json.NewEncoder(&buf).Encode(body); err != nil {
			s.t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, s.URL+path, &buf)
	if err != nil {
		s.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if s.forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", s.forwardedFor)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(res.Body)
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			s.t.Fatalf("%s %s: decode %q: %v", method, path, raw, err)
		}
	}
	return res
}

func (s *dbServer) setup() api.SessionResponse {
	s.t.Helper()
	var sess api.SessionResponse
	res := s.call(http.MethodPost, "/api/v1/setup", "", api.SetupRequest{Email: "admin@example.com", Password: "password1", FirstName: "Ada", LastName: "Lovelace"}, &sess)
	if res.StatusCode != http.StatusCreated {
		s.t.Fatalf("setup: status %d", res.StatusCode)
	}
	return sess
}

func (s *dbServer) login(password string) (api.SessionResponse, *http.Response) {
	s.t.Helper()
	var sess api.SessionResponse
	res := s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "admin@example.com", Password: password}, &sess)
	return sess, res
}

func errorCode(t *testing.T, res *http.Response, body *httpx.ErrorResponse, want int, code string) {
	t.Helper()
	if res.StatusCode != want || body.Error.Code != code {
		t.Fatalf("status %d code %q, want %d %q", res.StatusCode, body.Error.Code, want, code)
	}
}

func TestAuthRoutesWithoutDatabase(t *testing.T) {
	ts := newTestServer(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/setup"},
		{http.MethodPost, "/api/v1/auth/login"},
		{http.MethodGet, "/api/v1/auth/me"},
	} {
		req, _ := http.NewRequest(tc.method, ts.URL+tc.path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("%s %s: status %d, want 503", tc.method, tc.path, res.StatusCode)
		}
	}
}

// A server started with HEARTHKEY_REQUIRE_SETUP_TOKEN says so on the status
// route and refuses to make the first account without the token, so no
// stranger claims an instance that is reachable before its owner opens it.
func TestSetupTokenRequired(t *testing.T) {
	t.Parallel()
	root, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{RootKey: root, RequireSetupToken: true}
	s := newDBServerWith(t, cfg)

	var st api.StatusResponse
	s.call(http.MethodGet, "/api/v1/status", "", nil, &st)
	if !st.SetupRequired || !st.SetupTokenRequired {
		t.Fatalf("status %+v", st)
	}

	req := api.SetupRequest{Email: "admin@example.com", Password: "password1", FirstName: "Ada", LastName: "Lovelace"}
	var denied httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/setup", "", req, &denied)
	errorCode(t, res, &denied, http.StatusUnauthorized, "setup_token_invalid")
	req.SetupToken = "hks_wrong"
	res = s.call(http.MethodPost, "/api/v1/setup", "", req, &denied)
	errorCode(t, res, &denied, http.StatusUnauthorized, "setup_token_invalid")
	if denied.Error.Params != nil {
		t.Fatalf("the refusal carries params: %v", denied.Error.Params)
	}

	req.SetupToken = cfg.SetupToken()
	if req.SetupToken != crypto.SetupToken(root) {
		t.Fatalf("SetupToken() = %q, not the derivation an operator computes", req.SetupToken)
	}
	var sess api.SessionResponse
	res = s.call(http.MethodPost, "/api/v1/setup", "", req, &sess)
	if res.StatusCode != http.StatusCreated || sess.User.Email != "admin@example.com" {
		t.Fatalf("setup with the right token: %d %+v", res.StatusCode, sess)
	}

	s.call(http.MethodGet, "/api/v1/status", "", nil, &st)
	if st.SetupRequired {
		t.Fatal("setupRequired still true")
	}
}

func TestSetupOnceAndStatus(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)

	var st api.StatusResponse
	s.call(http.MethodGet, "/api/v1/status", "", nil, &st)
	if !st.SetupRequired {
		t.Fatal("setupRequired false on an empty database")
	}

	var bad httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/setup", "", api.SetupRequest{Email: "nope", Password: "password1"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "email_invalid")
	res = s.call(http.MethodPost, "/api/v1/setup", "", `{"email": "a@b", "password": `, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "body_malformed")
	if bad.Error.Message != "request body is not valid JSON" {
		t.Fatalf("the JSON library's text leaked: %q", bad.Error.Message)
	}

	sess := s.setup()
	if sess.Token == "" || sess.User.Email != "admin@example.com" || sess.User.FirstName != "Ada" || sess.User.LastName != "Lovelace" || sess.User.DisplayName != "" {
		t.Fatalf("session %+v", sess)
	}
	if ttl := time.Until(sess.ExpiresAt.Time()); ttl < auth.SessionTTL-time.Minute || ttl > auth.SessionTTL {
		t.Fatalf("expiry %s", ttl)
	}

	var conflict httpx.ErrorResponse
	res = s.call(http.MethodPost, "/api/v1/setup", "", api.SetupRequest{Email: "b@example.com", Password: "password1", FirstName: "B", LastName: "C"}, &conflict)
	errorCode(t, res, &conflict, http.StatusConflict, "setup_complete")
	// Both names are required and checked before anything else is touched.
	var missing httpx.ErrorResponse
	res = s.call(http.MethodPost, "/api/v1/setup", "", api.SetupRequest{Email: "c@example.com", Password: "password1", LastName: "C"}, &missing)
	errorCode(t, res, &missing, http.StatusBadRequest, "first_name_empty")
	res = s.call(http.MethodPost, "/api/v1/setup", "", api.SetupRequest{Email: "c@example.com", Password: "password1", FirstName: "B", LastName: " "}, &missing)
	errorCode(t, res, &missing, http.StatusBadRequest, "last_name_empty")

	s.call(http.MethodGet, "/api/v1/status", "", nil, &st)
	if st.SetupRequired {
		t.Fatal("setupRequired still true")
	}

	// Timestamps are RFC 3339 with exactly three fractional digits.
	var raw map[string]json.RawMessage
	s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "admin@example.com", Password: "password1"}, &raw)
	if ts := string(raw["expiresAt"]); len(ts) != len(`"2026-09-09T12:00:00.000Z"`) || !strings.HasSuffix(ts, `Z"`) {
		t.Fatalf("expiresAt %s", ts)
	}
}

func TestLoginLogoutMe(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	s.setup()

	var unauth httpx.ErrorResponse
	_, res := s.login("wrong")
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d", res.StatusCode)
	}

	sess, res := s.login("password1")
	if res.StatusCode != http.StatusOK || sess.Token == "" {
		t.Fatalf("login: %d %+v", res.StatusCode, sess)
	}

	var me api.MeResponse
	res = s.call(http.MethodGet, "/api/v1/auth/me", sess.Token, nil, &me)
	if res.StatusCode != http.StatusOK || me.Type != model.PrincipalUser || me.ID != sess.User.ID || me.Name != "Ada Lovelace" || me.Email != "admin@example.com" || me.ClientID != "" {
		t.Fatalf("me: %d %+v", res.StatusCode, me)
	}

	for _, header := range []string{"", "Bearer", "Basic abc", "Bearer nope"} {
		req, _ := http.NewRequest(http.MethodGet, s.URL+"/api/v1/auth/me", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = json.NewDecoder(res.Body).Decode(&unauth)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized || unauth.Error.Code != "unauthorized" || res.Header.Get("WWW-Authenticate") == "" {
			t.Errorf("header %q: status %d code %q", header, res.StatusCode, unauth.Error.Code)
		}
	}

	res = s.call(http.MethodPost, "/api/v1/auth/logout", sess.Token, nil, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", res.StatusCode)
	}
	res = s.call(http.MethodGet, "/api/v1/auth/me", sess.Token, nil, &unauth)
	errorCode(t, res, &unauth, http.StatusUnauthorized, "unauthorized")
}

func TestLogoutEverywhere(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	s.setup()
	first, _ := s.login("password1")
	second, _ := s.login("password1")
	if res := s.call(http.MethodPost, "/api/v1/auth/logout", first.Token, api.LogoutRequest{Everywhere: true}, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("logout everywhere: %d", res.StatusCode)
	}
	var body httpx.ErrorResponse
	for _, tok := range []string{first.Token, second.Token} {
		res := s.call(http.MethodGet, "/api/v1/auth/me", tok, nil, &body)
		errorCode(t, res, &body, http.StatusUnauthorized, "unauthorized")
	}
}

func TestExpiredTokenIsRejected(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	sess := s.setup()
	st := store.New(s.pool)
	ctx := context.Background()
	tok, hash, _ := auth.NewToken()
	user, err := st.GetUserByEmail(ctx, "admin@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertAccessToken(ctx, store.NewAccessToken{TokenHash: hash,
		Principal: model.Principal{Type: model.PrincipalUser, ID: user.ID}, Kind: model.TokenBrowser,
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	var body httpx.ErrorResponse
	res := s.call(http.MethodGet, "/api/v1/auth/me", tok, nil, &body)
	errorCode(t, res, &body, http.StatusUnauthorized, "unauthorized")
	if res := s.call(http.MethodGet, "/api/v1/auth/me", sess.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("live token: %d", res.StatusCode)
	}
}

// Past five failures a wrong password answers 429 with Retry-After, and the
// right password still gets in: the limit slows guessing, it never locks
// the account.
func TestLoginBackoff(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	s.setup()
	for range 5 {
		if _, res := s.login("wrong"); res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status %d", res.StatusCode)
		}
	}
	var body httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "admin@example.com", Password: "wrong"}, &body)
	errorCode(t, res, &body, http.StatusTooManyRequests, "rate_limited")
	retryAfter := res.Header.Get("Retry-After")
	if retryAfter == "" {
		t.Fatal("no Retry-After header")
	}
	if fmt.Sprint(body.Error.Params["retryAfter"]) != retryAfter {
		t.Fatalf("params %+v do not match Retry-After %q", body.Error.Params, retryAfter)
	}
	if _, res := s.login("password1"); res.StatusCode != http.StatusOK {
		t.Fatalf("right password under backoff: %d", res.StatusCode)
	}
}

// An address that keeps failing on any credential is refused before the
// password is checked, and only that address. X-Forwarded-For names the
// address only when the peer is a trusted proxy.
func TestLoginAddressBudget(t *testing.T) {
	t.Parallel()
	trusted, err := httpx.ParseTrustedProxies("private")
	if err != nil {
		t.Fatal(err)
	}
	s := newDBServerWith(t, config.Config{TrustedProxies: trusted})
	s.setup()
	s.forwardedFor = "198.51.100.7"
	// Malformed emails fail without a hash and count against the address.
	for range 50 {
		if res := s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "not-an-email", Password: "x"}, nil); res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status %d", res.StatusCode)
		}
	}
	var body httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "admin@example.com", Password: "password1"}, &body)
	errorCode(t, res, &body, http.StatusTooManyRequests, "rate_limited")
	if res.Header.Get("Retry-After") == "" {
		t.Fatal("no Retry-After header")
	}
	s.forwardedFor = "198.51.100.8"
	if _, res := s.login("password1"); res.StatusCode != http.StatusOK {
		t.Fatalf("other address: %d", res.StatusCode)
	}

	// With no trusted proxies the header is ignored and the peer is the
	// address, so spoofing it neither evades the budget nor frames anyone.
	s = newDBServer(t)
	s.setup()
	for i := range 50 {
		s.forwardedFor = fmt.Sprintf("203.0.113.%d", i+1)
		if res := s.call(http.MethodPost, "/api/v1/auth/login", "", api.LoginRequest{Email: "not-an-email", Password: "x"}, nil); res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status %d", res.StatusCode)
		}
	}
	s.forwardedFor = "203.0.113.99"
	if _, res := s.login("password1"); res.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("untrusted header changed the address: %d", res.StatusCode)
	}
}

func TestChangePassword(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	s.setup()
	keep, _ := s.login("password1")
	other, _ := s.login("password1")

	var body httpx.ErrorResponse
	res := s.call(http.MethodPut, "/api/v1/auth/password", keep.Token, api.ChangePasswordRequest{CurrentPassword: "nope", NewPassword: "password2"}, &body)
	errorCode(t, res, &body, http.StatusUnauthorized, "current_password_incorrect")
	res = s.call(http.MethodPut, "/api/v1/auth/password", keep.Token, api.ChangePasswordRequest{CurrentPassword: "password1", NewPassword: "short"}, &body)
	errorCode(t, res, &body, http.StatusBadRequest, "password_weak")

	res = s.call(http.MethodPut, "/api/v1/auth/password", keep.Token, api.ChangePasswordRequest{CurrentPassword: "password1", NewPassword: "password2"}, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("change: %d", res.StatusCode)
	}
	if res := s.call(http.MethodGet, "/api/v1/auth/me", keep.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("calling session: %d", res.StatusCode)
	}
	if res := s.call(http.MethodGet, "/api/v1/auth/me", other.Token, nil, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("other session: %d", res.StatusCode)
	}
	if _, res := s.login("password1"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password: %d", res.StatusCode)
	}
	if _, res := s.login("password2"); res.StatusCode != http.StatusOK {
		t.Fatalf("new password: %d", res.StatusCode)
	}
}

func TestChangePasswordBackoff(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	s.setup()
	sess, _ := s.login("password1")
	for range 5 {
		res := s.call(http.MethodPut, "/api/v1/auth/password", sess.Token, api.ChangePasswordRequest{CurrentPassword: "wrong", NewPassword: "password2"}, nil)
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status %d", res.StatusCode)
		}
	}
	var body httpx.ErrorResponse
	res := s.call(http.MethodPut, "/api/v1/auth/password", sess.Token, api.ChangePasswordRequest{CurrentPassword: "wrong", NewPassword: "password2"}, &body)
	errorCode(t, res, &body, http.StatusTooManyRequests, "rate_limited")
	if res.Header.Get("Retry-After") == "" {
		t.Fatal("no Retry-After header")
	}
	// The budget is the login budget, and a failed attempt changes nothing.
	if res := s.call(http.MethodGet, "/api/v1/auth/me", sess.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("calling session: %d", res.StatusCode)
	}
	res = s.call(http.MethodPut, "/api/v1/auth/password", sess.Token, api.ChangePasswordRequest{CurrentPassword: "password1", NewPassword: "password2"}, nil)
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("right current password under backoff: %d", res.StatusCode)
	}
	if _, res := s.login("password2"); res.StatusCode != http.StatusOK {
		t.Fatalf("new password: %d", res.StatusCode)
	}
}

// Identity tokens authenticate but may not use user-only routes. Identity
// login itself arrives with the identities step; here the row and token are
// inserted directly.
func TestIdentityTokenIsForbiddenFromUserRoutes(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	s.setup()
	ctx := context.Background()
	var identityID string
	err := s.pool.QueryRow(ctx,
		"INSERT INTO identities (name, client_secret_hash) VALUES ('jellyfin', '$h') RETURNING id::text").Scan(&identityID)
	if err != nil {
		t.Fatal(err)
	}
	tok, hash, _ := auth.NewToken()
	st := store.New(s.pool)
	var id model.Identity
	if _, err := s.pool.Exec(ctx, "SELECT 1"); err != nil {
		t.Fatal(err)
	}
	if err := s.pool.QueryRow(ctx, "SELECT id FROM identities WHERE name = 'jellyfin'").Scan(&id.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertAccessToken(ctx, store.NewAccessToken{TokenHash: hash,
		Principal: model.Principal{Type: model.PrincipalIdentity, ID: id.ID}, Kind: model.TokenIdentity,
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	var me api.MeResponse
	res := s.call(http.MethodGet, "/api/v1/auth/me", tok, nil, &me)
	if res.StatusCode != http.StatusOK || me.Type != model.PrincipalIdentity || me.Name != "jellyfin" || me.Email != "" || me.ClientID == "" {
		t.Fatalf("me: %d %+v", res.StatusCode, me)
	}
	var body httpx.ErrorResponse
	res = s.call(http.MethodPut, "/api/v1/auth/password", tok, api.ChangePasswordRequest{CurrentPassword: "a", NewPassword: "password2"}, &body)
	errorCode(t, res, &body, http.StatusForbidden, "user_session_required")
	if res := s.call(http.MethodPost, "/api/v1/auth/logout", tok, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("identity logout: %d", res.StatusCode)
	}
}

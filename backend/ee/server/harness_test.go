package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238 is HMAC-SHA1, and the test computes what an authenticator would
	"encoding/base32"
	"encoding/binary"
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

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	eeorgs "github.com/hearthkey/hearthkey-backend/ee/organizations"
	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/config"
	"github.com/hearthkey/hearthkey-backend/internal/crypto"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/kms"
	"github.com/hearthkey/hearthkey-backend/internal/license"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/server"
	"github.com/hearthkey/hearthkey-backend/internal/store"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
)

// testLicense is a licence whose one feature a test turns on and off.
type testLicense struct {
	mu      sync.Mutex
	enabled bool
}

func (l *testLicense) set(on bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.enabled = on
}

func (l *testLicense) Held() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.enabled
}

func (l *testLicense) OrganizationsEnabled() bool { return l.Held() }

func (l *testLicense) Status(context.Context) (license.Status, error) {
	if l.Held() {
		return license.Status{State: license.StateLicensed, Features: license.FeaturesOf(l)}, nil
	}
	return license.Status{State: license.StateLapsed, Features: license.FeaturesOf(l)}, nil
}

func (l *testLicense) Install(context.Context, license.Actor, string) (license.Status, error) {
	return license.Status{}, license.ErrRequired
}

func (l *testLicense) Remove(ctx context.Context, _ license.Actor) (license.Status, error) {
	return l.Status(ctx)
}

func (l *testLicense) CheckIn(ctx context.Context, _ license.Actor) (license.Status, error) {
	return l.Status(ctx)
}

// syncBuffer is a log destination the server and the test share.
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

// env is the whole server as main wires it, organizations included, over a
// test database, with a licence the test controls.
type env struct {
	*httptest.Server
	t    *testing.T
	db   *pgxpool.Pool
	st   *store.Store
	lic  *testLicense
	orgs *eeorgs.Service
	logs *syncBuffer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	lic := &testLicense{enabled: true}
	e := newEnvWith(t, func(*store.Store, *kms.Ring, *slog.Logger) license.Manager { return lic })
	e.lic = lic
	return e
}

// newEnvWith is newEnv with the licence the server runs on built by licence,
// from the store and the key ring it runs on, as main builds it.
func newEnvWith(t *testing.T, licence func(*store.Store, *kms.Ring, *slog.Logger) license.Manager) *env {
	t.Helper()
	pool := testdb.Open(t)
	logs := &syncBuffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	root, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	st := store.New(pool)
	ring, err := kms.Load(context.Background(), st, root, log)
	if err != nil {
		t.Fatal(err)
	}
	lic := licence(st, ring, log)
	orgs := eeorgs.New(eeorgs.Options{Store: st, License: lic, Log: log})
	h := server.New(config.Config{}, pool, ring, log, server.Options{
		License: lic, Organizations: orgs, Extensions: []server.Extension{New(orgs, lic, log)},
	})
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return &env{Server: ts, t: t, db: pool, st: st, orgs: orgs, logs: logs}
}

// call sends a JSON request and decodes the response into out when non-nil.
func (e *env) call(method, path, token string, body any, out any) *http.Response {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, e.URL+path, &buf)
	if err != nil {
		e.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			e.t.Fatalf("%s %s: decode %q: %v", method, path, raw, err)
		}
	}
	return res
}

// want checks a refusal's status and code.
func (e *env) want(res *http.Response, body *httpx.ErrorResponse, status int, code string) {
	e.t.Helper()
	if res.StatusCode != status || body.Error.Code != code {
		e.t.Fatalf("%s %s: %d %q, want %d %q", res.Request.Method, res.Request.URL.Path, res.StatusCode, body.Error.Code, status, code)
	}
}

const adminPassword = "password1"

// person is somebody signed in: who they are and a session.
type person struct {
	ID    string
	Email string
	Token string
}

func (p person) principal() model.Principal {
	return model.Principal{Type: model.PrincipalUser, ID: uuid.MustParse(p.ID)}
}

// setup claims the instance; its first user administers it.
func (e *env) setup() person {
	e.t.Helper()
	var sess api.SessionResponse
	res := e.call(http.MethodPost, "/api/v1/setup", "", api.SetupRequest{Email: "admin@example.com", Password: adminPassword, FirstName: "Ada", LastName: "Lovelace"}, &sess)
	if res.StatusCode != http.StatusCreated {
		e.t.Fatalf("setup: %d", res.StatusCode)
	}
	return person{ID: sess.User.ID, Email: "admin@example.com", Token: sess.Token}
}

// invite brings in an instance-level member who has accepted and signed in.
func (e *env) invite(adminToken, email string) person {
	e.t.Helper()
	var inv api.InviteResponse
	if res := e.call(http.MethodPost, "/api/v1/users", adminToken, map[string]any{"email": email}, &inv); res.StatusCode != http.StatusCreated {
		e.t.Fatalf("invite %s: %d", email, res.StatusCode)
	}
	token := inv.Link[strings.LastIndex(inv.Link, "/")+1:]
	var sess api.SessionResponse
	res := e.call(http.MethodPost, "/api/v1/invitations/"+token+":accept", "",
		map[string]any{"firstName": "Grace", "lastName": "Hopper", "password": adminPassword}, &sess)
	if res.StatusCode != http.StatusOK || sess.Token == "" {
		e.t.Fatalf("accept %s: %d", email, res.StatusCode)
	}
	return person{ID: inv.User.ID, Email: email, Token: sess.Token}
}

// login is the password step for somebody, answering in any of its shapes.
func (e *env) login(email string) loginResult {
	e.t.Helper()
	var out loginResult
	if res := e.call(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"email": email, "password": adminPassword}, &out); res.StatusCode != http.StatusOK {
		e.t.Fatalf("login %s: %d", email, res.StatusCode)
	}
	return out
}

type loginResult struct {
	Token                 string `json:"token"`
	MFARequired           bool   `json:"mfaRequired"`
	MFAEnrollmentRequired bool   `json:"mfaEnrollmentRequired"`
	MFAToken              string `json:"mfaToken"`
}

// enrolTOTP sets an authenticator up on a session and returns its secret.
func (e *env) enrolTOTP(token string) []byte {
	e.t.Helper()
	var setup api.TOTPSetupResponse
	if res := e.call(http.MethodPost, "/api/v1/account/mfa/totp", token, nil, &setup); res.StatusCode != http.StatusOK {
		e.t.Fatalf("begin totp: %d", res.StatusCode)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(setup.Secret)
	if err != nil {
		e.t.Fatal(err)
	}
	if res := e.call(http.MethodPost, "/api/v1/account/mfa/totp:confirm", token,
		map[string]any{"code": totpCodeAt(secret, time.Now())}, nil); res.StatusCode != http.StatusOK {
		e.t.Fatalf("confirm totp: %d", res.StatusCode)
	}
	return secret
}

// signInWithTOTP is a whole sign-in with a second step.
func (e *env) signInWithTOTP(email string, secret []byte) string {
	e.t.Helper()
	first := e.login(email)
	if !first.MFARequired {
		e.t.Fatalf("password step for %s: %+v", email, first)
	}
	var second api.SecondStepResponse
	res := e.call(http.MethodPost, "/api/v1/auth/mfa/totp", "",
		map[string]any{"mfaToken": first.MFAToken, "code": totpCodeAt(secret, time.Now().Add(auth.TOTPPeriod))}, &second)
	if res.StatusCode != http.StatusOK || second.Token == "" {
		e.t.Fatalf("second step: %d", res.StatusCode)
	}
	return second.Token
}

func totpCodeAt(secret []byte, at time.Time) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(at.Unix()/int64(auth.TOTPPeriod/time.Second))) //nolint:gosec // a step is never negative
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1000000)
}

// organization creates one with the caller as its first administrator.
func (e *env) organization(token, slug string) api.OrganizationResponse {
	e.t.Helper()
	var out api.CreateOrganizationResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations", token, map[string]any{"name": slug}, &out); res.StatusCode != http.StatusCreated {
		e.t.Fatalf("create organization %s: %d", slug, res.StatusCode)
	}
	return out.Organization
}

// project creates an instance-level project, or one in an organization.
func (e *env) project(token, slug string, org *string) api.ProjectResponse {
	e.t.Helper()
	body := map[string]any{"name": slug}
	if org != nil {
		body["organizationId"] = *org
	}
	var p api.ProjectResponse
	if res := e.call(http.MethodPost, "/api/v1/projects", token, body, &p); res.StatusCode != http.StatusCreated {
		e.t.Fatalf("create project %s: %d", slug, res.StatusCode)
	}
	return p
}

// grantRole gives a principal an organization role straight in the store:
// organization memberships have no routes of their own yet.
func (e *env) grantRole(orgID string, subject model.Subject, role string) {
	e.t.Helper()
	if _, err := e.st.GrantOrganizationRole(context.Background(), uuid.MustParse(orgID), subject, role); err != nil {
		e.t.Fatal(err)
	}
}

// addMember gives a user a membership of a project with one role.
func (e *env) addMember(token, project, userID, role string) {
	e.t.Helper()
	res := e.call(http.MethodPost, "/api/v1/projects/"+project+"/memberships", token, map[string]any{
		"subject": map[string]any{"type": "user", "id": userID},
		"roles":   []map[string]any{{"role": role}},
	}, nil)
	if res.StatusCode != http.StatusCreated {
		e.t.Fatalf("add %s to %s: %d", userID, project, res.StatusCode)
	}
}

// age makes a session look as if it was signed in age ago and last used
// idle ago, which is what a cap on sessions judges.
func (e *env) age(token string, age, idle time.Duration) {
	e.t.Helper()
	tag, err := e.db.Exec(context.Background(),
		"UPDATE access_tokens SET created_at = now() - $2::interval, last_used_at = now() - $3::interval WHERE token_hash = $1",
		auth.HashToken(token), age.String(), idle.String())
	if err != nil || tag.RowsAffected() != 1 {
		e.t.Fatalf("age a session: %v %d", err, tag.RowsAffected())
	}
}

// ownedPerson is somebody Acme invited through its own route, who has
// accepted and signed in.
func (e *env) ownedPerson(token, email string) person {
	e.t.Helper()
	var inv api.OrganizationInviteResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/users", token, map[string]any{"email": email, "sendMail": false}, &inv); res.StatusCode != http.StatusCreated {
		e.t.Fatalf("invite %s into acme: %d", email, res.StatusCode)
	}
	return person{ID: inv.User.ID, Email: email, Token: e.accept(inv.Link, "Wile")}
}

// signIn is a whole sign-in with a password and no second step.
func (e *env) signIn(email string) string {
	e.t.Helper()
	got := e.login(email)
	if got.Token == "" {
		e.t.Fatalf("sign in %s: %+v", email, got)
	}
	return got.Token
}

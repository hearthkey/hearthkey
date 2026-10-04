package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	eelicense "github.com/hearthkey/hearthkey/backend/ee/license"
	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/kms"
	"github.com/hearthkey/hearthkey/backend/internal/license"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// licenceService is the private licence service as the server sees it: it
// signs a seven-day lease for whatever instance checks in while it is
// reachable, and answers nothing usable while it is not. Its clock is the one
// the server's licence reads, so a test can let weeks pass for the licence
// alone.
type licenceService struct {
	*httptest.Server
	mu        sync.Mutex
	now       time.Time
	reachable bool
	pub       ed25519.PublicKey
	priv      ed25519.PrivateKey
}

func newLicenceService(t *testing.T) *licenceService {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s := &licenceService{now: time.Now().UTC().Truncate(time.Second), reachable: true, pub: pub, priv: priv}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req eelicense.CheckInRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || r.URL.Path != eelicense.CheckInPath {
			http.Error(w, "unexpected request", http.StatusTeapot)
			return
		}
		s.mu.Lock()
		reachable, now := s.reachable, s.now
		s.mu.Unlock()
		if !reachable {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		lease, err := eelicense.Sign(eelicense.Lease{
			LicenseID: "lic_acme", InstanceID: req.InstanceID, Features: []string{"organizations"},
			SubscriptionEndsAt: now.Add(365 * 24 * time.Hour), ValidUntil: now.Add(7 * 24 * time.Hour), IssuedAt: now,
		}, priv)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(eelicense.CheckInAnswer{Lease: lease})
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *licenceService) clock() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now
}

// goDark makes the service unreachable and lets days pass for the licence.
func (s *licenceService) goDark(days int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reachable = false
	s.now = s.now.Add(time.Duration(days) * 24 * time.Hour)
}

// enrolAtSignIn is a sign-in that a two-step requirement walks through
// enrolment: the password step answers an enrolment challenge, an
// authenticator is set up on it, and confirming it issues the session.
func (e *env) enrolAtSignIn(email string) ([]byte, string) {
	e.t.Helper()
	first := e.login(email)
	if !first.MFAEnrollmentRequired || first.MFAToken == "" {
		e.t.Fatalf("%s was not walked through enrolment: %+v", email, first)
	}
	var setup api.TOTPSetupResponse
	if res := e.call(http.MethodPost, "/api/v1/auth/mfa/enroll/totp", "", map[string]any{"mfaToken": first.MFAToken}, &setup); res.StatusCode != http.StatusOK {
		e.t.Fatalf("begin enrolment: %d", res.StatusCode)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(setup.Secret)
	if err != nil {
		e.t.Fatal(err)
	}
	var done struct {
		Token string `json:"token"`
	}
	if res := e.call(http.MethodPost, "/api/v1/auth/mfa/enroll/totp:confirm", "",
		map[string]any{"mfaToken": first.MFAToken, "code": totpCodeAt(secret, time.Now())}, &done); res.StatusCode != http.StatusOK || done.Token == "" {
		e.t.Fatalf("confirm enrolment: %d", res.StatusCode)
	}
	return secret, done.Token
}

// enrolTOTPWithCodes is enrolTOTP that keeps the recovery codes the first
// factor earns.
func (e *env) enrolTOTPWithCodes(token string) ([]byte, []string) {
	e.t.Helper()
	var setup api.TOTPSetupResponse
	if res := e.call(http.MethodPost, "/api/v1/account/mfa/totp", token, nil, &setup); res.StatusCode != http.StatusOK {
		e.t.Fatalf("begin totp: %d", res.StatusCode)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(setup.Secret)
	if err != nil {
		e.t.Fatal(err)
	}
	var codes api.RecoveryCodesResponse
	if res := e.call(http.MethodPost, "/api/v1/account/mfa/totp:confirm", token,
		map[string]any{"code": totpCodeAt(secret, time.Now())}, &codes); res.StatusCode != http.StatusOK || len(codes.RecoveryCodes) == 0 {
		e.t.Fatalf("confirm totp: %d", res.StatusCode)
	}
	return secret, codes.RecoveryCodes
}

// signInWithRecoveryCode is a whole sign-in whose second step is a recovery
// code, for a second sign-in inside one authenticator step.
func (e *env) signInWithRecoveryCode(email, code string) string {
	e.t.Helper()
	first := e.login(email)
	var second api.SecondStepResponse
	if res := e.call(http.MethodPost, "/api/v1/auth/mfa/recovery", "", map[string]any{"mfaToken": first.MFAToken, "code": code}, &second); res.StatusCode != http.StatusOK || second.Token == "" {
		e.t.Fatalf("recovery sign-in: %d", res.StatusCode)
	}
	return second.Token
}

// The design's Done-when paragraph, as one story, on the licence client main
// wires in and a licence service that goes dark for 38 days.
func TestDoneWhen(t *testing.T) {
	svc := newLicenceService(t)
	var lic *eelicense.Client
	e := newEnvWith(t, func(st *store.Store, ring *kms.Ring, log *slog.Logger) license.Manager {
		lic = eelicense.New(eelicense.Options{
			Settings: st, Sealer: ring, Counter: st, Organizations: st.CountOrganizations, Log: log,
			ServiceURL: svc.URL, ServerVersion: "test", TrustedKeys: []ed25519.PublicKey{svc.pub},
			HTTPClient: svc.Client(), Now: svc.clock,
		})
		if err := lic.Load(context.Background()); err != nil {
			t.Fatal(err)
		}
		return lic
	})
	var bad httpx.ErrorResponse
	ada := e.setup() // the instance's administrator
	var status api.LicenseResponse
	if res := e.call(http.MethodPut, "/api/v1/instance/license", ada.Token, map[string]any{"key": "hk_acme"}, &status); res.StatusCode != http.StatusOK || status.State != "licensed" {
		t.Fatalf("install the licence: %d %+v", res.StatusCode, status)
	}

	// Acme, administered by a person it owns, invited as its first admin.
	var created api.CreateOrganizationResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations", ada.Token, map[string]any{
		"name": "Acme", "slug": "acme", "firstAdmin": map[string]any{"type": "email", "email": "boss@acme.example"}, "sendMail": false,
	}, &created); res.StatusCode != http.StatusCreated || created.Invite == nil {
		t.Fatalf("create acme: %d %+v", res.StatusCode, created)
	}
	acme := created.Organization
	boss := person{ID: created.Invite.User.ID, Email: "boss@acme.example", Token: e.accept(created.Invite.Link, "Boss")}
	// Ada joins to set up Acme's project and holds its secrets; Boss does not.
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme:join", ada.Token, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("join: %d", res.StatusCode)
	}
	e.project(ada.Token, "anvils", &acme.ID)
	e.project(ada.Token, "homelab", nil)
	e.putTZ(ada.Token, "anvils", "prod")
	e.putTZ(ada.Token, "anvils", "dev")
	e.want(e.call(http.MethodGet, "/api/v1/projects/anvils/environments/dev/secrets/TZ", boss.Token, nil, &bad), &bad, http.StatusNotFound, "project_not_found")

	// An Acme admin with no secret access invites a person and creates a
	// machine identity, both owned by Acme.
	var inv api.OrganizationInviteResponse
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/users", boss.Token, map[string]any{"email": "wile@acme.example", "sendMail": false}, &inv); res.StatusCode != http.StatusCreated ||
		inv.User.Organization == nil || inv.User.Organization.ID != acme.ID {
		t.Fatalf("invite wile: %d %+v", res.StatusCode, inv)
	}
	wile := person{ID: inv.User.ID, Email: "wile@acme.example", Token: e.accept(inv.Link, "Wile")}
	bot, botToken := e.identity(boss.Token, "deployer")
	if bot.Organization == nil || bot.Organization.ID != acme.ID {
		t.Fatalf("the identity is not Acme's: %+v", bot)
	}
	// Neither can be added to an instance-level project.
	for _, subject := range []map[string]any{{"type": "user", "id": wile.ID}, {"type": "identity", "id": bot.ID}} {
		e.want(e.call(http.MethodPost, "/api/v1/projects/homelab/memberships", ada.Token, map[string]any{"subject": subject, "roles": roleList("viewer")}, &bad),
			&bad, http.StatusBadRequest, "principal_out_of_scope")
	}

	// Grace is an instance-level person and an external member of Acme's
	// project; she also works in homelab.
	grace := e.invite(ada.Token, "grace@example.com")
	e.addMember(ada.Token, "anvils", grace.ID, "viewer")
	e.addMember(ada.Token, "homelab", grace.ID, "viewer")

	// Boss turns on requireMfa from a session with a second step (from a
	// password-only one it would lock Boss out, and is refused).
	e.want(e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", boss.Token, map[string]any{"requireMfa": "everyone"}, &bad),
		&bad, http.StatusForbidden, "mfa_required_by_organization")
	bossSecret := e.enrolTOTP(boss.Token)
	boss.Token = e.signInWithTOTP(boss.Email, bossSecret)
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", boss.Token, map[string]any{"requireMfa": "everyone"}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("require mfa: %d", res.StatusCode)
	}
	// Wile is walked through enrolment at his next sign-in.
	wileSecret, wileToken := e.enrolAtSignIn(wile.Email)
	// Grace is refused at Acme's projects until she signs in with a second
	// step, and nowhere else.
	e.want(e.call(http.MethodGet, "/api/v1/projects/anvils/environments", grace.Token, nil, &bad), &bad, http.StatusForbidden, "mfa_required_by_organization")
	if res := e.call(http.MethodGet, "/api/v1/projects/homelab/environments", grace.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("grace in homelab: %d", res.StatusCode)
	}
	graceSecret, graceCodes := e.enrolTOTPWithCodes(grace.Token)
	graceToken := e.signInWithTOTP(grace.Email, graceSecret)
	if res := e.call(http.MethodGet, "/api/v1/projects/anvils/environments", graceToken, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("grace with a second step: %d", res.StatusCode)
	}

	// Acme's eight-hour session cap refuses Grace's three-day-old session at
	// Acme's door and nowhere else.
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", boss.Token, map[string]any{"sessionMaxLifetime": 8 * 3600}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("session cap: %d", res.StatusCode)
	}
	e.age(graceToken, 72*time.Hour, 0)
	e.want(e.call(http.MethodGet, "/api/v1/projects/anvils/environments", graceToken, nil, &bad), &bad, http.StatusForbidden, "organization_session_expired")
	for _, path := range []string{"/api/v1/projects/homelab/environments", "/api/v1/auth/me"} {
		if res := e.call(http.MethodGet, path, graceToken, nil, nil); res.StatusCode != http.StatusOK {
			t.Fatalf("grace's old session at %s: %d", path, res.StatusCode)
		}
	}

	// A guardrail refuses an Acme identity reading prod even after a project
	// admin grants it directly.
	if res := e.call(http.MethodPost, "/api/v1/organizations/acme/guardrails", boss.Token, map[string]any{
		"slug": "prod-human-only", "appliesTo": "identities", "permissions": rawJSON(prodHumanOnly),
	}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("guardrail: %d", res.StatusCode)
	}
	// Ada is bound by Acme's two-step requirement too, at Acme's projects.
	e.want(e.call(http.MethodGet, "/api/v1/projects/anvils/memberships", ada.Token, nil, &bad), &bad, http.StatusForbidden, "mfa_required_by_organization")
	ada.Token = e.signInWithTOTP(ada.Email, e.enrolTOTP(ada.Token))
	e.addIdentity(ada.Token, "anvils", bot.ID, "admin")
	if got := e.readTZ(botToken, "anvils", "prod"); got != http.StatusForbidden {
		t.Fatalf("the identity read prod: %d", got)
	}
	if got := e.readTZ(botToken, "anvils", "dev"); got != http.StatusOK {
		t.Fatalf("the identity read dev: %d", got)
	}

	// An Acme member reads Acme's people and policy and nothing else.
	memberReads := func(token string) {
		t.Helper()
		// The people include who holds what among them.
		for _, path := range []string{"/organizations/acme/users", "/organizations/acme/policy", "/organizations/acme/guardrails", "/organizations/acme/memberships?type=user"} {
			if status, code := answer(e, http.MethodGet, path, token, nil); status != http.StatusOK {
				t.Fatalf("a member reading %s: %d %s", path, status, code)
			}
		}
		for _, path := range []string{"/organizations/acme/memberships?type=identity", "/organizations/acme/memberships?type=group",
			"/organizations/acme/roles", "/organizations/acme/groups"} {
			if status, code := answer(e, http.MethodGet, path, token, nil); status != http.StatusForbidden || code != "permission_denied" {
				t.Fatalf("a member reading %s: %d %s", path, status, code)
			}
		}
		var ids api.IdentityListResponse
		if res := e.call(http.MethodGet, "/api/v1/organizations/acme/identities", token, nil, &ids); res.StatusCode != http.StatusOK || ids.TotalCount != 0 {
			t.Fatalf("a member's identities: %d %+v", res.StatusCode, ids)
		}
		if status, code := answer(e, http.MethodPatch, "/organizations/acme/policy", token, map[string]any{"allowExternalMembers": false}); status != http.StatusForbidden || code != "permission_denied" {
			t.Fatalf("a member editing policy: %d %s", status, code)
		}
		if status, code := answer(e, http.MethodGet, "/projects/anvils/environments", token, nil); status != http.StatusNotFound || code != "project_not_found" {
			t.Fatalf("a member at Acme's project: %d %s", status, code)
		}
	}
	memberReads(wileToken)

	// The licence service goes dark for 38 days: the lease runs out, grace
	// passes, and the licence lapses.
	svc.goDark(38)
	if status, _ := answer(e, http.MethodPost, "/instance/license:check-in", ada.Token, nil); status != http.StatusBadGateway {
		t.Fatalf("check-in while dark: %d", status)
	}
	if res := e.call(http.MethodGet, "/api/v1/instance/license", ada.Token, nil, &status); res.StatusCode != http.StatusOK || status.State != "lapsed" || lic.OrganizationsEnabled() {
		t.Fatalf("after 38 days: %d %+v", res.StatusCode, status)
	}

	// All of that still holds.
	for _, subject := range []map[string]any{{"type": "user", "id": wile.ID}, {"type": "identity", "id": bot.ID}} {
		e.want(e.call(http.MethodPost, "/api/v1/projects/homelab/memberships", ada.Token, map[string]any{"subject": subject, "roles": roleList("viewer")}, &bad),
			&bad, http.StatusBadRequest, "principal_out_of_scope")
	}
	if first := e.login(wile.Email); !first.MFARequired {
		t.Fatalf("wile's sign-in asks no second step: %+v", first)
	}
	wileToken = e.signInWithTOTP(wile.Email, wileSecret)
	if first := e.login(grace.Email); !first.MFARequired {
		t.Fatalf("grace's sign-in asks no second step: %+v", first)
	}
	e.want(e.call(http.MethodGet, "/api/v1/projects/anvils/environments", grace.Token, nil, &bad), &bad, http.StatusForbidden, "mfa_required_by_organization")
	e.want(e.call(http.MethodGet, "/api/v1/projects/anvils/environments", graceToken, nil, &bad), &bad, http.StatusForbidden, "organization_session_expired")
	if res := e.call(http.MethodGet, "/api/v1/projects/homelab/environments", graceToken, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("lapsed, grace's old session in homelab: %d", res.StatusCode)
	}
	if res := e.call(http.MethodGet, "/api/v1/projects/anvils/environments", e.signInWithRecoveryCode(grace.Email, graceCodes[0]), nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("lapsed, grace with a fresh second step: %d", res.StatusCode)
	}
	botToken = e.identityLogin(bot)
	if got := e.readTZ(botToken, "anvils", "prod"); got != http.StatusForbidden {
		t.Fatalf("lapsed, the identity read prod: %d", got)
	}
	if got := e.readTZ(botToken, "anvils", "dev"); got != http.StatusOK {
		t.Fatalf("lapsed, the identity read dev: %d", got)
	}
	memberReads(wileToken)

	// And creating a second organization is refused with license_required.
	e.want(e.call(http.MethodPost, "/api/v1/organizations", ada.Token, map[string]any{"name": "Globex"}, &bad), &bad, http.StatusForbidden, "license_required")
	if bad.Error.Params["feature"] != "organizations" {
		t.Fatalf("params: %+v", bad.Error.Params)
	}
}

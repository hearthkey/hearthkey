package license

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/license"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// memSettings is instance_settings in memory.
type memSettings struct {
	mu       sync.Mutex
	instance uuid.UUID
	rows     map[string][]byte
}

func (m *memSettings) InstanceID(context.Context) (uuid.UUID, error) { return m.instance, nil }

func (m *memSettings) GetInstanceSetting(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.rows[key]
	if !ok {
		return nil, store.ErrNotFound
	}
	return v, nil
}

func (m *memSettings) SetInstanceSetting(_ context.Context, key string, value []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[key] = value
	return nil
}

func (m *memSettings) DeleteInstanceSettings(_ context.Context, keys ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range keys {
		delete(m.rows, k)
	}
	return nil
}

// fakeSealer stands in for the key ring: it reverses the bytes behind the
// associated data, and refuses to open under any other.
type fakeSealer struct{}

func (fakeSealer) Seal(ad string, value []byte) ([]byte, int, error) {
	out := append([]byte(ad+"|"), value...)
	slices.Reverse(out)
	return out, 1, nil
}

func (fakeSealer) Open(ad string, _ int, blob []byte) ([]byte, error) {
	b := slices.Clone(blob)
	slices.Reverse(b)
	prefix := []byte(ad + "|")
	if !bytes.HasPrefix(b, prefix) {
		return nil, errors.New("wrong associated data")
	}
	return b[len(prefix):], nil
}

type fakeCounter struct{}

func (fakeCounter) CountUsersByStatus(context.Context) (map[model.UserStatus]int, error) {
	return map[model.UserStatus]int{model.UserActive: 3, model.UserInvited: 1, model.UserDisabled: 1}, nil
}

func (fakeCounter) CountIdentities(context.Context) (int, error) { return 2, nil }

type fakeMetrics struct {
	mu         sync.Mutex
	outcomes   []string
	validUntil time.Time
}

func (f *fakeMetrics) RecordLicenseCheckIn(o string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.outcomes = append(f.outcomes, o)
}

func (f *fakeMetrics) SetLicenseLeaseValidUntil(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.validUntil = t
}

// stub is the licence service: it records every request and answers with
// whatever the test set.
type stub struct {
	*httptest.Server
	mu       sync.Mutex
	requests []map[string]any
	answer   func(req CheckInRequest) (int, any)
}

func newStub(t *testing.T) *stub {
	s := &stub{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != CheckInPath || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "unexpected request", http.StatusTeapot)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var loose map[string]any
		var req CheckInRequest
		if json.Unmarshal(raw, &loose) != nil || json.Unmarshal(raw, &req) != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		s.requests = append(s.requests, loose)
		answer := s.answer
		s.mu.Unlock()
		status, body := answer(req)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *stub) set(answer func(CheckInRequest) (int, any)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answer = answer
}

func (s *stub) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requests)
}

func (s *stub) last() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests[len(s.requests)-1]
}

// refuse answers a check-in with the service's error shape.
func refuse(status int, code string) func(CheckInRequest) (int, any) {
	return func(CheckInRequest) (int, any) {
		return status, map[string]any{"error": map[string]any{"code": code, "message": "refused"}}
	}
}

// harness is a client over memory, a stub service and a clock the test moves.
type harness struct {
	t        *testing.T
	settings *memSettings
	svc      *stub
	pub      ed25519.PublicKey
	priv     ed25519.PrivateKey
	sink     *audit.Memory
	metrics  *fakeMetrics
	now      time.Time
	client   *Client
	envKey   string
}

func newHarness(t *testing.T) *harness {
	h := &harness{
		t: t, settings: &memSettings{instance: uuid.New(), rows: map[string][]byte{}},
		svc: newStub(t), sink: &audit.Memory{}, metrics: &fakeMetrics{},
		now: time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC),
	}
	h.pub, h.priv = newKey(t)
	h.svc.set(h.issue)
	h.client = h.newClient()
	return h
}

// newClient is a fresh client over the same storage, as a restart would be.
func (h *harness) newClient() *Client {
	c := New(Options{
		Settings: h.settings, Sealer: fakeSealer{}, Counter: fakeCounter{},
		Audit: h.sink, Metrics: h.metrics, EnvKey: h.envKey,
		ServiceURL: h.svc.URL + "/", ServerVersion: "1.2.3",
		TrustedKeys: []ed25519.PublicKey{h.pub}, HTTPClient: h.svc.Client(),
		Now: func() time.Time { return h.now },
	})
	if err := c.Load(context.Background()); err != nil {
		h.t.Fatal(err)
	}
	return c
}

// issue is the service accepting the key and signing a fresh lease for the
// instance the request names.
func (h *harness) issue(req CheckInRequest) (int, any) {
	if req.LicenseKey != "hk_good" {
		return http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "license_invalid"}}
	}
	return http.StatusOK, CheckInAnswer{Lease: mustSign(h.t, leaseFor(req.InstanceID, h.now), h.priv)}
}

func (h *harness) actions() []string {
	var out []string
	for _, e := range h.sink.Events {
		out = append(out, e.Action)
	}
	return out
}

var admin = license.Actor{Principal: model.Principal{Type: model.PrincipalUser, ID: uuid.New()}, Name: "Ada Lovelace"}

// An instance with no key is community, answers no to every feature, and
// never contacts the licence service, whether it is started, scheduled or
// asked.
func TestNoKeyContactsNothing(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.client.Run(ctx); close(done) }()
	if _, err := h.client.CheckIn(context.Background(), admin); err != nil {
		t.Fatal(err)
	}
	st, err := h.client.Status(context.Background())
	if err != nil || st.State != license.StateCommunity || st.Features.Organizations || h.client.Held() {
		t.Fatalf("status %+v %v", st, err)
	}
	cancel()
	<-done
	if n := h.svc.count(); n != 0 {
		t.Fatalf("a community instance made %d requests", n)
	}
	if len(h.metrics.outcomes) != 0 || len(h.sink.Events) != 0 {
		t.Fatalf("recorded %v %v", h.metrics.outcomes, h.actions())
	}
}

// Installing checks in at once; the request is exactly the documented one,
// the key is stored sealed, and the instance is licensed.
func TestInstall(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	st, err := h.client.Install(ctx, admin, "  hk_good \n")
	if err != nil {
		t.Fatal(err)
	}
	if st.State != license.StateLicensed || !st.Features.Organizations || !h.client.OrganizationsEnabled() || st.LicenseID != "lic_test" {
		t.Fatalf("status %+v", st)
	}
	if st.LeaseValidUntil == nil || !st.LeaseValidUntil.Equal(h.now.Add(7*24*time.Hour)) || st.SubscriptionEndsAt == nil || st.KeyFromEnvironment {
		t.Fatalf("lease in status %+v", st)
	}
	if st.LastCheckIn == nil || st.LastCheckIn.Outcome != license.OutcomeOK ||
		st.LastCheckIn.Counts != (license.Counts{Organizations: 0, ActivePeople: 3, Identities: 2}) {
		t.Fatalf("last check-in %+v", st.LastCheckIn)
	}

	// Exactly the key, the instance id, the server version and three counts.
	req := h.svc.last()
	keys := make([]string, 0, len(req))
	for k := range req {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if strings.Join(keys, ",") != "counts,instanceId,licenseKey,serverVersion" {
		t.Fatalf("request fields %v", keys)
	}
	counts, _ := req["counts"].(map[string]any)
	if len(counts) != 3 || counts["organizations"] != 0.0 || counts["activePeople"] != 3.0 || counts["identities"] != 2.0 {
		t.Fatalf("counts %v", counts)
	}
	if req["licenseKey"] != "hk_good" || req["instanceId"] != h.settings.instance.String() || req["serverVersion"] != "1.2.3" {
		t.Fatalf("request %v", req)
	}

	// The key is stored sealed under the data key, never in clear.
	raw := h.settings.rows[store.LicenseKeySetting]
	if len(raw) == 0 || bytes.Contains(raw, []byte("hk_good")) {
		t.Fatalf("stored key %q", raw)
	}
	if got := h.actions(); !slices.Equal(got, []string{audit.LicenseInstalled, audit.LicenseCheckedIn}) {
		t.Fatalf("audit %v", got)
	}
	for _, e := range h.sink.Events {
		if e.LicenseID != "lic_test" || e.Actor != admin.Principal {
			t.Fatalf("event %+v", e)
		}
	}
	if !slices.Equal(h.metrics.outcomes, []string{"ok"}) || !h.metrics.validUntil.Equal(h.now.Add(7*24*time.Hour)) {
		t.Fatalf("metrics %+v", h.metrics)
	}

	// A restart reads it all back, the key opened from its seal.
	again := h.newClient()
	if !again.OrganizationsEnabled() {
		t.Fatal("a restarted server is not licensed")
	}
	if again.key != "hk_good" {
		t.Fatal("the stored key did not open")
	}
}

// What installing a key answers when the service will not give a lease that
// verifies; in every case nothing is stored and the instance stays as it was.
func TestInstallRefused(t *testing.T) {
	_, otherPriv := newKey(t)
	for _, tc := range []struct {
		name    string
		key     string
		answer  func(h *harness) func(CheckInRequest) (int, any)
		want    error
		outcome string
	}{
		{"an unknown key", "hk_bad", func(h *harness) func(CheckInRequest) (int, any) { return h.issue }, license.ErrInvalid, "invalid"},
		{"a key bound elsewhere", "hk_good", func(*harness) func(CheckInRequest) (int, any) {
			return refuse(http.StatusConflict, "license_bound_elsewhere")
		}, license.ErrBoundElsewhere, "bound_elsewhere"},
		{"a revoked key", "hk_good", func(*harness) func(CheckInRequest) (int, any) {
			return refuse(http.StatusForbidden, "license_revoked")
		}, license.ErrInvalid, "revoked"},
		{"a service in trouble", "hk_good", func(*harness) func(CheckInRequest) (int, any) {
			return refuse(http.StatusServiceUnavailable, "")
		}, license.ErrServiceUnreachable, "unreachable"},
		{"a lease signed by an unknown key", "hk_good", func(h *harness) func(CheckInRequest) (int, any) {
			return func(req CheckInRequest) (int, any) {
				return http.StatusOK, CheckInAnswer{Lease: mustSign(h.t, leaseFor(req.InstanceID, h.now), otherPriv)}
			}
		}, license.ErrServiceUnreachable, "lease_refused"},
		{"a lease for another instance id", "hk_good", func(h *harness) func(CheckInRequest) (int, any) {
			return func(CheckInRequest) (int, any) {
				return http.StatusOK, CheckInAnswer{Lease: mustSign(h.t, leaseFor(uuid.New(), h.now), h.priv)}
			}
		}, license.ErrServiceUnreachable, "lease_refused"},
		{"an empty key", "  ", func(h *harness) func(CheckInRequest) (int, any) { return h.issue }, license.ErrInvalid, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.svc.set(tc.answer(h))
			if _, err := h.client.Install(context.Background(), admin, tc.key); !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if len(h.settings.rows) != 0 {
				t.Fatalf("stored %v", h.settings.rows)
			}
			st, _ := h.client.Status(context.Background())
			if st.State != license.StateCommunity || h.client.Held() {
				t.Fatalf("state %s", st.State)
			}
			if tc.outcome == "" {
				if h.svc.count() != 0 {
					t.Fatal("an empty key was sent")
				}
				return
			}
			if !slices.Equal(h.metrics.outcomes, []string{tc.outcome}) || !slices.Equal(h.actions(), []string{audit.LicenseCheckInFailed}) {
				t.Fatalf("recorded %v %v", h.metrics.outcomes, h.actions())
			}
		})
	}
}

// The service out of reach for 38 days: the lease runs out after seven, grace
// runs thirty more, then the instance lapses. Each move is seen by a
// check-in and recorded once, and access to the feature checks follows the
// clock whether or not a check-in has run.
func TestUnreachableFor38DaysLapses(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := h.client.Install(ctx, admin, "hk_good"); err != nil {
		t.Fatal(err)
	}
	h.svc.set(refuse(http.StatusBadGateway, ""))
	day := 24 * time.Hour

	h.now = h.now.Add(3 * day)
	if _, err := h.client.CheckIn(ctx, admin); !errors.Is(err, license.ErrServiceUnreachable) {
		t.Fatalf("a failed check-in: %v", err)
	}
	if !h.client.OrganizationsEnabled() {
		t.Fatal("a lease with four days left stopped vouching")
	}

	h.now = h.now.Add(5 * day) // day 8: a day past validUntil
	_, _ = h.client.checkInHeld(ctx, serverActor)
	st, _ := h.client.Status(ctx)
	if st.State != license.StateGrace || !h.client.OrganizationsEnabled() || st.GraceEndsAt == nil {
		t.Fatalf("day 8: %+v", st)
	}

	// Between check-ins the clock alone moves it on.
	h.now = h.now.Add(30 * day) // day 38
	if h.client.OrganizationsEnabled() || h.client.Held() {
		t.Fatal("a lease 38 days stale still enables organizations")
	}
	_, _ = h.client.checkInHeld(ctx, serverActor)
	if st, _ = h.client.Status(ctx); st.State != license.StateLapsed || st.Features.Organizations {
		t.Fatalf("day 38: %+v", st)
	}
	want := []string{
		audit.LicenseInstalled, audit.LicenseCheckedIn,
		audit.LicenseCheckInFailed,
		audit.LicenseCheckInFailed, audit.LicenseGraceStarted,
		audit.LicenseCheckInFailed, audit.LicenseLapsed,
	}
	if got := h.actions(); !slices.Equal(got, want) {
		t.Fatalf("audit %v\nwant %v", got, want)
	}
	last := h.sink.Events[len(h.sink.Events)-2]
	if last.Actor.Type != audit.ActorServer || last.Outcome != "unreachable" {
		t.Fatalf("a scheduled check-in's event: %+v", last)
	}

	// The service answering again licenses it again.
	h.svc.set(h.issue)
	if st, err := h.client.CheckIn(ctx, admin); err != nil || st.State != license.StateLicensed {
		t.Fatalf("back: %+v %v", st, err)
	}
}

// The service saying the licence was revoked starts grace at once, however
// much the lease had left, and a later lease ends it.
func TestRevokedStartsGrace(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := h.client.Install(ctx, admin, "hk_good"); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(time.Hour)
	revokedAt := h.now
	h.svc.set(refuse(http.StatusForbidden, "license_revoked"))
	st, err := h.client.CheckIn(ctx, admin)
	if err != nil || st.State != license.StateGrace || st.RevokedAt == nil || !st.RevokedAt.Equal(revokedAt) {
		t.Fatalf("revoked: %+v %v", st, err)
	}
	if !st.GraceEndsAt.Equal(revokedAt.Add(GracePeriod)) {
		t.Fatalf("grace ends %v", st.GraceEndsAt)
	}
	// Asked again, the revocation keeps its first date.
	h.now = h.now.Add(24 * time.Hour)
	if st, _ = h.client.CheckIn(ctx, admin); !st.RevokedAt.Equal(revokedAt) {
		t.Fatalf("revocation moved: %v", st.RevokedAt)
	}
	h.now = revokedAt.Add(GracePeriod)
	if h.client.Held() {
		t.Fatal("still held thirty days after revocation")
	}
	h.svc.set(h.issue)
	if st, err = h.client.CheckIn(ctx, admin); err != nil || st.State != license.StateLicensed || st.RevokedAt != nil {
		t.Fatalf("reinstated: %+v %v", st, err)
	}
}

// A key from the environment wins over the stored one, makes the routes
// read-only, and is what a check-in sends.
func TestEnvironmentKey(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := h.client.Install(ctx, admin, "hk_good"); err != nil {
		t.Fatal(err)
	}
	h.envKey = "hk_env"
	c := h.newClient()
	// The stored lease was issued for another key, so it vouches for nothing.
	if c.Held() {
		t.Fatal("a lease issued for the stored key vouches for the environment's")
	}
	if _, err := c.Install(ctx, admin, "hk_good"); !errors.Is(err, license.ErrReadOnly) {
		t.Fatalf("install: %v", err)
	}
	if _, err := c.Remove(ctx, admin); !errors.Is(err, license.ErrReadOnly) {
		t.Fatalf("remove: %v", err)
	}
	h.svc.set(func(req CheckInRequest) (int, any) {
		return http.StatusOK, CheckInAnswer{Lease: mustSign(h.t, leaseFor(req.InstanceID, h.now), h.priv)}
	})
	st, err := c.CheckIn(ctx, admin)
	if err != nil || st.State != license.StateLicensed || !st.KeyFromEnvironment {
		t.Fatalf("check-in: %+v %v", st, err)
	}
	if h.svc.last()["licenseKey"] != "hk_env" {
		t.Fatalf("sent %v", h.svc.last()["licenseKey"])
	}
}

// Removing the key forgets everything stored about the licence; with licensed
// things still in existence the instance is lapsed rather than community.
func TestRemove(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := h.client.Install(ctx, admin, "hk_good"); err != nil {
		t.Fatal(err)
	}
	st, err := h.client.Remove(ctx, admin)
	if err != nil || st.State != license.StateCommunity || st.LastCheckIn != nil || h.client.Held() {
		t.Fatalf("removed: %+v %v", st, err)
	}
	if len(h.settings.rows) != 0 {
		t.Fatalf("left behind %v", h.settings.rows)
	}
	if got := h.actions(); got[len(got)-1] != audit.LicenseRemoved || h.sink.Events[len(got)-1].LicenseID != "lic_test" {
		t.Fatalf("audit %v", got)
	}
	if !h.metrics.validUntil.IsZero() {
		t.Fatal("the gauge still reports a lease")
	}

	h.client.opts.Organizations = func(context.Context) (int, error) { return 2, nil }
	if st, _ = h.client.Status(ctx); st.State != license.StateLapsed {
		t.Fatalf("no key with organizations: %s", st.State)
	}
}

// A lease stored and later found not to verify — the trusted keys changed,
// or the row was edited — vouches for nothing.
func TestStoredLeaseIsVerifiedOnLoad(t *testing.T) {
	h := newHarness(t)
	if _, err := h.client.Install(context.Background(), admin, "hk_good"); err != nil {
		t.Fatal(err)
	}
	h.pub, _ = newKey(t)
	if h.newClient().Held() {
		t.Fatal("a lease signed by a key no longer trusted vouches")
	}
}

// Run checks in at start when a key is held, and a key installed while it
// waits starts the schedule without a second check-in.
func TestRunChecksInAtStart(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	if _, err := h.client.Install(ctx, admin, "hk_good"); err != nil {
		t.Fatal(err)
	}
	c := h.newClient()
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { c.Run(runCtx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for h.svc.count() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if n := h.svc.count(); n != 2 {
		t.Fatalf("%d requests, want the install's and the start's", n)
	}
}

// The schedule is a day give or take an hour.
func TestNextCheckIn(t *testing.T) {
	for range 1000 {
		if d := nextCheckIn(); d < 23*time.Hour || d >= 25*time.Hour {
			t.Fatalf("next check-in in %s", d)
		}
	}
}

// Check-ins go through the proxy the environment names.
func TestHTTPClientHonoursProxy(t *testing.T) {
	tr, ok := newHTTPClient().Transport.(*http.Transport)
	if !ok || tr.Proxy == nil {
		t.Fatal("the check-in client ignores HTTPS_PROXY")
	}
}

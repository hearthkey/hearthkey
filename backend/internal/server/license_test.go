package server

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/config"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/license"
)

// fakeLicense is a license.Manager whose answers the test sets. The real one
// is enterprise code this package may not import; what is tested here is the
// routes, the guard and how each refusal is answered.
type fakeLicense struct {
	mu      sync.Mutex
	held    bool
	err     error
	keys    []string
	actors  []license.Actor
	checked int
	removed int
}

func (f *fakeLicense) Held() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.held
}

func (f *fakeLicense) OrganizationsEnabled() bool { return f.Held() }

func (f *fakeLicense) status() license.Status {
	at := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	until := at.Add(7 * 24 * time.Hour)
	if !f.held {
		return license.Status{State: license.StateCommunity}
	}
	return license.Status{
		State: license.StateLicensed, Features: license.FeatureSet{Organizations: true},
		LicenseID: "lic_test", LeaseIssuedAt: &at, LeaseValidUntil: &until, SubscriptionEndsAt: &until,
		LastCheckIn: &license.CheckIn{At: at, Outcome: license.OutcomeOK, Counts: license.Counts{ActivePeople: 2}},
	}
}

func (f *fakeLicense) Status(context.Context) (license.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status(), nil
}

func (f *fakeLicense) Install(_ context.Context, by license.Actor, key string) (license.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys, f.actors = append(f.keys, key), append(f.actors, by)
	if f.err != nil {
		return license.Status{}, f.err
	}
	f.held = true
	return f.status(), nil
}

func (f *fakeLicense) Remove(_ context.Context, by license.Actor) (license.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actors = append(f.actors, by)
	if f.err != nil {
		return license.Status{}, f.err
	}
	f.removed++
	f.held = false
	return f.status(), nil
}

func (f *fakeLicense) CheckIn(_ context.Context, by license.Actor) (license.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actors = append(f.actors, by)
	f.checked++
	if f.err != nil {
		return license.Status{}, f.err
	}
	return f.status(), nil
}

func (f *fakeLicense) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

// The licence page is an instance administrator's; every refusal the licence
// can give has its status; /status says whether a licence is held and answers
// the named feature checks, and never names a tier.
func TestLicenseRoutes(t *testing.T) {
	lic := &fakeLicense{}
	s := newDBServerOpts(t, config.Config{}, Options{License: lic})
	admin := s.setup().Token
	_, member := s.member(admin)
	var bad httpx.ErrorResponse

	var st api.StatusResponse
	s.call(http.MethodGet, "/api/v1/status", "", nil, &st)
	if st.Licensed || st.Features.Organizations {
		t.Fatalf("status before a licence: %+v", st)
	}

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/instance/license"},
		{http.MethodPut, "/api/v1/instance/license"},
		{http.MethodDelete, "/api/v1/instance/license"},
		{http.MethodPost, "/api/v1/instance/license:check-in"},
	} {
		res := s.call(tc.method, tc.path, member, api.LicenseRequest{Key: "hk_x"}, &bad)
		errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")
		if bad.Error.Params["subject"] != "license" {
			t.Errorf("%s %s: params %+v", tc.method, tc.path, bad.Error.Params)
		}
	}
	if len(lic.keys) != 0 || lic.checked != 0 || lic.removed != 0 {
		t.Fatal("a member reached the licence")
	}

	var got api.LicenseResponse
	res := s.call(http.MethodGet, "/api/v1/instance/license", admin, nil, &got)
	if res.StatusCode != http.StatusOK || got.State != "community" || got.Licensed || got.LicenseID != nil || got.LastCheckIn != nil {
		t.Fatalf("get: %d %+v", res.StatusCode, got)
	}

	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{license.ErrInvalid, http.StatusBadRequest, "license_invalid"},
		{license.ErrBoundElsewhere, http.StatusConflict, "license_bound_elsewhere"},
		{license.ErrReadOnly, http.StatusConflict, "license_read_only"},
		{license.ErrServiceUnreachable, http.StatusBadGateway, "license_service_unreachable"},
		{license.ErrRequired, http.StatusForbidden, "license_required"},
	} {
		lic.fail(tc.err)
		res := s.call(http.MethodPut, "/api/v1/instance/license", admin, api.LicenseRequest{Key: "hk_x"}, &bad)
		errorCode(t, res, &bad, tc.status, tc.code)
		res = s.call(http.MethodPost, "/api/v1/instance/license:check-in", admin, nil, &bad)
		errorCode(t, res, &bad, tc.status, tc.code)
	}
	lic.fail(nil)

	res = s.call(http.MethodPut, "/api/v1/instance/license", admin, api.LicenseRequest{Key: "hk_good"}, &got)
	if res.StatusCode != http.StatusOK || got.State != "licensed" || !got.Licensed || !got.Features.Organizations ||
		got.LicenseID == nil || *got.LicenseID != "lic_test" || got.LeaseValidUntil == nil || got.LastCheckIn == nil ||
		got.LastCheckIn.Outcome != "ok" || got.LastCheckIn.Counts.ActivePeople != 2 {
		t.Fatalf("put: %d %+v", res.StatusCode, got)
	}
	if lic.keys[len(lic.keys)-1] != "hk_good" || lic.actors[len(lic.actors)-1].Name != "Ada Lovelace" {
		t.Fatalf("installed %v by %+v", lic.keys, lic.actors)
	}
	s.call(http.MethodGet, "/api/v1/status", "", nil, &st)
	if !st.Licensed || !st.Features.Organizations {
		t.Fatalf("status with a licence: %+v", st)
	}
	if res := s.call(http.MethodPost, "/api/v1/instance/license:check-in", admin, nil, &got); res.StatusCode != http.StatusOK || got.State != "licensed" {
		t.Fatalf("check-in: %d %+v", res.StatusCode, got)
	}
	if res := s.call(http.MethodDelete, "/api/v1/instance/license", admin, nil, nil); res.StatusCode != http.StatusNoContent || lic.removed != 1 {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	s.call(http.MethodGet, "/api/v1/status", "", nil, &st)
	if st.Licensed || st.Features.Organizations {
		t.Fatalf("status after removal: %+v", st)
	}
}

// With nothing wired in the server is community: the page reads as such, a
// key cannot be installed, and /status answers no to every feature.
func TestLicenseCommunityByDefault(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup().Token
	var got api.LicenseResponse
	if res := s.call(http.MethodGet, "/api/v1/instance/license", admin, nil, &got); res.StatusCode != http.StatusOK || got.State != "community" {
		t.Fatalf("get: %d %+v", res.StatusCode, got)
	}
	var bad httpx.ErrorResponse
	res := s.call(http.MethodPut, "/api/v1/instance/license", admin, api.LicenseRequest{Key: "hk_x"}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "license_required")
	var st api.StatusResponse
	s.call(http.MethodGet, "/api/v1/status", "", nil, &st)
	if st.Licensed || st.Features.Organizations {
		t.Fatalf("status %+v", st)
	}
}

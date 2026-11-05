package server_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

func mustNow() time.Time { return time.Now() }

// The policy is read by every member and changed by its administrators, every
// setting stored and served: durations in seconds that only shorten the
// instance's, external members, hidden roles.
func TestOrganizationPolicy(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	acme := e.organization(admin.Token, "acme")
	e.grantRole(acme.ID, model.PrincipalSubject(grace.principal()), "member")
	var bad httpx.ErrorResponse

	var p api.OrganizationPolicyResponse
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/policy", grace.Token, nil, &p); res.StatusCode != http.StatusOK ||
		p.RequireMFA != "off" || p.SessionIdleTimeout != nil || !p.AllowExternalMembers || p.HiddenRoles == nil || len(p.HiddenRoles) != 0 ||
		p.InstanceLimits.SessionIdleTimeout != 43200 || p.InstanceLimits.SessionMaxLifetime != 2592000 ||
		p.InstanceLimits.IdentityTokenTTL != 3600 || p.InstanceLimits.IdentityTokenTTLMin != 300 || p.ExternalMemberCount != 2 {
		t.Fatalf("defaults: %d %+v", res.StatusCode, p)
	}
	res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", grace.Token, map[string]any{"requireMfa": "off"}, &bad)
	e.want(res, &bad, http.StatusForbidden, "permission_denied")
	if bad.Error.Params["subject"] != "policy" || bad.Error.Params["action"] != "edit" {
		t.Fatalf("params: %+v", bad.Error)
	}

	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{
		"sessionIdleTimeout": 28800, "sessionMaxLifetime": 86400, "identityTokenTtl": 600,
		"allowExternalMembers": false, "hiddenRoles": []string{"viewer", "member", "viewer"},
	}, &p)
	if res.StatusCode != http.StatusOK || p.SessionIdleTimeout == nil || *p.SessionIdleTimeout != 28800 ||
		*p.SessionMaxLifetime != 86400 || *p.IdentityTokenTTL != 600 || p.AllowExternalMembers ||
		!slices.Equal(p.HiddenRoles, []string{"member", "viewer"}) {
		t.Fatalf("patch: %d %+v", res.StatusCode, p)
	}
	// Null puts back the instance's own; an absent field is left alone.
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{"sessionIdleTimeout": nil}, &p)
	if res.StatusCode != http.StatusOK || p.SessionIdleTimeout != nil || p.SessionMaxLifetime == nil || p.AllowExternalMembers {
		t.Fatalf("reset: %d %+v", res.StatusCode, p)
	}
	logs := e.logs.String()
	for _, setting := range []string{"sessionIdleTimeout", "sessionMaxLifetime", "identityTokenTtl", "allowExternalMembers", "hiddenRoles"} {
		if !strings.Contains(logs, "action=organization.policy_updated") || !strings.Contains(logs, "key="+setting) {
			t.Errorf("%s was not recorded", setting)
		}
	}

	for _, tc := range []struct {
		body   map[string]any
		status int
		code   string
		param  string
	}{
		{map[string]any{}, http.StatusBadRequest, "nothing_to_change", ""},
		{map[string]any{"requireMfa": "sometimes"}, http.StatusBadRequest, "setting_invalid", "requireMfa"},
		{map[string]any{"sessionIdleTimeout": 43201}, http.StatusBadRequest, "policy_exceeds_instance", "sessionIdleTimeout"},
		{map[string]any{"sessionMaxLifetime": 2592001}, http.StatusBadRequest, "policy_exceeds_instance", "sessionMaxLifetime"},
		{map[string]any{"identityTokenTtl": 3601}, http.StatusBadRequest, "policy_exceeds_instance", "identityTokenTtl"},
		{map[string]any{"identityTokenTtl": 299}, http.StatusBadRequest, "setting_invalid", "identityTokenTtl"},
		{map[string]any{"hiddenRoles": []string{"admin"}}, http.StatusBadRequest, "role_cannot_be_hidden", ""},
		{map[string]any{"hiddenRoles": []string{"custom"}}, http.StatusBadRequest, "setting_invalid", "hiddenRoles"},
	} {
		res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, tc.body, &bad)
		e.want(res, &bad, tc.status, tc.code)
		if tc.param != "" && bad.Error.Params["setting"] != tc.param {
			t.Errorf("%v: params %+v", tc.body, bad.Error)
		}
		if tc.code == "policy_exceeds_instance" && bad.Error.Params["max"] == nil {
			t.Errorf("%v: no max in %+v", tc.body, bad.Error)
		}
	}

	// Editing the policy is growth: refused while organizations are off.
	// Reading it never is.
	e.setOrganizations(false)
	res = e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{"allowExternalMembers": true}, &bad)
	e.want(res, &bad, http.StatusForbidden, "organizations_disabled")
	if res := e.call(http.MethodGet, "/api/v1/organizations/acme/policy", grace.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("read while off: %d", res.StatusCode)
	}
}

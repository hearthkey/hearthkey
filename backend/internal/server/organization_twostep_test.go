package server_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// The acceptance for two-step verification moving up to organizations:
// turning on an organization's requireMfa is refused from a session it would
// lock out, then refuses a member without a second step at its projects with
// mfa_required_by_organization — and at its own routes — while the same
// session still works everywhere else, and walks them through enrolment at
// their next sign-in. A project in no organization asks nothing.
func TestTurningOnAnOrganizationsRequireMfa(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	acme := e.organization(admin.Token, "acme")
	e.project(admin.Token, "anvils", &acme.ID)
	e.project(admin.Token, "homelab", nil)
	e.grantRole(acme.ID, model.PrincipalSubject(grace.principal()), "member")
	e.addMember(admin.Token, "anvils", grace.ID, "member")
	e.addMember(admin.Token, "homelab", grace.ID, "member")
	var bad httpx.ErrorResponse

	// The administrator's password-only session would be refused at once, so
	// it may not turn the requirement on; after a second step it may.
	res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", admin.Token, map[string]any{"requireMfa": "everyone"}, &bad)
	e.want(res, &bad, http.StatusForbidden, "mfa_required_by_organization")
	if bad.Error.Params["organizationId"] != acme.ID || bad.Error.Params["organizationSlug"] != "acme" {
		t.Fatalf("params: %+v", bad.Error)
	}
	secret := e.enrolTOTP(admin.Token)
	stepped := e.signInWithTOTP(admin.Email, secret)
	var policy api.OrganizationPolicyResponse
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", stepped, map[string]any{"requireMfa": "everyone"}, &policy); res.StatusCode != http.StatusOK || policy.RequireMFA != "everyone" {
		t.Fatalf("turn on: %d %+v", res.StatusCode, policy)
	}

	// Grace's password-only session is refused at the organization's projects
	// and at the organization itself, told why and by whom; her membership is
	// not in doubt, so she is never told the project is not there.
	for _, path := range []string{
		"/api/v1/projects/anvils",
		"/api/v1/projects/anvils/environments/dev/secrets",
		"/api/v1/organizations/acme",
		"/api/v1/organizations/acme/policy",
	} {
		res := e.call(http.MethodGet, path, grace.Token, nil, &bad)
		e.want(res, &bad, http.StatusForbidden, "mfa_required_by_organization")
		if bad.Error.Params["organizationName"] != "acme" {
			t.Fatalf("%s params: %+v", path, bad.Error)
		}
	}
	// The same session still works everywhere else.
	var homelab api.ProjectResponse
	if res := e.call(http.MethodGet, "/api/v1/projects/homelab", grace.Token, nil, &homelab); res.StatusCode != http.StatusOK || homelab.MFARequiredBy != nil {
		t.Fatalf("an instance-level project: %d %+v", res.StatusCode, homelab)
	}
	var list api.ProjectListResponse
	e.call(http.MethodGet, "/api/v1/projects", grace.Token, nil, &list)
	for _, p := range list.Projects {
		switch p.Slug {
		case "anvils":
			if !p.MFARequired || p.MFARequiredBy == nil || *p.MFARequiredBy != "organization" {
				t.Errorf("anvils in the listing: %+v", p)
			}
		case "homelab":
			if p.MFARequired || p.MFARequiredBy != nil {
				t.Errorf("homelab in the listing: %+v", p)
			}
		}
	}
	// Her next sign-in walks her through enrolment, and the account page
	// says a level requires it.
	if first := e.login(grace.Email); !first.MFAEnrollmentRequired || first.MFAToken == "" {
		t.Fatalf("next sign-in: %+v", first)
	}
	var mfa api.MFAStatusResponse
	if e.call(http.MethodGet, "/api/v1/account/mfa", grace.Token, nil, &mfa); !mfa.RequiredByPolicy {
		t.Fatalf("account: %+v", mfa)
	}
	// Once she has a second step she is let in.
	graceSecret := e.enrolTOTP(grace.Token)
	graceStepped := e.signInWithTOTP(grace.Email, graceSecret)
	var anvils api.ProjectResponse
	if res := e.call(http.MethodGet, "/api/v1/projects/anvils", graceStepped, nil, &anvils); res.StatusCode != http.StatusOK || anvils.MFARequired ||
		anvils.MFARequiredBy == nil || *anvils.MFARequiredBy != "organization" {
		t.Fatalf("after a second step: %d %+v", res.StatusCode, anvils)
	}

	// "admins" covers the organization's administrators only: Grace, a
	// member, is let back in on a password, and asked nothing at sign-in.
	if res := e.call(http.MethodPatch, "/api/v1/organizations/acme/policy", stepped, map[string]any{"requireMfa": "admins"}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("admins: %d", res.StatusCode)
	}
	if res := e.call(http.MethodGet, "/api/v1/projects/anvils", grace.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("a member under admins: %d", res.StatusCode)
	}
	res = e.call(http.MethodGet, "/api/v1/projects/anvils", admin.Token, nil, &bad)
	e.want(res, &bad, http.StatusForbidden, "mfa_required_by_organization")
}

// An organization membership held through a group counts at sign-in as one
// held directly, and a deleted organization asks nothing there.
func TestTheRequirementReachesThroughAGroup(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin := e.setup()
	grace := e.invite(admin.Token, "grace@example.com")
	acme := e.organization(admin.Token, "acme")
	var group api.GroupResponse
	if res := e.call(http.MethodPost, "/api/v1/groups", admin.Token, map[string]any{"name": "Platform"}, &group); res.StatusCode != http.StatusCreated {
		t.Fatalf("group: %d", res.StatusCode)
	}
	if res := e.call(http.MethodPost, "/api/v1/groups/"+group.ID+"/members", admin.Token,
		map[string]any{"subject": map[string]any{"type": "user", "id": grace.ID}}, nil); res.StatusCode != http.StatusCreated {
		t.Fatalf("group member: %d", res.StatusCode)
	}
	e.grantRole(acme.ID, model.GroupSubject(uuid.MustParse(group.ID)), "no-access")
	level := model.MFAEveryone
	if _, err := e.st.UpdateOrganizationPolicy(context.Background(), uuid.MustParse(acme.ID), store.PolicyUpdate{RequireMFA: &level}); err != nil {
		t.Fatal(err)
	}
	if first := e.login(grace.Email); !first.MFAEnrollmentRequired {
		t.Fatalf("through a group: %+v", first)
	}
	if err := e.st.SoftDeleteOrganization(context.Background(), uuid.MustParse(acme.ID), mustNow()); err != nil {
		t.Fatal(err)
	}
	if first := e.login(grace.Email); first.MFAEnrollmentRequired || first.Token == "" {
		t.Fatalf("after the organization was deleted: %+v", first)
	}
}

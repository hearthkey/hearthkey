package server

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/config"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/organizations"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// fakeOrganizations is an organization layer the open server's tests drive by
// hand: which organizations require a second step at their door, whether one
// requires it at sign-in, and what placing or moving a project answers. The
// real one is enterprise code, tested where it lives; these tests are about
// what the open server does with the answers.
type fakeOrganizations struct {
	mu       sync.Mutex
	st       *store.Store
	requires map[uuid.UUID]bool
	signIn   bool
	place    error
	move     error
}

var _ organizations.Layer = (*fakeOrganizations)(nil)

func (f *fakeOrganizations) require(org uuid.UUID, on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.requires == nil {
		f.requires = map[uuid.UUID]bool{}
	}
	f.requires[org] = on
}

func (f *fakeOrganizations) DoorPolicies(ctx context.Context, _ model.Principal, orgs []uuid.UUID) (map[uuid.UUID]authz.DoorPolicy, error) {
	refs, err := f.st.OrganizationRefs(ctx, orgs)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[uuid.UUID]authz.DoorPolicy{}
	for _, id := range orgs {
		out[id] = authz.DoorPolicy{Organization: refs[id], RequiresMfa: f.requires[id]}
	}
	return out, nil
}

func (f *fakeOrganizations) SignInRequiresMFA(context.Context, uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.signIn, nil
}

func (f *fakeOrganizations) PlaceProject(ctx context.Context, _ auth.Caller, org uuid.UUID) (model.OrganizationRef, error) {
	if f.place != nil {
		return model.OrganizationRef{}, f.place
	}
	refs, err := f.st.OrganizationRefs(ctx, []uuid.UUID{org})
	if err != nil {
		return model.OrganizationRef{}, err
	}
	ref, ok := refs[org]
	if !ok {
		return model.OrganizationRef{}, organizations.ErrNotFound
	}
	return ref, nil
}

func (f *fakeOrganizations) MoveProject(context.Context, auth.Caller, model.Project, *uuid.UUID) error {
	return f.move
}

// newOrgServer is a database server with the fake organization layer wired in,
// and an organization made straight in the store, administered by the
// instance's first user.
func newOrgServer(t *testing.T) (*dbServer, *fakeOrganizations, api.SessionResponse, model.Organization) {
	t.Helper()
	fake := &fakeOrganizations{}
	s := newDBServerOpts(t, config.Config{}, Options{Organizations: fake})
	fake.st = store.New(s.pool)
	admin := s.setup()
	by := uuid.MustParse(admin.User.ID)
	org, err := fake.st.CreateOrganization(context.Background(), store.NewOrganization{
		Name: "Acme", Slug: "acme", CreatedBy: &by,
		FirstAdmin: model.PrincipalSubject(model.Principal{Type: model.PrincipalUser, ID: by}), AdminRole: string(authz.OrgRoleAdmin),
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, fake, admin, org
}

// An organization's two-step requirement is asked at the door of each of its
// projects: the same person is refused with mfa_required_by_organization on a
// password-only session and let in once they have taken one, a stranger is
// still told there is no such project, and a machine identity is unaffected.
// It moved here from a project's own enforceMfa, which is gone.
func TestTheOrganizationDoorRequiresASecondStep(t *testing.T) {
	s, fake, admin, org := newOrgServer(t)
	s.project(admin.Token, "homelab")
	identityID, identityToken := s.identity(admin.Token)
	s.addMemberOfKind(admin.Token, "homelab", "identity", identityID, "member")
	_, stranger := s.member(admin.Token)

	// Into the organization; nothing is required yet.
	var moved api.ProjectResponse
	res := s.call(http.MethodPatch, "/api/v1/projects/homelab", admin.Token, map[string]any{"organizationId": org.ID}, &moved)
	if res.StatusCode != http.StatusOK || moved.Organization == nil || moved.Organization.Slug != "acme" ||
		moved.Organization.ID != org.ID.String() || moved.Organization.Name != "Acme" || moved.MFARequiredBy != nil || moved.MFARequired {
		t.Fatalf("move in: %d %+v", res.StatusCode, moved)
	}
	secret, _ := s.enrolTOTP(admin.Token)
	stepped := s.signInWithTOTP("password1", secret)
	fake.require(org.ID, true)

	// From here the password-only session is refused, on the project and on
	// everything below it, and told why and by whom rather than told the
	// project is not there.
	var bad httpx.ErrorResponse
	for _, path := range []string{
		"/api/v1/projects/homelab",
		"/api/v1/projects/homelab/permissions",
		"/api/v1/projects/homelab/environments",
		"/api/v1/projects/homelab/memberships",
		homelabFolders,
		"/api/v1/projects/homelab/environments/dev/secrets",
	} {
		res := s.call(http.MethodGet, path, admin.Token, nil, &bad)
		if res.StatusCode != http.StatusForbidden || bad.Error.Code != "mfa_required_by_organization" ||
			bad.Error.Params["organizationSlug"] != "acme" || bad.Error.Params["organizationId"] != org.ID.String() ||
			bad.Error.Params["organizationName"] != "Acme" {
			t.Errorf("%s: %d %+v, want 403 mfa_required_by_organization naming acme", path, res.StatusCode, bad.Error)
		}
	}
	// A stranger learns nothing, least of all that the project exists.
	res = s.call(http.MethodGet, "/api/v1/projects/homelab", stranger, nil, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "project_not_found")

	// The project is still listed, saying who requires the second step and
	// that this session is the one refused, so a client can explain the door.
	var list api.ProjectListResponse
	s.call(http.MethodGet, "/api/v1/projects", admin.Token, nil, &list)
	if len(list.Projects) != 1 || !list.Projects[0].MFARequired || list.Projects[0].MFARequiredBy == nil ||
		*list.Projects[0].MFARequiredBy != "organization" || list.Projects[0].Organization == nil {
		t.Fatalf("listing: %+v", list)
	}

	// A machine identity is exempt: its credential is already a secret
	// exchanged for a short-lived token, and it has no second step to take.
	var seen api.ProjectResponse
	res = s.call(http.MethodGet, "/api/v1/projects/homelab", identityToken, nil, &seen)
	if res.StatusCode != http.StatusOK || seen.MFARequired || seen.MFARequiredBy != nil {
		t.Fatalf("identity: %d %+v", res.StatusCode, seen)
	}
	res = s.call(http.MethodGet, "/api/v1/projects/homelab/environments/dev/secrets", identityToken, nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("identity below the environment: %d", res.StatusCode)
	}

	// The way in is the second step itself.
	res = s.call(http.MethodGet, "/api/v1/projects/homelab", stepped, nil, &seen)
	if res.StatusCode != http.StatusOK || seen.MFARequired || seen.MFARequiredBy == nil || *seen.MFARequiredBy != "organization" {
		t.Fatalf("after the second step: %d %+v", res.StatusCode, seen)
	}
	res = s.call(http.MethodGet, "/api/v1/projects/homelab/environments/dev/secrets", stepped, nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("below the environment after the second step: %d", res.StatusCode)
	}

	// Turning it off lets the password-only session back in, because the
	// door is asked on every request and nothing is cached.
	fake.require(org.ID, false)
	if res := s.call(http.MethodGet, "/api/v1/projects/homelab", admin.Token, nil, &seen); res.StatusCode != http.StatusOK || seen.MFARequiredBy != nil {
		t.Fatalf("the password-only session after it was turned off: %d %+v", res.StatusCode, seen)
	}

	// The move is recorded under the organization, and so is what happens
	// inside the project afterwards, whichever service records it.
	logs := s.logs.String()
	if !strings.Contains(logs, "action=project.organization_changed") || !strings.Contains(logs, "organization="+org.ID.String()) {
		t.Fatalf("audit: %s", logs)
	}
	s.call(http.MethodPost, "/api/v1/projects/homelab/environments", stepped, map[string]any{"name": "QA", "slug": "qa"}, nil)
	var tagged bool
	for _, line := range strings.Split(s.logs.String(), "\n") {
		if strings.Contains(line, "action=environment.created") && strings.Contains(line, "organization="+org.ID.String()) {
			tagged = true
		}
	}
	if !tagged {
		t.Fatalf("an event inside the project does not carry its organization:\n%s", s.logs.String())
	}

	// And out again, which takes the door with it.
	fake.require(org.ID, true)
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", stepped, map[string]any{"organizationId": nil}, &moved)
	if res.StatusCode != http.StatusOK || moved.Organization != nil {
		t.Fatalf("move out: %d %+v", res.StatusCode, moved)
	}
	if res := s.call(http.MethodGet, "/api/v1/projects/homelab", admin.Token, nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("the password-only session after the move out: %d", res.StatusCode)
	}
}

// A project no longer has a second-step switch of its own: enforceMfa is gone
// from the shape and a stray one in a PATCH changes nothing. Where a project
// sits is the organization layer's answer, and what it says is what the
// caller hears.
func TestProjectOrganizationField(t *testing.T) {
	s, fake, admin, org := newOrgServer(t)
	tok := admin.Token

	p := s.project(tok, "homelab")
	if p.Organization != nil || p.MFARequiredBy != nil || p.MFARequired {
		t.Fatalf("a new project: %+v", p)
	}
	var bad httpx.ErrorResponse
	res := s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{"enforceMfa": true}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "nothing_to_change")

	// Created in an organization, when the layer allows it.
	var created api.ProjectResponse
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Billing", "organizationId": org.ID}, &created)
	if res.StatusCode != http.StatusCreated || created.Organization == nil || created.Organization.Slug != "acme" ||
		len(created.Roles) != 1 || created.Roles[0] != "admin" {
		t.Fatalf("create in an organization: %d %+v", res.StatusCode, created)
	}
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Nowhere", "organizationId": uuid.New()}, &bad)
	errorCode(t, res, &bad, http.StatusNotFound, "organization_not_found")

	// Whatever the layer refuses with is what the caller is told, and a
	// refused move leaves the rest of the request undone.
	fake.place = organizations.LicenseRequired()
	res = s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Refused", "organizationId": org.ID}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "license_required")
	if bad.Error.Params["feature"] != "organizations" {
		t.Fatalf("license_required params: %+v", bad.Error)
	}
	fake.move = organizations.ErrPrincipalOutOfScope.With(map[string]any{"users": 1, "identities": 0, "groups": 0})
	res = s.call(http.MethodPatch, "/api/v1/projects/billing", tok, map[string]any{"organizationId": nil, "name": "Renamed"}, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "principal_out_of_scope")
	var seen api.ProjectResponse
	if s.call(http.MethodGet, "/api/v1/projects/billing", tok, nil, &seen); seen.Name != "Billing" || seen.Organization == nil {
		t.Fatalf("a refused move changed the project: %+v", seen)
	}
	fake.move = organizations.ErrExternalMembersNotAllowed.With(authz.OrganizationParams(org.Ref()))
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{"organizationId": org.ID}, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "external_members_not_allowed")
	fake.move = authz.Denied(authz.SubjectProject, authz.ActionCreate)
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{"organizationId": org.ID}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "permission_denied")

	// The instance's own requirement is named when no organization's is.
	s.setSettings(tok, map[string]any{"requireMfa": "everyone"})
	if s.call(http.MethodGet, "/api/v1/projects/homelab", tok, nil, &seen); seen.MFARequiredBy == nil || *seen.MFARequiredBy != "instance" || seen.MFARequired {
		t.Fatalf("instance requirement: %+v", seen)
	}
}

// Without an organization layer wired in there are no organizations: placing
// or moving a project into one is a licensed feature, and moving one out,
// which is a way out, is never refused.
func TestCommunityProjectsHaveNoOrganization(t *testing.T) {
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	var bad httpx.ErrorResponse
	res := s.call(http.MethodPost, "/api/v1/projects", tok, map[string]any{"name": "Billing", "organizationId": uuid.New()}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "license_required")
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{"organizationId": uuid.New()}, &bad)
	errorCode(t, res, &bad, http.StatusForbidden, "license_required")
	var p api.ProjectResponse
	res = s.call(http.MethodPatch, "/api/v1/projects/homelab", tok, map[string]any{"organizationId": nil}, &p)
	if res.StatusCode != http.StatusOK || p.Organization != nil {
		t.Fatalf("out to where it already is: %d %+v", res.StatusCode, p)
	}
}

// What an organization requires at sign-in is asked beside the instance's: a
// person it applies to who has no factor enrols inside the login flow, is told
// the requirement on the account page, and may not remove their last factor.
func TestAnOrganizationRequirementAtSignIn(t *testing.T) {
	s, fake, admin, _ := newOrgServer(t)
	fake.mu.Lock()
	fake.signIn = true
	fake.mu.Unlock()

	var enrol api.MFAEnrollmentResponse
	res := s.call(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"email": "admin@example.com", "password": "password1"}, &enrol)
	if res.StatusCode != http.StatusOK || !enrol.MFAEnrollmentRequired || enrol.MFAToken == "" {
		t.Fatalf("login: %d %+v", res.StatusCode, enrol)
	}
	var status api.MFAStatusResponse
	if res := s.call(http.MethodGet, "/api/v1/account/mfa", admin.Token, nil, &status); res.StatusCode != http.StatusOK || !status.RequiredByPolicy {
		t.Fatalf("account: %d %+v", res.StatusCode, status)
	}
	secret, _ := s.enrolTOTP(admin.Token)
	s.stepUp(admin.Token, "password1", secret)
	var bad httpx.ErrorResponse
	res = s.call(http.MethodDelete, "/api/v1/account/mfa/totp", admin.Token, nil, &bad)
	errorCode(t, res, &bad, http.StatusConflict, "mfa_required_by_policy")
}

func (f *fakeOrganizations) PlaceIdentity(ctx context.Context, c auth.Caller, org uuid.UUID) (model.OrganizationRef, error) {
	return f.PlaceProject(ctx, c, org)
}

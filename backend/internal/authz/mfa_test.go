package authz

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// The one comparison a resolved second-step requirement costs: it applies to
// a person who has not taken one, to nobody else, and never to a machine
// identity, whose credential is already a secret exchanged for a token.
func TestMfaRequired(t *testing.T) {
	at := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	session := func(kind model.PrincipalType, mfaAt *time.Time) model.AccessToken {
		return model.AccessToken{Principal: model.Principal{Type: kind, ID: uuid.New()}, MFAAt: mfaAt}
	}
	for _, tc := range []struct {
		name     string
		required bool
		session  model.AccessToken
		want     bool
	}{
		{"off, password only", false, session(model.PrincipalUser, nil), false},
		{"on, password only", true, session(model.PrincipalUser, nil), true},
		{"on, second step taken", true, session(model.PrincipalUser, &at), false},
		{"on, identity", true, session(model.PrincipalIdentity, nil), false},
		{"off, identity", false, session(model.PrincipalIdentity, nil), false},
	} {
		if got := MfaRequired(tc.required, tc.session); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// An organization's requirement applies to everyone acting in it, or to the
// holders of its admin role, whatever else they hold.
func TestOrganizationRequiresMfa(t *testing.T) {
	for _, tc := range []struct {
		level model.RequireMFA
		roles []RoleSlug
		want  bool
	}{
		{model.MFAOff, []RoleSlug{OrgRoleAdmin}, false},
		{model.MFAEveryone, nil, true},
		{model.MFAEveryone, []RoleSlug{OrgRoleNoAccess}, true},
		{model.MFAAdmins, []RoleSlug{OrgRoleAdmin}, true},
		{model.MFAAdmins, []RoleSlug{OrgRoleMember, OrgRoleAdmin}, true},
		{model.MFAAdmins, []RoleSlug{OrgRoleMember}, false},
		{model.MFAAdmins, nil, false},
		{"sometimes", []RoleSlug{OrgRoleAdmin}, false},
	} {
		if got := OrganizationRequiresMfa(tc.level, tc.roles); got != tc.want {
			t.Errorf("%s %v: %v, want %v", tc.level, tc.roles, got, tc.want)
		}
	}
}

// The door's refusal names the organization, and lets in a session that took a
// second step, an identity, and anybody the requirement does not apply to.
func TestDoorPolicyRefusal(t *testing.T) {
	at := time.Now()
	acme := model.OrganizationRef{ID: uuid.New(), Slug: "acme", Name: "Acme"}
	person := model.AccessToken{Principal: model.Principal{Type: model.PrincipalUser, ID: uuid.New()}, CreatedAt: at}
	stepped := person
	stepped.MFAAt = &at
	machine := model.AccessToken{Principal: model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()}, CreatedAt: at}

	err := DoorPolicy{Organization: acme, RequiresMfa: true}.Refusal(person, at)
	var coded *apierr.Error
	if !errors.As(err, &coded) || coded.Code != "mfa_required_by_organization" ||
		coded.Params["organizationId"] != acme.ID.String() || coded.Params["organizationSlug"] != "acme" || coded.Params["organizationName"] != "Acme" {
		t.Fatalf("refusal: %+v", err)
	}
	for name, session := range map[string]model.AccessToken{"stepped": stepped, "identity": machine} {
		if err := (DoorPolicy{Organization: acme, RequiresMfa: true}).Refusal(session, at); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := (DoorPolicy{Organization: acme}).Refusal(person, at); err != nil {
		t.Errorf("not required: %v", err)
	}
	// The community door asks nothing of anybody.
	got, err := OpenDoor{}.DoorPolicies(context.Background(), person.Principal, []uuid.UUID{acme.ID})
	if err != nil || len(got) != 0 {
		t.Fatalf("open door: %v %v", got, err)
	}
}

// The door's caps count a session's or a token's age from when it was signed
// in: a person's session older than sessionMaxLifetime and a machine token
// older than identityTokenTtl are refused with the organization named, one
// young enough is let in, a cap of the other kind never applies, and the
// second step is asked about first.
func TestDoorPolicyCaps(t *testing.T) {
	now := time.Now()
	acme := model.OrganizationRef{ID: uuid.New(), Slug: "acme", Name: "Acme"}
	eight, hour := 8*time.Hour, time.Hour
	policy := DoorPolicy{Organization: acme, SessionMaxLifetime: &eight, IdentityTokenTTL: &hour}
	session := func(kind model.PrincipalType, age time.Duration) model.AccessToken {
		return model.AccessToken{Principal: model.Principal{Type: kind, ID: uuid.New()}, CreatedAt: now.Add(-age)}
	}
	for _, tc := range []struct {
		name    string
		session model.AccessToken
		policy  DoorPolicy
		code    string
	}{
		{"a fresh session", session(model.PrincipalUser, time.Hour), policy, ""},
		{"a three-day-old session", session(model.PrincipalUser, 72*time.Hour), policy, "organization_session_expired"},
		{"exactly at the cap", session(model.PrincipalUser, eight), policy, ""},
		{"no cap", session(model.PrincipalUser, 72*time.Hour), DoorPolicy{Organization: acme}, ""},
		{"a fresh token", session(model.PrincipalIdentity, 10*time.Minute), policy, ""},
		{"an old token", session(model.PrincipalIdentity, 2*time.Hour), policy, "organization_token_expired"},
		{"a token under a session cap only", session(model.PrincipalIdentity, 2*time.Hour), DoorPolicy{Organization: acme, SessionMaxLifetime: &eight}, ""},
		{"a session under a token cap only", session(model.PrincipalUser, 2*time.Hour), DoorPolicy{Organization: acme, IdentityTokenTTL: &hour}, ""},
		{"two-step first", session(model.PrincipalUser, 72*time.Hour), DoorPolicy{Organization: acme, RequiresMfa: true, SessionMaxLifetime: &eight}, "mfa_required_by_organization"},
	} {
		err := tc.policy.Refusal(tc.session, now)
		var coded *apierr.Error
		switch {
		case tc.code == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.code != "" && (!errors.As(err, &coded) || coded.Code != tc.code || coded.Params["organizationSlug"] != "acme"):
			t.Errorf("%s: %v, want %s", tc.name, err, tc.code)
		case tc.code != "" && !IsDoorRefusal(err):
			t.Errorf("%s: not a door refusal", tc.name)
		}
	}
}

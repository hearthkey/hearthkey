package authz

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// The organization roles' documents, as the API contract writes them: admin
// runs the organization and reads no project, member reads the organization,
// its people and its policy, no-access holds nothing.
func TestBuiltInOrganizationRoles(t *testing.T) {
	type perm struct {
		subject Subject
		action  Action
	}
	everything := []perm{}
	for subject, spec := range organizationSubjects {
		for _, a := range spec.actions {
			everything = append(everything, perm{subject, a})
		}
	}
	want := map[RoleSlug][]perm{
		OrgRoleAdmin: {
			{SubjectOrganization, ActionRead}, {SubjectOrganization, ActionEdit}, {SubjectOrganization, ActionDelete},
			{SubjectMember, ActionRead}, {SubjectMember, ActionCreate}, {SubjectMember, ActionEdit}, {SubjectMember, ActionDelete}, {SubjectMember, ActionGrantPrivileges},
			{SubjectIdentity, ActionRead}, {SubjectIdentity, ActionCreate}, {SubjectIdentity, ActionEdit}, {SubjectIdentity, ActionDelete}, {SubjectIdentity, ActionGrantPrivileges},
			{SubjectGroups, ActionRead}, {SubjectGroups, ActionCreate}, {SubjectGroups, ActionEdit}, {SubjectGroups, ActionDelete}, {SubjectGroups, ActionGrantPrivileges},
			{SubjectProject, ActionCreate},
			{SubjectPolicy, ActionRead}, {SubjectPolicy, ActionEdit},
			{SubjectRole, ActionRead}, {SubjectRole, ActionCreate}, {SubjectRole, ActionEdit}, {SubjectRole, ActionDelete},
		},
		OrgRoleMember:   {{SubjectOrganization, ActionRead}, {SubjectMember, ActionRead}, {SubjectPolicy, ActionRead}},
		OrgRoleNoAccess: {},
	}
	for slug, allowed := range want {
		res := OrganizationResolutionOf(Standing{Member: true, Roles: []RoleSlug{slug}})
		for _, p := range everything {
			if got := res.Allowed(p.subject, p.action); got != slices.Contains(allowed, p) {
				t.Errorf("%s %s:%s = %v", slug, p.subject, p.action, got)
			}
		}
	}
	// A project question is not an organization one: "project: edit" is a
	// project's, and nothing here grants it, nor reading secrets.
	admin := OrganizationResolutionOf(Standing{Member: true, Roles: []RoleSlug{OrgRoleAdmin}})
	for _, p := range []perm{{SubjectProject, ActionEdit}, {SubjectSecrets, ActionReadValue}, {SubjectAuditLogs, ActionRead}, {"certificates", ActionRead}} {
		if admin.Allowed(p.subject, p.action) {
			t.Errorf("admin holds %s:%s", p.subject, p.action)
		}
	}
	if err := admin.Require(SubjectAuditLogs, ActionRead); !errors.Is(err, ErrPermissionDenied) {
		t.Errorf("require: %v", err)
	}
}

type orgStanding Standing

func (s orgStanding) OrganizationStanding(context.Context, uuid.UUID, model.Principal) (Standing, error) {
	return Standing(s), nil
}

// Roles are the union of the caller's own and their groups', each once; a slug
// that is not an organization role grants nothing; and a non-member is told so.
func TestResolveOrganization(t *testing.T) {
	res, err := ResolveOrganization(context.Background(), orgStanding{
		Member: true, Roles: []RoleSlug{OrgRoleMember, "viewer", OrgRoleMember},
		Groups: []GroupRoles{{Slug: "platform", Roles: []RoleSlug{OrgRoleMember}}},
	}, uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()})
	if err != nil || !res.Member || !slices.Equal(res.Roles, []RoleSlug{OrgRoleMember, "viewer"}) || len(res.ViaGroups) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if !res.Allowed(SubjectPolicy, ActionRead) || res.Allowed(SubjectPolicy, ActionEdit) || res.HasRole(OrgRoleAdmin) {
		t.Fatalf("member rules: %+v", res)
	}
	stranger, err := ResolveOrganization(context.Background(), orgStanding{}, uuid.New(), model.Principal{Type: model.PrincipalUser, ID: uuid.New()})
	if err != nil || stranger.Member || stranger.Roles == nil || stranger.ViaGroups == nil || stranger.Allowed(SubjectOrganization, ActionRead) {
		t.Fatalf("stranger: %+v %v", stranger, err)
	}
}

type instanceStanding struct {
	role InstanceRole
	docs []Document
}

func (s instanceStanding) InstanceStanding(context.Context, uuid.UUID) (InstanceRole, []Document, error) {
	return s.role, s.docs, nil
}

// Creating an organization is an instance permission: an administrator's, or a
// live grant's; never an identity's.
func TestCanCreateOrganizations(t *testing.T) {
	person := model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	grant := Document{{Subject: SubjectOrganization, Action: []Action{ActionCreate}}}
	for _, tc := range []struct {
		name   string
		who    model.Principal
		holder instanceStanding
		want   bool
	}{
		{"admin", person, instanceStanding{role: InstanceAdmin}, true},
		{"member", person, instanceStanding{role: InstanceMember}, false},
		{"granted", person, instanceStanding{role: InstanceMember, docs: []Document{grant}}, true},
		{"identity", model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()}, instanceStanding{role: InstanceAdmin}, false},
	} {
		if got, err := CanCreateOrganizations(context.Background(), tc.holder, tc.who); err != nil || got != tc.want {
			t.Errorf("%s: %v %v", tc.name, got, err)
		}
	}
}

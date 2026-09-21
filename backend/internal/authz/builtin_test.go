package authz

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

// anywhere carries every property a condition can test, so a built-in role,
// which has no conditions, is asked about a real resource.
var anywhere = SecretResource("prod", "/jellyfin/db", "DB_ROOT_PASSWORD")

func roleDocument(t *testing.T, slug RoleSlug) Document {
	t.Helper()
	r, ok := BuiltInProjectRole(slug)
	if !ok {
		t.Fatalf("no built-in role %q", slug)
	}
	return r.Permissions
}

func TestBuiltInRolesAreTheDesignsFour(t *testing.T) {
	want := []struct {
		slug     RoleSlug
		name     string
		hideable bool
	}{
		{RoleAdmin, "Admin", false},
		{RoleMember, "Developer", true},
		{RoleViewer, "Viewer", true},
		{RoleNoAccess, "No access", true},
	}
	roles := BuiltInProjectRoles()
	if len(roles) != len(want) {
		t.Fatalf("got %d built-in roles", len(roles))
	}
	for i, w := range want {
		if roles[i].Slug != w.slug || roles[i].Name != w.name || roles[i].Hideable != w.hideable {
			t.Errorf("role %d: %+v, want %v %q hideable=%v", i, roles[i], w.slug, w.name, w.hideable)
		}
		if roles[i].Description == "" {
			t.Errorf("role %q has no description", w.slug)
		}
		if !ReservedRoleSlug(w.slug) {
			t.Errorf("%q is not reserved", w.slug)
		}
		if Hideable(w.slug) != w.hideable {
			t.Errorf("Hideable(%q) = %v", w.slug, !w.hideable)
		}
	}
	// The four built-in slugs and the marker a membership names a custom role
	// with: a custom role called "custom" could never be addressed.
	if len(ReservedRoleSlugs()) != 5 || !slices.Contains(ReservedRoleSlugs(), RoleCustom) {
		t.Errorf("reserved slugs: %v", ReservedRoleSlugs())
	}
	if !ReservedRoleSlug(RoleCustom) || BuiltInRoleSlug(RoleCustom) {
		t.Error("custom is reserved and is not a built-in role")
	}
	// Admin cannot be hidden, and a custom role is not hideable at all.
	if Hideable(RoleAdmin) || Hideable("jellyfin-operator") || ReservedRoleSlug("jellyfin-operator") {
		t.Error("hiding or reserving the wrong slug")
	}
	if _, ok := BuiltInProjectRole(RoleCustom); ok {
		t.Error("custom is a marker, not a role")
	}
}

// Their documents are documents like any other: they validate and they
// survive the trip through JSON the API sends them over.
func TestBuiltInDocumentsAreValidAndRoundTrip(t *testing.T) {
	for _, r := range BuiltInProjectRoles() {
		if err := r.Permissions.Validate(); err != nil {
			t.Errorf("%s: %v", r.Slug, err)
		}
		b, err := json.Marshal(r.Permissions)
		if err != nil {
			t.Fatalf("%s: %v", r.Slug, err)
		}
		var again Document
		if err := json.Unmarshal(b, &again); err != nil {
			t.Fatalf("%s: %v", r.Slug, err)
		}
		if len(r.Permissions) == 0 {
			if len(again) != 0 {
				t.Errorf("%s: %s", r.Slug, b)
			}
			continue
		}
		if !reflect.DeepEqual(r.Permissions, again) {
			t.Errorf("%s round-tripped to %s", r.Slug, b)
		}
	}
}

// Admin is every action on every subject, which is what lets it gain the
// right ones when a subject ships.
func TestAdminAllowsEverything(t *testing.T) {
	admin := roleDocument(t, RoleAdmin)
	for _, s := range Subjects() {
		for _, a := range Actions(s) {
			if !Allowed(admin, s, a, anywhere) {
				t.Errorf("admin cannot %s %s", a, s)
			}
		}
	}
}

func TestMemberAndViewerAndNoAccess(t *testing.T) {
	tests := []struct {
		role    RoleSlug
		subject Subject
		action  Action
		want    bool
	}{
		// Developer: everything with secrets and folders.
		{RoleMember, SubjectSecrets, ActionReadValue, true},
		{RoleMember, SubjectSecrets, ActionCreate, true},
		{RoleMember, SubjectSecrets, ActionDelete, true},
		{RoleMember, SubjectSecretFolders, ActionCreate, true},
		{RoleMember, SubjectSecretFolders, ActionDelete, true},
		{RoleMember, SubjectEnvironments, ActionRead, true},
		{RoleMember, SubjectEnvironments, ActionCreate, false},
		{RoleMember, SubjectMember, ActionRead, true},
		{RoleMember, SubjectRole, ActionRead, true},
		{RoleMember, SubjectRole, ActionEdit, false},
		{RoleMember, SubjectProject, ActionEdit, false},
		// Viewer: reads, and changes nothing.
		{RoleViewer, SubjectSecrets, ActionDescribeSecret, true},
		{RoleViewer, SubjectSecrets, ActionReadValue, true},
		{RoleViewer, SubjectSecrets, ActionCreate, false},
		{RoleViewer, SubjectSecrets, ActionEdit, false},
		{RoleViewer, SubjectSecretFolders, ActionRead, true},
		{RoleViewer, SubjectSecretFolders, ActionCreate, false},
		{RoleViewer, SubjectEnvironments, ActionRead, true},
		{RoleViewer, SubjectMember, ActionRead, true},
		{RoleViewer, SubjectProject, ActionEdit, false},
		// No access: nothing at all.
		{RoleNoAccess, SubjectSecrets, ActionDescribeSecret, false},
		{RoleNoAccess, SubjectSecretFolders, ActionRead, false},
	}
	for _, tc := range tests {
		if got := Allowed(roleDocument(t, tc.role), tc.subject, tc.action, anywhere); got != tc.want {
			t.Errorf("%s %s %s = %v, want %v", tc.role, tc.action, tc.subject, got, tc.want)
		}
	}
	if len(roleDocument(t, RoleNoAccess)) != 0 {
		t.Error("no-access has rules")
	}
}

// Granting is admin's alone: it is what makes a role a delegated
// administrator, and no other built-in carries it.
func TestOnlyAdminGrantsPrivileges(t *testing.T) {
	for _, r := range BuiltInProjectRoles() {
		for _, s := range []Subject{SubjectMember, SubjectIdentity, SubjectGroups} {
			got := Allowed(r.Permissions, s, ActionGrantPrivileges, nil)
			if want := r.Slug == RoleAdmin; got != want {
				t.Errorf("%s grant-privileges on %s = %v, want %v", r.Slug, s, got, want)
			}
		}
	}
}

func TestInstanceRoles(t *testing.T) {
	if got := InstanceRoles(); !reflect.DeepEqual(got, []InstanceRole{InstanceAdmin, InstanceMember}) {
		t.Errorf("instance roles: %v", got)
	}
	if !InstanceAdmin.Valid() || !InstanceMember.Valid() || InstanceRole("viewer").Valid() || InstanceRole("").Valid() {
		t.Error("instance role validity")
	}
}

// The lists handed out are copies, so a caller cannot reorder the roles
// everyone else sees.
func TestAccessorsReturnCopies(t *testing.T) {
	roles := BuiltInProjectRoles()
	roles[0].Slug = "tampered"
	if BuiltInProjectRoles()[0].Slug != RoleAdmin {
		t.Error("the built-in roles were changed from outside")
	}
	subjects := Subjects()
	subjects[0] = "tampered"
	if Subjects()[0] != SubjectSecrets {
		t.Error("the subject list was changed from outside")
	}
	actions := Actions(SubjectSecrets)
	actions[0] = "tampered"
	if Actions(SubjectSecrets)[0] != ActionDescribeSecret {
		t.Error("the action list was changed from outside")
	}
	keys := ConditionKeys(SubjectSecrets)
	keys[0] = "tampered"
	if ConditionKeys(SubjectSecrets)[0] != CondEnvironment {
		t.Error("the condition list was changed from outside")
	}
}

func TestTheSubjectTable(t *testing.T) {
	if !KnownSubject(SubjectSecrets) || KnownSubject("certificates") || KnownSubject("") {
		t.Error("KnownSubject")
	}
	if !KnownAction(SubjectSecrets, ActionReadValue) || KnownAction(SubjectSecrets, ActionRead) ||
		KnownAction(SubjectEnvironments, ActionReadValue) || KnownAction("certificates", ActionRead) {
		t.Error("KnownAction")
	}
	if got := ConditionKeys(SubjectSecrets); !reflect.DeepEqual(got, []ConditionKey{CondEnvironment, CondSecretPath, CondSecretName}) {
		t.Errorf("secrets conditions: %v", got)
	}
	if got := ConditionKeys(SubjectSecretFolders); !reflect.DeepEqual(got, []ConditionKey{CondEnvironment, CondSecretPath}) {
		t.Errorf("folder conditions: %v", got)
	}
	for _, s := range []Subject{SubjectEnvironments, SubjectMember, SubjectIdentity, SubjectGroups, SubjectRole, SubjectProject, SubjectAuditLogs} {
		if len(ConditionKeys(s)) != 0 {
			t.Errorf("%s takes conditions: %v", s, ConditionKeys(s))
		}
	}
	if got := Operators(); !reflect.DeepEqual(got, []Operator{OpEq, OpNeq, OpIn, OpGlob}) {
		t.Errorf("operators: %v", got)
	}
}

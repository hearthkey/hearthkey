package authz

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// parseDocument is what a request body goes through before validation.
func parseDocument(t *testing.T, raw string) (Document, error) {
	t.Helper()
	var d Document
	err := json.Unmarshal([]byte(raw), &d)
	return d, err
}

// The one document an instance privilege may carry, in both shapes CASL
// writes an action in.
func TestValidateInstanceDocumentAccepts(t *testing.T) {
	for _, raw := range []string{
		`[{"subject": "project", "action": ["create"]}]`,
		`[{"subject": "project", "action": "create"}]`,
		`[{"subject": "project", "action": ["create"], "inverted": false}]`,
		`[{"subject": "identity", "action": ["create"]}]`,
		`[{"subject": "organization", "action": ["create"]}]`,
	} {
		d, err := parseDocument(t, raw)
		if err != nil {
			t.Fatalf("%s: parse: %v", raw, err)
		}
		if err := ValidateInstanceDocument(d); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
}

// Anything else is permissions_invalid, naming the rule and why.
func TestValidateInstanceDocumentRefuses(t *testing.T) {
	for _, tc := range []struct {
		name   string
		raw    string
		index  int
		reason InvalidReason
	}{
		{"another action", `[{"subject": "project", "action": ["delete"]}]`, 0, InvalidNotGrantable},
		{"one action too many", `[{"subject": "project", "action": ["create", "delete"]}]`, 0, InvalidNotGrantable},
		{"another subject", `[{"subject": "member", "action": ["create"]}]`, 0, InvalidNotGrantable},
		{"another identity action", `[{"subject": "identity", "action": ["delete"]}]`, 0, InvalidNotGrantable},
		{"another organization action", `[{"subject": "organization", "action": ["edit"]}]`, 0, InvalidNotGrantable},
		{"two grantable permissions in one grant", `[{"subject": "project", "action": ["create"]}, {"subject": "identity", "action": ["create"]}]`, 1, InvalidNotGrantable},
		{"a subject this server does not have", `[{"subject": "certificates", "action": ["create"]}]`, 0, InvalidNotGrantable},
		{"inverted", `[{"subject": "project", "action": ["create"], "inverted": true}]`, 0, InvalidInverted},
		{"conditions", `[{"subject": "project", "action": ["create"], "conditions": {}}]`, 0, InvalidConditions},
		{"nothing at all", `[]`, 0, InvalidNotGrantable},
		{"the right rule twice", `[{"subject": "project", "action": ["create"]}, {"subject": "project", "action": ["create"]}]`, 1, InvalidNotGrantable},
		{"a second rule", `[{"subject": "project", "action": ["create"]}, {"subject": "member", "action": ["read"]}]`, 1, InvalidNotGrantable},
	} {
		d, err := parseDocument(t, tc.raw)
		if err != nil {
			t.Fatalf("%s: parse: %v", tc.name, err)
		}
		err = ValidateInstanceDocument(d)
		if !errors.Is(err, ErrPermissionsInvalid) {
			t.Errorf("%s: %v, want permissions_invalid", tc.name, err)
			continue
		}
		var coded *apierr.Error
		if !errors.As(err, &coded) {
			t.Fatalf("%s: %v is not a coded error", tc.name, err)
		}
		if coded.Params["index"] != tc.index || coded.Params["reason"] != string(tc.reason) {
			t.Errorf("%s: params %+v, want index %d reason %s", tc.name, coded.Params, tc.index, tc.reason)
		}
	}
}

// A condition on a subject that takes none is refused while the document is
// being read, before the instance grammar sees it, and says which key.
func TestInstanceDocumentWithConditionsIsRefusedOnParse(t *testing.T) {
	_, err := parseDocument(t, `[{"subject": "project", "action": ["create"], "conditions": {"environment": "dev"}}]`)
	var coded *apierr.Error
	if !errors.As(err, &coded) || coded.Code != "permissions_invalid" {
		t.Fatalf("%v", err)
	}
	if coded.Params["reason"] != string(InvalidUnknownCondition) {
		t.Fatalf("params %+v", coded.Params)
	}
}

// standing is an InstanceGrants for one user, as the store would answer.
type standing struct {
	role       InstanceRole
	privileges []Document
	err        error
}

func (s standing) InstanceStanding(context.Context, uuid.UUID) (InstanceRole, []Document, error) {
	return s.role, s.privileges, s.err
}

func mustDocument(t *testing.T, raw string) Document {
	t.Helper()
	d, err := parseDocument(t, raw)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Who may create a project: an administrator, or the holder of a live grant.
func TestCanCreateProjects(t *testing.T) {
	create := mustDocument(t, `[{"subject": "project", "action": ["create"]}]`)
	forbid := mustDocument(t, `[{"subject": "project", "action": ["create"], "inverted": true}]`)
	user := model.Principal{Type: model.PrincipalUser, ID: uuid.New()}

	for _, tc := range []struct {
		name    string
		caller  model.Principal
		holds   standing
		allowed bool
	}{
		{"an administrator", user, standing{role: InstanceAdmin}, true},
		{"a member with nothing", user, standing{role: InstanceMember}, false},
		{"a member with a live grant", user, standing{role: InstanceMember, privileges: []Document{create}}, true},
		{"a member whose grant has expired", user, standing{role: InstanceMember}, false},
		{"someone with no instance role at all", user, standing{privileges: []Document{create}}, true},
		{"a forbid rule, which wins", user, standing{role: InstanceMember, privileges: []Document{forbid, create}}, false},
		{"an administrator with a forbid rule, who is still an administrator", user,
			standing{role: InstanceAdmin, privileges: []Document{forbid}}, true},
		{"an identity", model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()},
			standing{role: InstanceAdmin, privileges: []Document{create}}, false},
	} {
		got, err := CanCreateProjects(context.Background(), tc.holds, tc.caller)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.allowed {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.allowed)
		}
	}
}

// An identity is answered without asking storage anything, and a storage
// failure is never read as a refusal.
func TestCanCreateProjectsStorage(t *testing.T) {
	boom := errors.New("no database")
	identity := model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()}
	if ok, err := CanCreateProjects(context.Background(), standing{err: boom}, identity); ok || err != nil {
		t.Fatalf("identity: %v %v", ok, err)
	}
	user := model.Principal{Type: model.PrincipalUser, ID: uuid.New()}
	if _, err := CanCreateProjects(context.Background(), standing{err: boom}, user); !errors.Is(err, boom) {
		t.Fatalf("user: %v", err)
	}
}

// A document a client sent is evaluated as it is stored, not as it was meant:
// a grant of something else grants nothing.
func TestGrantsProjectCreation(t *testing.T) {
	other := mustDocument(t, `[{"subject": "member", "action": ["create"]}]`)
	if GrantsProjectCreation(InstanceMember, []Document{other}) {
		t.Error("a grant of another permission created projects")
	}
	if GrantsProjectCreation(InstanceMember, nil) {
		t.Error("no grants created projects")
	}
	if !GrantableInstancePermission(SubjectProject, ActionCreate) {
		t.Error("project: create is not grantable")
	}
	if GrantableInstancePermission(SubjectProject, ActionDelete) {
		t.Error("project: delete is grantable")
	}
}

// Who may create a machine identity: the same rule as projects, for its own
// permission, so a grant of one is not a grant of the other.
func TestCanCreateIdentities(t *testing.T) {
	identities := mustDocument(t, `[{"subject": "identity", "action": ["create"]}]`)
	projects := mustDocument(t, `[{"subject": "project", "action": ["create"]}]`)
	forbid := mustDocument(t, `[{"subject": "identity", "action": ["create"], "inverted": true}]`)
	user := model.Principal{Type: model.PrincipalUser, ID: uuid.New()}

	for _, tc := range []struct {
		name    string
		caller  model.Principal
		holds   standing
		allowed bool
	}{
		{"an administrator", user, standing{role: InstanceAdmin}, true},
		{"a member with nothing", user, standing{role: InstanceMember}, false},
		{"a member granted identity: create", user, standing{role: InstanceMember, privileges: []Document{identities}}, true},
		{"a member granted only project: create", user, standing{role: InstanceMember, privileges: []Document{projects}}, false},
		{"a forbid rule, which wins", user, standing{role: InstanceMember, privileges: []Document{identities, forbid}}, false},
		{"an identity", model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()},
			standing{role: InstanceAdmin, privileges: []Document{identities}}, false},
	} {
		got, err := CanCreateIdentities(context.Background(), tc.holds, tc.caller)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.allowed {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.allowed)
		}
		if tc.caller.Type == model.PrincipalUser && GrantsIdentityCreation(tc.holds.role, tc.holds.privileges) != tc.allowed {
			t.Errorf("%s: GrantsIdentityCreation disagrees with CanCreateIdentities", tc.name)
		}
	}
	if GrantsProjectCreation(InstanceMember, []Document{identities}) {
		t.Error("a grant of identity: create created projects")
	}
}

// Only an administrator manages every identity; anybody else manages the ones
// they created, which is the store's predicate, not this.
func TestManagesEveryIdentity(t *testing.T) {
	if !ManagesEveryIdentity(InstanceAdmin) {
		t.Error("an administrator does not manage every identity")
	}
	for _, role := range []InstanceRole{InstanceMember, ""} {
		if ManagesEveryIdentity(role) {
			t.Errorf("%q manages every identity", role)
		}
	}
}

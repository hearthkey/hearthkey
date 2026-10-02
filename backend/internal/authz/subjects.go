package authz

import "slices"

// Subject is the kind of thing a rule is about. A document may name subjects
// this server does not have, since Infisical has several dozen; those are
// kept and match nothing.
type Subject string

// The subjects Hearthkey knows.
const (
	// SubjectSecrets is the secrets themselves.
	SubjectSecrets Subject = "secrets"
	// SubjectSecretFolders is the project's folder tree, which every one of
	// its environments shares. A folder is in no environment, so its rules
	// take no environment condition; what a change to a folder does to the
	// secrets inside it is judged per environment, as secrets.
	SubjectSecretFolders Subject = "secret-folders"
	// SubjectEnvironments is the environments of the project.
	SubjectEnvironments Subject = "environments"
	// SubjectMember is the user memberships of the project.
	SubjectMember Subject = "member"
	// SubjectIdentity is the identity memberships of the project. Creating
	// identities themselves is the instance permission of the same name
	// (instance.go), which no project document grants.
	SubjectIdentity Subject = "identity"
	// SubjectGroups is the group memberships of the project.
	SubjectGroups Subject = "groups"
	// SubjectRole is the project's custom roles.
	SubjectRole Subject = "role"
	// SubjectProject is the project itself: rename, describe, delete.
	SubjectProject Subject = "project"
	// SubjectAuditLogs is reserved. It is accepted in documents and grants
	// nothing until a stored audit log exists.
	SubjectAuditLogs Subject = "audit-logs"
)

// Action is what a rule allows or forbids on its subject. Actions this
// server does not know are kept and match nothing.
type Action string

// The actions. Most subjects take the four CRUD ones; secrets split reading
// into seeing that a key exists and reading its value.
const (
	// ActionDescribeSecret is seeing that a key exists, with its comment and
	// version. Listing needs it.
	ActionDescribeSecret Action = "describeSecret"
	// ActionReadValue is reading the value. Get and export need it.
	ActionReadValue Action = "readValue"
	// ActionRead is reading anything that is not a secret.
	ActionRead Action = "read"
	// ActionCreate makes a new one.
	ActionCreate Action = "create"
	// ActionEdit changes an existing one.
	ActionEdit Action = "edit"
	// ActionDelete removes one.
	ActionDelete Action = "delete"
	// ActionGrantPrivileges changes what someone else may do: assigning a
	// role or adding a privilege on that membership subject.
	ActionGrantPrivileges Action = "grant-privileges"
)

// ConditionKey is a property of the resource that a rule's conditions test.
type ConditionKey string

// The condition keys. Which of them a subject takes is in the table below;
// anything else is refused, since a condition that is not evaluated would
// widen the rule it was written to narrow.
const (
	// CondEnvironment is the environment slug.
	CondEnvironment ConditionKey = "environment"
	// CondSecretPath is the folder path: the folder holding the secret, or,
	// for a folder, its own path.
	CondSecretPath ConditionKey = "secretPath"
	// CondSecretName is the secret's key.
	CondSecretName ConditionKey = "secretName"
)

// subjectSpec is one row of the subject table: what a subject can be asked
// and what its rules may be narrowed by.
type subjectSpec struct {
	actions    []Action
	conditions []ConditionKey
}

// crud is what most subjects take.
var crud = []Action{ActionRead, ActionCreate, ActionEdit, ActionDelete}

// membership subjects add granting on top of crud.
var membershipActions = append(slices.Clone(crud), ActionGrantPrivileges)

// subjects is the table. Adding a subject or an action here is what makes the
// built-in roles gain it, since they are computed from this.
var subjects = map[Subject]subjectSpec{
	SubjectSecrets: {
		actions:    []Action{ActionDescribeSecret, ActionReadValue, ActionCreate, ActionEdit, ActionDelete},
		conditions: []ConditionKey{CondEnvironment, CondSecretPath, CondSecretName},
	},
	SubjectSecretFolders: {
		actions:    crud,
		conditions: []ConditionKey{CondSecretPath},
	},
	SubjectEnvironments: {actions: crud},
	SubjectMember:       {actions: membershipActions},
	SubjectIdentity:     {actions: membershipActions},
	SubjectGroups:       {actions: membershipActions},
	SubjectRole:         {actions: crud},
	SubjectProject:      {actions: []Action{ActionEdit, ActionDelete}},
	SubjectAuditLogs:    {actions: []Action{ActionRead}},
}

// subjectOrder is the order a role editor shows them in.
var subjectOrder = []Subject{
	SubjectSecrets, SubjectSecretFolders, SubjectEnvironments,
	SubjectMember, SubjectIdentity, SubjectGroups,
	SubjectRole, SubjectProject, SubjectAuditLogs,
}

// Subjects lists every subject this server knows, in subjectOrder.
func Subjects() []Subject { return slices.Clone(subjectOrder) }

// Actions lists what can be asked of a subject, or nothing for a subject
// this server does not know.
func Actions(s Subject) []Action { return slices.Clone(subjects[s].actions) }

// ConditionKeys lists what a subject's rules may be narrowed by.
func ConditionKeys(s Subject) []ConditionKey { return slices.Clone(conditionKeys(s)) }

// conditionKeys is the unexported form, without the copy.
func conditionKeys(s Subject) []ConditionKey { return subjects[s].conditions }

// KnownSubject reports whether this server has the subject. An unknown one is
// kept in a document and matches nothing.
func KnownSubject(s Subject) bool {
	_, ok := subjects[s]
	return ok
}

// KnownAction reports whether the subject takes the action. An unknown one is
// kept in a document and matches nothing.
func KnownAction(s Subject, a Action) bool {
	return slices.Contains(subjects[s].actions, a)
}

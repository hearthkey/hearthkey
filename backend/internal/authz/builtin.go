package authz

import (
	"slices"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

var (
	// ErrRoleNotFound answers a role slug this instance does not have,
	// whether it was asked for on a project or on the instance itself.
	ErrRoleNotFound = apierr.New("role_not_found", "no such role")
	// ErrPermissionDenied answers a caller who holds no permission for what
	// they asked. Its params name the subject and the action, so a client
	// can word the refusal; use Denied to build one.
	ErrPermissionDenied = apierr.New("permission_denied", "you do not have permission to do this")
	// ErrRoleCannotBeHidden answers hiding the admin role, which project
	// creation, joining and the last-administrator guard all depend on. It
	// lives here, with Hideable, because both places that raise it — one
	// project's list and the instance-wide one — are asking Hideable's
	// question, and a code is registered once. It carries no params: the only
	// role it can ever name is admin.
	ErrRoleCannotBeHidden = apierr.New("role_cannot_be_hidden", "the admin role cannot be hidden")
)

// Denied returns ErrPermissionDenied naming what was refused.
func Denied(subject Subject, action Action) error {
	return ErrPermissionDenied.With(map[string]any{"subject": string(subject), "action": string(action)})
}

// RoleSlug names a project role: one of the built-in slugs, or the slug of a
// custom role of that project.
type RoleSlug string

// The built-in project roles, plus the marker a membership uses when it names
// a custom role instead.
const (
	// RoleAdmin may do everything, including granting access.
	RoleAdmin RoleSlug = "admin"
	// RoleMember is shown as Developer: everything with secrets, nothing
	// about who has access.
	RoleMember RoleSlug = "member"
	// RoleViewer reads and changes nothing.
	RoleViewer RoleSlug = "viewer"
	// RoleNoAccess grants nothing. It is the base for a membership that
	// exists only to carry additional privileges.
	RoleNoAccess RoleSlug = "no-access"
	// RoleCustom is what a membership names when the role it points at is a
	// row rather than one of the above, with the id beside it, as Infisical
	// has it. It is not itself a role.
	RoleCustom RoleSlug = "custom"
)

// BuiltInRole is a role that lives in code rather than in a row, so that it
// gains the right actions when a new subject ships and cannot be edited into
// something surprising. Its Permissions must not be modified.
type BuiltInRole struct {
	// Slug is what a membership names.
	Slug RoleSlug
	// Name is how it is shown.
	Name string
	// Description is one English sentence about what it grants.
	Description string
	// Permissions is its rule list, computed from the subject table.
	Permissions Document
	// Hideable says whether an instance or a project may take this role out
	// of the pickers. Hiding removes a choice, never access.
	Hideable bool
}

// allow builds an unconditional allow rule.
func allow(subject Subject, actions ...Action) Rule {
	return Rule{Subject: subject, Action: actions}
}

// adminDocument is every action on every subject, including granting.
func adminDocument() Document {
	d := make(Document, 0, len(subjectOrder))
	for _, s := range subjectOrder {
		d = append(d, allow(s, Actions(s)...))
	}
	return d
}

// memberDocument is everything on secrets and folders, and reading the shape
// of the project. It deliberately has no grant-privileges: a Developer
// cannot change who has access.
func memberDocument() Document {
	return Document{
		allow(SubjectSecrets, Actions(SubjectSecrets)...),
		allow(SubjectSecretFolders, Actions(SubjectSecretFolders)...),
		allow(SubjectEnvironments, ActionRead),
		allow(SubjectMember, ActionRead),
		allow(SubjectIdentity, ActionRead),
		allow(SubjectGroups, ActionRead),
		allow(SubjectRole, ActionRead),
	}
}

// viewerDocument is reading secrets and reading everything else that can be
// read.
func viewerDocument() Document {
	d := make(Document, 0, len(subjectOrder))
	d = append(d, allow(SubjectSecrets, ActionDescribeSecret, ActionReadValue))
	for _, s := range subjectOrder {
		if s == SubjectSecrets || !KnownAction(s, ActionRead) {
			continue
		}
		d = append(d, allow(s, ActionRead))
	}
	return d
}

// builtInProjectRoles is the list, in the order a picker shows it. Every slug
// here is reserved: a custom role may not take one.
var builtInProjectRoles = []BuiltInRole{
	{
		Slug:        RoleAdmin,
		Name:        "Admin",
		Description: "Every action on every subject, including granting access to others.",
		Permissions: adminDocument(),
	},
	{
		Slug:        RoleMember,
		Name:        "Developer",
		Description: "Everything on secrets and folders, and reading the rest. Cannot change who has access.",
		Permissions: memberDocument(),
		Hideable:    true,
	},
	{
		Slug:        RoleViewer,
		Name:        "Viewer",
		Description: "Reads secrets and everything else, and changes nothing.",
		Permissions: viewerDocument(),
		Hideable:    true,
	},
	{
		Slug:        RoleNoAccess,
		Name:        "No access",
		Description: "Nothing. The base for a membership that exists only to carry additional privileges.",
		Hideable:    true,
	},
}

// BuiltInProjectRoles returns the built-in project roles in picker order. The
// documents they carry are shared and must not be modified.
func BuiltInProjectRoles() []BuiltInRole { return slices.Clone(builtInProjectRoles) }

// BuiltInProjectRole returns the built-in role with this slug.
func BuiltInProjectRole(slug RoleSlug) (BuiltInRole, bool) {
	for _, r := range builtInProjectRoles {
		if r.Slug == slug {
			return r, true
		}
	}
	return BuiltInRole{}, false
}

// ReservedRoleSlugs are the slugs a custom role may not take: the four
// built-in ones and the marker a membership names a custom role with. A custom
// role called "custom" would be unaddressable, since every route and every
// body reads that slug as the marker.
func ReservedRoleSlugs() []RoleSlug {
	out := make([]RoleSlug, 0, len(builtInProjectRoles)+1)
	for _, r := range builtInProjectRoles {
		out = append(out, r.Slug)
	}
	return append(out, RoleCustom)
}

// ReservedRoleSlug reports whether slug is one of those.
func ReservedRoleSlug(slug RoleSlug) bool {
	return slug == RoleCustom || BuiltInRoleSlug(slug)
}

// BuiltInRoleSlug reports whether slug belongs to a built-in role. It is the
// narrower question: "custom" is reserved and is not a role.
func BuiltInRoleSlug(slug RoleSlug) bool {
	_, ok := BuiltInProjectRole(slug)
	return ok
}

// Hideable reports whether the built-in role with this slug may be hidden,
// for an instance or for one project. Every built-in but admin may; admin may
// not, because project creation, joining a project and the guard that keeps
// one administrator all depend on it. A slug that is not a built-in
// role is not hideable: custom roles are deleted rather than hidden.
func Hideable(slug RoleSlug) bool {
	r, ok := BuiltInProjectRole(slug)
	return ok && r.Hideable
}

// InstanceRole is the role a user or a group holds on the instance itself,
// which is Infisical's organization role. It carries no rule document:
// what an instance admin may do is not expressed as permissions, and
// everything else at instance level is a granted privilege.
type InstanceRole string

// The instance roles.
const (
	// InstanceAdmin administers the instance: users, groups, settings. It
	// carries no access to any project's secrets; an admin joins a project,
	// audited, like anyone else.
	InstanceAdmin InstanceRole = "admin"
	// InstanceMember is an ordinary account.
	InstanceMember InstanceRole = "member"
)

var instanceRoles = []InstanceRole{InstanceAdmin, InstanceMember}

// InstanceRoles lists the instance roles.
func InstanceRoles() []InstanceRole { return slices.Clone(instanceRoles) }

// Valid reports whether r is one of them.
func (r InstanceRole) Valid() bool { return slices.Contains(instanceRoles, r) }

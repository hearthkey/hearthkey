package authz

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// An organization is a delegated instance inside the instance, and the
// questions asked at its level have a vocabulary of their own. "project" there
// is the organization's projects, and creating one is the only thing asked of
// it; "member", "identity" and "groups" are its people, machines and groups;
// "organization" is the organization itself and "policy" its policy. That is
// why an organization rule is read against its own subject table below rather
// than a project's, where "project" means one project and takes edit and
// delete.
//
// An organization membership carries organization roles: admin, member or
// no-access, built-in only, Go values computed from that table like the
// project roles. They govern the organization and never reach a project's
// contents by themselves.

// SubjectPolicy is an organization's policy: its two-step requirement, its
// session and token caps, whether it takes external members, the roles it
// hides. It is an organization subject only.
const SubjectPolicy Subject = "policy"

// The organization roles.
const (
	// OrgRoleAdmin administers the organization: its people, identities,
	// groups, roles, policy and projects. It reads no secret by itself.
	OrgRoleAdmin RoleSlug = "admin"
	// OrgRoleMember reads the organization's people and its policy.
	OrgRoleMember RoleSlug = "member"
	// OrgRoleNoAccess lists the organization for its holder and grants
	// nothing, so somebody can hold project roles there without reading its
	// people.
	OrgRoleNoAccess RoleSlug = "no-access"
)

// organizationSubjects is the subject table at organization scope.
var organizationSubjects = map[Subject]subjectSpec{
	SubjectOrganization: {actions: []Action{ActionRead, ActionEdit, ActionDelete}},
	SubjectMember:       {actions: membershipActions},
	SubjectIdentity:     {actions: membershipActions},
	SubjectGroups:       {actions: membershipActions},
	SubjectProject:      {actions: []Action{ActionCreate}},
	SubjectPolicy:       {actions: []Action{ActionRead, ActionEdit}},
	SubjectRole:         {actions: crud},
	SubjectAuditLogs:    {actions: []Action{ActionRead}},
}

// grantableOrganizationPermissions is what an organization privilege that
// governs the organization itself may carry: creating projects in it and
// creating machine identities it owns. Reading the audit log joins them when
// the audit log exists, so nobody holds a grant that does nothing.
var grantableOrganizationPermissions = map[Subject][]Action{
	SubjectProject:  {ActionCreate},
	SubjectIdentity: {ActionCreate},
}

// GrantableOrganizationPermission reports whether this subject and action can
// be given to someone as an organization privilege.
func GrantableOrganizationPermission(subject Subject, action Action) bool {
	return slices.Contains(grantableOrganizationPermissions[subject], action)
}

// ValidateOrganizationDocument checks a document offered as an organization
// privilege on the organization itself. It is as strict as an instance
// privilege's, for the same reason: exactly one rule, naming a grantable
// organization permission, with no forbid and no conditions; anything else is
// permissions_invalid with not_grantable beside the usual reasons. A privilege
// an organization membership applies in its projects is a project document
// and is validated as one.
func ValidateOrganizationDocument(d Document) error {
	return validateGrant(d, GrantableOrganizationPermission)
}

// KnownOrganizationSubject reports whether the organization's subject table
// has the subject.
func KnownOrganizationSubject(s Subject) bool {
	_, ok := organizationSubjects[s]
	return ok
}

// KnownOrganizationAction reports whether an organization-scope subject takes
// the action. Anything else allows nothing there, however many rules name it.
func KnownOrganizationAction(s Subject, a Action) bool {
	return slices.Contains(organizationSubjects[s].actions, a)
}

// orgAdminDocument is every action at organization scope but reading the
// audit log, which arrives with the audit log and is granted then.
func orgAdminDocument() Document {
	return Document{
		allow(SubjectOrganization, ActionRead, ActionEdit, ActionDelete),
		allow(SubjectMember, membershipActions...),
		allow(SubjectIdentity, membershipActions...),
		allow(SubjectGroups, membershipActions...),
		allow(SubjectProject, ActionCreate),
		allow(SubjectPolicy, ActionRead, ActionEdit),
		allow(SubjectRole, crud...),
	}
}

// orgMemberDocument is reading the organization, its people and its policy.
func orgMemberDocument() Document {
	return Document{
		allow(SubjectOrganization, ActionRead),
		allow(SubjectMember, ActionRead),
		allow(SubjectPolicy, ActionRead),
	}
}

// builtInOrganizationRoles is the list, in the order a picker shows it. None of
// them can be hidden or edited.
var builtInOrganizationRoles = []BuiltInRole{
	{
		Slug:        OrgRoleAdmin,
		Name:        "Admin",
		Description: "Administers the organization: people, identities, groups, roles, policy and projects. Reads no secret without a project role.",
		Permissions: orgAdminDocument(),
	},
	{
		Slug:        OrgRoleMember,
		Name:        "Member",
		Description: "Reads the organization, its people and its policy.",
		Permissions: orgMemberDocument(),
	},
	{
		Slug:        OrgRoleNoAccess,
		Name:        "No access",
		Description: "Nothing at the organization. Lists it, and is the base for project roles alone.",
	},
}

// BuiltInOrganizationRoles returns the organization roles in picker order. The
// documents they carry are shared and must not be modified.
func BuiltInOrganizationRoles() []BuiltInRole { return slices.Clone(builtInOrganizationRoles) }

// BuiltInOrganizationRole returns the organization role with this slug.
func BuiltInOrganizationRole(slug RoleSlug) (BuiltInRole, bool) {
	for _, r := range builtInOrganizationRoles {
		if r.Slug == slug {
			return r, true
		}
	}
	return BuiltInRole{}, false
}

// OrganizationGrants is what an organization question needs from storage:
// where one principal stands in one organization. The window of a temporary
// assignment is filtered in that query, never here.
type OrganizationGrants interface {
	OrganizationStanding(ctx context.Context, organization uuid.UUID, principal model.Principal) (Standing, error)
}

// OrganizationResolution is what a caller may do at one organization: whether
// they hold a membership of it at all, the organization roles they hold, and
// the flat rule list those and their organization privileges stand for.
// Handlers ask it questions; they never read the rules themselves.
type OrganizationResolution struct {
	// Member says the caller holds an organization membership, their own or a
	// group's. Holding one that carries nothing is a member who may do
	// nothing, not a stranger.
	Member bool
	// Roles are the organization role slugs held, sorted, each once.
	Roles []RoleSlug
	// ViaGroups is which of them came through a group, in slug order.
	ViaGroups []GroupRoles
	// Rules is every role's document and every organization privilege's,
	// concatenated. Order never changes a verdict, because a forbid rule
	// always wins.
	Rules Document
	// Privileges is the organization privileges in force alone, concatenated:
	// what the caller holds there beyond their roles.
	Privileges Document
	// ProjectRoles are the slugs of the project roles the caller's
	// memberships apply in every project the organization owns, sorted, each
	// once. They decide nothing at the organization.
	ProjectRoles []RoleSlug
	// Origins says where each stretch of Rules came from, for the explainer.
	Origins []Origin
}

// ResolveOrganization reads where a caller stands in one organization and
// expands it into rules. Nothing is cached, so a membership removed or a role
// expired lands on the caller's next call. It is the resolution of a project
// without the project half: the organization memberships the caller holds,
// directly or through a group, their organization roles and their
// organization privileges.
func ResolveOrganization(ctx context.Context, g OrganizationGrants, organization uuid.UUID, principal model.Principal) (OrganizationResolution, error) {
	standing, err := g.OrganizationStanding(ctx, organization, principal)
	if err != nil {
		return OrganizationResolution{}, err
	}
	return OrganizationResolutionOf(standing), nil
}

// OrganizationResolutionOf expands a standing already read, for a listing that
// read the standings of a whole page at once.
func OrganizationResolutionOf(standing Standing) OrganizationResolution {
	res := OrganizationResolution{
		Member: standing.Member, Roles: slices.Clone(standing.Roles), ViaGroups: slices.Clone(standing.Groups),
		ProjectRoles: slices.Clone(standing.ProjectRoles), Privileges: Document{},
	}
	if res.Roles == nil {
		res.Roles = []RoleSlug{}
	}
	if res.ViaGroups == nil {
		res.ViaGroups = []GroupRoles{}
	}
	if res.ProjectRoles == nil {
		res.ProjectRoles = []RoleSlug{}
	}
	slices.Sort(res.Roles)
	res.Roles = slices.Compact(res.Roles)
	slices.Sort(res.ProjectRoles)
	res.ProjectRoles = slices.Compact(res.ProjectRoles)
	// A slug that is not an organization role grants nothing, as an unknown
	// subject in a document does. Organization roles are built-in only, so a
	// custom role on this side reads as nothing.
	grants := slices.Clone(standing.RoleGrants)
	for _, slug := range res.Roles {
		// A role named with no grant beside it is held directly.
		if !slices.ContainsFunc(grants, func(g Grant) bool { return g.Slug == slug && g.CustomRoleID == nil }) {
			grants = append(grants, Grant{Slug: slug})
		}
	}
	res.Rules, res.Origins = expandRoles(grants, BuiltInOrganizationRole)
	for _, p := range standing.Privileges {
		res.Privileges = append(res.Privileges, p.Permissions...)
	}
	res.Rules, res.Origins = appendGrants(res.Rules, res.Origins, SourcePrivilege, standing.Privileges)
	return res
}

// Allowed reports whether the caller's organization rules allow this action:
// an allow rule names it and no forbid rule does. A subject or action that is
// not in the organization table allows nothing.
func (r OrganizationResolution) Allowed(subject Subject, action Action) bool {
	if !KnownOrganizationAction(subject, action) {
		return false
	}
	return allows(r.Rules, subject, action, nil)
}

// Decide is Allowed with the rules that produced the answer, for the
// organization's explainer.
func (r OrganizationResolution) Decide(subject Subject, action Action) Decision {
	if !KnownOrganizationAction(subject, action) {
		return Decision{Reason: ReasonNoRule}
	}
	return decide(r.Rules, subject, action, nil)
}

// Explain says which role or privilege the rule at this index of Rules came
// from, and where that rule sits in that document.
func (r OrganizationResolution) Explain(index int) (Origin, int, bool) {
	return explain(r.Origins, index)
}

// Require is Allowed as a refusal naming the subject and the action.
func (r OrganizationResolution) Require(subject Subject, action Action) error {
	if !r.Allowed(subject, action) {
		return Denied(subject, action)
	}
	return nil
}

// HasRole reports whether the caller holds this organization role. It is for
// saying who administers the organization — the last-administrator guard, the
// two-step requirement that applies to admins — never for deciding whether
// something is allowed: that is what the rules are for.
func (r OrganizationResolution) HasRole(slug RoleSlug) bool { return slices.Contains(r.Roles, slug) }

// CanCreateOrganizations reports whether this caller may create an
// organization: an instance administrator, or the holder of a live instance
// privilege granting organization: create. An identity never may. Whether the
// licence lets organizations grow is a separate question, asked by name where
// the organization is created.
func CanCreateOrganizations(ctx context.Context, g InstanceGrants, caller model.Principal) (bool, error) {
	return canInstance(ctx, g, caller, SubjectOrganization, ActionCreate)
}

package authz

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// The instance is the level above every project: its users, its identities,
// its groups, its settings, and the projects themselves. An instance
// administrator holds all of it. Everyone else holds nothing there by default,
// and an administrator hands out one permission at a time as an *instance
// privilege*: a rule document, in the same format a role carries, attached to
// one holder and optionally to a window of time.
//
// Three permissions are grantable — creating projects, creating machine
// identities and creating organizations — so the grammar below is deliberately
// narrow: a document that says anything else is refused on the way in rather
// than stored and ignored, which keeps the table unchanged when more
// permissions become grantable. The vocabulary is the same as a project
// document's one level up — at instance level the subject "project" is this
// instance's projects and "identity" its machine identities, and "create" is
// making one — which is why an instance rule is not evaluated against the
// project subject table, where "project" means one project and takes edit and
// delete, and "identity" means the identity memberships of that project.

// SubjectOrganization is the instance's organizations. It is an instance
// subject only: nothing inside a project is about an organization, so it is
// not in the project subject table.
const SubjectOrganization Subject = "organization"

// grantableInstancePermissions is what an instance privilege may carry. It is
// not the whole list of instance permissions: an administrator holds those by
// being one, and custom instance roles, which would need to name the rest, are
// out of scope.
var grantableInstancePermissions = map[Subject][]Action{
	SubjectProject:      {ActionCreate},
	SubjectIdentity:     {ActionCreate},
	SubjectOrganization: {ActionCreate},
}

// GrantableInstancePermission reports whether this subject and action can be
// given to someone as an instance privilege.
func GrantableInstancePermission(subject Subject, action Action) bool {
	return slices.Contains(grantableInstancePermissions[subject], action)
}

// InvalidNotGrantable joins the reasons in document.go: the rule is a rule,
// but what it names cannot be granted as an instance privilege. It is the
// answer to a subject or an action outside the table above, and to a document
// that does not hold exactly one rule.
const InvalidNotGrantable InvalidReason = "not_grantable"

// ValidateInstanceDocument checks a document offered as an instance privilege.
// It is stricter than a role's document on purpose: unknown subjects and
// actions are kept in a role because it round-trips from Infisical, while a
// privilege is granted here and now and must mean exactly what it says. The
// error names the rule at fault and why, as everywhere else.
func ValidateInstanceDocument(d Document) error {
	return validateGrant(d, GrantableInstancePermission)
}

// validateGrant is the check a privilege that hands out one permission gets,
// at the instance and at an organization: every rule well formed and naming a
// permission grantable there, and exactly one of them.
func validateGrant(d Document, grantable func(Subject, Action) bool) error {
	for i, r := range d {
		if reason := invalidGrantRule(r, grantable); reason != "" {
			return invalid(i, reason)
		}
	}
	switch {
	case len(d) == 0:
		// Nothing to grant: the rule that is missing is the first one.
		return invalid(0, InvalidNotGrantable)
	case len(d) > 1:
		// A grant is one permission, so a second rule cannot be part of it;
		// a second permission is a second grant.
		return invalid(1, InvalidNotGrantable)
	}
	return nil
}

// invalidGrantRule returns what is wrong with one rule of a grant, or the
// empty reason.
func invalidGrantRule(r Rule, grantable func(Subject, Action) bool) InvalidReason {
	switch {
	case r.Inverted:
		// A forbid rule would take away what nobody holds by default.
		return InvalidInverted
	case r.Conditions != nil || r.rawConditions != nil:
		// A grantable permission is not about a resource, so there is nothing
		// for a condition to narrow; accepting one would mean ignoring it.
		return InvalidConditions
	case len(r.Action) == 0:
		return InvalidAction
	}
	for _, a := range r.Action {
		if !grantable(r.Subject, a) {
			return InvalidNotGrantable
		}
	}
	return ""
}

// InstanceGrants is what an instance question needs from storage: where one
// user stands on the instance itself. It is an interface because this package
// reads rules and nothing else — no HTTP, no database — so whoever holds the
// store answers it.
type InstanceGrants interface {
	// InstanceStanding returns the instance role this user's membership
	// carries, empty when they hold none, and the permission document of every
	// instance privilege of theirs whose window contains now. The expiry check
	// belongs to that query, not here: an expired grant is simply not returned.
	InstanceStanding(ctx context.Context, user uuid.UUID) (InstanceRole, []Document, error)
}

// CanCreateProjects reports whether this caller may create a project. An
// instance administrator may; so does the holder of a live instance privilege
// granting project: create. An identity never may — creating a project is a
// user-session route, and an identity holds no instance standing — and nothing
// here is remembered between calls, so a grant and a revocation both take
// effect on the caller's next request.
func CanCreateProjects(ctx context.Context, g InstanceGrants, caller model.Principal) (bool, error) {
	return canInstance(ctx, g, caller, SubjectProject, ActionCreate)
}

// GrantsProjectCreation is the same verdict from a standing that has already
// been read: what a listing of people uses, so that it asks the database once
// rather than once per person. The rule is in one place either way.
func GrantsProjectCreation(role InstanceRole, privileges []Document) bool {
	return GrantsInstancePermission(role, privileges, SubjectProject, ActionCreate)
}

// CanCreateIdentities reports whether this caller may create a machine
// identity: an instance administrator, or the holder of a live instance
// privilege granting identity: create. An identity never may, for the reason
// it may not create a project. It is CanCreateProjects' rule for the other
// permission, and nothing is cached either.
func CanCreateIdentities(ctx context.Context, g InstanceGrants, caller model.Principal) (bool, error) {
	return canInstance(ctx, g, caller, SubjectIdentity, ActionCreate)
}

// GrantsIdentityCreation is CanCreateIdentities from a standing already read.
func GrantsIdentityCreation(role InstanceRole, privileges []Document) bool {
	return GrantsInstancePermission(role, privileges, SubjectIdentity, ActionCreate)
}

// ManagesEveryIdentity reports whether a user holding this instance role
// manages every machine identity — renames, rotates and deletes it — rather
// than only the ones they created. An instance administrator does, which is
// also who manages an identity whose creator is unknown or gone.
func ManagesEveryIdentity(role InstanceRole) bool {
	return role == InstanceAdmin
}

// canInstance asks storage where a user stands and answers one grantable
// instance permission from it.
func canInstance(ctx context.Context, g InstanceGrants, caller model.Principal, subject Subject, action Action) (bool, error) {
	if caller.Type != model.PrincipalUser {
		return false, nil
	}
	role, privileges, err := g.InstanceStanding(ctx, caller.ID)
	if err != nil {
		return false, err
	}
	return GrantsInstancePermission(role, privileges, subject, action), nil
}

// GrantsInstancePermission is the one rule for a grantable instance
// permission: an administrator holds every one, and anybody else holds one
// when a grant in force allows it and none forbids it.
func GrantsInstancePermission(role InstanceRole, privileges []Document, subject Subject, action Action) bool {
	if role == InstanceAdmin {
		return true
	}
	// A caller's rules are the concatenation of every grant they hold, so a
	// forbid rule in one of them wins over an allow in another, exactly as it
	// does inside a single document.
	var rules Document
	for _, d := range privileges {
		rules = append(rules, d...)
	}
	return grantsInstance(rules, subject, action)
}

// grantsInstance reports whether one document allows this instance permission:
// an allow rule names it and no forbid rule does, the same forbid-wins reading
// a project document gets. A rule carrying conditions matches nothing here,
// because an instance permission has no resource for them to hold about; the
// validation above is what keeps one from being stored in the first place.
func grantsInstance(d Document, subject Subject, action Action) bool {
	if !GrantableInstancePermission(subject, action) {
		return false
	}
	allowed := false
	for _, r := range d {
		if r.Subject != subject || r.Conditions != nil || r.rawConditions != nil {
			continue
		}
		if !slices.Contains(r.Action, action) {
			continue
		}
		if r.Inverted {
			return false
		}
		allowed = true
	}
	return allowed
}

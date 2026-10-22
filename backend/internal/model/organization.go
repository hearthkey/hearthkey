package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
)

// RequireMFA is a two-step requirement: nobody, the administrators of the level
// that sets it, or everybody acting there signs in with a second step. The
// instance has one and so does each organization; each governs its own.
type RequireMFA string

const (
	// MFAOff asks nobody for a second step. It is what a level that has never
	// set the requirement has.
	MFAOff RequireMFA = "off"
	// MFAAdmins applies to whoever holds the admin role of the level that sets
	// it: the instance's administrators, or an organization's.
	MFAAdmins RequireMFA = "admins"
	// MFAEveryone applies to every person. Machine identities are never
	// affected: their credential is already a generated secret.
	MFAEveryone RequireMFA = "everyone"
)

// Valid reports whether r is one of the three levels.
func (r RequireMFA) Valid() bool {
	switch r {
	case MFAOff, MFAAdmins, MFAEveryone:
		return true
	}
	return false
}

// The ceilings an organization's policy durations live under: the instance's
// own lifetimes, which an organization may shorten and never lengthen, and the
// floor below which a duration is not a setting anybody means. They must stay
// in step with the organizations_*_range constraints.
const (
	MaxSessionIdleTimeout = 12 * time.Hour
	MaxSessionMaxLifetime = 30 * 24 * time.Hour
	MaxIdentityTokenTTL   = time.Hour
	MinPolicyDuration     = 5 * time.Minute
)

// Organization is a delegated instance inside the instance: it owns projects,
// has its own administrators, and has a policy that binds everyone acting
// inside it. The policy is on the row rather than on a role, so nobody routes
// around it by holding a different one.
type Organization struct {
	ID   uuid.UUID
	Name string
	// Slug is what a path segment names the organization by; ValidateSlug's
	// grammar, unique among live organizations.
	Slug        string
	Description string
	// RequireMFA is who must sign in with a second step to act on the
	// organization or its projects.
	RequireMFA RequireMFA
	// The three durations shorten the instance's; nil is the instance's own.
	SessionIdleTimeout *time.Duration
	SessionMaxLifetime *time.Duration
	IdentityTokenTTL   *time.Duration
	// AllowExternalMembers says whether an instance-level principal may be
	// added to the organization or its projects.
	AllowExternalMembers bool
	// HiddenRoles are built-in project role slugs the organization's projects
	// do not offer.
	HiddenRoles []string
	// CreatedBy is who created it, nil once that row is gone.
	CreatedBy *uuid.UUID
	// DeletedAt is set by a soft delete, which frees the slug.
	DeletedAt *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Ref is the organization as something else names it.
func (o Organization) Ref() OrganizationRef {
	return OrganizationRef{ID: o.ID, Slug: o.Slug, Name: o.Name}
}

// OrganizationRef is what a project, or anything else an organization owns,
// carries to name its owner.
type OrganizationRef struct {
	ID   uuid.UUID
	Slug string
	Name string
}

// OrganizationCounts is what an organization owns that is live: what deleting
// it waits for, and what its page shows.
type OrganizationCounts struct {
	Projects   int
	Users      int
	Identities int
	Groups     int
}

// Empty reports whether it owns nothing.
func (c OrganizationCounts) Empty() bool {
	return c.Projects == 0 && c.Users == 0 && c.Identities == 0 && c.Groups == 0
}

// Params names the organization in a refusal's params, the three fields every
// code that names an organization carries.
func (o OrganizationRef) Params() map[string]any {
	return map[string]any{"organizationId": o.ID.String(), "organizationSlug": o.Slug, "organizationName": o.Name}
}

var (
	// ErrOrganizationNotFound answers an unknown or deleted organization, and
	// one the caller may not be told about, so an organization slug cannot be
	// probed.
	ErrOrganizationNotFound = apierr.New("organization_not_found", "no such organization")
	// ErrOrganizationsDisabled answers a write that would grow an
	// organization while HEARTHKEY_ORGANIZATIONS is off. Reading, enforcement
	// and every way out keep working with it off.
	ErrOrganizationsDisabled = apierr.New("organizations_disabled", "organizations are not enabled on this instance")
	// ErrPrincipalOutOfScope answers a write that would reach past the scope a
	// principal or a project belongs to: a principal an organization owns
	// given a membership, a privilege or a group outside it, an instance-level
	// group given a member an organization owns, a project moved out of an
	// organization while its own principals are members, or anything moved
	// straight from one organization to another, which is two moves.
	ErrPrincipalOutOfScope = apierr.New("principal_out_of_scope", "that would reach outside the scope it belongs to")
	// ErrExternalMembersNotAllowed answers a write that would bring an
	// instance-level principal into an organization whose policy keeps them
	// out. Its params name the organization.
	ErrExternalMembersNotAllowed = apierr.New("external_members_not_allowed",
		"this organization does not allow members from outside it")
	// ErrPrincipalHasOutsideAccess answers transferring a principal into an
	// organization while it still reaches something outside it. Its params
	// count what is in the way.
	ErrPrincipalHasOutsideAccess = apierr.New("principal_has_outside_access",
		"the principal still has access outside that organization")
)

// Placement is how a principal stands at the place a write would attach it:
// a membership, a privilege, or a seat in a group.
type Placement int

const (
	// PlacementInside is a principal of the place's own scope: an
	// instance-level principal on the instance or on something instance-level,
	// or an organization's own principal in that organization.
	PlacementInside Placement = iota
	// PlacementExternal is an instance-level principal attached inside an
	// organization: allowed while the organization's policy takes external
	// members.
	PlacementExternal
	// PlacementOutOfScope is a principal an organization owns attached
	// anywhere outside that organization. It is never allowed.
	PlacementOutOfScope
)

// Confine is the confinement rule. owner is the organization that owns the
// principal, nil for an instance-level one; place is the organization that
// owns where it would be attached — the organization itself, the project's,
// the group's — nil for something instance-level; instance says the place is
// the instance itself, an instance membership or privilege, which only an
// instance-level principal may hold. internal/store asks it on every write
// that attaches a principal, in the write's own transaction.
func Confine(owner, place *uuid.UUID, instance bool) Placement {
	switch {
	case owner == nil && (instance || place == nil):
		return PlacementInside
	case owner == nil:
		return PlacementExternal
	case !instance && place != nil && *place == *owner:
		return PlacementInside
	}
	return PlacementOutOfScope
}

// GuardrailAppliesTo is the kind of principal a guardrail binds.
type GuardrailAppliesTo string

const (
	// GuardrailUsers binds people.
	GuardrailUsers GuardrailAppliesTo = "users"
	// GuardrailIdentities binds machine identities.
	GuardrailIdentities GuardrailAppliesTo = "identities"
	// GuardrailAll binds every principal.
	GuardrailAll GuardrailAppliesTo = "all"
)

// Valid reports whether a is one of the three kinds.
func (a GuardrailAppliesTo) Valid() bool {
	switch a {
	case GuardrailUsers, GuardrailIdentities, GuardrailAll:
		return true
	}
	return false
}

// GuardrailAppliesToPrincipal is the kind a guardrail names to bind a
// principal of this type: users for a person, identities for a machine.
func GuardrailAppliesToPrincipal(t PrincipalType) GuardrailAppliesTo {
	if t == PrincipalIdentity {
		return GuardrailIdentities
	}
	return GuardrailUsers
}

// Guardrail is a named rule list an organization binds every principal of one
// kind with in every project it owns. Its rules only ever forbid, which the
// permission engine checks when the document is written.
type Guardrail struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Slug           string
	Name           string
	Description    string
	AppliesTo      GuardrailAppliesTo
	// Permissions is the raw document, exactly as it was written.
	Permissions []byte
	// CreatedBy is who created it, nil once that row is gone.
	CreatedBy *uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Lifetimes are an organization's caps on the sessions and machine tokens of
// the principals it owns, each nil for the instance's own. They only ever
// shorten what the instance allows.
type Lifetimes struct {
	SessionIdleTimeout *time.Duration
	SessionMaxLifetime *time.Duration
	IdentityTokenTTL   *time.Duration
}

package model

import (
	"time"

	"github.com/google/uuid"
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

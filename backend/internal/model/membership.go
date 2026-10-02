package model

import (
	"time"

	"github.com/google/uuid"
)

// Membership is one attachment of a principal to a scope, with the roles it
// carries. Roles holds every assignment on the row, expired ones included: a
// listing shows an expired grant, marked, until somebody removes it, while the
// queries that decide access filter by the window in SQL.
type Membership struct {
	ID uuid.UUID
	// ProjectID is nil for the instance membership, which carries the
	// instance role rather than a project one, and for an organization's.
	ProjectID *uuid.UUID
	// OrganizationID is set on an organization membership, which carries an
	// organization role; at most one of it and ProjectID is set.
	OrganizationID *uuid.UUID
	UserID         *uuid.UUID
	IdentityID     *uuid.UUID
	// GroupID is set when the membership attaches a group rather than one
	// principal; everybody in it holds what the row carries.
	GroupID   *uuid.UUID
	CreatedAt time.Time
	Roles     []RoleAssignment
}

// Principal is who the membership is for, or the zero principal when it
// attaches a group, which is a set of principals rather than one.
func (m Membership) Principal() Principal {
	switch {
	case m.UserID != nil:
		return Principal{Type: PrincipalUser, ID: *m.UserID}
	case m.IdentityID != nil:
		return Principal{Type: PrincipalIdentity, ID: *m.IdentityID}
	}
	return Principal{}
}

// SubjectGroup is the kind of a membership subject that is a group. A group is
// not a principal — it is a set of them — so it is not a PrincipalType.
const SubjectGroup = "group"

// Subject is who a membership is for: one of the three principal columns. It
// is not a Principal, because a group can be one.
type Subject struct {
	// Kind is "user", "identity" or SubjectGroup.
	Kind string
	ID   uuid.UUID
}

// PrincipalSubject is a principal as a membership subject.
func PrincipalSubject(p Principal) Subject { return Subject{Kind: string(p.Type), ID: p.ID} }

// GroupSubject is a group as a membership subject.
func GroupSubject(id uuid.UUID) Subject { return Subject{Kind: SubjectGroup, ID: id} }

// Subject is who this membership attaches.
func (m Membership) Subject() Subject {
	if m.GroupID != nil {
		return GroupSubject(*m.GroupID)
	}
	return PrincipalSubject(m.Principal())
}

// What a role assignment or an additional privilege is for. Every grant on a
// project or instance membership is TargetScope; an organization membership
// carries both: its organization roles and privileges (TargetScope) and the
// project roles and privileges it applies in every project the organization
// owns (TargetProjects).
const (
	TargetScope    = "scope"
	TargetProjects = "projects"
)

// RoleAssignment is one role a membership carries. Temporary is nil on an
// assignment that does not expire.
type RoleAssignment struct {
	ID           uuid.UUID
	MembershipID uuid.UUID
	// Target is TargetScope for a role held where the membership attaches,
	// and TargetProjects for one an organization membership applies in every
	// project the organization owns.
	Target string
	Role   string
	// CustomRoleID and CustomRoleSlug are the custom role the assignment names,
	// both nil when Role is a built-in slug. The slug is read back beside the
	// id because that is what a client shows and what a rule would name.
	CustomRoleID   *uuid.UUID
	CustomRoleSlug *string
	Temporary      *TemporaryWindow
	CreatedAt      time.Time
	// Expired says the window has closed. The store leaves it false; the
	// service that serves the assignment sets it against its own clock, the
	// moment the resolution query was asked about. An expired assignment is
	// listed, marked, until somebody removes it: "who had prod access last
	// Tuesday" is the question it answers.
	Expired bool
}

// GroupProject is one project a group reaches, with the roles its membership
// carries. Expired assignments are included and marked by the service, as they
// are on a person's membership. An inherited one is reached through the
// organization that owns the project, whose membership of the group carries
// project roles: Roles are those, and Organization names it.
type GroupProject struct {
	Project
	Roles        []RoleAssignment
	Inherited    bool
	Organization *OrganizationRef
}

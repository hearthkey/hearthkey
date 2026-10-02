package model

import (
	"time"

	"github.com/google/uuid"
)

// AdditionalPrivilege is a rule list on one membership rather than on a role,
// as it is stored, so that a one-off grant needs no one-off role. Permissions
// is the raw document, exactly as it was written: what it means is
// internal/authz's. Temporary is nil on one that does not expire.
type AdditionalPrivilege struct {
	ID           uuid.UUID
	MembershipID uuid.UUID
	// Target is TargetScope, or TargetProjects for a privilege an
	// organization membership applies in every project the organization owns.
	Target      string
	Slug        string
	Permissions []byte
	Temporary   *TemporaryWindow
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// Expired says the window has closed. The store leaves it false; the
	// service that serves the privilege sets it against its own clock. The row
	// is kept and listed, marked, because "who could do this last Tuesday" is a
	// question it answers.
	Expired bool
}

// InstancePrivilege is one grant of an instance permission, as it is stored.
// Permissions is the raw document; exactly one of UserID and GroupID is the
// holder, and CreatedByID is the administrator who granted it, nil once their
// row is gone. Temporary is nil on a grant that does not expire.
type InstancePrivilege struct {
	ID          uuid.UUID
	UserID      *uuid.UUID
	GroupID     *uuid.UUID
	Permissions []byte
	Temporary   *TemporaryWindow
	CreatedByID *uuid.UUID
	CreatedAt   time.Time
	// Expired says the window has closed, set by the service against its own
	// clock as it is on an additional privilege; the store leaves it false.
	Expired bool
}

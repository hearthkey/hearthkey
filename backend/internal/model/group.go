package model

import (
	"time"

	"github.com/google/uuid"
)

// GroupSource says where a group came from. Every group is local today; the
// three directory sources are reserved so that a synced group can be told
// apart and refused every write when SSO arrives.
type GroupSource string

const (
	// GroupLocal is a group made and managed here.
	GroupLocal GroupSource = "local"
	// GroupOIDC is a group synced from an OpenID Connect provider. Nothing
	// writes one yet; the directory sources are what group_read_only is for.
	GroupOIDC GroupSource = "oidc"
	// GroupSCIM is a group synced from a SCIM directory.
	GroupSCIM GroupSource = "scim"
	// GroupLDAP is a group synced from an LDAP directory.
	GroupLDAP GroupSource = "ldap"
)

// Local reports whether the group is managed here rather than by a directory.
// Only a local group can be changed.
func (s GroupSource) Local() bool { return s == GroupLocal }

// Group is a named set of principals that joins a project as one, so that
// access follows team membership: add somebody to a group and they have what
// it has everywhere it reaches. A group holds users and machine identities
// alike, and groups do not nest.
type Group struct {
	ID   uuid.UUID
	Name string
	// Slug is what a person names the group by, in the grammar a project slug
	// follows (ValidateSlug); it is unique across the instance.
	Slug        string
	Description string
	Source      GroupSource
	// ExternalID is the directory's own identifier for a synced group, nil
	// for a local one.
	ExternalID *string
	// OrganizationID is the organization that owns it, nil for an
	// instance-level one; set when it is made and changed only by a transfer.
	OrganizationID *uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

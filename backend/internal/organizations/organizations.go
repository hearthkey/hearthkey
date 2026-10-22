// Package organizations is the organization layer: the service behind the
// /organizations routes, the door at an organization's projects, what
// organizations require at sign-in, and whether a project may be placed in or
// moved out of one. Layer is what the rest of the server asks of it, so a
// server test can stand a fake in for the service.
//
// It reads and writes through internal/store and decides through
// internal/authz: no SQL lives here and no role is inspected here. With
// HEARTHKEY_ORGANIZATIONS off it refuses creating an organization, joining
// one, placing a project in one and every other write that grows one, and
// nothing else: access, enforcement and every way out keep working either
// way.
package organizations

import (
	"context"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

var (
	// ErrNotFound answers an unknown or deleted organization, and one the
	// caller may not be told about, so an organization slug cannot be probed.
	ErrNotFound = model.ErrOrganizationNotFound
	// ErrSlugTaken answers a slug another live organization holds.
	ErrSlugTaken = apierr.New("organization_slug_taken", "an organization with that slug already exists")
	// ErrNotEmpty answers deleting an organization that still owns something.
	// Its params count what is in the way: projects, users, identities and
	// groups.
	ErrNotEmpty = apierr.New("organization_not_empty", "the organization still owns projects, people, identities or groups")
	// ErrPrincipalOutOfScope answers a write that would reach past the scope a
	// principal or a project belongs to. The confinement rule that raises it
	// is internal/model's, asked by the store on every write.
	ErrPrincipalOutOfScope = model.ErrPrincipalOutOfScope
	// ErrExternalMembersNotAllowed answers a write that would bring an
	// instance-level principal into an organization whose policy keeps them
	// out. Its params name the organization.
	ErrExternalMembersNotAllowed = model.ErrExternalMembersNotAllowed
	// ErrPrincipalHasOutsideAccess answers a transfer into an organization of
	// a principal that still reaches something outside it.
	ErrPrincipalHasOutsideAccess = model.ErrPrincipalHasOutsideAccess
	// ErrPolicyExceedsInstance answers a policy duration longer than the
	// instance's own: an organization may shorten a lifetime, never lengthen
	// it. Its params name the setting and the ceiling in seconds.
	ErrPolicyExceedsInstance = apierr.New("policy_exceeds_instance", "an organization may not allow longer than the instance does")
	// ErrGuardrailNotFound answers a guardrail slug the organization does not
	// have.
	ErrGuardrailNotFound = apierr.New("guardrail_not_found", "no such guardrail")
	// ErrGuardrailSlugTaken answers a slug another of the organization's
	// guardrails holds.
	ErrGuardrailSlugTaken = apierr.New("guardrail_slug_taken", "a guardrail with that slug already exists in this organization")
	// ErrGuardrailAllows answers a guardrail with a rule that is not a forbid;
	// the grammar is internal/authz's.
	ErrGuardrailAllows = authz.ErrGuardrailAllows
	// ErrDisabled answers a write that would grow an organization while
	// HEARTHKEY_ORGANIZATIONS is off.
	ErrDisabled = model.ErrOrganizationsDisabled
)

// Layer is what the rest of the server asks of the organization layer. Every
// answer is asked per request and cached nowhere.
type Layer interface {
	// The door at an organization's projects: what each organization's policy
	// asks of a principal acting there.
	authz.Door
	// What organizations require of a person at sign-in.
	auth.OrganizationPolicy
	// PlaceProject is asked before a project is created in an organization:
	// it answers the organization, or why the caller may not create a project
	// there — organization_not_found for one they may not see,
	// permission_denied without its project: create, organizations_disabled
	// while organizations are off.
	PlaceProject(ctx context.Context, c auth.Caller, organization uuid.UUID) (model.OrganizationRef, error)
	// PlaceIdentity is PlaceProject for a machine identity the organization
	// will own: it answers the organization, or organization_not_found,
	// permission_denied without its identity: create, or
	// organizations_disabled.
	PlaceIdentity(ctx context.Context, c auth.Caller, organization uuid.UUID) (model.OrganizationRef, error)
	// MoveProject is asked before a project's organization changes to, which
	// is nil for out to the instance. The caller already holds project: edit
	// on the project. It answers nil, or why not.
	MoveProject(ctx context.Context, c auth.Caller, project model.Project, to *uuid.UUID) error
}

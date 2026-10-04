// Package organizations is the seam between the open server and the
// organization layer. It defines what the open code asks of organizations —
// the door at their projects, what they require at sign-in, whether a project
// may be placed in or moved out of one — the codes those answers and the
// organization routes refuse with, and the community implementation, which has
// no organizations: it asks nothing at the door or at sign-in and refuses
// placing a project in one as a feature that needs a licence.
//
// The implementation that serves organizations is enterprise code and lives
// outside the open packages; the server's entry point wires it in. The schema,
// the rows and the permission engine it runs on are open.
package organizations

import (
	"context"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/license"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

var (
	// ErrNotFound answers an unknown or deleted organization, and one the
	// caller may not be told about, so an organization slug cannot be probed.
	ErrNotFound = apierr.New("organization_not_found", "no such organization")
	// ErrSlugTaken answers a slug another live organization holds.
	ErrSlugTaken = apierr.New("organization_slug_taken", "an organization with that slug already exists")
	// ErrNotEmpty answers deleting an organization that still owns something.
	// Its params count what is in the way: projects, users, identities and
	// groups.
	ErrNotEmpty = apierr.New("organization_not_empty", "the organization still owns projects, people, identities or groups")
	// ErrPrincipalOutOfScope answers a write that would reach past the scope a
	// principal or a project belongs to. The confinement rule that raises it
	// is open code in internal/model, asked by the store on every write.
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
)

// FeatureOrganizations is the name a licence refusal gives the feature.
const FeatureOrganizations = license.FeatureOrganizations

// LicenseRequired is the refusal of an organization write while the licence
// does not let organizations grow.
func LicenseRequired() error {
	return license.ErrRequired.With(map[string]any{"feature": FeatureOrganizations})
}

// Layer is what the open server asks of the organization layer. Every answer
// is asked per request and cached nowhere.
type Layer interface {
	// The door at an organization's projects: what each organization's policy
	// asks of a principal acting there.
	authz.Door
	// What organizations require of a person at sign-in.
	auth.OrganizationPolicy
	// PlaceProject is asked before a project is created in an organization:
	// it answers the organization, or why the caller may not create a project
	// there — organization_not_found for one they may not see,
	// permission_denied without its project: create, license_required while
	// the licence does not let organizations grow.
	PlaceProject(ctx context.Context, c auth.Caller, organization uuid.UUID) (model.OrganizationRef, error)
	// PlaceIdentity is PlaceProject for a machine identity the organization
	// will own: it answers the organization, or organization_not_found,
	// permission_denied without its identity: create, or license_required.
	PlaceIdentity(ctx context.Context, c auth.Caller, organization uuid.UUID) (model.OrganizationRef, error)
	// MoveProject is asked before a project's organization changes to, which
	// is nil for out to the instance. The caller already holds project: edit
	// on the project. It answers nil, or why not.
	MoveProject(ctx context.Context, c auth.Caller, project model.Project, to *uuid.UUID) error
}

// Community is the Layer of a build with no organization layer wired in. It
// asks nothing at the door or at sign-in, and refuses placing or moving a
// project into an organization as a feature that needs a licence. Moving one
// out is never refused: a way out is never a licensed feature.
type Community struct{ authz.OpenDoor }

var _ Layer = Community{}

// SignInRequiresMFA asks nothing.
func (Community) SignInRequiresMFA(context.Context, uuid.UUID) (bool, error) { return false, nil }

// PlaceProject is refused: there is no organization to place one in.
func (Community) PlaceProject(context.Context, auth.Caller, uuid.UUID) (model.OrganizationRef, error) {
	return model.OrganizationRef{}, LicenseRequired()
}

// PlaceIdentity is refused: there is no organization to own one.
func (Community) PlaceIdentity(context.Context, auth.Caller, uuid.UUID) (model.OrganizationRef, error) {
	return model.OrganizationRef{}, LicenseRequired()
}

// MoveProject refuses moving in and lets a project out.
func (Community) MoveProject(_ context.Context, _ auth.Caller, _ model.Project, to *uuid.UUID) error {
	if to != nil {
		return LicenseRequired()
	}
	return nil
}

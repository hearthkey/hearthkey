package authz

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// Two-step verification is required by a level, never by a project: the
// instance requires it of its administrators or of everybody, and an
// organization of its own administrators or of everybody acting in it. Each
// level governs its own. At sign-in, a requirement that applies is met by
// enrolling inside the login flow, so nobody is locked out; at an
// organization's door it is one comparison against the session beside a
// resolution, and it is the reason a session records when its second step
// happened at all.

// ErrMfaRequiredByOrganization answers somebody acting on an organization or
// one of its projects whose session has no second step while the
// organization's requirement applies to them. It is asked after the
// membership is resolved — a caller who holds none is still told there is no
// such project, so a slug cannot be probed — and before anything inside is
// read, so the refusal says why without saying what is inside. Its params name
// the organization; signing in again with a second step fixes it, and the
// session still works everywhere else.
var ErrMfaRequiredByOrganization = apierr.New("mfa_required_by_organization",
	"this organization requires two-step verification")

// MfaRequired reports whether a session is refused for want of a second step:
// a requirement that has already been resolved for this caller applies, the
// caller is a person, and their session never took the second step. It is
// also what a listing answers with, so somebody who cannot open a project is
// told why rather than left to guess.
//
// Machine identities are exempt: their credential is already a generated
// secret exchanged for a short-lived token, so there is no second step for
// one to take and requiring one would only make the project unreachable.
func MfaRequired(required bool, session model.AccessToken) bool {
	return required && session.Principal.Type == model.PrincipalUser && session.MFAAt == nil
}

// OrganizationRequiresMfa reports whether an organization's requirement
// applies to somebody holding these organization roles there: everyone means
// everyone acting in it, whatever they hold or however they arrived, and
// admins means the holders of its admin role. An unknown level requires
// nothing here; the store's constraint is what keeps one from existing.
func OrganizationRequiresMfa(level model.RequireMFA, roles []RoleSlug) bool {
	switch level {
	case model.MFAEveryone:
		return true
	case model.MFAAdmins:
		return slices.Contains(roles, OrgRoleAdmin)
	case model.MFAOff:
	}
	return false
}

// The organization's door is where a policy that binds everyone acting inside
// an organization meets one request: after the caller's membership of the
// project or the organization is settled and before anything inside is read.
// What an organization's policy says is enterprise code; the question, and the
// refusal it turns into, are here, so the open server asks it of every project
// that has an organization and of nothing else.

// Door reads what organizations' policies ask of one principal. The community
// implementation, OpenDoor, asks nothing; the enterprise one reads each
// organization's policy and the principal's standing in it.
type Door interface {
	// DoorPolicies answers, for each organization named, what its policy asks
	// of this principal. An organization left out of the map asks nothing.
	// Nothing is cached, so a policy changed or a role taken away lands on the
	// next request.
	DoorPolicies(ctx context.Context, principal model.Principal, organizations []uuid.UUID) (map[uuid.UUID]DoorPolicy, error)
}

// DoorPolicy is one organization's policy as it applies to one principal.
type DoorPolicy struct {
	// Organization names it in a refusal.
	Organization model.OrganizationRef
	// RequiresMfa says its two-step requirement applies to this principal.
	RequiresMfa bool
}

// Refusal is what the door answers this session: nil to let it in, or the
// refusal naming the organization. A machine identity is never refused for
// want of a second step.
func (p DoorPolicy) Refusal(session model.AccessToken) error {
	if MfaRequired(p.RequiresMfa, session) {
		return ErrMfaRequiredByOrganization.With(OrganizationParams(p.Organization))
	}
	return nil
}

// OrganizationParams are the params every refusal that names an organization
// carries, so a client can say which one and what to do about it.
func OrganizationParams(o model.OrganizationRef) map[string]any {
	return map[string]any{"organizationId": o.ID.String(), "organizationSlug": o.Slug, "organizationName": o.Name}
}

// OpenDoor is the community Door: no organization asks anything, so nothing is
// ever refused at one.
type OpenDoor struct{}

var _ Door = OpenDoor{}

// DoorPolicies asks nothing of anybody.
func (OpenDoor) DoorPolicies(context.Context, model.Principal, []uuid.UUID) (map[uuid.UUID]DoorPolicy, error) {
	return map[uuid.UUID]DoorPolicy{}, nil
}

package organizations

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/organizations"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// An organization's policy binds everyone acting inside it, owned, external or
// arriving by a direct project membership, because it is held on the
// organization rather than on a role. Every setting is stored and served here;
// the two-step requirement is enforced at sign-in and at the door, and the
// session and token caps, the hidden roles and keeping external members out
// are each enforced where that work is done.

// Policy is an organization's policy as its page shows it: the row, and how
// many memberships instance-level principals hold in it or its projects.
type Policy struct {
	Organization    model.Organization
	ExternalMembers int
}

// Policy reads the policy, for a caller holding policy: read there.
func (s *Service) Policy(ctx context.Context, a Access) (Policy, error) {
	if err := a.Standing.Require(authz.SubjectPolicy, authz.ActionRead); err != nil {
		return Policy{}, err
	}
	return s.policy(ctx, a.Organization)
}

func (s *Service) policy(ctx context.Context, org model.Organization) (Policy, error) {
	n, err := s.st.CountExternalMemberships(ctx, org.ID)
	if err != nil {
		return Policy{}, fmt.Errorf("count external members: %w", err)
	}
	return Policy{Organization: org, ExternalMembers: n}, nil
}

// DurationPatch is one policy duration in a patch: Set says the request named
// it, and nil Seconds then puts back the instance's own.
type DurationPatch struct {
	Set     bool
	Seconds *int64
}

// PolicyPatch is what a PATCH of the policy changes; a nil field and an unset
// duration are left alone.
type PolicyPatch struct {
	RequireMFA           *string
	SessionIdleTimeout   DurationPatch
	SessionMaxLifetime   DurationPatch
	IdentityTokenTTL     DurationPatch
	AllowExternalMembers *bool
	HiddenRoles          *[]string
}

// The settings by the names the API calls them, which is what a refusal and an
// audit event name.
const (
	settingRequireMFA           = "requireMfa"
	settingSessionIdleTimeout   = "sessionIdleTimeout"
	settingSessionMaxLifetime   = "sessionMaxLifetime"
	settingIdentityTokenTTL     = "identityTokenTtl"
	settingAllowExternalMembers = "allowExternalMembers"
	settingHiddenRoles          = "hiddenRoles"
)

// UpdatePolicy changes the policy, for a caller holding policy: edit there,
// while the licence lets organizations grow. Everything is checked before
// anything is written, so a refusal changes nothing. Turning a two-step
// requirement on from a session it would refuse is refused with the answer the
// door would give, because the caller would be locked out of the organization
// at once, turning it off again included; every other change lands on the next
// request anybody makes, and turning allowExternalMembers off removes nobody.
func (s *Service) UpdatePolicy(ctx context.Context, c auth.Caller, a Access, in PolicyPatch) (Policy, error) {
	if err := a.Standing.Require(authz.SubjectPolicy, authz.ActionEdit); err != nil {
		return Policy{}, err
	}
	if !s.lic.OrganizationsEnabled() {
		return Policy{}, organizations.LicenseRequired()
	}
	update := store.PolicyUpdate{AllowExternalMembers: in.AllowExternalMembers}
	var changed []string
	if in.RequireMFA != nil {
		level := model.RequireMFA(*in.RequireMFA)
		if !level.Valid() {
			return Policy{}, auth.ErrSettingInvalid.With(map[string]any{"setting": settingRequireMFA})
		}
		if authz.MfaRequired(authz.OrganizationRequiresMfa(level, a.Standing.Roles), c.Token) {
			return Policy{}, authz.ErrMfaRequiredByOrganization.With(authz.OrganizationParams(a.Organization.Ref()))
		}
		update.RequireMFA = &level
		changed = append(changed, settingRequireMFA)
	}
	for _, d := range []struct {
		setting string
		in      DurationPatch
		max     time.Duration
		out     *store.DurationSetting
	}{
		{settingSessionIdleTimeout, in.SessionIdleTimeout, model.MaxSessionIdleTimeout, &update.SessionIdleTimeout},
		{settingSessionMaxLifetime, in.SessionMaxLifetime, model.MaxSessionMaxLifetime, &update.SessionMaxLifetime},
		{settingIdentityTokenTTL, in.IdentityTokenTTL, model.MaxIdentityTokenTTL, &update.IdentityTokenTTL},
	} {
		if !d.in.Set {
			continue
		}
		value, err := policyDuration(d.setting, d.in.Seconds, d.max)
		if err != nil {
			return Policy{}, err
		}
		*d.out = store.DurationSetting{Set: true, Value: value}
		changed = append(changed, d.setting)
	}
	if in.AllowExternalMembers != nil {
		changed = append(changed, settingAllowExternalMembers)
	}
	if in.HiddenRoles != nil {
		hidden, err := hiddenRoles(*in.HiddenRoles)
		if err != nil {
			return Policy{}, err
		}
		update.HiddenRoles = &hidden
		changed = append(changed, settingHiddenRoles)
	}
	if len(changed) == 0 {
		// The route refuses a patch naming nothing; one that gets here
		// changes nothing and records nothing.
		return s.policy(ctx, a.Organization)
	}
	org, err := s.st.UpdateOrganizationPolicy(ctx, a.Organization.ID, update)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Policy{}, organizations.ErrNotFound
	case err != nil:
		return Policy{}, fmt.Errorf("update policy: %w", err)
	}
	for _, setting := range changed {
		s.record(ctx, c, audit.OrganizationPolicyUpdated, org.ID, func(e *audit.Event) { e.Key = setting })
	}
	s.log.Info("organization policy updated", "organization", org.ID, "settings", changed, "by", c.Principal.ID)
	return s.policy(ctx, org)
}

// policyDuration checks one duration in seconds: at least the floor every
// policy duration has, at most the instance's own for that setting.
func policyDuration(setting string, seconds *int64, ceiling time.Duration) (*time.Duration, error) {
	if seconds == nil {
		return nil, nil
	}
	d := time.Duration(*seconds) * time.Second
	switch {
	case *seconds > int64(ceiling/time.Second):
		return nil, organizations.ErrPolicyExceedsInstance.With(map[string]any{"setting": setting, "max": int64(ceiling / time.Second)})
	case d < model.MinPolicyDuration:
		return nil, auth.ErrSettingInvalid.With(map[string]any{"setting": setting})
	}
	return &d, nil
}

// hiddenRoles checks what a request asked to hide and returns it once each,
// in the order a picker lists the roles. admin is refused by name, because a
// client can say so; anything else that is not a hideable built-in project
// role is a value this setting does not have.
func hiddenRoles(asked []string) ([]string, error) {
	for _, slug := range asked {
		if authz.Hideable(authz.RoleSlug(slug)) {
			continue
		}
		if authz.BuiltInRoleSlug(authz.RoleSlug(slug)) {
			return nil, authz.ErrRoleCannotBeHidden
		}
		return nil, auth.ErrSettingInvalid.With(map[string]any{"setting": settingHiddenRoles})
	}
	out := make([]string, 0, len(asked))
	for _, r := range authz.BuiltInProjectRoles() {
		if slices.Contains(asked, string(r.Slug)) {
			out = append(out, string(r.Slug))
		}
	}
	return out, nil
}

package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/mail"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// What an instance decided about itself: whether a second factor is required,
// and which built-in project roles are offered. Both live in instance_settings
// as one row each, under the name the API calls them by, because more than one
// package reads them and a name that is the same everywhere is one fewer thing
// to get wrong.
//
// Enforcement never locks anybody out, the administrator who turns it on
// included: a person it applies to who has no factor is not refused, they are
// asked to set one up inside the login flow.

// RequireMFA is a two-step requirement: nobody, the administrators, or
// everybody signs in in two steps. The instance has one; so does each
// organization, and the type is shared with them through internal/model.
type RequireMFA = model.RequireMFA

const (
	// MFAOff asks nobody for a second step. It is what an instance that has
	// never set the policy has.
	MFAOff = model.MFAOff
	// MFAAdmins applies to whoever holds the admin instance role, their own or
	// through a group, which is exactly who the policy protects.
	MFAAdmins = model.MFAAdmins
	// MFAEveryone applies to every person. Machine identities are never
	// affected: their credential is already a generated secret.
	MFAEveryone = model.MFAEveryone
)

// OrganizationPolicy is what organizations ask of a person at sign-in. Each
// level governs its own: the instance's requirement is read here, and an
// organization's is enterprise code, wired in with UseOrganizations. The
// community answer, which a service starts with, asks nothing.
type OrganizationPolicy interface {
	// SignInRequiresMFA reports whether an organization requires a second step
	// of this person: one they hold an organization membership of, their own
	// or through a group, whose requirement applies to them.
	SignInRequiresMFA(ctx context.Context, userID uuid.UUID) (bool, error)
}

// noOrganizations is the community OrganizationPolicy: there are none to ask.
type noOrganizations struct{}

func (noOrganizations) SignInRequiresMFA(context.Context, uuid.UUID) (bool, error) { return false, nil }

// UseOrganizations wires in what organizations ask at sign-in. It is called
// once, while the server is built, before any request is served; nil puts back
// the community answer.
func (s *Service) UseOrganizations(p OrganizationPolicy) {
	if p == nil {
		p = noOrganizations{}
	}
	s.organizations = p
	// The layer that answers at sign-in is also the door at each
	// organization, which managing an identity an organization owns passes
	// through as acting on its projects does.
	s.door = authz.OpenDoor{}
	if d, ok := p.(authz.Door); ok {
		s.door = d
	}
}

// The instance_settings keys. They are the field names of the API, because
// internal/authz's callers read hiddenBuiltInRoles under exactly this name to
// decide whether a role may still be assigned — which is why that one is
// store.HiddenBuiltInRolesSetting, named once for both readers, rather than a
// second spelling here.
const settingRequireMFA = "requireMfa"

var (
	// ErrMFARequiredByPolicy refuses taking the last factor away from somebody
	// a two-step requirement applies to, the instance's or an organization's.
	// The way out is an administrator's reset, not a removal.
	ErrMFARequiredByPolicy = apierr.New("mfa_required_by_policy",
		"a two-step requirement applies to this account, so the last factor cannot be removed")
	// ErrSettingInvalid answers a setting value this server does not have. Its
	// params name the setting, so a client can say which field was at fault.
	ErrSettingInvalid = apierr.New("setting_invalid", "that is not a valid value for this setting")
	// Hiding admin is refused with authz.ErrRoleCannotBeHidden, which is
	// registered there beside Hideable because a project's own list raises the
	// same refusal and a code is defined once.
)

// settingInvalid returns ErrSettingInvalid naming the setting.
func settingInvalid(setting string) error {
	return ErrSettingInvalid.With(map[string]any{"setting": setting})
}

// requireMFA reads the instance policy. A setting nobody has written is off,
// which is what a new instance has. A value this server cannot read is an
// error rather than off: a policy that is silently not applied is worse than a
// refusal somebody will notice, and nothing but a hand-edited row can produce
// one.
func requireMFA(ctx context.Context, st *store.Store) (RequireMFA, error) {
	raw, err := st.GetInstanceSetting(ctx, settingRequireMFA)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return MFAOff, nil
	case err != nil:
		return "", fmt.Errorf("read %s: %w", settingRequireMFA, err)
	}
	var level RequireMFA
	if err := json.Unmarshal(raw, &level); err != nil {
		return "", fmt.Errorf("read %s: %w", settingRequireMFA, err)
	}
	if !level.Valid() {
		return "", fmt.Errorf("read %s: %q is not a level", settingRequireMFA, level)
	}
	return level, nil
}

// hiddenBuiltInRoles reads the built-in roles this instance takes out of every
// picker. An absent setting hides nothing. What is stored is served back as it
// is: this server only ever writes hideable slugs, and one that somehow says
// otherwise hides a role that does not exist, which takes nothing away from
// anybody.
func hiddenBuiltInRoles(ctx context.Context, st *store.Store) ([]string, error) {
	raw, err := st.GetInstanceSetting(ctx, store.HiddenBuiltInRolesSetting)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return []string{}, nil
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", store.HiddenBuiltInRolesSetting, err)
	}
	var slugs []string
	if err := json.Unmarshal(raw, &slugs); err != nil {
		return nil, fmt.Errorf("read %s: %w", store.HiddenBuiltInRolesSetting, err)
	}
	if slugs == nil {
		// A stored null hides nothing, and the field is a list either way.
		slugs = []string{}
	}
	return slugs, nil
}

// mfaRequiredFor reports whether any level requires a second step of this
// person: the instance, or an organization they hold a membership of. It is
// asked at the password step, when the last factor is about to go, and by the
// account page; nothing caches it, so turning a requirement on or off lands on
// the next request.
func (s *Service) mfaRequiredFor(ctx context.Context, userID uuid.UUID) (bool, error) {
	required, err := s.instanceRequiresMFA(ctx, userID)
	if err != nil || required {
		return required, err
	}
	required, err = s.organizations.SignInRequiresMFA(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("organization two-step requirement: %w", err)
	}
	return required, nil
}

// InstanceRequiresMFA reports whether the instance's own requirement applies to
// this principal: what a project names as the level that requires a second
// step when its organization does not. A machine identity is never required to
// take one.
func (s *Service) InstanceRequiresMFA(ctx context.Context, p model.Principal) (bool, error) {
	if p.Type != model.PrincipalUser {
		return false, nil
	}
	return s.instanceRequiresMFA(ctx, p.ID)
}

// instanceRequiresMFA reports whether the instance policy applies to this
// person.
func (s *Service) instanceRequiresMFA(ctx context.Context, userID uuid.UUID) (bool, error) {
	level, err := requireMFA(ctx, s.st)
	if err != nil {
		return false, err
	}
	switch level {
	case MFAEveryone:
		return true, nil
	case MFAAdmins:
		// The role in force, their own or the wider one a group hands them:
		// the policy protects whoever can administer the instance now.
		role, err := s.st.InstanceRole(ctx, userID, s.now())
		if err != nil {
			return false, fmt.Errorf("instance role: %w", err)
		}
		return authz.InstanceRole(role) == authz.InstanceAdmin, nil
	case MFAOff:
	}
	return false, nil
}

// refuseLastFactorRemoval answers mfa_required_by_policy when what is about to
// be removed is the last factor of somebody a requirement applies to. keepsFactor
// says whether another factor would remain; with one, nothing is refused.
func (s *Service) refuseLastFactorRemoval(ctx context.Context, userID uuid.UUID, keepsFactor bool) error {
	if keepsFactor {
		return nil
	}
	required, err := s.mfaRequiredFor(ctx, userID)
	if err != nil {
		return err
	}
	if required {
		return ErrMFARequiredByPolicy
	}
	return nil
}

// InstanceSettings is what an administrator reads and changes about the
// instance itself, with the two read-only counts a client shows before it
// changes anything.
type InstanceSettings struct {
	// ID is the instance's own id, stable for the life of the database.
	ID         uuid.UUID
	RequireMFA RequireMFA
	// HiddenBuiltInRoles are the built-in project roles no project offers.
	HiddenBuiltInRoles []string
	// UsersWithoutMFA is how many active people have no second factor, scoped
	// to the population a level of the policy would apply to.
	UsersWithoutMFA int
	// HiddenRoleAssignments is how many memberships hold each built-in slug
	// now, so the confirmation before hiding one can say who keeps it. A slug
	// nobody holds is absent.
	HiddenRoleAssignments map[string]int
}

// SettingsPatch changes the instance settings. A nil field is left alone; an
// empty HiddenBuiltInRoles clears the list, which is how "none" is asked for.
type SettingsPatch struct {
	RequireMFA         *string
	HiddenBuiltInRoles *[]string
}

// InstanceSettings reads the settings. forLevel scopes usersWithoutMfa to the
// population that level of the policy would apply to — every active person for
// everyone, the administrators for admins, nobody for off — and an empty
// forLevel counts every active person.
func (u *Users) InstanceSettings(ctx context.Context, forLevel string) (InstanceSettings, error) {
	level := RequireMFA(forLevel)
	if forLevel != "" && !level.Valid() {
		return InstanceSettings{}, settingInvalid("for")
	}
	id, err := u.st.InstanceID(ctx)
	if err != nil {
		return InstanceSettings{}, fmt.Errorf("instance id: %w", err)
	}
	require, err := requireMFA(ctx, u.st)
	if err != nil {
		return InstanceSettings{}, err
	}
	hidden, err := hiddenBuiltInRoles(ctx, u.st)
	if err != nil {
		return InstanceSettings{}, err
	}
	now := u.now()
	var without int
	if level != MFAOff {
		role := ""
		if level == MFAAdmins {
			role = string(authz.InstanceAdmin)
		}
		if without, err = u.st.CountUsersWithoutMFA(ctx, role, now); err != nil {
			return InstanceSettings{}, fmt.Errorf("count users without a second factor: %w", err)
		}
	}
	assignments, err := u.st.CountBuiltInRoleAssignments(ctx, builtInSlugs(), now)
	if err != nil {
		return InstanceSettings{}, fmt.Errorf("count role assignments: %w", err)
	}
	return InstanceSettings{
		ID: id, RequireMFA: require, HiddenBuiltInRoles: hidden,
		UsersWithoutMFA: without, HiddenRoleAssignments: assignments,
	}, nil
}

// UpdateInstanceSettings writes what the patch names and answers with the
// settings as they now stand. Everything is checked before anything is
// written, so a refusal changes nothing, and each setting the request named
// records its own instance.setting_updated.
func (u *Users) UpdateInstanceSettings(ctx context.Context, c Caller, in SettingsPatch) (InstanceSettings, error) {
	if c.User == nil {
		return InstanceSettings{}, ErrForbidden
	}
	var level RequireMFA
	if in.RequireMFA != nil {
		if level = RequireMFA(*in.RequireMFA); !level.Valid() {
			return InstanceSettings{}, settingInvalid(settingRequireMFA)
		}
	}
	var hidden []string
	if in.HiddenBuiltInRoles != nil {
		var err error
		if hidden, err = hideableSlugs(*in.HiddenBuiltInRoles); err != nil {
			return InstanceSettings{}, err
		}
	}

	if in.RequireMFA != nil {
		value, err := json.Marshal(level)
		if err != nil {
			return InstanceSettings{}, fmt.Errorf("write %s: %w", settingRequireMFA, err)
		}
		if err := u.st.SetInstanceSetting(ctx, settingRequireMFA, value); err != nil {
			return InstanceSettings{}, fmt.Errorf("write %s: %w", settingRequireMFA, err)
		}
		u.recordSetting(ctx, c, settingRequireMFA)
		u.log.Info("instance setting updated", "setting", settingRequireMFA, "value", level, "by", c.Principal.ID)
	}
	if in.HiddenBuiltInRoles != nil {
		value, err := json.Marshal(hidden)
		if err != nil {
			return InstanceSettings{}, fmt.Errorf("write %s: %w", store.HiddenBuiltInRolesSetting, err)
		}
		if err := u.st.SetInstanceSetting(ctx, store.HiddenBuiltInRolesSetting, value); err != nil {
			return InstanceSettings{}, fmt.Errorf("write %s: %w", store.HiddenBuiltInRolesSetting, err)
		}
		u.recordSetting(ctx, c, store.HiddenBuiltInRolesSetting)
		u.log.Info("instance setting updated", "setting", store.HiddenBuiltInRolesSetting, "value", hidden, "by", c.Principal.ID)
	}
	return u.InstanceSettings(ctx, "")
}

// recordSetting reports one setting an administrator changed, by name. The
// value is in the log line, not in the event: what changed is the setting.
func (u *Users) recordSetting(ctx context.Context, c Caller, setting string) {
	u.audit.Record(ctx, audit.Event{
		Action: audit.InstanceSettingUpdated, Actor: c.Principal, ActorName: c.Name(),
		Key: setting, At: u.now(),
	})
}

// hideableSlugs checks what a request asked to hide and returns it once each,
// in the order a picker lists the roles. admin is refused by name, because a
// client can say so; anything else that is not a hideable built-in role is a
// value this setting does not have.
//
// The question is BuiltInRoleSlug and not ReservedRoleSlug: "custom" is
// reserved and is not a role, so asking to hide it is a value this setting does
// not have rather than a role that cannot be hidden.
func hideableSlugs(asked []string) ([]string, error) {
	for _, slug := range asked {
		if authz.Hideable(authz.RoleSlug(slug)) {
			continue
		}
		if authz.BuiltInRoleSlug(authz.RoleSlug(slug)) {
			return nil, authz.ErrRoleCannotBeHidden
		}
		return nil, settingInvalid(store.HiddenBuiltInRolesSetting)
	}
	out := make([]string, 0, len(asked))
	for _, r := range authz.BuiltInProjectRoles() {
		if slices.Contains(asked, string(r.Slug)) {
			out = append(out, string(r.Slug))
		}
	}
	return out, nil
}

// builtInSlugs is every built-in role slug, for the assignment counts. The
// slugs come from internal/authz, which is the only place they are named. They
// are the built-in roles and not the reserved slugs: "custom" is reserved and
// is the marker a membership names a custom role with, so counting it would
// report custom-role assignments as a built-in role's.
func builtInSlugs() []string {
	roles := authz.BuiltInProjectRoles()
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		out = append(out, string(r.Slug))
	}
	return out
}

// ResetMFA is an administrator taking every factor away from somebody who has
// lost them all: the authenticator, every passkey and the recovery codes go,
// every session and half-finished sign-in with them, and the person is told.
// It is refused for your own account, as disabling and deleting are: somebody
// else does it, and the administrator is expected to have checked who asked.
// Under enforcement the person enrols again at their next sign-in.
func (u *Users) ResetMFA(ctx context.Context, c Caller, id uuid.UUID) error {
	if c.User == nil {
		return ErrForbidden
	}
	if id == c.Principal.ID {
		return ErrCannotModifySelf
	}
	user, err := u.user(ctx, id)
	if err != nil {
		return err
	}
	return u.resetMFA(ctx, user, c.Principal, c.Name())
}

// ResetMFAFor is the server binary's own reset path, for the only
// administrator, who cannot sign in to ask for it. It has no caller and
// records the server itself as the actor, exactly as the reset link does.
func (u *Users) ResetMFAFor(ctx context.Context, email string) (model.User, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return model.User{}, err
	}
	user, err := u.st.GetUserByEmail(ctx, email)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.User{}, ErrUserNotFound
	case err != nil:
		return model.User{}, fmt.Errorf("get user: %w", err)
	}
	actor := model.Principal{Type: audit.ActorServerCLI}
	if err := u.resetMFA(ctx, user, actor, string(audit.ActorServerCLI)); err != nil {
		return model.User{}, err
	}
	return user, nil
}

// resetMFA is the work both paths do: the factors and everything they held
// open go in one transaction, the event names who it was about by id, and the
// notice tells the address that it happened. The notice carries no link, so it
// cannot itself be a way in.
func (u *Users) resetMFA(ctx context.Context, user model.User, actor model.Principal, actorName string) error {
	now := u.now()
	if err := u.st.ResetUserMFA(ctx, user.ID, now); err != nil {
		return fmt.Errorf("reset two-step verification: %w", err)
	}
	target := model.Principal{Type: model.PrincipalUser, ID: user.ID}
	u.audit.Record(ctx, audit.Event{
		Action: audit.UserMFAReset, Actor: actor, ActorName: actorName, Target: &target, At: now,
	})
	u.mail.Send(ctx, mail.Recipient{Address: user.Email, UserID: user.ID}, mail.MFAResetParams{})
	u.log.Info("two-step verification reset", "user", user.ID, "by", actor.ID)
	return nil
}

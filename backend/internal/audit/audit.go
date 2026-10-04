// Package audit records who changed what. Every write to a secret goes
// through a Sink; services and handlers never format the audit line
// themselves. The one implementation so far writes a structured
// log line naming the actor and the key, never the value. An audit_events
// table or a ClickHouse sink are later implementations of the same interface.
package audit

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// Actions are stable identifiers, so a sink that stores events can be
// queried by them after the log wording changes.
const (
	SecretCreated        = "secret.created"
	SecretUpdated        = "secret.updated"
	SecretCommentUpdated = "secret.comment_updated"
	SecretDeleted        = "secret.deleted"
	SecretMoved          = "secret.moved"

	ProjectCreated  = "project.created"
	ProjectUpdated  = "project.updated"
	ProjectDeleted  = "project.deleted"
	ProjectRestored = "project.restored"
	ProjectPurged   = "project.purged"
	// ProjectJoinedByAdmin is an instance administrator giving themselves an
	// admin membership of a project they were not in. The capability cannot be
	// removed, so it is recorded instead, and the project's other
	// administrators see the membership like any other.
	ProjectJoinedByAdmin = "project.joined_by_admin"
	// ProjectOrganizationChanged is a project moving into an organization,
	// out of one, or both; OrganizationID is where it went (zero for the
	// instance) and FromOrganizationID where it came from.
	ProjectOrganizationChanged = "project.organization_changed"

	// Organizations. Each carries OrganizationID. joined_by_admin is an
	// instance administrator giving themselves the organization's admin role,
	// recorded for the reason project.joined_by_admin is; policy_updated names
	// the setting it changed as Key, one event per setting.
	OrganizationCreated       = "organization.created"
	OrganizationUpdated       = "organization.updated"
	OrganizationDeleted       = "organization.deleted"
	OrganizationRestored      = "organization.restored"
	OrganizationPurged        = "organization.purged"
	OrganizationJoinedByAdmin = "organization.joined_by_admin"
	OrganizationPolicyUpdated = "organization.policy_updated"

	// An organization's guardrails. Each carries OrganizationID and the
	// guardrail's slug as Role; the ones that change a document carry a hash of
	// it before and after, never the rules, as a role event does.
	GuardrailCreated = "guardrail.created"
	GuardrailUpdated = "guardrail.updated"
	GuardrailDeleted = "guardrail.deleted"

	// Who may reach a project. Each carries the principal whose access changed
	// as Target and the roles the membership holds afterwards as Role.
	MembershipCreated      = "membership.created"
	MembershipRolesUpdated = "membership.roles_updated"
	MembershipDeleted      = "membership.deleted"

	// A project's own roles. Each carries the slug as Role; the three that
	// change a document carry a hash of it before and after, never the rules.
	RoleCreated = "role.created"
	RoleUpdated = "role.updated"
	RoleDeleted = "role.deleted"
	// RoleHidden and RoleShown are a built-in role taken out of this project's
	// pickers and put back. Neither changes what anybody may do.
	RoleHidden = "role.hidden"
	RoleShown  = "role.shown"

	// Additional privileges: a rule list on one membership rather than on a
	// role. Both carry the principal whose access changed as Target, the
	// privilege as PrivilegeID and its slug as Role.
	PrivilegeGranted = "privilege.granted"
	PrivilegeRevoked = "privilege.revoked"

	EnvironmentCreated = "environment.created"
	EnvironmentUpdated = "environment.updated"
	EnvironmentDeleted = "environment.deleted"

	FolderCreated = "folder.created"
	FolderUpdated = "folder.updated"
	FolderDeleted = "folder.deleted"
	// FolderMoved and SecretMoved are the two events that name two places:
	// Event.FromPath is where it was and Path where it now is.
	FolderMoved = "folder.moved"

	// The account lifecycle. Every one of these carries the person it is
	// about as Target, by id: an audit event never names an email address.
	UserInvited             = "user.invited"
	UserInvitationAccepted  = "user.invitation_accepted"
	UserRoleUpdated         = "user.role_updated"
	UserDisabled            = "user.disabled"
	UserEnabled             = "user.enabled"
	UserPasswordResetIssued = "user.password_reset_issued"
	UserDeleted             = "user.deleted"
	// UserMFAReset is an administrator, or the server binary's own flag,
	// taking every second factor away from somebody who lost them all.
	UserMFAReset = "user.mfa_reset"

	// Machine identities. Each carries the identity as Target and, for one an
	// organization owns, that organization as OrganizationID; never the client
	// secret, which is only ever returned once.
	IdentityCreated       = "identity.created"
	IdentityUpdated       = "identity.updated"
	IdentitySecretRotated = "identity.secret_rotated"
	IdentityDeleted       = "identity.deleted"

	// A user, an identity or a group changing owner: into an organization or
	// out of one to the instance. OrganizationID is where it went (zero for
	// the instance) and FromOrganizationID where it came from; a person or an
	// identity is the Target, a group the GroupID.
	UserTransferred     = "user.transferred"
	IdentityTransferred = "identity.transferred"
	GroupTransferred    = "group.transferred"

	AccountProfileUpdated       = "account.profile_updated"
	AccountPasswordChanged      = "account.password_changed"
	AccountPasswordReset        = "account.password_reset"
	AccountPhotoUpdated         = "account.photo_updated"
	AccountPhotoRemoved         = "account.photo_removed"
	AccountSessionRevoked       = "account.session_revoked"
	AccountEmailChangeRequested = "account.email_change_requested"
	AccountEmailChanged         = "account.email_changed"

	// Two-step verification, all about the person who did it to their own
	// account. A code is never recorded, spent or not; only that one was used.
	AccountTOTPEnabled              = "account.totp_enabled"
	AccountTOTPDisabled             = "account.totp_disabled"
	AccountPasskeyAdded             = "account.passkey_added"
	AccountPasskeyRenamed           = "account.passkey_renamed"
	AccountPasskeyRemoved           = "account.passkey_removed"
	AccountRecoveryCodesRegenerated = "account.recovery_codes_regenerated"
	AccountRecoveryCodeUsed         = "account.recovery_code_used"
	AccountSteppedUp                = "account.stepped_up"

	// Instance privileges: what someone was given on the instance itself
	// without being made an administrator. Both carry the holder as Target and
	// the grant as PrivilegeID.
	InstancePrivilegeGranted = "instance.privilege_granted"
	InstancePrivilegeRevoked = "instance.privilege_revoked"

	// InstanceSettingUpdated is one instance-wide setting an administrator
	// changed. Event.Key names which one; the value it was given is in the
	// log line, because what an audit reader wants first is what changed.
	InstanceSettingUpdated = "instance.setting_updated"

	// Groups: a named set of principals that joins a project as one. Each
	// carries the group as GroupID, and the two member events carry the
	// principal whose access changed as Target — which is the point of a
	// group, one event each way rather than one per project.
	GroupCreated       = "group.created"
	GroupUpdated       = "group.updated"
	GroupDeleted       = "group.deleted"
	GroupMemberAdded   = "group.member_added"
	GroupMemberRemoved = "group.member_removed"

	// The instance's licence. Installed and removed are an administrator's;
	// a check-in is an administrator's when asked for and the server's own
	// (ActorServer) when it runs on its schedule. Each names the licence by
	// the id its lease carries, never by its key, and a failed check-in names
	// how it ended as Outcome. GraceStarted and Lapsed are recorded when a
	// check-in first finds the instance in that state; what the licence
	// allows is computed from the stored lease whenever it is asked, not by
	// these events.
	LicenseInstalled     = "license.installed"
	LicenseRemoved       = "license.removed"
	LicenseCheckedIn     = "license.checked_in"
	LicenseCheckInFailed = "license.check_in_failed"
	LicenseGraceStarted  = "license.grace_started"
	LicenseLapsed        = "license.lapsed"

	// MailSent and MailFailed are recorded by mail.Mailer on every send
	// attempt that reaches the SMTP transport; the log transport (no SMTP
	// host configured) records neither. See internal/mail.
	MailSent   = "mail.sent"
	MailFailed = "mail.failed"
)

// ActorServerCLI is the actor of a change made by the server binary's own
// flags (hearthkey-server -reset-link), where nobody is signed in. It is not
// a principal type any token can have.
const ActorServerCLI model.PrincipalType = "server-cli"

// ActorServer is the actor of what the running server does on its own
// schedule, such as the daily licence check-in. Like ActorServerCLI it is not
// a principal type any token can have.
const ActorServer model.PrincipalType = "server"

// Event is one recorded change. It carries names and identifiers only; a
// secret's value never appears in an event.
type Event struct {
	// Action is one of the constants above.
	Action string
	// Actor is the principal that made the change.
	Actor model.Principal
	// ActorName is the actor's display name at the time, for readers of the log.
	ActorName string
	// ProjectID names the project the change is inside, or the project that
	// changed. Zero for a change that belongs to no project.
	ProjectID uuid.UUID
	// OrganizationID names the organization that owns what changed, or the
	// organization that changed: every event about something an organization
	// owns, or inside one of its projects, carries it, so an organization's
	// view of the log is a filter. Zero for anything instance-level.
	OrganizationID uuid.UUID
	// FromOrganizationID is where a project or a principal moved from, on
	// project.organization_changed and the three *.transferred alone; zero
	// for the instance.
	FromOrganizationID uuid.UUID
	// Environment is the environment slug the change is inside, or the
	// environment that changed. Empty when none applies.
	Environment string
	// Path is the folder the change is inside, or the folder that changed.
	// Empty when none applies.
	Path string
	// FromPath is where a folder or a secret was before it moved; Path is
	// then where it is now. Empty on everything but folder.moved and
	// secret.moved.
	FromPath string
	// Key is the secret key concerned, the last segment of its address.
	Key string
	// Version is the secret version written, or zero when none was.
	Version int
	// At is when the change happened.
	At time.Time
	// Template is the mail template name; set only on MailSent and
	// MailFailed.
	Template string
	// Target is who the action concerns, when that differs from Actor:
	// the recipient of a mailed message, for instance. Nil when there is
	// none. Never carries an email address.
	Target *model.Principal
	// PrivilegeID names the grant an access change was about, so that a
	// revocation can be matched to the grant it undid. Zero for everything
	// else.
	PrivilegeID uuid.UUID
	// GroupID names the group a change was about or went through: the group
	// events themselves, and a membership of a project a group holds. Zero
	// for everything else.
	GroupID uuid.UUID
	// Role is what an access change granted: the role slugs a membership
	// carries after it, comma-separated where there is more than one, the slug
	// of the role that changed on a role event, or a privilege's slug. Empty
	// for everything else.
	Role string
	// DocumentBefore and DocumentAfter are short hashes of a permission
	// document before and after a change, so that two versions can be told
	// apart in a log that must not carry the rules themselves. Empty where
	// there was no document, and on every event that has none.
	DocumentBefore string
	DocumentAfter  string
	// LicenseID names the licence a license.* event is about, from its lease;
	// empty where there is no lease. Never the key.
	LicenseID string
	// Outcome is how a check-in ended (internal/license's Outcome); set on
	// license.checked_in and license.check_in_failed.
	Outcome string
}

// Sink receives events. A sink must not fail the operation it records:
// it reports its own problems (to the log, for instance) and returns.
type Sink interface {
	Record(ctx context.Context, e Event)
}

// LogSink writes each event as one structured log line, message "audit".
type LogSink struct {
	log *slog.Logger
}

// NewLogSink returns a sink writing to log at info level.
func NewLogSink(log *slog.Logger) *LogSink {
	return &LogSink{log: log}
}

// Record writes the event. The line carries action, actor_type, actor_id,
// actor and key, plus project, env and version where the event has them.
func (s *LogSink) Record(ctx context.Context, e Event) {
	attrs := []any{
		"action", e.Action,
		"actor_type", e.Actor.Type,
		"actor_id", e.Actor.ID,
		"actor", e.ActorName,
	}
	if e.ProjectID != uuid.Nil {
		attrs = append(attrs, "project", e.ProjectID)
	}
	if e.OrganizationID != uuid.Nil {
		attrs = append(attrs, "organization", e.OrganizationID)
	}
	if e.FromOrganizationID != uuid.Nil {
		attrs = append(attrs, "from_organization", e.FromOrganizationID)
	}
	if e.Environment != "" {
		attrs = append(attrs, "env", e.Environment)
	}
	if e.FromPath != "" {
		attrs = append(attrs, "from", e.FromPath)
	}
	if e.Path != "" {
		attrs = append(attrs, "path", e.Path)
	}
	attrs = append(attrs, "key", e.Key)
	if e.Version > 0 {
		attrs = append(attrs, "version", e.Version)
	}
	if e.Template != "" {
		attrs = append(attrs, "template", e.Template)
	}
	if e.Target != nil {
		attrs = append(attrs, "target_type", e.Target.Type, "target_id", e.Target.ID)
	}
	if e.PrivilegeID != uuid.Nil {
		attrs = append(attrs, "privilege", e.PrivilegeID)
	}
	if e.GroupID != uuid.Nil {
		attrs = append(attrs, "group", e.GroupID)
	}
	if e.Role != "" {
		attrs = append(attrs, "role", e.Role)
	}
	if e.DocumentBefore != "" || e.DocumentAfter != "" {
		attrs = append(attrs, "doc_before", e.DocumentBefore, "doc_after", e.DocumentAfter)
	}
	if e.LicenseID != "" {
		attrs = append(attrs, "license", e.LicenseID)
	}
	if e.Outcome != "" {
		attrs = append(attrs, "outcome", e.Outcome)
	}
	s.log.InfoContext(ctx, "audit", attrs...)
}

// Memory keeps events in order, for tests.
type Memory struct {
	Events []Event
}

// Record appends the event.
func (m *Memory) Record(_ context.Context, e Event) {
	m.Events = append(m.Events, e)
}

// WithProjectOrganizations wraps a sink so that an event about something inside
// a project carries the organization that owns the project, whichever service
// recorded it: lookup answers a project's organization, nil for an
// instance-level one. An event that already names an organization, or names no
// project, passes through as it is; a failed lookup records the event without
// one rather than losing it.
func WithProjectOrganizations(next Sink, lookup func(ctx context.Context, projectID uuid.UUID) (*uuid.UUID, error)) Sink {
	return organizationTagger{next: next, lookup: lookup}
}

type organizationTagger struct {
	next   Sink
	lookup func(ctx context.Context, projectID uuid.UUID) (*uuid.UUID, error)
}

func (t organizationTagger) Record(ctx context.Context, e Event) {
	if e.ProjectID != uuid.Nil && e.OrganizationID == uuid.Nil {
		if org, err := t.lookup(ctx, e.ProjectID); err == nil && org != nil {
			e.OrganizationID = *org
		}
	}
	t.next.Record(ctx, e)
}

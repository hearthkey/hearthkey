// Package license is the seam between the open server and the licensed
// features. It defines the questions the open code may ask — one named check
// per feature, never a tier — and the interface the instance's licence page is
// served through, with a community implementation that holds no licence and
// answers no to every feature.
//
// The implementation that verifies leases and checks in with the licence
// service is enterprise code and lives outside the open packages; the server's
// entry point wires it in. Nothing here contacts anything.
//
// A licence state may refuse growth but never access, enforcement or a way
// out: a check answering false is a reason to refuse creating something
// licensed, never a reason to refuse reading, using or removing what exists.
package license

import (
	"context"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

var (
	// ErrRequired answers a write a licensed feature needs a licence in force
	// for. It is what a feature check answering false turns into at a route.
	ErrRequired = apierr.New("license_required", "this needs a Hearthkey licence in force")
	// ErrInvalid answers a licence key the licence service does not accept.
	ErrInvalid = apierr.New("license_invalid", "the licence key was not accepted")
	// ErrBoundElsewhere answers a key the licence service has bound to another
	// instance. Moving a licence is done on the licence portal.
	ErrBoundElsewhere = apierr.New("license_bound_elsewhere", "the licence key is bound to another instance")
	// ErrServiceUnreachable answers a check-in that got no usable answer: the
	// service could not be reached, answered with an error of its own, or
	// sent a lease this server cannot verify.
	ErrServiceUnreachable = apierr.New("license_service_unreachable", "the licence service could not be reached or gave no usable answer")
	// ErrReadOnly answers installing or removing a key while the server's
	// environment sets one, which wins over anything stored.
	ErrReadOnly = apierr.New("license_read_only", "the licence key is set by the server's environment")
)

// FeatureOrganizations is the name a licence refusal gives the organizations
// feature, in its params.
const FeatureOrganizations = "organizations"

// State is where an instance stands with its licence.
type State string

const (
	// StateCommunity is an instance with no licence key and nothing licensed.
	StateCommunity State = "community"
	// StateLicensed is a verified lease whose validity and subscription both
	// run ahead.
	StateLicensed State = "licensed"
	// StateGrace is the thirty days after the earlier of the two ran out, or
	// after the licence service answered that the licence was revoked. It
	// behaves as licensed.
	StateGrace State = "grace"
	// StateLapsed is after grace, a key with no lease that verifies, or a key
	// removed while licensed things still exist: growth is refused, nothing
	// else is.
	StateLapsed State = "lapsed"
)

// InForce reports whether a licence is held in this state: licensed or
// grace.
func (s State) InForce() bool { return s == StateLicensed || s == StateGrace }

// Features is the named checks, one per licensed feature. A call site asks
// about its own feature and never about a tier, so splitting what each
// licence carries changes the answers here and nothing at the call sites.
type Features interface {
	// Held reports whether a licence is in force: the licensed and grace
	// states.
	Held() bool
	// OrganizationsEnabled reports whether organizations may be created and
	// grown.
	OrganizationsEnabled() bool
}

// FeatureSet is every named check's answer at once, as a client is told them.
type FeatureSet struct {
	Organizations bool
}

// FeaturesOf reads every named check.
func FeaturesOf(f Features) FeatureSet {
	return FeatureSet{Organizations: f.OrganizationsEnabled()}
}

// Counts is what a check-in reports about the instance: how many live
// organizations, active people (instance-level and owned alike) and machine
// identities it has. Nothing else about the instance is ever sent.
type Counts struct {
	Organizations int
	ActivePeople  int
	Identities    int
}

// Outcome is how one check-in ended, a fixed enumeration for the licence
// page and the metric.
type Outcome string

const (
	// OutcomeOK is a verified lease received and stored.
	OutcomeOK Outcome = "ok"
	// OutcomeInvalid is the service refusing the key.
	OutcomeInvalid Outcome = "invalid"
	// OutcomeBoundElsewhere is the service saying the key belongs to another
	// instance.
	OutcomeBoundElsewhere Outcome = "bound_elsewhere"
	// OutcomeRevoked is the service saying the licence was revoked, which
	// starts the grace period.
	OutcomeRevoked Outcome = "revoked"
	// OutcomeUnreachable is no usable answer: the network, a timeout, or an
	// error of the service's own.
	OutcomeUnreachable Outcome = "unreachable"
	// OutcomeLeaseRefused is a lease that would not verify: signed by a key
	// this server does not trust, or for another instance.
	OutcomeLeaseRefused Outcome = "lease_refused"
)

// Outcomes is every outcome, in the order a client lists them.
func Outcomes() []Outcome {
	return []Outcome{OutcomeOK, OutcomeInvalid, OutcomeBoundElsewhere, OutcomeRevoked, OutcomeUnreachable, OutcomeLeaseRefused}
}

// CheckIn is the last check-in: when, how it ended and the counts it sent.
type CheckIn struct {
	At      time.Time
	Outcome Outcome
	Counts  Counts
}

// Status is the licence as the instance administrator's page shows it. It
// never carries the key.
type Status struct {
	State    State
	Features FeatureSet
	// KeyFromEnvironment says the key comes from the server's environment,
	// which makes installing and removing one read-only.
	KeyFromEnvironment bool
	// The lease in force, when there is one that verifies; zero otherwise.
	LicenseID          string
	SubscriptionEndsAt *time.Time
	LeaseIssuedAt      *time.Time
	LeaseValidUntil    *time.Time
	// RevokedAt is when the licence service answered that the licence was
	// revoked, nil unless it did.
	RevokedAt *time.Time
	// GraceEndsAt is when the instance lapses, set in the grace state.
	GraceEndsAt *time.Time
	// LastCheckIn is nil before the first one.
	LastCheckIn *CheckIn
}

// Actor is who asked for a change to the licence: an instance administrator,
// or the server itself for a scheduled check-in.
type Actor struct {
	Principal model.Principal
	Name      string
}

// Manager is the instance's licence: the feature checks, and the four things
// the licence page does.
type Manager interface {
	Features
	// Status reads the licence as it stands now.
	Status(ctx context.Context) (Status, error)
	// Install checks a key in at once and keeps it only if a lease came back.
	Install(ctx context.Context, by Actor, key string) (Status, error)
	// Remove forgets the key and the lease.
	Remove(ctx context.Context, by Actor) (Status, error)
	// CheckIn checks the held key in now.
	CheckIn(ctx context.Context, by Actor) (Status, error)
}

// Community is the Manager of a build with no enterprise implementation wired
// in: no licence, every feature off, nothing ever contacted. It can hold no
// key, so installing one is refused as a feature that needs a licence is.
type Community struct{}

var _ Manager = Community{}

// Held is false: there is no licence.
func (Community) Held() bool { return false }

// OrganizationsEnabled is false.
func (Community) OrganizationsEnabled() bool { return false }

// Status is the community state.
func (c Community) Status(context.Context) (Status, error) {
	return Status{State: StateCommunity, Features: FeaturesOf(c)}, nil
}

// Install is refused: this build has nothing that could verify a lease.
func (Community) Install(context.Context, Actor, string) (Status, error) {
	return Status{}, ErrRequired
}

// Remove has nothing to remove.
func (c Community) Remove(ctx context.Context, _ Actor) (Status, error) {
	return c.Status(ctx)
}

// CheckIn has nothing to check in.
func (c Community) CheckIn(ctx context.Context, _ Actor) (Status, error) {
	return c.Status(ctx)
}

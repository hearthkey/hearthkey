package license

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/license"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// The schedule: a check-in at start, then one a day, each moved by up to an
// hour either way so that a fleet started together does not arrive together.
const (
	checkInInterval = 24 * time.Hour
	checkInJitter   = time.Hour
)

// Settings is where the key, the lease and the last check-in are kept: the
// instance_settings rows, which the store implements.
type Settings interface {
	InstanceID(ctx context.Context) (uuid.UUID, error)
	GetInstanceSetting(ctx context.Context, key string) ([]byte, error)
	SetInstanceSetting(ctx context.Context, key string, value []byte) error
	DeleteInstanceSettings(ctx context.Context, keys ...string) error
}

// Sealer seals the stored key under the data key, as an authenticator secret
// is sealed; the key ring implements it.
type Sealer interface {
	Seal(ad string, value []byte) ([]byte, int, error)
	Open(ad string, kmsKeyVersion int, blob []byte) ([]byte, error)
}

// Counter is what the counts a check-in sends are read from; the store
// implements it.
type Counter interface {
	CountUsersByStatus(ctx context.Context) (map[model.UserStatus]int, error)
	CountIdentities(ctx context.Context) (int, error)
}

// Metrics is what a check-in reports to; internal/metrics implements it.
type Metrics interface {
	RecordLicenseCheckIn(outcome string)
	SetLicenseLeaseValidUntil(t time.Time)
}

// Options are what main wires a Client from.
type Options struct {
	Settings Settings
	Sealer   Sealer
	Counter  Counter
	// Organizations counts live organizations; main wires the store's count.
	// Nil counts none.
	Organizations func(ctx context.Context) (int, error)
	Audit         audit.Sink
	// Metrics is nil when metrics are off.
	Metrics Metrics
	Log     *slog.Logger
	// EnvKey is HEARTHKEY_LICENSE_KEY. When set it wins over the stored key,
	// and installing or removing one is refused.
	EnvKey string
	// ServiceURL is HEARTHKEY_LICENSE_SERVICE_URL; empty is DefaultServiceURL.
	ServiceURL    string
	ServerVersion string
	// TrustedKeys replaces the compiled-in list; nil keeps it. Tests sign
	// their own leases with this.
	TrustedKeys []ed25519.PublicKey
	// HTTPClient replaces the client check-ins go through; nil is one that
	// honours HTTPS_PROXY.
	HTTPClient *http.Client
	// Now replaces the clock, for tests.
	Now func() time.Time
}

// serverActor is who a scheduled check-in is recorded as.
var serverActor = license.Actor{
	Principal: model.Principal{Type: audit.ActorServer},
	Name:      "hearthkey-server",
}

// Client is the instance's licence. It implements license.Manager.
type Client struct {
	opts       Options
	serviceURL string
	trusted    []ed25519.PublicKey
	http       *http.Client
	now        func() time.Time

	// mu guards what the feature checks read; checkIn serialises check-ins
	// and the writes that go with them, so two never interleave.
	mu       sync.RWMutex
	instance uuid.UUID
	key      string
	lease    *Lease
	last     *storedCheckIn
	checkIn  sync.Mutex
	wake     chan struct{}
}

var _ license.Manager = (*Client)(nil)

// New builds a client. Nothing is read or contacted until Load and Run.
func New(opts Options) *Client {
	c := &Client{opts: opts, serviceURL: opts.ServiceURL, trusted: opts.TrustedKeys, http: opts.HTTPClient, now: opts.Now, wake: make(chan struct{}, 1)}
	if c.serviceURL == "" {
		c.serviceURL = DefaultServiceURL
	}
	c.serviceURL = strings.TrimRight(c.serviceURL, "/")
	if c.opts.Log == nil {
		c.opts.Log = slog.New(slog.DiscardHandler)
	}
	if c.trusted == nil {
		c.trusted = TrustedKeys()
		// A development build may trust one more key, the stand-in
		// service's; any other build has none to add.
		dev, err := devKeys()
		if err != nil {
			c.opts.Log.Warn("development licence key ignored", "err", err)
		}
		if len(dev) > 0 {
			c.opts.Log.Warn("development build: trusting the licence key from " + DevKeyEnv + "; never run this build in production")
			c.trusted = append(c.trusted, dev...)
		}
	}
	if c.http == nil {
		c.http = newHTTPClient()
	}
	if c.now == nil {
		c.now = time.Now
	}
	return c
}

// What is stored, one instance_settings row each. The key row holds the key
// sealed under the data key; the lease row holds the signed lease exactly as
// received and a hash of the key it was issued for, so a lease is never read
// as vouching for another key; the check-in row holds the last outcome, the
// counts it sent, when the service said the licence was revoked, and the
// state that check-in found, from which the next one tells whether grace has
// started or the licence has lapsed since.
type storedKey struct {
	Sealed     []byte `json:"sealed"`
	KeyVersion int    `json:"keyVersion"`
}

type storedLease struct {
	KeyHash string      `json:"keyHash"`
	Lease   SignedLease `json:"lease"`
}

type storedCheckIn struct {
	At        time.Time       `json:"at"`
	Outcome   license.Outcome `json:"outcome"`
	Counts    CheckInCounts   `json:"counts"`
	RevokedAt *time.Time      `json:"revokedAt,omitempty"`
	State     license.State   `json:"state"`
}

// keyAD binds the sealed key to this instance, so the row cannot be opened as
// anything else.
func keyAD(instance uuid.UUID) string { return "hk:license-key:" + instance.String() }

// keyHash is what a stored lease records about the key it was issued for.
func keyHash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// Load reads the key, the lease and the last check-in into memory. A stored
// lease that no longer verifies, or was issued for another key, is ignored,
// as if there were none. The environment's key wins over the stored one.
func (c *Client) Load(ctx context.Context) error {
	// A check-in writes storage before memory; reading while one is under
	// way could put what it replaced back.
	c.checkIn.Lock()
	defer c.checkIn.Unlock()
	instance, err := c.opts.Settings.InstanceID(ctx)
	if err != nil {
		return fmt.Errorf("instance id: %w", err)
	}
	key := c.opts.EnvKey
	if key == "" {
		if key, err = c.storedKey(ctx, instance); err != nil {
			return err
		}
	}
	var lease *Lease
	if key != "" {
		if lease, err = c.storedLease(ctx, instance, key); err != nil {
			return err
		}
	}
	var last *storedCheckIn
	raw, err := c.opts.Settings.GetInstanceSetting(ctx, store.LicenseLastCheckInSetting)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return fmt.Errorf("read last check-in: %w", err)
	default:
		last = &storedCheckIn{}
		if err := json.Unmarshal(raw, last); err != nil {
			return fmt.Errorf("read last check-in: %w", err)
		}
	}
	c.mu.Lock()
	c.instance, c.key, c.lease, c.last = instance, key, lease, last
	c.mu.Unlock()
	c.reportLease(lease)
	return nil
}

func (c *Client) storedKey(ctx context.Context, instance uuid.UUID) (string, error) {
	raw, err := c.opts.Settings.GetInstanceSetting(ctx, store.LicenseKeySetting)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("read licence key: %w", err)
	}
	var k storedKey
	if err := json.Unmarshal(raw, &k); err != nil {
		return "", fmt.Errorf("read licence key: %w", err)
	}
	plain, err := c.opts.Sealer.Open(keyAD(instance), k.KeyVersion, k.Sealed)
	if err != nil {
		return "", fmt.Errorf("open licence key: %w", err)
	}
	return string(plain), nil
}

func (c *Client) storedLease(ctx context.Context, instance uuid.UUID, key string) (*Lease, error) {
	raw, err := c.opts.Settings.GetInstanceSetting(ctx, store.LicenseLeaseSetting)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read licence lease: %w", err)
	}
	var s storedLease
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("read licence lease: %w", err)
	}
	if s.KeyHash != keyHash(key) {
		c.opts.Log.Warn("licence lease ignored", "reason", "issued for another key")
		return nil, nil
	}
	l, err := Verify(s.Lease, c.trusted, instance)
	if err != nil {
		c.opts.Log.Warn("licence lease ignored", "reason", err.Error())
		return nil, nil
	}
	return &l, nil
}

// standing is what the state is computed from, under the read lock.
func (c *Client) standing() standing {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s := standing{key: c.key != "", lease: c.lease}
	if c.last != nil {
		s.revokedAt = c.last.RevokedAt
	}
	return s
}

// Held reports whether a licence is in force: the licensed and grace states.
// It is answered from memory, against the clock, every time it is asked.
func (c *Client) Held() bool {
	state, _ := stateAt(c.standing(), c.now())
	return state.InForce()
}

// OrganizationsEnabled is true while a licence is in force. When licences
// are split it reads the lease's features as well.
func (c *Client) OrganizationsEnabled() bool { return c.Held() }

// Status reads what is stored again, so a change another replica made is
// seen, and describes it. With no key and licensed things still in existence
// the state is lapsed, not community.
func (c *Client) Status(ctx context.Context) (license.Status, error) {
	if err := c.Load(ctx); err != nil {
		return license.Status{}, err
	}
	s := c.standing()
	state, graceEnds := stateAt(s, c.now())
	if state == license.StateCommunity {
		n, err := c.countOrganizations(ctx)
		if err != nil {
			return license.Status{}, err
		}
		if n > 0 {
			state = license.StateLapsed
		}
	}
	st := license.Status{
		State:              state,
		Features:           license.FeaturesOf(c),
		KeyFromEnvironment: c.opts.EnvKey != "",
		GraceEndsAt:        graceEnds,
		RevokedAt:          s.revokedAt,
	}
	if l := s.lease; l != nil {
		st.LicenseID = l.LicenseID
		st.SubscriptionEndsAt, st.LeaseIssuedAt, st.LeaseValidUntil = &l.SubscriptionEndsAt, &l.IssuedAt, &l.ValidUntil
	}
	c.mu.RLock()
	if last := c.last; last != nil {
		st.LastCheckIn = &license.CheckIn{At: last.At, Outcome: last.Outcome, Counts: license.Counts{
			Organizations: last.Counts.Organizations, ActivePeople: last.Counts.ActivePeople, Identities: last.Counts.Identities,
		}}
	}
	c.mu.RUnlock()
	return st, nil
}

// Install checks a key in at once and keeps it only when the service answers
// with a lease that verifies. A key the environment set cannot be replaced.
func (c *Client) Install(ctx context.Context, by license.Actor, key string) (license.Status, error) {
	if c.opts.EnvKey != "" {
		return license.Status{}, license.ErrReadOnly
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return license.Status{}, license.ErrInvalid
	}
	c.checkIn.Lock()
	instance, err := c.opts.Settings.InstanceID(ctx)
	if err != nil {
		c.checkIn.Unlock()
		return license.Status{}, fmt.Errorf("instance id: %w", err)
	}
	counts, err := c.counts(ctx)
	if err != nil {
		c.checkIn.Unlock()
		return license.Status{}, err
	}
	x := c.exchange(ctx, key, instance, counts)
	c.recordOutcome(x)
	if x.outcome != license.OutcomeOK {
		c.checkIn.Unlock()
		c.opts.Log.Warn("licence not installed", "outcome", x.outcome, "detail", x.detail)
		c.record(ctx, audit.LicenseCheckInFailed, by, "", x.outcome)
		return license.Status{}, errFor(x.outcome, true)
	}
	now := c.now()
	rec := &storedCheckIn{At: now, Outcome: x.outcome, Counts: toWire(counts)}
	rec.State, _ = stateAt(standing{key: true, lease: x.lease}, now)
	// The lease first and the key last: until the key is written, a lease
	// recording another key's hash is ignored, so a write that fails half way
	// leaves the licence as it was.
	if err := c.persist(ctx, instance, key, x.signed, rec, true); err != nil {
		c.checkIn.Unlock()
		return license.Status{}, err
	}
	c.mu.Lock()
	c.instance, c.key, c.lease, c.last = instance, key, x.lease, rec
	c.mu.Unlock()
	c.checkIn.Unlock()
	c.reportLease(x.lease)
	c.opts.Log.Info("licence installed", "license", x.lease.LicenseID, "state", rec.State, "valid_until", x.lease.ValidUntil)
	c.record(ctx, audit.LicenseInstalled, by, x.lease.LicenseID, "")
	c.record(ctx, audit.LicenseCheckedIn, by, x.lease.LicenseID, x.outcome)
	c.poke()
	return c.Status(ctx)
}

// Remove forgets the stored key, the lease and the last check-in. A key the
// environment set cannot be removed here.
func (c *Client) Remove(ctx context.Context, by license.Actor) (license.Status, error) {
	if c.opts.EnvKey != "" {
		return license.Status{}, license.ErrReadOnly
	}
	c.checkIn.Lock()
	if err := c.opts.Settings.DeleteInstanceSettings(ctx,
		store.LicenseKeySetting, store.LicenseLeaseSetting, store.LicenseLastCheckInSetting); err != nil {
		c.checkIn.Unlock()
		return license.Status{}, fmt.Errorf("remove licence: %w", err)
	}
	c.mu.Lock()
	var id string
	if c.lease != nil {
		id = c.lease.LicenseID
	}
	c.key, c.lease, c.last = "", nil, nil
	c.mu.Unlock()
	c.checkIn.Unlock()
	c.reportLease(nil)
	c.opts.Log.Info("licence removed", "license", id)
	c.record(ctx, audit.LicenseRemoved, by, id, "")
	return c.Status(ctx)
}

// CheckIn checks the held key in now. With no key there is nothing to check
// in and nothing is contacted. A check-in that gets no usable answer is
// recorded and answered with its error; the lease already stored keeps
// vouching until it runs out.
func (c *Client) CheckIn(ctx context.Context, by license.Actor) (license.Status, error) {
	o, err := c.checkInHeld(ctx, by)
	if err != nil {
		return license.Status{}, err
	}
	if err := errFor(o, false); err != nil {
		return license.Status{}, err
	}
	return c.Status(ctx)
}

// Run checks in at start and then on the schedule until ctx ends. With no
// key it waits, contacting nothing, until Install gives it one.
func (c *Client) Run(ctx context.Context) {
	due := true
	for {
		if due {
			if _, err := c.checkInHeld(ctx, serverActor); err != nil && ctx.Err() == nil {
				c.opts.Log.Warn("licence check-in", "err", err)
			}
		}
		var tick <-chan time.Time
		var timer *time.Timer
		if c.standing().key {
			timer = time.NewTimer(nextCheckIn())
			tick = timer.C
		}
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case <-tick:
			due = true
		case <-c.wake:
			// A key was just installed, and installing checked in: the
			// schedule starts from here.
			due = false
		}
		if timer != nil {
			timer.Stop()
		}
	}
}

// nextCheckIn is a day, moved by up to an hour either way.
func nextCheckIn() time.Duration {
	return checkInInterval - checkInJitter + rand.N(2*checkInJitter) //nolint:gosec // jitter, not a secret
}

// poke wakes Run so that the schedule starts for a key just installed.
func (c *Client) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// checkInHeld is one check-in with the key held now, recorded whatever its
// outcome. It returns the outcome, or an error for something that went wrong
// here rather than at the service; with no key it does nothing.
func (c *Client) checkInHeld(ctx context.Context, by license.Actor) (license.Outcome, error) {
	c.checkIn.Lock()
	defer c.checkIn.Unlock()
	c.mu.RLock()
	instance, key, lease, last := c.instance, c.key, c.lease, c.last
	c.mu.RUnlock()
	if key == "" {
		return license.OutcomeOK, nil
	}
	counts, err := c.counts(ctx)
	if err != nil {
		return "", err
	}
	x := c.exchange(ctx, key, instance, counts)
	c.recordOutcome(x)

	now := c.now()
	rec := &storedCheckIn{At: now, Outcome: x.outcome, Counts: toWire(counts)}
	if last != nil {
		rec.RevokedAt = last.RevokedAt
	}
	switch x.outcome {
	case license.OutcomeOK:
		// A fresh lease is the service vouching again, revoked or not before.
		lease, rec.RevokedAt = x.lease, nil
	case license.OutcomeRevoked:
		if rec.RevokedAt == nil {
			rec.RevokedAt = &now
		}
	}
	rec.State, _ = stateAt(standing{key: true, lease: lease, revokedAt: rec.RevokedAt}, now)
	if err := c.persist(ctx, instance, key, x.signed, rec, false); err != nil {
		return "", err
	}
	c.mu.Lock()
	c.lease, c.last = lease, rec
	c.mu.Unlock()
	c.reportLease(lease)

	var id string
	if lease != nil {
		id = lease.LicenseID
	}
	if x.outcome == license.OutcomeOK {
		c.opts.Log.Info("licence checked in", "license", id, "state", rec.State, "valid_until", lease.ValidUntil)
		c.record(ctx, audit.LicenseCheckedIn, by, id, x.outcome)
	} else {
		c.opts.Log.Warn("licence check-in failed", "license", id, "outcome", x.outcome, "detail", x.detail, "state", rec.State)
		c.record(ctx, audit.LicenseCheckInFailed, by, id, x.outcome)
	}
	// The state moves with the clock and nothing runs when it does; a
	// check-in is where the move is first seen, so it is recorded here once.
	var was license.State
	if last != nil {
		was = last.State
	}
	if rec.State != was {
		switch rec.State {
		case license.StateGrace:
			c.record(ctx, audit.LicenseGraceStarted, by, id, "")
		case license.StateLapsed:
			c.record(ctx, audit.LicenseLapsed, by, id, "")
		}
	}
	return x.outcome, nil
}

// persist writes a check-in's results: a new lease when there is one, the
// check-in record, and, when installing, the sealed key, in that order.
func (c *Client) persist(ctx context.Context, instance uuid.UUID, key string, signed SignedLease, rec *storedCheckIn, installing bool) error {
	if signed.Payload != "" {
		raw, err := json.Marshal(storedLease{KeyHash: keyHash(key), Lease: signed})
		if err != nil {
			return err
		}
		if err := c.opts.Settings.SetInstanceSetting(ctx, store.LicenseLeaseSetting, raw); err != nil {
			return fmt.Errorf("store licence lease: %w", err)
		}
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if err := c.opts.Settings.SetInstanceSetting(ctx, store.LicenseLastCheckInSetting, raw); err != nil {
		return fmt.Errorf("store licence check-in: %w", err)
	}
	if !installing {
		return nil
	}
	sealed, version, err := c.opts.Sealer.Seal(keyAD(instance), []byte(key))
	if err != nil {
		return fmt.Errorf("seal licence key: %w", err)
	}
	if raw, err = json.Marshal(storedKey{Sealed: sealed, KeyVersion: version}); err != nil {
		return err
	}
	if err := c.opts.Settings.SetInstanceSetting(ctx, store.LicenseKeySetting, raw); err != nil {
		return fmt.Errorf("store licence key: %w", err)
	}
	return nil
}

// counts reads the three numbers a check-in sends.
func (c *Client) counts(ctx context.Context) (license.Counts, error) {
	byStatus, err := c.opts.Counter.CountUsersByStatus(ctx)
	if err != nil {
		return license.Counts{}, fmt.Errorf("count people: %w", err)
	}
	identities, err := c.opts.Counter.CountIdentities(ctx)
	if err != nil {
		return license.Counts{}, fmt.Errorf("count identities: %w", err)
	}
	orgs, err := c.countOrganizations(ctx)
	if err != nil {
		return license.Counts{}, err
	}
	return license.Counts{Organizations: orgs, ActivePeople: byStatus[model.UserActive], Identities: identities}, nil
}

func (c *Client) countOrganizations(ctx context.Context) (int, error) {
	if c.opts.Organizations == nil {
		return 0, nil
	}
	n, err := c.opts.Organizations(ctx)
	if err != nil {
		return 0, fmt.Errorf("count organizations: %w", err)
	}
	return n, nil
}

func toWire(n license.Counts) CheckInCounts {
	return CheckInCounts{Organizations: n.Organizations, ActivePeople: n.ActivePeople, Identities: n.Identities}
}

// record writes one licence event through the audit sink.
func (c *Client) record(ctx context.Context, action string, by license.Actor, licenseID string, outcome license.Outcome) {
	if c.opts.Audit == nil {
		return
	}
	c.opts.Audit.Record(ctx, audit.Event{
		Action: action, Actor: by.Principal, ActorName: by.Name,
		LicenseID: licenseID, Outcome: string(outcome), At: c.now(),
	})
}

func (c *Client) recordOutcome(x exchange) {
	if c.opts.Metrics != nil {
		c.opts.Metrics.RecordLicenseCheckIn(string(x.outcome))
	}
}

func (c *Client) reportLease(l *Lease) {
	if c.opts.Metrics == nil {
		return
	}
	if l == nil {
		c.opts.Metrics.SetLicenseLeaseValidUntil(time.Time{})
		return
	}
	c.opts.Metrics.SetLicenseLeaseValidUntil(l.ValidUntil)
}

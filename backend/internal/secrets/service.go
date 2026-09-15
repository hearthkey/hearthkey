// Package secrets is the service behind the secrets API: it applies the
// caller's scope, seals and opens values with the data key ring, and records
// every change with the audit sink, naming the actor and the key.
package secrets

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/kms"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

var (
	// ErrNotFound is returned for a key that does not exist or that the caller may not read.
	ErrNotFound = apierr.New("secret_not_found", "no such secret")
	// ErrForbidden is returned when an identity attempts a write.
	ErrForbidden = apierr.New("identity_cannot_write", "identities may not write secrets")
	// ErrInvalidVersion is returned for a version number below zero.
	ErrInvalidVersion = apierr.New("version_invalid", "version must be a positive integer")
	// ErrAcknowledgementRequired is returned for a write whose key fired
	// checks set to warn, until the caller repeats it acknowledging them.
	ErrAcknowledgementRequired = apierr.New("key_acknowledgement_required", "the key was flagged by checks set to warn; repeat the write with acknowledgeWarnings true to save it anyway")
)

// Service reads and writes secrets on behalf of a caller.
type Service struct {
	st     *store.Store
	ring   *kms.Ring
	audit  audit.Sink
	policy model.KeyPolicy
	now    func() time.Time
}

// NewService wires the store, the key ring, the audit sink every write
// reports to, and the key policy writes are checked against (nil means the
// default policy).
func NewService(st *store.Store, ring *kms.Ring, sink audit.Sink, policy model.KeyPolicy) *Service {
	if policy == nil {
		policy = model.DefaultKeyPolicy()
	}
	return &Service{st: st, ring: ring, audit: sink, policy: policy, now: time.Now}
}

// Value is a decrypted secret: the row, the version read, and its plaintext.
type Value struct {
	Secret  model.Secret
	Version model.SecretVersion
	Value   string
}

// scope derives what the caller may read.
func scope(c auth.Caller) store.Scope {
	if c.IsUser() {
		return store.UserScope
	}
	if c.Identity == nil {
		return store.IdentityScope(nil)
	}
	return store.IdentityScope(c.Identity.AllowPatterns)
}

// List returns the secrets the caller may read under prefix, without values.
func (s *Service) List(ctx context.Context, c auth.Caller, prefix string) ([]model.Secret, bool, error) {
	secrets, truncated, err := s.st.ListSecrets(ctx, scope(c), prefix)
	if err != nil {
		return nil, false, fmt.Errorf("list secrets: %w", err)
	}
	return secrets, truncated, nil
}

// Get returns one version of a secret with its value; version 0 is the current one.
func (s *Service) Get(ctx context.Context, c auth.Caller, key string, version int) (Value, error) {
	if err := model.CheckKey(key); err != nil {
		return Value{}, ErrNotFound
	}
	if version < 0 {
		return Value{}, ErrInvalidVersion
	}
	sv, err := s.st.GetSecretValue(ctx, scope(c), key, version)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Value{}, ErrNotFound
	case err != nil:
		return Value{}, fmt.Errorf("get secret: %w", err)
	}
	return s.open(sv)
}

func (s *Service) open(sv store.SecretValue) (Value, error) {
	plain, err := s.ring.OpenSecret(sv.Secret.Key, sv.Version.KMSKeyVersion, sv.Version.Ciphertext)
	if err != nil {
		return Value{}, fmt.Errorf("open %s v%d: %w", sv.Secret.Key, sv.Version.Version, err)
	}
	return Value{Secret: sv.Secret, Version: sv.Version, Value: string(plain)}, nil
}

// Versions lists the history of a secret, newest first, without values.
func (s *Service) Versions(ctx context.Context, c auth.Caller, key string) (model.Secret, []store.SecretVersionInfo, error) {
	if err := model.CheckKey(key); err != nil {
		return model.Secret{}, nil, ErrNotFound
	}
	sec, err := s.st.GetSecret(ctx, scope(c), key)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Secret{}, nil, ErrNotFound
	case err != nil:
		return model.Secret{}, nil, fmt.Errorf("get secret: %w", err)
	}
	versions, err := s.st.ListSecretVersions(ctx, sec.ID)
	if err != nil {
		return model.Secret{}, nil, fmt.Errorf("list versions: %w", err)
	}
	return sec, versions, nil
}

// PutResult says what a Put did.
type PutResult struct {
	Secret model.Secret
	// Created is true when the key did not exist before.
	Created bool
	// Changed is false when the value (and comment, if given) already matched
	// and no version was written.
	Changed bool
	// Warnings are the key checks that fired at warn level. With
	// ErrAcknowledgementRequired they are the reason nothing was written;
	// on success they were acknowledged and the caller should still show them.
	Warnings []*apierr.Error
}

// Put creates or updates a secret. Writing the current value again is a
// no-op that returns the existing version, so retries and config-management
// loops do not grow the history. A nil comment leaves the comment alone. A
// key that fires warn-level checks is written only when acknowledge is set;
// otherwise nothing is written and the result carries the warnings with
// ErrAcknowledgementRequired, for the caller to show and ask again.
func (s *Service) Put(ctx context.Context, c auth.Caller, key, value string, comment *string, acknowledge bool) (PutResult, error) {
	if !c.IsUser() {
		return PutResult{}, ErrForbidden
	}
	warnings, err := s.policy.Validate(key)
	if err != nil {
		return PutResult{}, err
	}
	if len(warnings) > 0 && !acknowledge {
		return PutResult{Warnings: warnings}, ErrAcknowledgementRequired
	}
	if err := model.ValidateValue([]byte(value)); err != nil {
		return PutResult{}, err
	}

	current, err := s.st.GetSecretValue(ctx, store.UserScope, key, 0)
	switch {
	case err == nil:
		cur, err := s.open(current)
		if err != nil {
			return PutResult{}, err
		}
		if cur.Value == value {
			sec := current.Secret
			if comment != nil && *comment != sec.Comment {
				if sec, err = s.st.UpdateSecretComment(ctx, key, *comment); err != nil {
					return PutResult{}, fmt.Errorf("update comment: %w", err)
				}
				s.record(ctx, c, audit.SecretCommentUpdated, key, sec.CurrentVersion)
				return PutResult{Secret: sec, Changed: true, Warnings: warnings}, nil
			}
			return PutResult{Secret: sec, Warnings: warnings}, nil
		}
	case errors.Is(err, store.ErrNotFound):
	default:
		return PutResult{}, fmt.Errorf("get secret: %w", err)
	}

	blob, keyVersion, err := s.ring.SealSecret(key, []byte(value))
	if err != nil {
		return PutResult{}, fmt.Errorf("seal %s: %w", key, err)
	}
	sec, _, created, err := s.st.PutSecret(ctx, key, comment, blob, keyVersion, c.Principal)
	if err != nil {
		return PutResult{}, fmt.Errorf("put secret: %w", err)
	}
	if created {
		s.record(ctx, c, audit.SecretCreated, key, sec.CurrentVersion)
	} else {
		s.record(ctx, c, audit.SecretUpdated, key, sec.CurrentVersion)
	}
	return PutResult{Secret: sec, Created: created, Changed: true, Warnings: warnings}, nil
}

// Delete soft-deletes a secret; its history stays readable through Versions
// until the key is created again.
func (s *Service) Delete(ctx context.Context, c auth.Caller, key string) error {
	if !c.IsUser() {
		return ErrForbidden
	}
	if err := model.CheckKey(key); err != nil {
		return ErrNotFound
	}
	err := s.st.DeleteSecret(ctx, key, s.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("delete secret: %w", err)
	}
	s.record(ctx, c, audit.SecretDeleted, key, 0)
	return nil
}

// Export returns the current values of every readable secret under any of the
// prefixes (all readable secrets when prefixes is empty), in one round trip.
func (s *Service) Export(ctx context.Context, c auth.Caller, prefixes []string) ([]Value, bool, error) {
	rows, truncated, err := s.st.ExportSecrets(ctx, scope(c), prefixes)
	if err != nil {
		return nil, false, fmt.Errorf("export secrets: %w", err)
	}
	values := make([]Value, 0, len(rows))
	for _, row := range rows {
		v, err := s.open(row)
		if err != nil {
			return nil, false, err
		}
		values = append(values, v)
	}
	return values, truncated, nil
}

// record reports one change to the audit sink: who, what, which key.
func (s *Service) record(ctx context.Context, c auth.Caller, action, key string, version int) {
	s.audit.Record(ctx, audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(), Key: key, Version: version, At: s.now(),
	})
}

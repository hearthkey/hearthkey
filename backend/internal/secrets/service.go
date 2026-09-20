// Package secrets is the service behind the secrets API: it applies the
// caller's scope, seals and opens values with the data key ring, and records
// every change with the audit sink, naming the actor, the project, the
// environment and the key.
package secrets

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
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

// Location is the project and environment a call works in. The server
// resolves the path segments into one before reaching this package, so no
// query here can see another environment's rows.
type Location struct {
	ProjectID     uuid.UUID
	EnvironmentID uuid.UUID
	// Environment is the environment's slug, for the audit event.
	Environment string
}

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

// cursorKey pages a secret listing on the key, which is unique among the
// live secrets of one environment.
func cursorKey(s model.Secret) string { return s.Key }

// List returns one page of the secrets the caller may read under prefix,
// without values, and the cursor for the page after it.
func (s *Service) List(ctx context.Context, c auth.Caller, loc Location, prefix string, page httpx.Page) ([]model.Secret, string, error) {
	rows, err := s.st.ListSecrets(ctx, loc.EnvironmentID, scope(c), prefix, page.After, page.Rows())
	if err != nil {
		return nil, "", fmt.Errorf("list secrets: %w", err)
	}
	list, next := httpx.NextCursor(rows, page, cursorKey)
	return list, next, nil
}

// Get returns one version of a secret with its value; version 0 is the current one.
func (s *Service) Get(ctx context.Context, c auth.Caller, loc Location, key string, version int) (Value, error) {
	if err := model.CheckKey(key); err != nil {
		return Value{}, ErrNotFound
	}
	if version < 0 {
		return Value{}, ErrInvalidVersion
	}
	sv, err := s.st.GetSecretValue(ctx, loc.EnvironmentID, scope(c), key, version)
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
func (s *Service) Versions(ctx context.Context, c auth.Caller, loc Location, key string) (model.Secret, []store.SecretVersionInfo, error) {
	if err := model.CheckKey(key); err != nil {
		return model.Secret{}, nil, ErrNotFound
	}
	sec, err := s.st.GetSecret(ctx, loc.EnvironmentID, scope(c), key)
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
func (s *Service) Put(ctx context.Context, c auth.Caller, loc Location, key, value string, comment *string, acknowledge bool) (PutResult, error) {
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

	current, err := s.st.GetSecretValue(ctx, loc.EnvironmentID, store.UserScope, key, 0)
	switch {
	case err == nil:
		cur, err := s.open(current)
		if err != nil {
			return PutResult{}, err
		}
		if cur.Value == value {
			sec := current.Secret
			if comment != nil && *comment != sec.Comment {
				if sec, err = s.st.UpdateSecretComment(ctx, loc.EnvironmentID, key, *comment); err != nil {
					return PutResult{}, fmt.Errorf("update comment: %w", err)
				}
				s.record(ctx, c, loc, audit.SecretCommentUpdated, key, sec.CurrentVersion)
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
	sec, _, created, err := s.st.PutSecret(ctx, loc.EnvironmentID, key, comment, blob, keyVersion, c.Principal)
	if err != nil {
		return PutResult{}, fmt.Errorf("put secret: %w", err)
	}
	if created {
		s.record(ctx, c, loc, audit.SecretCreated, key, sec.CurrentVersion)
	} else {
		s.record(ctx, c, loc, audit.SecretUpdated, key, sec.CurrentVersion)
	}
	return PutResult{Secret: sec, Created: created, Changed: true, Warnings: warnings}, nil
}

// Delete soft-deletes a secret; its history stays readable through Versions
// until the key is created again.
func (s *Service) Delete(ctx context.Context, c auth.Caller, loc Location, key string) error {
	if !c.IsUser() {
		return ErrForbidden
	}
	if err := model.CheckKey(key); err != nil {
		return ErrNotFound
	}
	err := s.st.DeleteSecret(ctx, loc.EnvironmentID, key, s.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("delete secret: %w", err)
	}
	s.record(ctx, c, loc, audit.SecretDeleted, key, 0)
	return nil
}

// Export returns one page of the current values of every readable secret
// under any of the prefixes (all readable secrets when prefixes is empty),
// with the cursor for the page after it.
func (s *Service) Export(ctx context.Context, c auth.Caller, loc Location, prefixes []string, page httpx.Page) ([]Value, string, error) {
	rows, err := s.st.ExportSecrets(ctx, loc.EnvironmentID, scope(c), prefixes, page.After, page.Rows())
	if err != nil {
		return nil, "", fmt.Errorf("export secrets: %w", err)
	}
	rows, next := httpx.NextCursor(rows, page, func(v store.SecretValue) string { return v.Secret.Key })
	values := make([]Value, 0, len(rows))
	for _, row := range rows {
		v, err := s.open(row)
		if err != nil {
			return nil, "", err
		}
		values = append(values, v)
	}
	return values, next, nil
}

// record reports one change to the audit sink: who, what, where, which key.
func (s *Service) record(ctx context.Context, c auth.Caller, loc Location, action, key string, version int) {
	s.audit.Record(ctx, audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: loc.ProjectID, Environment: loc.Environment,
		Key: key, Version: version, At: s.now(),
	})
}

package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

var (
	// ErrIdentityNotFound is returned for an unknown identity id.
	ErrIdentityNotFound = apierr.New("identity_not_found", "no such identity")
	// ErrIdentityNameTaken is returned when another identity has the name.
	ErrIdentityNameTaken = apierr.New("identity_name_taken", "an identity with that name already exists")
	// ErrForbidden is returned when an identity attempts to manage identities.
	ErrForbidden = apierr.New("user_session_required", "this action requires a user session")
)

// clientSecretBytes is the entropy in a client secret.
const clientSecretBytes = 32

// newClientSecret returns a fresh client secret: 32 random bytes in unpadded
// base64url, the same shape as a bearer token.
func newClientSecret() (string, error) {
	raw := make([]byte, clientSecretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate client secret: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// ListIdentities returns every identity in name order.
func (s *Service) ListIdentities(ctx context.Context) ([]model.Identity, error) {
	list, err := s.st.ListIdentities(ctx)
	if err != nil {
		return nil, fmt.Errorf("list identities: %w", err)
	}
	return list, nil
}

// GetIdentity returns one identity by id.
func (s *Service) GetIdentity(ctx context.Context, id uuid.UUID) (model.Identity, error) {
	i, err := s.st.GetIdentity(ctx, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Identity{}, ErrIdentityNotFound
	case err != nil:
		return model.Identity{}, fmt.Errorf("get identity: %w", err)
	}
	return i, nil
}

// CreateIdentity creates an identity and returns its client secret, the only
// time the secret is available in clear. Only its Argon2id hash is stored.
func (s *Service) CreateIdentity(ctx context.Context, c Caller, name string, patterns model.AllowPatterns) (model.Identity, string, error) {
	if !c.IsUser() {
		return model.Identity{}, "", ErrForbidden
	}
	name, err := model.NormalizeIdentityName(name)
	if err != nil {
		return model.Identity{}, "", err
	}
	if err := patterns.Validate(s.keyPolicy); err != nil {
		return model.Identity{}, "", err
	}
	secret, hash, err := s.newSecretAndHash(ctx)
	if err != nil {
		return model.Identity{}, "", err
	}
	i, err := s.st.CreateIdentity(ctx, name, hash, patterns)
	switch {
	case errors.Is(err, store.ErrConflict):
		return model.Identity{}, "", ErrIdentityNameTaken
	case err != nil:
		return model.Identity{}, "", fmt.Errorf("create identity: %w", err)
	}
	s.logIdentity(c, "identity created", i)
	return i, secret, nil
}

// UpdateIdentity renames an identity and/or replaces its allow patterns; a
// nil argument leaves that field alone. Tokens already issued see the new
// patterns on their next request because the identity row is read each time.
func (s *Service) UpdateIdentity(ctx context.Context, c Caller, id uuid.UUID, name *string, patterns *model.AllowPatterns) (model.Identity, error) {
	if !c.IsUser() {
		return model.Identity{}, ErrForbidden
	}
	if name != nil {
		n, err := model.NormalizeIdentityName(*name)
		if err != nil {
			return model.Identity{}, err
		}
		name = &n
	}
	if patterns != nil {
		if err := patterns.Validate(s.keyPolicy); err != nil {
			return model.Identity{}, err
		}
	}
	i, err := s.st.UpdateIdentity(ctx, id, name, patterns)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Identity{}, ErrIdentityNotFound
	case errors.Is(err, store.ErrConflict):
		return model.Identity{}, ErrIdentityNameTaken
	case err != nil:
		return model.Identity{}, fmt.Errorf("update identity: %w", err)
	}
	s.logIdentity(c, "identity updated", i)
	return i, nil
}

// RotateIdentitySecret issues a new client secret. The old one stops working
// at once; tokens already issued live out their hour.
func (s *Service) RotateIdentitySecret(ctx context.Context, c Caller, id uuid.UUID) (model.Identity, string, error) {
	if !c.IsUser() {
		return model.Identity{}, "", ErrForbidden
	}
	secret, hash, err := s.newSecretAndHash(ctx)
	if err != nil {
		return model.Identity{}, "", err
	}
	i, err := s.st.UpdateIdentitySecret(ctx, id, hash)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.Identity{}, "", ErrIdentityNotFound
	case err != nil:
		return model.Identity{}, "", fmt.Errorf("rotate identity secret: %w", err)
	}
	s.logIdentity(c, "identity secret rotated", i)
	return i, secret, nil
}

// DeleteIdentity removes an identity and revokes its tokens.
func (s *Service) DeleteIdentity(ctx context.Context, c Caller, id uuid.UUID) error {
	if !c.IsUser() {
		return ErrForbidden
	}
	revoked, err := s.st.DeleteIdentity(ctx, id, s.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrIdentityNotFound
	case err != nil:
		return fmt.Errorf("delete identity: %w", err)
	}
	s.log.Info("identity deleted", "actor_type", c.Principal.Type, "actor_id", c.Principal.ID, "actor", c.Name(), "identity_id", id, "tokens_revoked", revoked)
	return nil
}

// IdentityLogin exchanges a client id and secret for a fixed-life token.
// Unknown client ids and wrong secrets are indistinguishable in error and in
// time, and the failure limits apply as for users, under the client id and
// the client address o.Addr. The token records where it came from, as every
// other login path does.
func (s *Service) IdentityLogin(ctx context.Context, clientID, clientSecret string, o Origin) (model.Identity, Session, error) {
	addr := o.Addr
	clientID = strings.ToLower(strings.TrimSpace(clientID))
	var identity model.Identity
	err := s.checkCredential(ctx, "identity:"+clientID, addr, func(ctx context.Context) (bool, error) {
		known := false
		storedHash := s.dummyHash
		var found model.Identity
		if id, err := uuid.Parse(clientID); err == nil {
			var err error
			found, err = s.st.GetIdentityByClientID(ctx, id)
			switch {
			case err == nil:
				known, storedHash = true, found.ClientSecretHash
			case errors.Is(err, store.ErrNotFound):
			default:
				return false, fmt.Errorf("look up identity: %w", err)
			}
		}
		ok, err := s.verifyPassword(ctx, storedHash, clientSecret)
		if err != nil {
			return false, fmt.Errorf("verify client secret for %s: %w", clientID, err)
		}
		if !ok || !known {
			s.log.Warn("identity login failed", "client_id", clientID, "addr", addr)
			return false, nil
		}
		identity = found
		return true, nil
	})
	if err != nil {
		return model.Identity{}, Session{}, err
	}

	now := s.now()
	sess, err := s.issue(ctx, model.Principal{Type: model.PrincipalIdentity, ID: identity.ID}, model.TokenIdentity, o, IdentityTokenTTL)
	if err != nil {
		return model.Identity{}, Session{}, err
	}
	if err := s.st.TouchIdentityLogin(ctx, identity.ID, now); err != nil {
		return model.Identity{}, Session{}, fmt.Errorf("record identity login: %w", err)
	}
	identity.LastLoginAt = &now
	s.log.Info("identity login", "identity_id", identity.ID, "identity", identity.Name, "addr", addr)
	return identity, sess, nil
}

// newSecretAndHash generates a client secret and its Argon2id hash.
func (s *Service) newSecretAndHash(ctx context.Context) (secret, hash string, err error) {
	if secret, err = newClientSecret(); err != nil {
		return "", "", err
	}
	if hash, err = s.hashPassword(ctx, secret); err != nil {
		return "", "", fmt.Errorf("hash client secret: %w", err)
	}
	return secret, hash, nil
}

// logIdentity is the audit line for identity changes: who did it, to which identity.
func (s *Service) logIdentity(c Caller, msg string, i model.Identity) {
	s.log.Info(msg, "actor_type", c.Principal.Type, "actor_id", c.Principal.ID, "actor", c.Name(),
		"identity_id", i.ID, "identity", i.Name, "allow", []string(i.AllowPatterns))
}

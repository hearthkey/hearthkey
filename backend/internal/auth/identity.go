package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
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

// Identity is a machine identity as the routes serve it: the row, the person
// who made it, named, nil when nobody is recorded or their row is gone, and
// the organization that owns it, nil for an instance-level one.
type Identity struct {
	model.Identity
	CreatedBy    *model.User
	Organization *model.OrganizationRef
}

// Who manages an identity: the person who made it; every instance
// administrator, who also manages the ones whose maker is unknown; and, for
// one an organization owns, whoever holds that organization's identity
// permission for what they are doing (read, edit, delete), through its door.
// Making an instance-level one is the instance permission identity: create,
// which administrators hold and anybody else may be granted; making one an
// organization owns is that organization's, asked by the caller before
// CreateIdentity. Which identities a caller manages is a filter in every
// query that reads or writes one, so one they do not manage is not found,
// exactly as one that does not exist, and nothing is fetched to be thrown
// away.

// identityFilter is the identities this caller manages for action, narrowed
// to owner. It is asked on every call and cached nowhere, so becoming or
// ceasing to be an administrator takes effect on the next one. An identity
// manages no identities.
func (s *Service) identityFilter(ctx context.Context, c Caller, action authz.Action, owner store.OwnerFilter) (store.IdentityFilter, error) {
	if c.User == nil {
		return store.IdentityFilter{}, ErrForbidden
	}
	role, err := s.st.InstanceRole(ctx, c.User.ID, s.now())
	if err != nil {
		return store.IdentityFilter{}, fmt.Errorf("instance role: %w", err)
	}
	if authz.ManagesEveryIdentity(authz.InstanceRole(role)) {
		return store.IdentityFilter{Owner: owner}, nil
	}
	orgs, err := s.managingOrganizations(ctx, c, action)
	if err != nil {
		return store.IdentityFilter{}, err
	}
	id := c.User.ID
	return store.IdentityFilter{ManagedBy: &id, Organizations: orgs, Owner: owner}, nil
}

// managingOrganizations is the live organizations where the caller holds the
// identity permission action and whose door lets this session in: the ones
// whose identities they manage beside their own.
func (s *Service) managingOrganizations(ctx context.Context, c Caller, action authz.Action) ([]uuid.UUID, error) {
	member, err := s.st.MemberOrganizations(ctx, c.Principal)
	if err != nil {
		return nil, fmt.Errorf("member organizations: %w", err)
	}
	if len(member) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, 0, len(member))
	for _, o := range member {
		ids = append(ids, o.ID)
	}
	standings, err := s.st.OrganizationStandings(ctx, c.Principal, ids, s.now())
	if err != nil {
		return nil, fmt.Errorf("organization standings: %w", err)
	}
	doors, err := s.door.DoorPolicies(ctx, c.Principal, ids)
	if err != nil {
		return nil, fmt.Errorf("organization doors: %w", err)
	}
	var out []uuid.UUID
	for _, id := range ids {
		if !authz.OrganizationResolutionOf(standings[id]).Allowed(authz.SubjectIdentity, action) {
			continue
		}
		if doors[id].Refusal(c.Token, s.now()) != nil {
			continue
		}
		out = append(out, id)
	}
	return out, nil
}

// InstanceStanding is where a user stands on the instance itself, for the
// instance questions internal/authz answers. The expiry of a temporary grant
// is filtered in the query behind it.
func (s *Service) InstanceStanding(ctx context.Context, userID uuid.UUID) (authz.InstanceRole, []authz.Document, error) {
	return instanceStanding(ctx, s.st, userID, s.now())
}

// CanCreateIdentities answers, for one caller, whether they may make a
// machine identity. The rule is authz's; this only reads.
func (s *Service) CanCreateIdentities(ctx context.Context, caller model.Principal) (bool, error) {
	return authz.CanCreateIdentities(ctx, s, caller)
}

// ListIdentities returns one page of the identities this caller manages, in
// name order, whose name contains search and whose owner owner keeps, and how
// many that is across every page.
func (s *Service) ListIdentities(ctx context.Context, c Caller, search string, owner store.OwnerFilter, page httpx.Page) (httpx.Listing[Identity], error) {
	f, err := s.identityFilter(ctx, c, authz.ActionRead, owner)
	if err != nil {
		return httpx.Listing[Identity]{}, err
	}
	got, err := s.st.ListIdentities(ctx, f, search, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[Identity]{}, fmt.Errorf("list identities: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.IdentityCursorKey)
	list, err := s.identities(ctx, l.Rows)
	if err != nil {
		return httpx.Listing[Identity]{}, err
	}
	return httpx.ListingOf(l, list), nil
}

// GetIdentity returns one identity this caller manages among those owner
// keeps.
func (s *Service) GetIdentity(ctx context.Context, c Caller, id uuid.UUID, owner store.OwnerFilter) (Identity, error) {
	f, err := s.identityFilter(ctx, c, authz.ActionRead, owner)
	if err != nil {
		return Identity{}, err
	}
	i, err := s.st.GetManagedIdentity(ctx, id, f)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Identity{}, ErrIdentityNotFound
	case err != nil:
		return Identity{}, fmt.Errorf("get identity: %w", err)
	}
	return s.identity(ctx, i)
}

// CreateIdentity creates an identity made by the caller and returns its
// client secret, the only time the secret is available in clear. Only its
// Argon2id hash is stored. An instance-level one (owner nil) needs
// identity: create on the instance, asked here. One an organization owns is
// placed there by the organization layer, which has already answered that
// the caller holds that organization's identity: create and passed its door;
// owner is the organization it answered with.
func (s *Service) CreateIdentity(ctx context.Context, c Caller, name string, owner *model.OrganizationRef) (Identity, string, error) {
	if c.User == nil {
		return Identity{}, "", ErrForbidden
	}
	if owner == nil {
		allowed, err := s.CanCreateIdentities(ctx, c.Principal)
		if err != nil {
			return Identity{}, "", fmt.Errorf("may create identities: %w", err)
		}
		if !allowed {
			s.log.Warn("instance permission denied", "user", c.User.ID,
				"subject", authz.SubjectIdentity, "action", authz.ActionCreate)
			return Identity{}, "", authz.Denied(authz.SubjectIdentity, authz.ActionCreate)
		}
	}
	name, err := model.NormalizeIdentityName(name)
	if err != nil {
		return Identity{}, "", err
	}
	secret, hash, err := s.newSecretAndHash(ctx)
	if err != nil {
		return Identity{}, "", err
	}
	maker := c.User.ID
	var org *uuid.UUID
	if owner != nil {
		org = &owner.ID
	}
	i, err := s.st.CreateIdentity(ctx, name, hash, &maker, org)
	switch {
	case errors.Is(err, store.ErrConflict):
		return Identity{}, "", ErrIdentityNameTaken
	case err != nil:
		return Identity{}, "", fmt.Errorf("create identity: %w", err)
	}
	s.recordIdentity(ctx, c, audit.IdentityCreated, i)
	return Identity{Identity: i, CreatedBy: c.User, Organization: owner}, secret, nil
}

// UpdateIdentity renames an identity the caller manages among those owner
// keeps; a nil name leaves it alone. What the identity may do is its project
// memberships' answer, resolved on every request, so a change of access lands
// on its next one.
func (s *Service) UpdateIdentity(ctx context.Context, c Caller, id uuid.UUID, owner store.OwnerFilter, name *string) (Identity, error) {
	f, err := s.identityFilter(ctx, c, authz.ActionEdit, owner)
	if err != nil {
		return Identity{}, err
	}
	if name != nil {
		n, err := model.NormalizeIdentityName(*name)
		if err != nil {
			return Identity{}, err
		}
		name = &n
	}
	i, err := s.st.UpdateIdentity(ctx, id, f, name)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Identity{}, ErrIdentityNotFound
	case errors.Is(err, store.ErrConflict):
		return Identity{}, ErrIdentityNameTaken
	case err != nil:
		return Identity{}, fmt.Errorf("update identity: %w", err)
	}
	s.recordIdentity(ctx, c, audit.IdentityUpdated, i)
	return s.identity(ctx, i)
}

// RotateIdentitySecret issues a new client secret for an identity the caller
// manages among those owner keeps. The old one stops working at once; tokens
// already issued live out their hour.
func (s *Service) RotateIdentitySecret(ctx context.Context, c Caller, id uuid.UUID, owner store.OwnerFilter) (Identity, string, error) {
	f, err := s.identityFilter(ctx, c, authz.ActionEdit, owner)
	if err != nil {
		return Identity{}, "", err
	}
	secret, hash, err := s.newSecretAndHash(ctx)
	if err != nil {
		return Identity{}, "", err
	}
	i, err := s.st.UpdateIdentitySecret(ctx, id, f, hash)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Identity{}, "", ErrIdentityNotFound
	case err != nil:
		return Identity{}, "", fmt.Errorf("rotate identity secret: %w", err)
	}
	s.recordIdentity(ctx, c, audit.IdentitySecretRotated, i)
	named, err := s.identity(ctx, i)
	return named, secret, err
}

// DeleteIdentity removes an identity the caller manages among those owner
// keeps and revokes its tokens. Deleting is a way out, which organizations
// being off never refuses.
func (s *Service) DeleteIdentity(ctx context.Context, c Caller, id uuid.UUID, owner store.OwnerFilter) error {
	f, err := s.identityFilter(ctx, c, authz.ActionDelete, owner)
	if err != nil {
		return err
	}
	gone, _, err := s.st.DeleteIdentity(ctx, id, f, s.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrIdentityNotFound
	case err != nil:
		return fmt.Errorf("delete identity: %w", err)
	}
	s.recordIdentity(ctx, c, audit.IdentityDeleted, gone)
	return nil
}

// identity names the maker of one identity.
func (s *Service) identity(ctx context.Context, i model.Identity) (Identity, error) {
	list, err := s.identities(ctx, []model.Identity{i})
	if err != nil {
		return Identity{}, err
	}
	return list[0], nil
}

// identities names the makers and owners of a page of identities in one
// query each rather than one per row.
func (s *Service) identities(ctx context.Context, rows []model.Identity) ([]Identity, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	owners := make([]uuid.UUID, 0, len(rows))
	for _, i := range rows {
		if i.CreatedByID != nil {
			ids = append(ids, *i.CreatedByID)
		}
		if i.OrganizationID != nil {
			owners = append(owners, *i.OrganizationID)
		}
	}
	refs, err := s.st.OrganizationRefs(ctx, owners)
	if err != nil {
		return nil, fmt.Errorf("organization refs: %w", err)
	}
	people, err := s.st.GetUsersByID(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("name identity makers: %w", err)
	}
	byID := make(map[uuid.UUID]model.User, len(people))
	for _, p := range people {
		byID[p.ID] = p
	}
	list := make([]Identity, 0, len(rows))
	for _, i := range rows {
		named := Identity{Identity: i}
		if i.OrganizationID != nil {
			if ref, ok := refs[*i.OrganizationID]; ok {
				named.Organization = &ref
			}
		}
		if i.CreatedByID != nil {
			if maker, ok := byID[*i.CreatedByID]; ok {
				named.CreatedBy = &maker
			}
		}
		list = append(list, named)
	}
	return list, nil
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

// recordIdentity records a change to an identity through the audit sink: who
// made it, the identity as its target, and the organization that owns it.
func (s *Service) recordIdentity(ctx context.Context, c Caller, action string, i model.Identity) {
	e := audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		Target: &model.Principal{Type: model.PrincipalIdentity, ID: i.ID}, At: s.now(),
	}
	if i.OrganizationID != nil {
		e.OrganizationID = *i.OrganizationID
	}
	s.audit.Record(ctx, e)
}

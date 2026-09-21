// Package secrets is the service behind the folder and secret API: it
// applies the caller's scope, seals and opens values with the data key ring,
// and records every change with the audit sink, naming the actor, the
// project, the environment and the address.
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
	// ErrNotFound is returned for an address that does not exist or that the caller may not read.
	ErrNotFound = apierr.New("secret_not_found", "no such secret")
	// ErrForbidden is returned when an identity attempts a write.
	ErrForbidden = apierr.New("identity_cannot_write", "identities may not write secrets")
	// ErrInvalidVersion is returned for a version number below zero.
	ErrInvalidVersion = apierr.New("version_invalid", "version must be a positive integer")
	// ErrAcknowledgementRequired is returned for a write whose key fired
	// checks set to warn, until the caller repeats it acknowledging them.
	ErrAcknowledgementRequired = apierr.New("key_acknowledgement_required", "the key was flagged by checks set to warn; repeat the write with acknowledgeWarnings true to save it anyway")
	// ErrFolderNotFound is returned for a path whose folders do not all
	// exist; params.path names the first level that is missing.
	ErrFolderNotFound = apierr.New("folder_not_found", "no such folder")
	// ErrFolderExists is returned when a folder is created where a live one
	// already is.
	ErrFolderExists = apierr.New("folder_exists", "a folder with that name is already there")
	// ErrFolderNotEmpty is returned when a folder that still holds a folder
	// or a secret is deleted without recursive.
	ErrFolderNotEmpty = apierr.New("folder_not_empty", "the folder is not empty; repeat the request with recursive to delete what is in it")
	// ErrSecretExists is returned when a move would put a key where a live
	// secret of that name already is; params name the key and the folder.
	ErrSecretExists = apierr.New("secret_exists", "a secret with that key is already there")
	// ErrFolderIsRoot is returned when an environment's root folder is
	// renamed or moved; it has no name and no parent.
	ErrFolderIsRoot = apierr.New("folder_is_root", "the root folder cannot be renamed or moved")
	// ErrFolderIntoSelf is returned when a folder is moved into itself or
	// into a folder inside it.
	ErrFolderIntoSelf = apierr.New("folder_move_into_self", "a folder cannot be moved into itself or into a folder inside it")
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

// Service reads and writes folders and secrets on behalf of a caller.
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

// Value is a decrypted secret: the row with its folder path, the version
// read, and its plaintext.
type Value struct {
	Secret  store.SecretInfo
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

// cursorKey pages a secret listing on the address, which is unique among the
// live secrets of one environment and is the order the listing is sorted in.
func cursorKey(s store.SecretInfo) string { return store.AddressCursorKey(s.Path, s.Key) }

// List returns one page of the secrets the caller may read in a folder, or
// anywhere below it when recursive, without values, and the cursor for the
// page after it. A path that names no folder lists nothing: a folder deleted
// under the caller reads as an empty one.
func (s *Service) List(ctx context.Context, c auth.Caller, loc Location, path string, recursive bool, page httpx.Page) ([]store.SecretInfo, string, error) {
	folder, err := model.NormalizePath(path)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.st.ListSecrets(ctx, loc.EnvironmentID, scope(c), folder, recursive, page.After, page.Rows())
	if err != nil {
		return nil, "", fmt.Errorf("list secrets: %w", err)
	}
	list, next := httpx.NextCursor(rows, page, cursorKey)
	return list, next, nil
}

// Get returns one version of a secret with its value; version 0 is the current one.
func (s *Service) Get(ctx context.Context, c auth.Caller, loc Location, addr model.Address, version int) (Value, error) {
	if version < 0 {
		return Value{}, ErrInvalidVersion
	}
	sv, err := s.st.GetSecretValue(ctx, loc.EnvironmentID, scope(c), addr, version)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Value{}, ErrNotFound
	case err != nil:
		return Value{}, fmt.Errorf("get secret: %w", err)
	}
	return s.open(sv)
}

func (s *Service) open(sv store.SecretValue) (Value, error) {
	// A value is bound to the row that holds it, the secret's id and the
	// version number, not to the address it was written at: renaming or
	// moving therefore touches no ciphertext, and a blob copied onto another
	// row or another version still fails to open.
	plain, err := s.ring.OpenSecret(sv.Version)
	if err != nil {
		return Value{}, fmt.Errorf("open %s v%d: %w", sv.Secret.Address(), sv.Version.Version, err)
	}
	return Value{Secret: sv.Secret, Version: sv.Version, Value: string(plain)}, nil
}

// Versions lists the history of a secret, newest first, without values.
func (s *Service) Versions(ctx context.Context, c auth.Caller, loc Location, addr model.Address) (store.SecretInfo, []store.SecretVersionInfo, error) {
	sec, err := s.st.GetSecret(ctx, loc.EnvironmentID, scope(c), addr)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return store.SecretInfo{}, nil, ErrNotFound
	case err != nil:
		return store.SecretInfo{}, nil, fmt.Errorf("get secret: %w", err)
	}
	versions, err := s.st.ListSecretVersions(ctx, sec.ID)
	if err != nil {
		return store.SecretInfo{}, nil, fmt.Errorf("list versions: %w", err)
	}
	return sec, versions, nil
}

// PutResult says what a Put did.
type PutResult struct {
	Secret store.SecretInfo
	// Created is true when the address did not exist before.
	Created bool
	// Changed is false when the value (and comment, if given) already matched
	// and no version was written.
	Changed bool
	// CreatedFolders are the folders the write had to create, outermost
	// first; empty unless it asked to.
	CreatedFolders []model.Folder
	// Warnings are the key checks that fired at warn level. With
	// ErrAcknowledgementRequired they are the reason nothing was written;
	// on success they were acknowledged and the caller should still show them.
	Warnings []*apierr.Error
}

// PutInput is a write: the value, an optional comment, and what the caller
// agreed to.
type PutInput struct {
	Value   string
	Comment *string
	// Acknowledge accepts the warn-level key checks a previous attempt was
	// refused for.
	Acknowledge bool
	// CreateFolders asks for the missing levels of the address to be created
	// with the write. Off by default: a write into a folder that is not
	// there is a typo far more often than it is a new tree.
	CreateFolders bool
}

// Put creates or updates a secret. Writing the current value again is a
// no-op that returns the existing version, so retries and config-management
// loops do not grow the history. A nil comment leaves the comment alone. A
// key that fires warn-level checks is written only when acknowledged;
// otherwise nothing is written and the result carries the warnings with
// ErrAcknowledgementRequired, for the caller to show and ask again. A
// missing folder is ErrFolderNotFound unless the write asks to create it.
func (s *Service) Put(ctx context.Context, c auth.Caller, loc Location, addr model.Address, in PutInput) (PutResult, error) {
	if !c.IsUser() {
		return PutResult{}, ErrForbidden
	}
	warnings, err := s.policy.Validate(addr.Key)
	if err != nil {
		return PutResult{}, err
	}
	// The policy applies to the folders this write would create, not to the
	// ones it writes into: a folder named under a looser policy stays
	// writable after the policy is tightened, exactly as a key does.
	if in.CreateFolders {
		for _, name := range model.PathSegments(addr.Path) {
			if err := s.policy.ValidateFolderName(name); err != nil {
				return PutResult{}, err
			}
		}
	}
	if len(warnings) > 0 && !in.Acknowledge {
		return PutResult{Warnings: warnings}, ErrAcknowledgementRequired
	}
	if err := model.ValidateValue([]byte(in.Value)); err != nil {
		return PutResult{}, err
	}

	current, err := s.st.GetSecretValue(ctx, loc.EnvironmentID, store.UserScope, addr, 0)
	switch {
	case err == nil:
		cur, err := s.open(current)
		if err != nil {
			return PutResult{}, err
		}
		if cur.Value == in.Value {
			sec := current.Secret
			if in.Comment != nil && *in.Comment != sec.Comment {
				updated, err := s.st.UpdateSecretComment(ctx, loc.EnvironmentID, addr, *in.Comment)
				if err != nil {
					return PutResult{}, fmt.Errorf("update comment: %w", err)
				}
				// updatedBy names who wrote the version, which a comment
				// leaves alone, so it is carried over from the read.
				sec.Secret = updated
				s.record(ctx, c, loc, audit.SecretCommentUpdated, addr, sec.CurrentVersion)
				return PutResult{Secret: sec, Changed: true, Warnings: warnings}, nil
			}
			return PutResult{Secret: sec, Warnings: warnings}, nil
		}
	case errors.Is(err, store.ErrNotFound):
	default:
		return PutResult{}, fmt.Errorf("get secret: %w", err)
	}

	// The value is sealed inside the store's transaction, because what binds
	// it is the secret's id and the version it is about to become, and both
	// are known only once the row is there.
	seal := func(secretID uuid.UUID, version int) ([]byte, int, error) {
		blob, keyVersion, err := s.ring.SealSecret(secretID, version, []byte(in.Value))
		if err != nil {
			return nil, 0, fmt.Errorf("seal %s: %w", addr, err)
		}
		return blob, keyVersion, nil
	}
	sec, _, created, folders, err := s.st.PutSecret(ctx, loc.EnvironmentID, addr, in.CreateFolders, in.Comment, c.Principal, seal)
	if err != nil {
		if missing := folderNotFound(err); missing != nil {
			return PutResult{}, missing
		}
		return PutResult{}, fmt.Errorf("put secret: %w", err)
	}
	for _, folder := range folders {
		s.record(ctx, c, loc, audit.FolderCreated, model.Address{Path: folder.Path}, 0)
	}
	if created {
		s.record(ctx, c, loc, audit.SecretCreated, addr, sec.CurrentVersion)
	} else {
		s.record(ctx, c, loc, audit.SecretUpdated, addr, sec.CurrentVersion)
	}
	info := store.SecretInfo{Secret: sec, Path: addr.Path, UpdatedBy: c.Principal, UpdatedByName: c.Name()}
	return PutResult{Secret: info, Created: created, Changed: true, CreatedFolders: folders, Warnings: warnings}, nil
}

// Delete soft-deletes a secret; its history stays readable through Versions
// until the address is used again.
func (s *Service) Delete(ctx context.Context, c auth.Caller, loc Location, addr model.Address) error {
	if !c.IsUser() {
		return ErrForbidden
	}
	err := s.st.DeleteSecret(ctx, loc.EnvironmentID, addr, s.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("delete secret: %w", err)
	}
	s.record(ctx, c, loc, audit.SecretDeleted, addr, 0)
	return nil
}

// MoveSecrets moves keys from one folder of an environment to another and
// returns how many moved. The whole call fails if a key is not in the source
// or its name is already taken at the destination, so a half-moved set cannot
// happen, and it creates no folder: the destination must be there already
// (ErrFolderNotFound names the first level that is not). No value is opened
// or sealed again; only the folder the secret hangs on changes.
func (s *Service) MoveSecrets(ctx context.Context, c auth.Caller, loc Location, from, to string, keys []string) (int, error) {
	if !c.IsUser() {
		return 0, ErrForbidden
	}
	source, err := model.NormalizePath(from)
	if err != nil {
		return 0, err
	}
	destination, err := model.NormalizePath(to)
	if err != nil {
		return 0, err
	}
	// The same key twice is one secret, and is moved and recorded once.
	unique, seen := make([]string, 0, len(keys)), make(map[string]bool, len(keys))
	for _, key := range keys {
		if err := model.CheckKey(key); err != nil {
			return 0, err
		}
		if !seen[key] {
			seen[key] = true
			unique = append(unique, key)
		}
	}
	err = s.st.MoveSecrets(ctx, loc.EnvironmentID, source, destination, unique)
	if err != nil {
		if missing := folderNotFound(err); missing != nil {
			return 0, missing
		}
		var absent *store.MissingSecretError
		if errors.As(err, &absent) {
			return 0, ErrNotFound.With(map[string]any{"key": absent.Key})
		}
		var taken *store.SecretExistsError
		if errors.As(err, &taken) {
			return 0, ErrSecretExists.With(map[string]any{"path": taken.Path, "key": taken.Key})
		}
		if errors.Is(err, store.ErrConflict) {
			// Somebody wrote one of the keys at the destination between the
			// check and the move; the unique index is what settles it, and it
			// does not say which key, so this answer cannot either.
			return 0, ErrSecretExists.With(map[string]any{"path": destination})
		}
		return 0, fmt.Errorf("move secrets: %w", err)
	}
	for _, key := range unique {
		s.recordMove(ctx, c, loc, audit.SecretMoved, source, model.Address{Path: destination, Key: key})
	}
	return len(unique), nil
}

// Export returns one page of the current values of every readable secret in
// the given folders, or below them when recursive (every readable secret in
// the environment when paths is empty), with the cursor for the page after
// it.
func (s *Service) Export(ctx context.Context, c auth.Caller, loc Location, paths []string, recursive bool, page httpx.Page) ([]Value, string, error) {
	folders := make([]string, 0, len(paths))
	for _, p := range paths {
		folder, err := model.NormalizePath(p)
		if err != nil {
			return nil, "", err
		}
		folders = append(folders, folder)
	}
	rows, err := s.st.ExportSecrets(ctx, loc.EnvironmentID, scope(c), folders, recursive, page.After, page.Rows())
	if err != nil {
		return nil, "", fmt.Errorf("export secrets: %w", err)
	}
	rows, next := httpx.NextCursor(rows, page, func(v store.SecretValue) string { return cursorKey(v.Secret) })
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

// ListFolders returns one page of the folders inside a path: its children, or
// the whole subtree below it when recursive.
func (s *Service) ListFolders(ctx context.Context, _ auth.Caller, loc Location, path string, recursive bool, page httpx.Page) ([]store.FolderInfo, string, error) {
	folder, err := model.NormalizePath(path)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.st.ListFolders(ctx, loc.EnvironmentID, folder, recursive, page.After, page.Rows())
	if err != nil {
		return nil, "", fmt.Errorf("list folders: %w", err)
	}
	list, next := httpx.NextCursor(rows, page, func(f store.FolderInfo) string { return f.Path })
	return list, next, nil
}

// Folder returns one folder of an environment by id, with what it holds.
func (s *Service) Folder(ctx context.Context, _ auth.Caller, loc Location, id uuid.UUID) (store.FolderInfo, error) {
	folder, err := s.st.GetFolderByID(ctx, loc.EnvironmentID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return store.FolderInfo{}, ErrFolderNotFound
	case err != nil:
		return store.FolderInfo{}, fmt.Errorf("get folder: %w", err)
	}
	return folder, nil
}

// CreateFolder creates one folder inside path, with every missing level above
// it, and returns it with the folders that had to be created on the way.
func (s *Service) CreateFolder(ctx context.Context, c auth.Caller, loc Location, path, name, description string) (store.FolderInfo, []model.Folder, error) {
	parent, err := model.NormalizePath(path)
	if err != nil {
		return store.FolderInfo{}, nil, err
	}
	if err := s.policy.ValidateFolderName(name); err != nil {
		return store.FolderInfo{}, nil, err
	}
	description, err = model.NormalizeDescription(description)
	if err != nil {
		return store.FolderInfo{}, nil, err
	}
	target, err := model.NormalizePath(model.JoinPath(parent, name))
	if err != nil {
		return store.FolderInfo{}, nil, err
	}
	for _, segment := range model.PathSegments(parent) {
		if err := s.policy.ValidateFolderName(segment); err != nil {
			return store.FolderInfo{}, nil, err
		}
	}
	created, err := s.st.CreateFolder(ctx, loc.EnvironmentID, target, description)
	switch {
	case errors.Is(err, store.ErrConflict):
		return store.FolderInfo{}, nil, ErrFolderExists
	case err != nil:
		return store.FolderInfo{}, nil, fmt.Errorf("create folder: %w", err)
	}
	for _, folder := range created {
		s.record(ctx, c, loc, audit.FolderCreated, model.Address{Path: folder.Path}, 0)
	}
	folder, err := s.st.GetFolderByID(ctx, loc.EnvironmentID, created[len(created)-1].ID)
	if err != nil {
		return store.FolderInfo{}, nil, fmt.Errorf("get folder: %w", err)
	}
	return folder, created[:len(created)-1], nil
}

// UpdateFolder renames, moves and describes a folder, in one transaction. A
// rename or a move rewrites the paths of the subtree and nothing else: no
// value is opened or sealed again, because a sealed value is bound to its
// secret's id and version rather than to the address it was written at.
//
// A folder stays in its environment, may not move into its own subtree
// (ErrFolderIntoSelf) or onto a path that is taken (ErrFolderExists), and a
// destination that does not exist is ErrFolderNotFound naming the first
// missing level. The root is neither renamed nor moved (ErrFolderIsRoot).
func (s *Service) UpdateFolder(ctx context.Context, c auth.Caller, loc Location, id uuid.UUID, in store.FolderUpdate) (store.FolderInfo, error) {
	if !c.IsUser() {
		return store.FolderInfo{}, ErrForbidden
	}
	if in.Name != nil {
		if err := s.policy.ValidateFolderName(*in.Name); err != nil {
			return store.FolderInfo{}, err
		}
	}
	if in.ParentPath != nil {
		parent, err := model.NormalizePath(*in.ParentPath)
		if err != nil {
			return store.FolderInfo{}, err
		}
		in.ParentPath = &parent
	}
	if in.Description != nil {
		description, err := model.NormalizeDescription(*in.Description)
		if err != nil {
			return store.FolderInfo{}, err
		}
		in.Description = &description
	}
	folder, from, moved, err := s.st.UpdateFolder(ctx, loc.EnvironmentID, id, in)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return store.FolderInfo{}, ErrFolderNotFound
	case errors.Is(err, store.ErrRootFolder):
		return store.FolderInfo{}, ErrFolderIsRoot
	case errors.Is(err, store.ErrFolderIntoSelf):
		return store.FolderInfo{}, ErrFolderIntoSelf
	case errors.Is(err, store.ErrConflict):
		return store.FolderInfo{}, ErrFolderExists
	case errors.Is(err, model.ErrPathTooLong), errors.Is(err, model.ErrFolderTooDeep):
		return store.FolderInfo{}, err
	case err != nil:
		if missing := folderNotFound(err); missing != nil {
			return store.FolderInfo{}, missing
		}
		return store.FolderInfo{}, fmt.Errorf("update folder: %w", err)
	}
	if moved {
		s.recordMove(ctx, c, loc, audit.FolderMoved, from, model.Address{Path: folder.Path})
	}
	if in.Description != nil {
		s.record(ctx, c, loc, audit.FolderUpdated, model.Address{Path: folder.Path}, 0)
	}
	return folder, nil
}

// DeleteFolder soft-deletes a folder. It refuses one that still holds
// anything unless recursive is set, which deletes the subtree and every
// secret in it in one transaction and records one event for each.
func (s *Service) DeleteFolder(ctx context.Context, c auth.Caller, loc Location, id uuid.UUID, recursive bool) error {
	if !c.IsUser() {
		return ErrForbidden
	}
	paths, addresses, err := s.st.SoftDeleteFolder(ctx, loc.EnvironmentID, id, recursive, s.now())
	switch {
	// The root is not a folder anyone can delete: it exists for as long as
	// the environment does, so there is nothing there to delete.
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrRootFolder):
		return ErrFolderNotFound
	case errors.Is(err, store.ErrNotEmpty):
		return ErrFolderNotEmpty
	case err != nil:
		return fmt.Errorf("delete folder: %w", err)
	}
	for _, addr := range addresses {
		s.record(ctx, c, loc, audit.SecretDeleted, addr, 0)
	}
	for _, path := range paths {
		s.record(ctx, c, loc, audit.FolderDeleted, model.Address{Path: path}, 0)
	}
	return nil
}

// folderNotFound turns the store's missing-level error into the API failure
// that names the first level that is not there.
func folderNotFound(err error) error {
	var missing *store.MissingFolderError
	if !errors.As(err, &missing) {
		return nil
	}
	return ErrFolderNotFound.With(map[string]any{"path": missing.Path})
}

// recordMove reports a rename or a move, the one kind of change that names
// two places: where the folder or the secret was, and where it now is.
func (s *Service) recordMove(ctx context.Context, c auth.Caller, loc Location, action, from string, addr model.Address) {
	s.audit.Record(ctx, audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: loc.ProjectID, Environment: loc.Environment,
		FromPath: from, Path: addr.Path, Key: addr.Key, At: s.now(),
	})
}

// record reports one change to the audit sink: who, what, where, which
// folder and, for a secret, which key.
func (s *Service) record(ctx context.Context, c auth.Caller, loc Location, action string, addr model.Address, version int) {
	s.audit.Record(ctx, audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: loc.ProjectID, Environment: loc.Environment,
		Path: addr.Path, Key: addr.Key, Version: version, At: s.now(),
	})
}

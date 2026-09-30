// Package secrets is the service behind the folder and secret API: it
// applies the caller's scope, seals and opens values with the data key ring,
// and records every change with the audit sink, naming the actor, the
// project, the environment and the address.
package secrets

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/kms"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

var (
	// ErrNotFound is returned for an address that does not exist or that the
	// caller may not describe. The two are one answer on purpose: a caller
	// without describeSecret learns nothing about what exists.
	ErrNotFound = apierr.New("secret_not_found", "no such secret")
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
// query here can see another environment's rows. A folder call works in the
// project alone, because the folder tree is the project's: its Location has
// no environment, and the secrets it reaches are judged each in its own.
type Location struct {
	ProjectID     uuid.UUID
	EnvironmentID uuid.UUID
	// Environment is the environment's slug, for the audit event and for the
	// environment condition of every rule this call is judged by. Empty for
	// a folder call.
	Environment string
	// Overwrite is the project's answer to a write that adds a key which is
	// already there; see PutInput.Add.
	Overwrite model.SecretOverwrite
}

// Caller is who is asking and what they may do here: the authenticated
// principal, and the permission engine's answers about this project and
// environment, resolved by the handler before the call. This package applies
// them and never reads a rule itself, which is what keeps internal/authz the
// only place a role is inspected.
type Caller struct {
	auth.Caller
	Access
}

// Access is the engine's answers for one environment, or, for a folder call,
// for every environment of the project at once (the secret scopes are then
// built with store.RuleScopeAcrossEnvironments, so each secret a subtree
// check counts is judged in its own environment). Each field is the caller's
// rules for one subject and one action: the store compiles it into the
// predicate of every query that reads rows, and Scope.Allows answers it for a
// single address, where there is no query to attach a predicate to. The same
// rules give both answers.
type Access struct {
	// Describe selects the secrets the caller may know exist. A secret
	// outside it is answered for as one that is not there.
	Describe store.Scope
	// Read selects the secrets whose value they may have. A secret they may
	// describe but not read comes back with secretValueHidden and no value.
	Read store.Scope
	// Create, Edit and Delete are the writes, judged at the address each one
	// is about.
	Create store.Scope
	Edit   store.Scope
	Delete store.Scope
	// Folders are the same answers for the folder tree.
	Folders FolderAccess
}

// FolderAccess is the engine's answers about folders: the four actions of the
// secret-folders subject, each as a scope over the folder path, which is the
// only condition that subject takes.
type FolderAccess struct {
	Read   store.Scope
	Create store.Scope
	Edit   store.Scope
	Delete store.Scope
}

// Hides reports whether this caller may know the secret at addr exists but
// not have its value, which is what secretValueHidden says on every shape
// that carries a secret. It asks the same rules the queries are built from.
func (a Access) Hides(loc Location, addr model.Address) bool {
	return !a.Read.Allows(loc.resource(addr))
}

// resource is one secret of this environment as the rules see it. Every
// secrets question is built here rather than by hand, so that no question ever
// leaves out a key a forbid rule is written about.
func (l Location) resource(addr model.Address) authz.Resource {
	return authz.SecretResource(l.Environment, addr.Path, addr.Key)
}

// folder is one folder of the project as the rules see it.
func (l Location) folder(path string) authz.Resource {
	return authz.FolderResource(path)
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
// read, and its plaintext. Hidden says the caller may describe the secret but
// not read its value, in which case Value is empty and no ciphertext was ever
// opened.
type Value struct {
	Secret  store.SecretInfo
	Version model.SecretVersion
	Value   string
	Hidden  bool
}

// cursorKey pages a secret listing on the address, which is unique among the
// live secrets of one environment and is the order the listing is sorted in.
func cursorKey(s store.SecretInfo) string { return store.AddressCursorKey(s.Path, s.Key) }

// List returns one page of the secrets the caller may describe in a folder, or
// anywhere below it when recursive, whose key contains search as a
// case-insensitive substring (every one when search is empty), without
// values, with the cursor for the page after it and how many there are. A
// path that names no folder lists nothing: a folder deleted under the caller
// reads as an empty one, and so does one their rules do not reach.
func (s *Service) List(ctx context.Context, c Caller, loc Location, path string, recursive bool, search string, page httpx.Page) (httpx.Listing[store.SecretInfo], error) {
	folder, err := model.NormalizePath(path)
	if err != nil {
		return httpx.Listing[store.SecretInfo]{}, err
	}
	got, err := s.st.ListSecrets(ctx, loc.EnvironmentID, c.Describe, folder, recursive, search, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[store.SecretInfo]{}, fmt.Errorf("list secrets: %w", err)
	}
	return httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, cursorKey), nil
}

// Get returns one version of a secret with its value; version 0 is the current
// one. A caller who may describe the secret but not read its value gets the
// row with Hidden set and no value, which is Infisical's shape for the same
// case; one who may not describe it is told there is no such secret.
func (s *Service) Get(ctx context.Context, c Caller, loc Location, addr model.Address, version int) (Value, error) {
	if version < 0 {
		return Value{}, ErrInvalidVersion
	}
	sv, err := s.st.GetSecretValue(ctx, loc.EnvironmentID, c.Read, addr, version)
	switch {
	case err == nil:
		return s.open(sv)
	case !errors.Is(err, store.ErrNotFound):
		return Value{}, fmt.Errorf("get secret: %w", err)
	}
	// Out of the reading scope: either the caller may not have the value, or
	// there is nothing there. The describing scope tells the two apart.
	sv, err = s.st.GetSecretValue(ctx, loc.EnvironmentID, c.Describe, addr, version)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Value{}, ErrNotFound
	case err != nil:
		return Value{}, fmt.Errorf("get secret: %w", err)
	}
	// Nothing is opened and the ciphertext does not travel: what the caller may
	// have is that the key exists, its comment and its version.
	sv.Version.Ciphertext = nil
	return Value{Secret: sv.Secret, Version: sv.Version, Hidden: true}, nil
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
// Seeing that a version exists is describing the secret; reading what it held
// is Get, which asks for the value.
func (s *Service) Versions(ctx context.Context, c Caller, loc Location, addr model.Address) (store.SecretInfo, []store.SecretVersionInfo, error) {
	sec, err := s.st.GetSecret(ctx, loc.EnvironmentID, c.Describe, addr)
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
	// Add says the caller means to add the key rather than to change it.
	// When the key is already there, the Location's Overwrite decides: an
	// error, a warning to acknowledge like a key check's, or an ordinary
	// update. Without it a write is an upsert.
	Add bool
}

// Put creates or updates a secret. Writing the current value again is a
// no-op that returns the existing version, so retries and config-management
// loops do not grow the history. A nil comment leaves the comment alone. A
// key that fires warn-level checks is written only when acknowledged;
// otherwise nothing is written and the result carries the warnings with
// ErrAcknowledgementRequired, for the caller to show and ask again; so is an
// add of a key that is there when the project says to warn about it. A
// missing folder is ErrFolderNotFound unless the write asks to create it.
func (s *Service) Put(ctx context.Context, c Caller, loc Location, addr model.Address, in PutInput) (PutResult, error) {
	resource := loc.resource(addr)
	// Neither writing action is allowed here, so the caller learns nothing
	// from the refusal about whether the key exists; which of the two applies
	// is settled below, once that is known.
	if !c.Create.Allows(resource) && !c.Edit.Allows(resource) {
		return PutResult{}, authz.Denied(authz.SubjectSecrets, authz.ActionCreate)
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
		if err := s.mayCreateFolders(ctx, c, loc, addr.Path); err != nil {
			return PutResult{}, err
		}
	}
	if err := model.ValidateValue([]byte(in.Value)); err != nil {
		return PutResult{}, err
	}

	// The current value is read past the caller's scope so that writing what
	// is already there stays a no-op for everyone who may read it; the value
	// is compared here and never returned.
	current, err := s.st.GetSecretValue(ctx, loc.EnvironmentID, store.Unscoped(), addr, 0)
	// An add that finds the key is answered by the project's setting, but
	// only to a caller who may describe the key: anyone else is told nothing
	// about whether it exists and the write goes on as an upsert.
	if err == nil && in.Add && c.Describe.Allows(resource) {
		exists := ErrSecretExists.With(map[string]any{"path": addr.Path, "key": addr.Key})
		switch loc.Overwrite {
		case model.OverwriteError:
			return PutResult{}, exists
		case model.OverwriteSilently:
		default:
			warnings = append(warnings, exists)
		}
	}
	if len(warnings) > 0 && !in.Acknowledge {
		return PutResult{Warnings: warnings}, ErrAcknowledgementRequired
	}
	switch {
	case err == nil:
		if err := require(c.Edit, resource, authz.ActionEdit); err != nil {
			return PutResult{}, err
		}
		// Only for a caller who may have the value. Comparing for one who may
		// not would answer "is this what is stored?" about whatever they sent,
		// and a caller who holds edit without readValue could read the secret
		// out one guess at a time from whether a version appeared. They write
		// a new version every time instead, which tells them nothing.
		if c.Read.Allows(resource) {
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
		}
	case errors.Is(err, store.ErrNotFound):
		if err := require(c.Create, resource, authz.ActionCreate); err != nil {
			return PutResult{}, err
		}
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
	sec, _, created, folders, err := s.st.PutSecret(ctx, loc.ProjectID, loc.EnvironmentID, addr, in.CreateFolders, in.Comment, c.Principal, seal)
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
// until the address is used again. A caller who may not describe the key is
// told there is no such secret, whether or not there is one.
func (s *Service) Delete(ctx context.Context, c Caller, loc Location, addr model.Address) error {
	resource := loc.resource(addr)
	if !c.Describe.Allows(resource) {
		return ErrNotFound
	}
	if err := require(c.Delete, resource, authz.ActionDelete); err != nil {
		return err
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
func (s *Service) MoveSecrets(ctx context.Context, c Caller, loc Location, from, to string, keys []string) (int, error) {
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
	// A move is a delete where the key is and a create where it is going, which
	// is what the design checks it as. Every key is judged before any of them
	// moves, so a refusal leaves everything where it was.
	for _, key := range unique {
		at := loc.resource(model.Address{Path: source, Key: key})
		if !c.Describe.Allows(at) {
			return 0, ErrNotFound.With(map[string]any{"key": key})
		}
		if err := require(c.Delete, at, authz.ActionDelete); err != nil {
			return 0, err
		}
		if err := require(c.Create, loc.resource(model.Address{Path: destination, Key: key}), authz.ActionCreate); err != nil {
			return 0, err
		}
	}
	err = s.st.MoveSecrets(ctx, loc.ProjectID, loc.EnvironmentID, source, destination, unique)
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
// it and how many there are. A key the caller may describe but not read is simply absent: an export
// is values, and there is nothing to hide in place of one.
func (s *Service) Export(ctx context.Context, c Caller, loc Location, paths []string, recursive bool, page httpx.Page) (httpx.Listing[Value], error) {
	folders := make([]string, 0, len(paths))
	for _, p := range paths {
		folder, err := model.NormalizePath(p)
		if err != nil {
			return httpx.Listing[Value]{}, err
		}
		folders = append(folders, folder)
	}
	got, err := s.st.ExportSecrets(ctx, loc.EnvironmentID, c.Read, folders, recursive, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[Value]{}, fmt.Errorf("export secrets: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, func(v store.SecretValue) string { return cursorKey(v.Secret) })
	values := make([]Value, 0, len(l.Rows))
	for _, row := range l.Rows {
		v, err := s.open(row)
		if err != nil {
			return httpx.Listing[Value]{}, err
		}
		values = append(values, v)
	}
	return httpx.ListingOf(l, values), nil
}

// ListFolders returns one page of the project's folders inside a path that
// the caller may read and whose name contains search as a case-insensitive
// substring (every one when search is empty): its children, or the whole
// subtree below it when recursive. The rules are part of the query, so a
// folder outside them is never fetched, and each one's secrets are counted
// only where the caller may describe them.
func (s *Service) ListFolders(ctx context.Context, c Caller, loc Location, path string, recursive bool, search string, page httpx.Page) (httpx.Listing[store.FolderInfo], error) {
	folder, err := model.NormalizePath(path)
	if err != nil {
		return httpx.Listing[store.FolderInfo]{}, err
	}
	got, err := s.st.ListFolders(ctx, loc.ProjectID, c.Folders.Read, c.Describe, folder, recursive, search, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[store.FolderInfo]{}, fmt.Errorf("list folders: %w", err)
	}
	return httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, func(f store.FolderInfo) string { return f.Path }), nil
}

// Overview is one page of the grid GET /projects/{project}/secrets:overview
// answers: for one folder path, which keys and child folders exist in which
// environments of the project, without loading any value. The rows are one
// sequence, the child folders by name and then the keys by key, and a page
// may hold both.
type Overview struct {
	Path         string
	Environments []OverviewEnvironment
	Folders      []OverviewFolder
	Keys         []OverviewKey
	// FolderCount and KeyCount are the matching rows of each kind across
	// every page; Next is the cursor for the page after this one, Prev the
	// one for the page before it, and Offset how many rows, folders then
	// keys, come before this page's first.
	FolderCount int
	KeyCount    int
	Next        string
	Prev        string
	Offset      int
}

// OverviewFilter narrows the grid's rows. Search keeps the folders whose name
// and the keys that contain it, case-insensitively. Environments, when not
// nil, are the slugs the caller is looking at: a key is a row only when one
// of those it may describe holds it, while the folder rows and every row's
// cells stay as they are. A slug the project lacks is ignored, as if it had
// not been sent, so a list of nothing but unknown slugs narrows nothing.
type OverviewFilter struct {
	Search       string
	Environments []string
}

// OverviewEnvironment is one column of the grid.
type OverviewEnvironment struct {
	Slug, Name string
	// Access says the caller may describe something at the path in this
	// environment; false makes every cell of the column nil, whatever a rule
	// narrowed by a specific key might otherwise say about one address the
	// coarse check does not ask about.
	Access bool
}

// OverviewFolder is one child folder row of the grid: a folder of the
// project the caller may read, whether or not they may describe anything in
// it anywhere.
type OverviewFolder struct {
	model.OverviewFolder
	// Counts is by environment slug: the secrets directly inside the folder
	// the caller may describe there, nil where that environment's Access is
	// false.
	Counts map[string]*int
}

// OverviewKey is one key row of the grid.
type OverviewKey struct {
	Key string
	// Present is by environment slug: whether the key lives directly at the
	// path there, nil where that environment's Access is false.
	Present map[string]*bool
}

// The two parts of the overview's row sequence a cursor can point into.
const (
	overviewCursorFolder = "f"
	overviewCursorKey    = "k"
)

// overviewRow is one row of the sequence: a folder, or a key when folder is
// nil.
type overviewRow struct {
	folder *model.OverviewFolder
	key    string
}

func overviewRowKey(r overviewRow) string {
	if r.folder != nil {
		return overviewCursorFolder + "\x1f" + r.folder.Name
	}
	return overviewCursorKey + "\x1f" + r.key
}

// Overview answers one page of the grid for one path across every
// environment of the project. It never queries an environment the caller may
// not describe anything in at that path: scope.Allows answers that per
// environment before any store query runs, the same way Access.Hides answers
// it for one address, and the column comes back nil throughout rather than as
// a row-by-row difference the caller cannot tell from "not asked yet". scope
// must be built with store.RuleScopeAcrossEnvironments, because the queries
// behind it span every environment named rather than the one
// Service.Environment would have pinned. folders is the caller's
// secret-folders read scope, which decides which child folders are rows at
// all.
//
// The paging is the store's: a page of folders and, when that leaves room, a
// page of keys, each a LIMIT in SQL beside a count, and then the cells of
// those rows alone, so nothing builds the whole grid to cut a page out of it.
func (s *Service) Overview(ctx context.Context, projectID uuid.UUID, environments []model.Environment, folders, scope store.Scope, path string, q OverviewFilter, page httpx.Page) (Overview, error) {
	folder, err := model.NormalizePath(path)
	if err != nil {
		return Overview{}, err
	}

	looking := slices.ContainsFunc(environments, func(e model.Environment) bool { return slices.Contains(q.Environments, e.Slug) })
	envs := make([]OverviewEnvironment, 0, len(environments))
	accessible := make([]uuid.UUID, 0, len(environments))
	keyEnvironments := make([]uuid.UUID, 0, len(environments))
	for _, e := range environments {
		access := scope.Allows(authz.SecretsAtResource(e.Slug, folder))
		envs = append(envs, OverviewEnvironment{Slug: e.Slug, Name: e.Name, Access: access})
		if !access {
			continue
		}
		accessible = append(accessible, e.ID)
		if !looking || slices.Contains(q.Environments, e.Slug) {
			keyEnvironments = append(keyEnvironments, e.ID)
		}
	}

	// A cursor is a part and a name; one this server did not make starts
	// among the folders, since a cursor grants nothing of its own.
	part, after, found := strings.Cut(page.After, "\x1f")
	if !found {
		part, after = overviewCursorFolder, page.After
	}
	inKeys := part == overviewCursorKey
	var folderQuery, keyQuery store.PageQuery
	if inKeys {
		// The page is keys alone: the folders are only counted, and so is
		// how many keys come before the page, and which row the previous
		// page follows when it is a key.
		keyQuery = store.PageAt(after, page.Limit)
	} else {
		folderQuery = store.PageAt(after, page.Limit)
	}
	folderPage, err := s.st.OverviewFolderPage(ctx, projectID, folders, folder, q.Search, folderQuery)
	if err != nil {
		return Overview{}, fmt.Errorf("overview folders: %w", err)
	}
	if !inKeys {
		// Keys from their start fill whatever room the folders left.
		keyQuery = store.PageQuery{Limit: max(0, page.Rows()-len(folderPage.Rows))}
	}
	keyPage, err := s.st.OverviewKeyPage(ctx, projectID, keyEnvironments, scope, folder, q.Search, keyQuery)
	if err != nil {
		return Overview{}, fmt.Errorf("overview keys: %w", err)
	}
	folderCount, keyCount := folderPage.Total, keyPage.Total

	rows := make([]overviewRow, 0, len(folderPage.Rows)+len(keyPage.Rows))
	for i := range folderPage.Rows {
		rows = append(rows, overviewRow{folder: &folderPage.Rows[i]})
	}
	for _, k := range keyPage.Rows {
		rows = append(rows, overviewRow{key: k})
	}

	// The row the previous page follows is page.Limit+1 rows back from the
	// cursor: in the part the cursor is in when that part holds that many
	// before it, otherwise, from a cursor among the keys, a folder counted
	// back from the last one.
	offset, before := folderPage.Offset, (*overviewRow)(nil)
	if folderPage.Before != nil {
		before = &overviewRow{folder: folderPage.Before}
	}
	if inKeys {
		offset = folderCount + keyPage.Offset
		switch {
		case keyPage.Before != nil:
			before = &overviewRow{key: *keyPage.Before}
		case offset > page.Limit:
			f, err := s.st.OverviewFolderFromEnd(ctx, projectID, folders, folder, q.Search, page.Limit-keyPage.Offset)
			if err != nil {
				return Overview{}, fmt.Errorf("overview folders: %w", err)
			}
			if f != nil {
				before = &overviewRow{folder: f}
			}
		}
	}
	l := httpx.PageOf(rows, folderCount+keyCount, offset, before, page, overviewRowKey)

	var pageFolders []model.OverviewFolder
	var folderIDs []uuid.UUID
	var pageKeys []string
	for _, r := range l.Rows {
		if r.folder != nil {
			pageFolders = append(pageFolders, *r.folder)
			folderIDs = append(folderIDs, r.folder.ID)
			continue
		}
		pageKeys = append(pageKeys, r.key)
	}
	counts, err := s.st.OverviewFolderCounts(ctx, projectID, accessible, folderIDs, scope)
	if err != nil {
		return Overview{}, fmt.Errorf("overview folder counts: %w", err)
	}
	present, err := s.st.OverviewKeys(ctx, projectID, accessible, scope, folder, pageKeys)
	if err != nil {
		return Overview{}, fmt.Errorf("overview key presence: %w", err)
	}
	return Overview{
		Path: folder, Environments: envs,
		Folders: overviewFolders(envs, pageFolders, counts), Keys: overviewKeys(envs, pageKeys, present),
		FolderCount: folderCount, KeyCount: keyCount, Next: l.Next, Prev: l.Prev, Offset: l.Offset,
	}, nil
}

// overviewFolders gives each folder row of the page a cell for every
// environment: the count where the query named one, zero for an accessible
// environment it named none for, nil where that environment has no access
// at all.
func overviewFolders(envs []OverviewEnvironment, rows []model.OverviewFolder, counts []store.OverviewFolderCount) []OverviewFolder {
	byFolder := map[uuid.UUID]map[string]int{}
	for _, c := range counts {
		if byFolder[c.FolderID] == nil {
			byFolder[c.FolderID] = map[string]int{}
		}
		byFolder[c.FolderID][c.Environment] = c.Count
	}
	out := make([]OverviewFolder, 0, len(rows))
	for _, f := range rows {
		out = append(out, OverviewFolder{OverviewFolder: f, Counts: overviewCounts(envs, byFolder[f.ID])})
	}
	return out
}

// overviewCounts builds one folder row's cells from its counts by
// environment slug, as overviewFolders collected them.
func overviewCounts(envs []OverviewEnvironment, counts map[string]int) map[string]*int {
	cells := make(map[string]*int, len(envs))
	for _, e := range envs {
		if !e.Access {
			cells[e.Slug] = nil
			continue
		}
		n := counts[e.Slug]
		cells[e.Slug] = &n
	}
	return cells
}

// overviewKeys is overviewFolders for the page's keys: present where the
// query found one and the environment has access, false for an accessible
// environment it found none in, nil where access is false.
func overviewKeys(envs []OverviewEnvironment, keys []string, rows []store.OverviewKey) []OverviewKey {
	byKey := map[string]map[string]bool{}
	for _, r := range rows {
		if byKey[r.Key] == nil {
			byKey[r.Key] = map[string]bool{}
		}
		byKey[r.Key][r.Environment] = true
	}
	out := make([]OverviewKey, 0, len(keys))
	for _, key := range keys {
		cells := make(map[string]*bool, len(envs))
		for _, e := range envs {
			if !e.Access {
				cells[e.Slug] = nil
				continue
			}
			v := byKey[key][e.Slug]
			cells[e.Slug] = &v
		}
		out = append(out, OverviewKey{Key: key, Present: cells})
	}
	return out
}

// Folder returns one folder of the project by id, with what it holds. One
// the caller may not read is one that is not there.
func (s *Service) Folder(ctx context.Context, c Caller, loc Location, id uuid.UUID) (store.FolderInfo, error) {
	folder, err := s.st.GetFolderByID(ctx, loc.ProjectID, id, c.Folders.Read, c.Describe)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return store.FolderInfo{}, ErrFolderNotFound
	case err != nil:
		return store.FolderInfo{}, fmt.Errorf("get folder: %w", err)
	}
	return folder, nil
}

// mayCreateFolders refuses a write that would create a level of path the
// caller may not create. The levels are the ones that are missing, so holding
// create on the folder being written into is not required to write into it.
func (s *Service) mayCreateFolders(ctx context.Context, c Caller, loc Location, path string) error {
	missing, err := s.st.MissingFolderLevels(ctx, loc.ProjectID, path)
	if err != nil {
		return fmt.Errorf("missing folder levels: %w", err)
	}
	for _, level := range missing {
		if err := require(c.Folders.Create, loc.folder(level), authz.ActionCreate, authz.SubjectSecretFolders); err != nil {
			return err
		}
	}
	return nil
}

// CreateFolder creates one folder inside path, with every missing level above
// it, and returns it with the folders that had to be created on the way. The
// caller needs create on each of them: a folder is a place access is granted
// on, so making one is not covered by permission to write inside its parent.
func (s *Service) CreateFolder(ctx context.Context, c Caller, loc Location, path, name, description string) (store.FolderInfo, []model.Folder, error) {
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
	if err := s.mayCreateFolders(ctx, c, loc, target); err != nil {
		return store.FolderInfo{}, nil, err
	}
	created, err := s.st.CreateFolder(ctx, loc.ProjectID, target, description)
	switch {
	case errors.Is(err, store.ErrConflict):
		return store.FolderInfo{}, nil, ErrFolderExists
	case err != nil:
		return store.FolderInfo{}, nil, fmt.Errorf("create folder: %w", err)
	}
	for _, folder := range created {
		s.record(ctx, c, loc, audit.FolderCreated, model.Address{Path: folder.Path}, 0)
	}
	// Read back past the caller's scope: they have just made this folder, and
	// whether they may also read it is a different question from whether the
	// answer to their own request is the row they created.
	folder, err := s.st.GetFolderByID(ctx, loc.ProjectID, created[len(created)-1].ID, store.Unscoped(), c.Describe)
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
// A folder stays in its project, may not move into its own subtree
// (ErrFolderIntoSelf) or onto a path that is taken (ErrFolderExists), and a
// destination that does not exist is ErrFolderNotFound naming the first
// missing level. The root is neither renamed nor moved (ErrFolderIsRoot).
//
// A move changes which rules apply to everything underneath, so it is checked
// as what it is: edit on the folder, plus delete on every secret, in every
// environment, and every folder of the subtree where they are, and create on
// all of them where they are going.
func (s *Service) UpdateFolder(ctx context.Context, c Caller, loc Location, id uuid.UUID, in store.FolderUpdate) (store.FolderInfo, error) {
	current, err := s.Folder(ctx, c, loc, id)
	if err != nil {
		return store.FolderInfo{}, err
	}
	if err := require(c.Folders.Edit, loc.folder(current.Path), authz.ActionEdit, authz.SubjectSecretFolders); err != nil {
		return store.FolderInfo{}, err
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
	if in.Moves() {
		name, parent := current.Name, model.ParentPath(current.Path)
		if in.Name != nil {
			name = *in.Name
		}
		if in.ParentPath != nil {
			parent = *in.ParentPath
		}
		if target := model.JoinPath(parent, name); target != current.Path {
			if err := s.mayMoveSubtree(ctx, c, loc, current.Path, target); err != nil {
				return store.FolderInfo{}, err
			}
		}
	}
	folder, from, moved, err := s.st.UpdateFolder(ctx, loc.ProjectID, id, in, c.Describe)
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

// mayMoveSubtree asks the questions a move of a whole subtree raises: may the
// caller take every secret and folder from where it is, and put every one of
// them where it is going. Both are counted in SQL, because the rows are what
// the rules are about, and both are asked before anything moves.
func (s *Service) mayMoveSubtree(ctx context.Context, c Caller, loc Location, from, to string) error {
	rewrite := &store.PathRewrite{From: from, To: to}
	for _, q := range []struct {
		scope   store.Scope
		folders store.Scope
		rewrite *store.PathRewrite
		action  authz.Action
	}{
		{c.Delete, c.Folders.Delete, nil, authz.ActionDelete},
		{c.Create, c.Folders.Create, rewrite, authz.ActionCreate},
	} {
		n, err := s.st.CountSecretsOutsideScope(ctx, loc.ProjectID, from, q.scope, q.rewrite)
		if err != nil {
			return fmt.Errorf("count secrets outside scope: %w", err)
		}
		if n > 0 {
			return authz.Denied(authz.SubjectSecrets, q.action)
		}
		n, err = s.st.CountFoldersOutsideScope(ctx, loc.ProjectID, from, q.folders, q.rewrite)
		if err != nil {
			return fmt.Errorf("count folders outside scope: %w", err)
		}
		if n > 0 {
			return authz.Denied(authz.SubjectSecretFolders, q.action)
		}
	}
	return nil
}

// DeleteFolder soft-deletes a folder. It refuses one that still holds
// anything, in any environment, unless recursive is set, which deletes the
// subtree and every secret in it, in every environment, in one transaction and
// records one event for each.
//
// A recursive delete deletes secrets, so it is refused unless the caller may
// delete every secret and every folder of the subtree: the design gives that
// rule for a move, and a delete takes the same rows away for good.
func (s *Service) DeleteFolder(ctx context.Context, c Caller, loc Location, id uuid.UUID, recursive bool) error {
	current, err := s.Folder(ctx, c, loc, id)
	if err != nil {
		return err
	}
	if err := require(c.Folders.Delete, loc.folder(current.Path), authz.ActionDelete, authz.SubjectSecretFolders); err != nil {
		return err
	}
	if recursive {
		n, err := s.st.CountSecretsOutsideScope(ctx, loc.ProjectID, current.Path, c.Delete, nil)
		if err != nil {
			return fmt.Errorf("count secrets outside scope: %w", err)
		}
		if n > 0 {
			return authz.Denied(authz.SubjectSecrets, authz.ActionDelete)
		}
		n, err = s.st.CountFoldersOutsideScope(ctx, loc.ProjectID, current.Path, c.Folders.Delete, nil)
		if err != nil {
			return fmt.Errorf("count folders outside scope: %w", err)
		}
		if n > 0 {
			return authz.Denied(authz.SubjectSecretFolders, authz.ActionDelete)
		}
	}
	paths, deleted, err := s.st.SoftDeleteFolder(ctx, loc.ProjectID, id, recursive, s.now())
	switch {
	// The root is not a folder anyone can delete: it exists for as long as
	// the project does, so there is nothing there to delete.
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrRootFolder):
		return ErrFolderNotFound
	case errors.Is(err, store.ErrNotEmpty):
		return ErrFolderNotEmpty
	case err != nil:
		return fmt.Errorf("delete folder: %w", err)
	}
	for _, d := range deleted {
		in := Location{ProjectID: loc.ProjectID, Environment: d.Environment}
		s.record(ctx, c, in, audit.SecretDeleted, d.Address, 0)
	}
	for _, path := range paths {
		s.record(ctx, c, loc, audit.FolderDeleted, model.Address{Path: path}, 0)
	}
	return nil
}

// require turns one of the engine's answers into a refusal. The subject is
// secrets unless one is given, since most of the questions here are about a
// secret; the refusal names it and the action, which is what a client words.
func require(scope store.Scope, resource authz.Resource, action authz.Action, subject ...authz.Subject) error {
	on := authz.SubjectSecrets
	if len(subject) > 0 {
		on = subject[0]
	}
	if scope.Allows(resource) {
		return nil
	}
	return authz.Denied(on, action)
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
func (s *Service) recordMove(ctx context.Context, c Caller, loc Location, action, from string, addr model.Address) {
	s.audit.Record(ctx, audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: loc.ProjectID, Environment: loc.Environment,
		FromPath: from, Path: addr.Path, Key: addr.Key, At: s.now(),
	})
}

// record reports one change to the audit sink: who, what, where, which
// folder and, for a secret, which key.
func (s *Service) record(ctx context.Context, c Caller, loc Location, action string, addr model.Address, version int) {
	s.audit.Record(ctx, audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: loc.ProjectID, Environment: loc.Environment,
		Path: addr.Path, Key: addr.Key, Version: version, At: s.now(),
	})
}

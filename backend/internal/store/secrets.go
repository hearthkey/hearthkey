package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// actorName is the writer's current name where the writer still exists: the
// display name when set, else the first and last name, else an identity's
// name. Never the email, which identities can read here and is the login
// identifier.
const actorName = "COALESCE(NULLIF(u.display_name, ''), NULLIF(btrim(u.first_name || ' ' || u.last_name), ''), i.name, '')"

const secretColumns = "s.id, s.folder_id, f.path, s.key, s.comment, s.current_version, s.deleted_at, s.created_at, s.updated_at" //nolint:gosec // column list, not a credential

// updatedByColumns name who wrote the current version. They come from an
// outer join: a row whose version is still being written has none.
const updatedByColumns = "v.created_by_type AS updated_by_type, v.created_by_id AS updated_by_id, " + actorName + " AS updated_by_name"

// secretFrom joins a secret to its folder, to the version that is current and
// to whoever wrote it. Every secret query goes through it, so the folder's
// path is always in hand, and every one pins s.environment_id, so no query
// can see another environment's rows.
const secretFrom = " FROM " + secretTables

// secretTables is secretFrom without the keyword, for a listing.
const secretTables = "secrets s JOIN folders f ON f.id = s.folder_id" +
	" LEFT JOIN secret_versions v ON v.secret_id = s.id AND v.version = s.current_version" +
	" LEFT JOIN users u ON v.created_by_type = 'user' AND u.id = v.created_by_id" +
	" LEFT JOIN identities i ON v.created_by_type = 'identity' AND i.id = v.created_by_id"

// SecretInfo is a secret with the path of its folder and who wrote its
// current version, which is what every read returns.
type SecretInfo struct {
	model.Secret
	Path string
	// UpdatedBy is the principal that wrote the current version, and
	// UpdatedByName its name at the time of reading, empty once it is gone.
	UpdatedBy     model.Principal
	UpdatedByName string
}

// Address is where the secret lives: the folder's path and the key.
func (s SecretInfo) Address() model.Address { return model.Address{Path: s.Path, Key: s.Key} }

// SecretValue is a secret with one of its versions, as read and export return it.
type SecretValue struct {
	Secret  SecretInfo
	Version model.SecretVersion
}

// SecretVersionInfo is a version with its actor's name resolved for history
// listings. Name is empty when the actor has since been deleted.
type SecretVersionInfo struct {
	model.SecretVersion
	CreatedByName string
}

// secretRow is the flat shape pgx scans a secret and its folder into.
type secretRow struct {
	ID             uuid.UUID
	FolderID       uuid.UUID
	Path           string
	Key            string
	Comment        string
	CurrentVersion int
	DeletedAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	UpdatedByType  *model.PrincipalType
	UpdatedByID    *uuid.UUID
	UpdatedByName  *string
}

func (r secretRow) info() SecretInfo {
	info := SecretInfo{
		Secret: model.Secret{ID: r.ID, FolderID: r.FolderID, Key: r.Key, Comment: r.Comment,
			CurrentVersion: r.CurrentVersion, DeletedAt: r.DeletedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt},
		Path: r.Path,
	}
	if r.UpdatedByType != nil && r.UpdatedByID != nil {
		info.UpdatedBy = model.Principal{Type: *r.UpdatedByType, ID: *r.UpdatedByID}
	}
	if r.UpdatedByName != nil {
		info.UpdatedByName = *r.UpdatedByName
	}
	return info
}

// secretValueRow is the flat join pgx scans for GetSecretValue and Export.
type secretValueRow struct {
	secretRow
	VersionID     uuid.UUID
	Version       int
	Ciphertext    []byte
	KMSKeyVersion int
	CreatedByType model.PrincipalType
	CreatedByID   uuid.UUID
	VersionAt     time.Time
}

func (r secretValueRow) value() SecretValue {
	return SecretValue{
		Secret: r.info(),
		Version: model.SecretVersion{ID: r.VersionID, SecretID: r.ID, Version: r.Version, Ciphertext: r.Ciphertext,
			KMSKeyVersion: r.KMSKeyVersion, CreatedBy: model.Principal{Type: r.CreatedByType, ID: r.CreatedByID}, CreatedAt: r.VersionAt},
	}
}

// secretValueSelect reads one named version rather than the current one, so
// it joins secret_versions a second time under the name w.
const secretValueSelect = "SELECT " + secretValueColumns + secretFrom + secretValueJoin

// secretValueColumns and secretValueJoin are the two halves of it a listing
// takes apart.
const (
	secretValueColumns = secretColumns + ", " + updatedByColumns +
		", w.id AS version_id, w.version, w.ciphertext, w.kms_key_version, w.created_by_type, w.created_by_id, w.created_at AS version_at"
	secretValueJoin = " JOIN secret_versions w ON w.secret_id = s.id" //nolint:gosec // a join, not a credential
)

// ListSecrets returns the live secrets of one environment within scope that
// live at path, or anywhere below it when recursive, and whose key contains
// search as a case-insensitive substring (every one, when search is empty),
// in (path, key) order, resuming after the cursor address and at most limit
// rows, and how many secrets that selects across every page.
func (s *Store) ListSecrets(ctx context.Context, environmentID uuid.UUID, scope Scope, path string, recursive bool, search, after string, limit int) ([]SecretInfo, int, error) {
	l := newListing(secretTables, environmentID)
	var within string
	if recursive {
		within = pathUnder("f.path", path, &l.args)
	} else {
		within = pathIs("f.path", path, &l.args)
	}
	l.where("s.deleted_at IS NULL", "f.deleted_at IS NULL", "s.environment_id = $1", within,
		scope.predicate(&l.args), containsCI("s.key", search, &l.args))
	raw, total, err := listPage(ctx, s, l, columns(secretColumns+", "+updatedByColumns), "f.path, s.key",
		func(args *[]any) string { return addressAfter(after, args) }, limit, pgx.RowToStructByName[secretRow])
	if err != nil {
		return nil, 0, err
	}
	list := make([]SecretInfo, len(raw))
	for i, r := range raw {
		list[i] = r.info()
	}
	return list, total, nil
}

// GetSecret returns a live secret of one environment within scope. Missing,
// in a folder that does not exist, and out of scope are all ErrNotFound, so
// an identity cannot probe for addresses it may not read.
func (s *Store) GetSecret(ctx context.Context, environmentID uuid.UUID, scope Scope, addr model.Address) (SecretInfo, error) {
	args := []any{environmentID, addr.Key}
	q := "SELECT " + secretColumns + ", " + updatedByColumns + secretFrom +
		" WHERE s.key = $2 AND s.deleted_at IS NULL AND f.deleted_at IS NULL AND s.environment_id = $1 AND " +
		pathIs("f.path", addr.Path, &args) + " AND " + scope.predicate(&args)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return SecretInfo{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[secretRow])
	return row.info(), wrapErr(err)
}

// GetSecretValue returns a live secret of one environment and one version of
// it: the current one when version is 0. A secret that exists but has no such
// version is ErrNotFound.
func (s *Store) GetSecretValue(ctx context.Context, environmentID uuid.UUID, scope Scope, addr model.Address, version int) (SecretValue, error) {
	args := []any{environmentID, addr.Key, version}
	q := secretValueSelect +
		" WHERE s.key = $2 AND s.deleted_at IS NULL AND f.deleted_at IS NULL AND s.environment_id = $1" +
		" AND w.version = CASE WHEN $3 = 0 THEN s.current_version ELSE $3 END AND " +
		pathIs("f.path", addr.Path, &args) + " AND " + scope.predicate(&args)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return SecretValue{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[secretValueRow])
	return row.value(), wrapErr(err)
}

// ExportSecrets returns the current value of every live secret of one
// environment in scope that lives at any of paths, or below one of them when
// recursive; an empty list is everything in the environment. Rows come in
// (path, key) order, resuming after the cursor address and at most limit
// rows, with how many secrets that selects across every page.
func (s *Store) ExportSecrets(ctx context.Context, environmentID uuid.UUID, scope Scope, paths []string, recursive bool, after string, limit int) ([]SecretValue, int, error) {
	l := newListing(secretTables+secretValueJoin, environmentID)
	within := "TRUE"
	if len(paths) > 0 {
		parts := make([]string, 0, len(paths))
		for _, p := range paths {
			if recursive {
				parts = append(parts, pathUnder("f.path", p, &l.args))
			} else {
				parts = append(parts, pathIs("f.path", p, &l.args))
			}
		}
		within = "(" + join(parts, " OR ") + ")"
	}
	l.where("s.deleted_at IS NULL", "f.deleted_at IS NULL", "s.environment_id = $1", "w.version = s.current_version",
		within, scope.predicate(&l.args))
	raw, total, err := listPage(ctx, s, l, columns(secretValueColumns), "f.path, s.key",
		func(args *[]any) string { return addressAfter(after, args) }, limit, pgx.RowToStructByName[secretValueRow])
	if err != nil {
		return nil, 0, err
	}
	values := make([]SecretValue, len(raw))
	for i, r := range raw {
		values[i] = r.value()
	}
	return values, total, nil
}

// SealFunc seals a value for the row that is about to hold it. The store
// calls it inside the transaction, once the secret's id and the number of the
// version being written are known, because those two are what the value is
// bound to (internal/kms). It returns the blob and the data key version to
// store beside it.
type SealFunc func(secretID uuid.UUID, version int) (ciphertext []byte, kmsKeyVersion int, err error)

// PutSecret appends a version to an address of one environment, creating the
// secret row when no live one exists. A nil comment keeps the existing
// comment. The secret row is locked for the transaction so concurrent puts
// get consecutive versions.
//
// The value is sealed by seal, called with the id and version it is about to
// be stored under: a new secret's row is therefore inserted before its first
// version is sealed, in this same transaction, and nothing is written if
// sealing fails.
//
// The folders of the address must exist, unless create is set, in which case
// the missing levels are created in the same transaction and returned;
// without it a missing level is a *MissingFolderError naming the first one
// and nothing is written.
func (s *Store) PutSecret(ctx context.Context, projectID, environmentID uuid.UUID, addr model.Address, create bool, comment *string, by model.Principal, seal SealFunc) (model.Secret, model.SecretVersion, bool, []model.Folder, error) {
	var zeroVersion model.SecretVersion
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Secret{}, zeroVersion, false, nil, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The folder is read from the project and the row is written into the
	// environment, so the two must be one project's: nothing else ties them.
	var inProject bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM environments WHERE id = $1 AND project_id = $2)",
		environmentID, projectID).Scan(&inProject); err != nil {
		return model.Secret{}, zeroVersion, false, nil, wrapErr(err)
	}
	if !inProject {
		return model.Secret{}, zeroVersion, false, nil, ErrNotFound
	}

	var createdFolders []model.Folder
	folder, err := resolveFolder(ctx, tx, projectID, addr.Path)
	var missing *MissingFolderError
	switch {
	case err == nil:
	case !errors.As(err, &missing) || !create:
		return model.Secret{}, zeroVersion, false, nil, err
	default:
		if createdFolders, err = createFolders(ctx, tx, projectID, addr.Path); err != nil {
			return model.Secret{}, zeroVersion, false, nil, err
		}
		if folder, err = resolveFolder(ctx, tx, projectID, addr.Path); err != nil {
			return model.Secret{}, zeroVersion, false, nil, err
		}
	}

	// The partial unique index serialises creation of one key, so the loser
	// of a create race sees ErrConflict; the caller may simply retry.
	created := false
	rows, err := tx.Query(ctx, "SELECT "+plainSecretColumns+" FROM secrets s WHERE s.environment_id = $1 AND s.folder_id = $2 AND s.key = $3 AND s.deleted_at IS NULL FOR UPDATE",
		environmentID, folder.ID, addr.Key)
	if err != nil {
		return model.Secret{}, zeroVersion, false, nil, wrapErr(err)
	}
	sec, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Secret])
	if err != nil && !isNoRows(err) {
		return model.Secret{}, zeroVersion, false, nil, wrapErr(err)
	}
	if isNoRows(err) {
		created = true
		rows, err := tx.Query(ctx, "INSERT INTO secrets AS s (environment_id, folder_id, key, comment) VALUES ($1, $2, $3, $4) RETURNING "+plainSecretColumns,
			environmentID, folder.ID, addr.Key, deref(comment))
		if err != nil {
			return model.Secret{}, zeroVersion, false, nil, wrapErr(err)
		}
		if sec, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Secret]); err != nil {
			return model.Secret{}, zeroVersion, false, nil, wrapErr(err)
		}
	}

	next := sec.CurrentVersion + 1
	ciphertext, kmsKeyVersion, err := seal(sec.ID, next)
	if err != nil {
		return model.Secret{}, zeroVersion, false, nil, err
	}
	vrows, err := tx.Query(ctx,
		"INSERT INTO secret_versions (secret_id, version, ciphertext, kms_key_version, created_by_type, created_by_id) VALUES ($1, $2, $3, $4, $5, $6) "+
			"RETURNING id, secret_id, version, ciphertext, kms_key_version, created_by_type, created_by_id, created_at",
		sec.ID, next, ciphertext, kmsKeyVersion, by.Type, by.ID)
	if err != nil {
		return model.Secret{}, zeroVersion, false, nil, wrapErr(err)
	}
	ver, err := pgx.CollectExactlyOneRow(vrows, pgx.RowToStructByName[secretVersionRow])
	if err != nil {
		return model.Secret{}, zeroVersion, false, nil, wrapErr(err)
	}

	rows, err = tx.Query(ctx,
		"UPDATE secrets AS s SET current_version = $2, comment = COALESCE($3, s.comment) WHERE s.id = $1 RETURNING "+plainSecretColumns,
		sec.ID, next, comment)
	if err != nil {
		return model.Secret{}, zeroVersion, false, nil, wrapErr(err)
	}
	if sec, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Secret]); err != nil {
		return model.Secret{}, zeroVersion, false, nil, wrapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Secret{}, zeroVersion, false, nil, wrapErr(err)
	}
	return sec, ver.model(), created, createdFolders, nil
}

// plainSecretColumns are the secret's own columns, for the writes that do not
// need the folder join.
const plainSecretColumns = "s.id, s.folder_id, s.key, s.comment, s.current_version, s.deleted_at, s.created_at, s.updated_at" //nolint:gosec // column list, not a credential

// UpdateSecretComment changes only the comment of a live secret.
func (s *Store) UpdateSecretComment(ctx context.Context, environmentID uuid.UUID, addr model.Address, comment string) (model.Secret, error) {
	args := []any{environmentID, addr.Key, comment}
	q := "UPDATE secrets AS s SET comment = $3 FROM folders f WHERE f.id = s.folder_id AND s.key = $2 AND s.deleted_at IS NULL" +
		" AND f.deleted_at IS NULL AND s.environment_id = $1 AND " + pathIs("f.path", addr.Path, &args) + " RETURNING " + plainSecretColumns
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return model.Secret{}, wrapErr(err)
	}
	sec, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Secret])
	return sec, wrapErr(err)
}

// MissingSecretError is returned for a key a move names that is not a live
// secret of the folder it reads from: the first one missing, in the order the
// caller asked for them.
type MissingSecretError struct{ Key string }

func (e *MissingSecretError) Error() string { return "store: no secret called " + e.Key }

// SecretExistsError is returned when the destination of a move already holds
// one of the keys. Path is the destination and Key the first collision.
type SecretExistsError struct{ Path, Key string }

func (e *SecretExistsError) Error() string { return "store: " + e.Key + " is already in " + e.Path }

// MoveSecrets moves one environment's copies of keys from one folder of the
// project to another in one transaction: every key moves, or none does, and
// the other environments' copies stay where they are. Both folders must already
// exist, because a move creates none; a path whose folders do not all exist
// is a *MissingFolderError naming the first missing level. A key that is not
// live in the source is a *MissingSecretError and one that is already at the
// destination a *SecretExistsError, both naming the first that is wrong, and
// both leave everything where it was.
//
// Only folder_id changes: the secret keeps its id, its history and its
// sealed values, which are bound to that id and to the version numbers rather
// than to the address.
func (s *Store) MoveSecrets(ctx context.Context, projectID, environmentID uuid.UUID, from, to string, keys []string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	source, err := resolveFolder(ctx, tx, projectID, from)
	if err != nil {
		return err
	}
	destination, err := resolveFolder(ctx, tx, projectID, to)
	if err != nil {
		return err
	}

	// The source rows are locked before the destination is read, so two moves
	// of the same key cannot both pass the collision check.
	present, err := liveKeys(ctx, tx, environmentID, source.ID, keys, true)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if !present[key] {
			return &MissingSecretError{Key: key}
		}
	}
	taken, err := liveKeys(ctx, tx, environmentID, destination.ID, keys, false)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if taken[key] {
			return &SecretExistsError{Path: to, Key: key}
		}
	}
	if _, err := tx.Exec(ctx,
		"UPDATE secrets SET folder_id = $3 WHERE environment_id = $1 AND folder_id = $2 AND key = ANY($4) AND deleted_at IS NULL",
		environmentID, source.ID, destination.ID, keys); err != nil {
		return wrapErr(err)
	}
	return wrapErr(tx.Commit(ctx))
}

// liveKeys reports which of keys are live secrets of a folder in one
// environment, locking those rows when the caller is about to move them.
func liveKeys(ctx context.Context, q querier, environmentID, folderID uuid.UUID, keys []string, lock bool) (map[string]bool, error) {
	sql := "SELECT s.key FROM secrets s WHERE s.environment_id = $1 AND s.folder_id = $2 AND s.key = ANY($3) AND s.deleted_at IS NULL"
	if lock {
		sql += " FOR UPDATE"
	}
	rows, err := q.Query(ctx, sql, environmentID, folderID, keys)
	if err != nil {
		return nil, wrapErr(err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, wrapErr(err)
	}
	live := make(map[string]bool, len(found))
	for _, key := range found {
		live[key] = true
	}
	return live, nil
}

// DeleteSecret soft-deletes a live secret. Its versions stay readable through
// history; the key can be created again as a new secret in the same folder.
func (s *Store) DeleteSecret(ctx context.Context, environmentID uuid.UUID, addr model.Address, at time.Time) error {
	args := []any{environmentID, addr.Key, at}
	q := "UPDATE secrets AS s SET deleted_at = $3 FROM folders f WHERE f.id = s.folder_id AND s.key = $2 AND s.deleted_at IS NULL" +
		" AND f.deleted_at IS NULL AND s.environment_id = $1 AND " + pathIs("f.path", addr.Path, &args)
	tag, err := s.pool.Exec(ctx, q, args...)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// secretVersionRow is the flat shape of a secret_versions row plus the
// optional actor name from history queries.
type secretVersionRow struct {
	ID            uuid.UUID
	SecretID      uuid.UUID
	Version       int
	Ciphertext    []byte
	KMSKeyVersion int
	CreatedByType model.PrincipalType
	CreatedByID   uuid.UUID
	CreatedAt     time.Time
}

func (r secretVersionRow) model() model.SecretVersion {
	return model.SecretVersion{ID: r.ID, SecretID: r.SecretID, Version: r.Version, Ciphertext: r.Ciphertext,
		KMSKeyVersion: r.KMSKeyVersion, CreatedBy: model.Principal{Type: r.CreatedByType, ID: r.CreatedByID}, CreatedAt: r.CreatedAt}
}

type secretHistoryRow struct {
	secretVersionRow
	CreatedByName string
}

// ListSecretVersions returns every version of a secret, newest first, with
// the actor's current name where the actor still exists. Ciphertext is left
// out; history is who and when, never values. A user is named by the rule in
// model.User.Name: display name when set, else first and last name; never
// the email, which identities can read here and is the login identifier.
func (s *Store) ListSecretVersions(ctx context.Context, secretID uuid.UUID) ([]SecretVersionInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT v.id, v.secret_id, v.version, ''::bytea AS ciphertext, v.kms_key_version, v.created_by_type, v.created_by_id, v.created_at,
		       `+actorName+` AS created_by_name
		FROM secret_versions v
		LEFT JOIN users u ON v.created_by_type = 'user' AND u.id = v.created_by_id
		LEFT JOIN identities i ON v.created_by_type = 'identity' AND i.id = v.created_by_id
		WHERE v.secret_id = $1 ORDER BY v.version DESC`, secretID)
	if err != nil {
		return nil, wrapErr(err)
	}
	raw, err := pgx.CollectRows(rows, pgx.RowToStructByName[secretHistoryRow])
	if err != nil {
		return nil, wrapErr(err)
	}
	out := make([]SecretVersionInfo, len(raw))
	for i, r := range raw {
		out[i] = SecretVersionInfo{SecretVersion: r.model(), CreatedByName: r.CreatedByName}
		out[i].Ciphertext = nil
	}
	return out, nil
}

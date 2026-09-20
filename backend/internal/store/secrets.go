package store

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// Scope is what a caller may read. Users read everything; an identity reads
// the keys matching its allow patterns. It becomes a WHERE predicate on every
// read so no more rows than the caller may see are ever fetched.
type Scope struct {
	All      bool
	Patterns model.AllowPatterns
}

// UserScope reads every key.
var UserScope = Scope{All: true}

// IdentityScope reads keys matching patterns.
func IdentityScope(patterns model.AllowPatterns) Scope { return Scope{Patterns: patterns} }

// predicate is the scope as a condition on the secrets alias s.
func (sc Scope) predicate(args *[]any) string {
	if sc.All {
		return "TRUE"
	}
	return keyMatchesAny("s.key", sc.Patterns, args)
}

const secretColumns = "s.id, s.environment_id, s.key, s.comment, s.current_version, s.deleted_at, s.created_at, s.updated_at" //nolint:gosec // column list, not a credential

// SecretValue is a secret with one of its versions, as read and export return it.
type SecretValue struct {
	Secret  model.Secret
	Version model.SecretVersion
}

// SecretVersionInfo is a version with its actor's name resolved for history
// listings. Name is empty when the actor has since been deleted.
type SecretVersionInfo struct {
	model.SecretVersion
	CreatedByName string
}

// environmentPredicate is the condition that pins a query to one environment.
// Every secret query carries it: nothing in one project, or one environment,
// is reachable from another.
func environmentPredicate(environmentID uuid.UUID, args *[]any) string {
	*args = append(*args, environmentID)
	return "s.environment_id = $" + itoa(len(*args))
}

// ListSecrets returns live secrets of one environment within scope whose key
// starts with prefix, in key order, resuming after the cursor key and at most
// limit rows.
func (s *Store) ListSecrets(ctx context.Context, environmentID uuid.UUID, scope Scope, prefix, after string, limit int) ([]model.Secret, error) {
	var args []any
	q := "SELECT " + secretColumns + " FROM secrets s WHERE s.deleted_at IS NULL AND " +
		environmentPredicate(environmentID, &args) + " AND " + scope.predicate(&args) + " AND " + keyHasPrefix("s.key", prefix, &args) +
		" AND " + keyAfter("s.key", after, &args) + " ORDER BY s.key LIMIT " + itoa(limit)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	secrets, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.Secret])
	return secrets, wrapErr(err)
}

// GetSecret returns a live secret of one environment within scope. Missing
// and out of scope are both ErrNotFound so an identity cannot probe for keys
// it may not read.
func (s *Store) GetSecret(ctx context.Context, environmentID uuid.UUID, scope Scope, key string) (model.Secret, error) {
	args := []any{key}
	q := "SELECT " + secretColumns + " FROM secrets s WHERE s.key = $1 AND s.deleted_at IS NULL AND " +
		environmentPredicate(environmentID, &args) + " AND " + scope.predicate(&args)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return model.Secret{}, wrapErr(err)
	}
	sec, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Secret])
	return sec, wrapErr(err)
}

// secretValueRow is the flat join pgx scans for GetSecretValue and Export.
type secretValueRow struct {
	ID             uuid.UUID
	EnvironmentID  uuid.UUID
	Key            string
	Comment        string
	CurrentVersion int
	DeletedAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	VersionID      uuid.UUID
	Version        int
	Ciphertext     []byte
	KMSKeyVersion  int
	CreatedByType  model.PrincipalType
	CreatedByID    uuid.UUID
	VersionAt      time.Time
}

func (r secretValueRow) value() SecretValue {
	return SecretValue{
		Secret: model.Secret{ID: r.ID, EnvironmentID: r.EnvironmentID, Key: r.Key, Comment: r.Comment, CurrentVersion: r.CurrentVersion,
			DeletedAt: r.DeletedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt},
		Version: model.SecretVersion{ID: r.VersionID, SecretID: r.ID, Version: r.Version, Ciphertext: r.Ciphertext,
			KMSKeyVersion: r.KMSKeyVersion, CreatedBy: model.Principal{Type: r.CreatedByType, ID: r.CreatedByID}, CreatedAt: r.VersionAt},
	}
}

const secretValueSelect = "SELECT " + secretColumns + ", v.id AS version_id, v.version, v.ciphertext, v.kms_key_version, " +
	"v.created_by_type, v.created_by_id, v.created_at AS version_at FROM secrets s JOIN secret_versions v ON v.secret_id = s.id"

// GetSecretValue returns a live secret of one environment and one version of
// it: the current one when version is 0. A secret that exists but has no such
// version is ErrNotFound.
func (s *Store) GetSecretValue(ctx context.Context, environmentID uuid.UUID, scope Scope, key string, version int) (SecretValue, error) {
	args := []any{key, version}
	q := secretValueSelect + " WHERE s.key = $1 AND s.deleted_at IS NULL AND v.version = CASE WHEN $2 = 0 THEN s.current_version ELSE $2 END AND " +
		environmentPredicate(environmentID, &args) + " AND " + scope.predicate(&args)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return SecretValue{}, wrapErr(err)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[secretValueRow])
	return row.value(), wrapErr(err)
}

// ExportSecrets returns the current value of every live secret of one
// environment in scope whose key starts with any of prefixes (all keys when
// prefixes is empty or holds an empty string), in key order, resuming after
// the cursor key and at most limit rows.
func (s *Store) ExportSecrets(ctx context.Context, environmentID uuid.UUID, scope Scope, prefixes []string, after string, limit int) ([]SecretValue, error) {
	var args []any
	envPred := environmentPredicate(environmentID, &args)
	prefixPred := "TRUE"
	if len(prefixes) > 0 && !slices.Contains(prefixes, "") {
		parts := make([]string, 0, len(prefixes))
		for _, p := range prefixes {
			parts = append(parts, keyHasPrefix("s.key", p, &args))
		}
		prefixPred = "(" + join(parts, " OR ") + ")"
	}
	q := secretValueSelect + " WHERE s.deleted_at IS NULL AND v.version = s.current_version AND " + envPred + " AND " +
		scope.predicate(&args) + " AND " + prefixPred + " AND " + keyAfter("s.key", after, &args) +
		" ORDER BY s.key LIMIT " + itoa(limit)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	raw, err := pgx.CollectRows(rows, pgx.RowToStructByName[secretValueRow])
	if err != nil {
		return nil, wrapErr(err)
	}
	values := make([]SecretValue, len(raw))
	for i, r := range raw {
		values[i] = r.value()
	}
	return values, nil
}

// PutSecret appends a version to a key of one environment, creating the
// secret row when no live one exists. A nil comment keeps the existing
// comment. The secret row is locked for the transaction so concurrent puts
// get consecutive versions.
func (s *Store) PutSecret(ctx context.Context, environmentID uuid.UUID, key string, comment *string, ciphertext []byte, kmsKeyVersion int, by model.Principal) (model.Secret, model.SecretVersion, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Secret{}, model.SecretVersion{}, false, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The partial unique index serialises creation of one key, so the loser
	// of a create race sees ErrConflict; the caller may simply retry.
	created := false
	rows, err := tx.Query(ctx, "SELECT "+secretColumns+" FROM secrets s WHERE s.environment_id = $1 AND s.key = $2 AND s.deleted_at IS NULL FOR UPDATE", environmentID, key)
	if err != nil {
		return model.Secret{}, model.SecretVersion{}, false, wrapErr(err)
	}
	sec, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Secret])
	if err != nil && !isNoRows(err) {
		return model.Secret{}, model.SecretVersion{}, false, wrapErr(err)
	}
	if isNoRows(err) {
		created = true
		rows, err := tx.Query(ctx, "INSERT INTO secrets AS s (environment_id, key, comment) VALUES ($1, $2, $3) RETURNING "+secretColumns,
			environmentID, key, deref(comment))
		if err != nil {
			return model.Secret{}, model.SecretVersion{}, false, wrapErr(err)
		}
		if sec, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Secret]); err != nil {
			return model.Secret{}, model.SecretVersion{}, false, wrapErr(err)
		}
	}

	next := sec.CurrentVersion + 1
	vrows, err := tx.Query(ctx,
		"INSERT INTO secret_versions (secret_id, version, ciphertext, kms_key_version, created_by_type, created_by_id) VALUES ($1, $2, $3, $4, $5, $6) "+
			"RETURNING id, secret_id, version, ciphertext, kms_key_version, created_by_type, created_by_id, created_at",
		sec.ID, next, ciphertext, kmsKeyVersion, by.Type, by.ID)
	if err != nil {
		return model.Secret{}, model.SecretVersion{}, false, wrapErr(err)
	}
	ver, err := pgx.CollectExactlyOneRow(vrows, pgx.RowToStructByName[secretVersionRow])
	if err != nil {
		return model.Secret{}, model.SecretVersion{}, false, wrapErr(err)
	}

	rows, err = tx.Query(ctx,
		"UPDATE secrets AS s SET current_version = $2, comment = COALESCE($3, s.comment) WHERE s.id = $1 RETURNING "+secretColumns,
		sec.ID, next, comment)
	if err != nil {
		return model.Secret{}, model.SecretVersion{}, false, wrapErr(err)
	}
	if sec, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Secret]); err != nil {
		return model.Secret{}, model.SecretVersion{}, false, wrapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Secret{}, model.SecretVersion{}, false, wrapErr(err)
	}
	return sec, ver.model(), created, nil
}

// UpdateSecretComment changes only the comment of a live secret.
func (s *Store) UpdateSecretComment(ctx context.Context, environmentID uuid.UUID, key, comment string) (model.Secret, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE secrets AS s SET comment = $3 WHERE s.environment_id = $1 AND s.key = $2 AND s.deleted_at IS NULL RETURNING "+secretColumns,
		environmentID, key, comment)
	if err != nil {
		return model.Secret{}, wrapErr(err)
	}
	sec, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Secret])
	return sec, wrapErr(err)
}

// DeleteSecret soft-deletes a live secret. Its versions stay readable through
// history; the key can be created again as a new secret.
func (s *Store) DeleteSecret(ctx context.Context, environmentID uuid.UUID, key string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, "UPDATE secrets SET deleted_at = $3 WHERE environment_id = $1 AND key = $2 AND deleted_at IS NULL", environmentID, key, at)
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
		       COALESCE(NULLIF(u.display_name, ''), NULLIF(btrim(u.first_name || ' ' || u.last_name), ''), i.name, '') AS created_by_name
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

package store

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const folderColumns = "f.id, f.project_id, f.parent_id, f.name, f.path, f.description, f.deleted_at, f.created_at, f.updated_at"

// folderCountColumns are what a folder holds. They are subqueries rather than
// joins so a folder with no children still comes back, and so paging is not
// thrown off by a group by. A folder holds secrets in every environment of
// the project, so the secrets are counted through describe, a scope built
// with RuleScopeAcrossEnvironments over "e.slug": a count is never a way to
// learn about keys in an environment the caller may not see.
func folderCountColumns(describe Scope, args *[]any) string {
	return "(SELECT count(*) FROM secrets s JOIN environments e ON e.id = s.environment_id AND e.deleted_at IS NULL" +
		" WHERE s.folder_id = f.id AND s.deleted_at IS NULL AND " + describe.predicate(args) + ") AS secret_count, " +
		"(SELECT count(*) FROM folders c WHERE c.parent_id = f.id AND c.deleted_at IS NULL) AS folder_count"
}

// FolderInfo is a folder with what it holds, which is what a listing shows:
// its live subfolders, and the secrets in it the caller may describe, across
// every environment.
type FolderInfo struct {
	model.Folder
	SecretCount int
	FolderCount int
}

// MissingFolderError is returned for a path whose folders do not all exist.
// Path is the first missing level, which is what folder_not_found reports so
// a typo is named at the level it went wrong.
type MissingFolderError struct{ Path string }

func (e *MissingFolderError) Error() string { return "store: no folder at " + e.Path }

// querier is the part of a pool or a transaction the folder helpers need, so
// one resolver serves both a plain read and a write inside a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// GetFolder returns one live folder of a project by path.
// A path that names no live folder is a *MissingFolderError naming the first
// level that is missing.
func (s *Store) GetFolder(ctx context.Context, projectID uuid.UUID, path string) (model.Folder, error) {
	return resolveFolder(ctx, s.pool, projectID, path)
}

// GetFolderByID returns one live folder of a project by id, within scope,
// with the secrets in it counted through describe. An id from another project
// is ErrNotFound, so nothing outside the project in the path is reachable, and
// so is a folder the caller's rules do not reach: a folder they may not see is
// a folder that is not there.
func (s *Store) GetFolderByID(ctx context.Context, projectID, id uuid.UUID, scope, describe Scope) (FolderInfo, error) {
	args := []any{id, projectID}
	return s.readFolder(ctx, args, scope.folderPredicate(&args), describe)
}

// readFolderByID is GetFolderByID without a scope, for reading back a row this
// package has just written: the caller's permission to make that change was
// settled before the write, and the new path may well be one they cannot read.
func (s *Store) readFolderByID(ctx context.Context, projectID, id uuid.UUID, describe Scope) (FolderInfo, error) {
	return s.readFolder(ctx, []any{id, projectID}, "TRUE", describe)
}

// readFolder is the query both of those run; args must hold the id and the
// project, in that order, and whatever the predicate bound.
func (s *Store) readFolder(ctx context.Context, args []any, predicate string, describe Scope) (FolderInfo, error) {
	counts := folderCountColumns(describe, &args)
	rows, err := s.pool.Query(ctx,
		"SELECT "+folderColumns+", "+counts+
			" FROM folders f WHERE f.id = $1 AND f.project_id = $2 AND f.deleted_at IS NULL AND "+predicate, args...)
	if err != nil {
		return FolderInfo{}, wrapErr(err)
	}
	f, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[FolderInfo])
	return f, wrapErr(err)
}

// ListFolders returns the live folders under a path that are within scope and
// whose name contains search as a case-insensitive substring (every one, when
// search is empty), in path order, resuming after the cursor path and at most
// limit rows: the direct children, or the whole subtree below it when
// recursive. The folder itself is never in the listing. An unknown path lists
// nothing; it is not an error, because a read of a folder that has been
// deleted under the caller is an empty folder, not a failure.
func (s *Store) ListFolders(ctx context.Context, projectID uuid.UUID, scope, describe Scope, path string, recursive bool, search, after string, limit int) ([]FolderInfo, error) {
	args := []any{projectID}
	var within string
	if recursive {
		within = pathBelow("f.path", path, &args)
	} else {
		within = pathChildOf("f.path", path, &args)
	}
	counts := folderCountColumns(describe, &args)
	q := "SELECT " + folderColumns + ", " + counts +
		" FROM folders f WHERE f.project_id = $1 AND f.deleted_at IS NULL AND " + within +
		" AND " + scope.folderPredicate(&args) + " AND " + containsCI("f.name", search, &args) +
		" AND " + pathAfter("f.path", after, &args) + " ORDER BY f.path LIMIT " + itoa(limit)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[FolderInfo])
	return list, wrapErr(err)
}

// PathRewrite is where a subtree is going: every path at or below From becomes
// the same path under To. It is what a move asks its permission questions
// about, since the rows are not there yet.
type PathRewrite struct{ From, To string }

// pathColumn is where a rule reads the path from: the row's own, or the one it
// would have after the move. Its values are bound only if the compiled
// predicate refers to the path at all.
func (r *PathRewrite) pathColumn() *scopeColumn {
	if r == nil {
		return queryColumn("f.path")
	}
	return builtExpr(func(args *[]any) string {
		*args = append(*args, r.To, utf8.RuneCountInString(r.From)+1)
		return fmt.Sprintf("($%d || substr(f.path, $%d))", len(*args)-1, len(*args))
	})
}

// CountSecretsOutsideScope returns how many live secrets at or below path, in
// any live environment of the project, this scope does not select: how many
// of them the caller may not act on. The scope must be built with
// RuleScopeAcrossEnvironments over "e.slug", since the rows span every
// environment. It is
// what a change to a whole subtree asks before making it, because a move or a
// recursive delete is a change to everything underneath.
//
// rewrite, when set, matches the rules against the path each row would have
// after the move rather than the one it has, which is how "may they create
// these where they are going" is asked.
func (s *Store) CountSecretsOutsideScope(ctx context.Context, projectID uuid.UUID, path string, scope Scope, rewrite *PathRewrite) (int, error) {
	args := []any{projectID}
	within := pathUnder("f.path", path, &args)
	q := "SELECT count(*) FROM secrets s JOIN folders f ON f.id = s.folder_id" +
		" JOIN environments e ON e.id = s.environment_id AND e.deleted_at IS NULL" +
		" WHERE f.project_id = $1 AND s.deleted_at IS NULL AND f.deleted_at IS NULL AND " + within +
		" AND NOT (" + scope.predicateAt(rewrite.pathColumn(), &args) + ")"
	var n int
	err := s.pool.QueryRow(ctx, q, args...).Scan(&n)
	return n, wrapErr(err)
}

// CountFoldersOutsideScope is the same question about the folders of a
// subtree, the folder at path included.
func (s *Store) CountFoldersOutsideScope(ctx context.Context, projectID uuid.UUID, path string, scope Scope, rewrite *PathRewrite) (int, error) {
	args := []any{projectID}
	within := pathUnder("f.path", path, &args)
	q := "SELECT count(*) FROM folders f" +
		" WHERE f.project_id = $1 AND f.deleted_at IS NULL AND " + within +
		" AND NOT (" + scope.folderPredicateAt(rewrite.pathColumn(), &args) + ")"
	var n int
	err := s.pool.QueryRow(ctx, q, args...).Scan(&n)
	return n, wrapErr(err)
}

// MissingFolderLevels returns the levels of path that do not exist yet,
// outermost first: exactly the folders a write that asks to create them would
// create, which is what the caller needs permission for.
func (s *Store) MissingFolderLevels(ctx context.Context, projectID uuid.UUID, path string) ([]string, error) {
	ancestors := model.AncestorPaths(path)
	rows, err := s.pool.Query(ctx,
		"SELECT f.path FROM folders f WHERE f.project_id = $1 AND f.deleted_at IS NULL AND f.path = ANY($2)",
		projectID, ancestors)
	if err != nil {
		return nil, wrapErr(err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, wrapErr(err)
	}
	live := make(map[string]bool, len(found))
	for _, p := range found {
		live[p] = true
	}
	missing := make([]string, 0, len(ancestors))
	for _, ancestor := range ancestors {
		if !live[ancestor] {
			missing = append(missing, ancestor)
		}
	}
	return missing, nil
}

// CreateFolder creates the folder at path and any missing level above it, in
// one transaction, and returns every folder it created, root first. The path
// itself is last. ErrConflict when a live folder is already there.
func (s *Store) CreateFolder(ctx context.Context, projectID uuid.UUID, path, description string) ([]model.Folder, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var missing *MissingFolderError
	switch _, err := resolveFolder(ctx, tx, projectID, path); {
	case err == nil:
		return nil, ErrConflict
	case !errors.As(err, &missing):
		return nil, err
	}
	created, err := createFolders(ctx, tx, projectID, path)
	if err != nil {
		return nil, err
	}
	if description != "" {
		last := &created[len(created)-1]
		if *last, err = updateDescription(ctx, tx, last.ID, description); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, wrapErr(err)
	}
	return created, nil
}

// FolderUpdate is what one PATCH changes. A nil field is left alone; Name and
// ParentPath are a rename, a move, or both, and the subtree follows.
type FolderUpdate struct {
	Name        *string
	ParentPath  *string
	Description *string
}

// Moves reports whether the update asks for a rename or a move.
func (u FolderUpdate) Moves() bool { return u.Name != nil || u.ParentPath != nil }

// UpdateFolder renames, moves and describes one live folder of a project in
// a single transaction, and returns it with the path it had and whether that
// path changed, with its secrets counted through describe.
//
// A rename or a move rewrites the subtree's paths with one UPDATE over
// folders alone. No secret row and no ciphertext is touched: a secret is
// reached through its folder, and its sealed value is bound to its own id and
// version rather than to its address.
//
// A project's root is neither renamed nor moved (ErrRootFolder), because
// it has no name and no parent. A move into the folder's own subtree is
// ErrFolderIntoSelf, a destination whose folders do not all exist is a
// *MissingFolderError naming the first missing level, and a path already
// taken is ErrConflict. A folder cannot leave its project: the id and the
// destination are both read inside it.
func (s *Store) UpdateFolder(ctx context.Context, projectID, id uuid.UUID, in FolderUpdate, describe Scope) (FolderInfo, string, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return FolderInfo{}, "", false, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		"SELECT "+folderColumns+" FROM folders f WHERE f.id = $1 AND f.project_id = $2 AND f.deleted_at IS NULL FOR UPDATE",
		id, projectID)
	if err != nil {
		return FolderInfo{}, "", false, wrapErr(err)
	}
	folder, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Folder])
	if err != nil {
		return FolderInfo{}, "", false, wrapErr(err)
	}

	moved := false
	if in.Moves() {
		if folder.IsRoot() {
			return FolderInfo{}, "", false, ErrRootFolder
		}
		name, parent := folder.Name, model.ParentPath(folder.Path)
		if in.Name != nil {
			name = *in.Name
		}
		if in.ParentPath != nil {
			parent = *in.ParentPath
		}
		// Renaming a folder to the name it already has is not a move; it
		// leaves the subtree alone rather than rewriting it onto itself.
		if target := model.JoinPath(parent, name); target != folder.Path {
			if err := moveFolder(ctx, tx, projectID, folder, parent, name, target); err != nil {
				return FolderInfo{}, "", false, err
			}
			moved = true
		}
	}
	if in.Description != nil {
		if _, err := updateDescription(ctx, tx, folder.ID, *in.Description); err != nil {
			return FolderInfo{}, "", false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return FolderInfo{}, "", false, wrapErr(err)
	}
	info, err := s.readFolderByID(ctx, projectID, id, describe)
	return info, folder.Path, moved, err
}

// moveFolder puts one folder at target and drags its subtree with it.
func moveFolder(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, folder model.Folder, parentPath, name, target string) error {
	// Into itself, or into something below it: the destination's parent would
	// be one of the rows this move rewrites, and the subtree would leave the
	// tree.
	if model.PathUnder(parentPath, folder.Path) {
		return ErrFolderIntoSelf
	}
	parent, err := resolveFolder(ctx, tx, projectID, parentPath)
	if err != nil {
		return err
	}
	var missing *MissingFolderError
	switch _, err := resolveFolder(ctx, tx, projectID, target); {
	case err == nil:
		return ErrConflict
	case !errors.As(err, &missing):
		return err
	}
	if err := checkSubtreeFits(ctx, tx, projectID, folder.Path, target); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE folders SET parent_id = $2, name = $3, path = $4 WHERE id = $1",
		folder.ID, parent.ID, name, target); err != nil {
		return wrapErr(err)
	}
	// Everything below keeps its parent and its name: only the prefix of the
	// materialised path changes. Deleted rows keep the path they were deleted
	// at, which is the location their secrets' history names.
	args := []any{projectID, target, utf8.RuneCountInString(folder.Path) + 1}
	q := "UPDATE folders AS f SET path = $2 || substr(f.path, $3)" +
		" WHERE f.project_id = $1 AND f.deleted_at IS NULL AND " + pathBelow("f.path", folder.Path, &args)
	if _, err := tx.Exec(ctx, q, args...); err != nil {
		return wrapErr(err)
	}
	return nil
}

// checkSubtreeFits refuses a move that would push the subtree past the path
// length or depth limits before anything is written, so the caller is told
// which limit it met instead of meeting a CHECK constraint row by row.
func checkSubtreeFits(ctx context.Context, q querier, projectID uuid.UUID, from, to string) error {
	args := []any{projectID}
	rows, err := q.Query(ctx,
		"SELECT coalesce(max(length(f.path)), 0), coalesce(max(length(f.path) - length(replace(f.path, '/', ''))), 0)"+
			" FROM folders f WHERE f.project_id = $1 AND f.deleted_at IS NULL AND "+pathUnder("f.path", from, &args), args...)
	if err != nil {
		return wrapErr(err)
	}
	type subtree struct{ Length, Depth int }
	widest, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[subtree])
	if err != nil {
		return wrapErr(err)
	}
	if widest.Length-utf8.RuneCountInString(from)+utf8.RuneCountInString(to) > model.MaxPathLength {
		return model.ErrPathTooLong
	}
	if widest.Depth-model.PathDepth(from)+model.PathDepth(to) > model.MaxFolderDepth {
		return model.ErrFolderTooDeep
	}
	return nil
}

// DeletedSecret is one secret a recursive folder delete took with it: the
// environment it was in and its address.
type DeletedSecret struct {
	Environment string
	model.Address
}

// SoftDeleteFolder marks a folder deleted. Without recursive it refuses a
// folder that still holds a live folder, or a live secret in any environment,
// with ErrNotEmpty; with it, the whole subtree and every secret in it, in
// every environment, go in one transaction. The deleted secrets and the paths
// of the deleted folders come back so the service can record one audit event
// for each. The root of a project cannot be deleted: ErrRootFolder.
func (s *Store) SoftDeleteFolder(ctx context.Context, projectID, id uuid.UUID, recursive bool, at time.Time) ([]string, []DeletedSecret, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		"SELECT "+folderColumns+" FROM folders f WHERE f.id = $1 AND f.project_id = $2 AND f.deleted_at IS NULL FOR UPDATE",
		id, projectID)
	if err != nil {
		return nil, nil, wrapErr(err)
	}
	folder, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Folder])
	if err != nil {
		return nil, nil, wrapErr(err)
	}
	if folder.IsRoot() {
		return nil, nil, ErrRootFolder
	}

	args := []any{projectID, at}
	var within string
	if recursive {
		within = pathUnder("f.path", folder.Path, &args)
	} else {
		empty, err := folderIsEmpty(ctx, tx, folder.ID)
		if err != nil {
			return nil, nil, err
		}
		if !empty {
			return nil, nil, ErrNotEmpty
		}
		within = pathIs("f.path", folder.Path, &args)
	}

	// The secrets first, while their folders are still live, so each one can
	// be named by its address in the audit log.
	secretRows, err := tx.Query(ctx,
		"UPDATE secrets AS s SET deleted_at = $2 FROM folders f, environments e WHERE f.id = s.folder_id AND e.id = s.environment_id"+
			" AND s.deleted_at IS NULL AND f.project_id = $1 AND "+within+" RETURNING e.slug, f.path, s.key", args...)
	if err != nil {
		return nil, nil, wrapErr(err)
	}
	addresses, err := pgx.CollectRows(secretRows, func(row pgx.CollectableRow) (DeletedSecret, error) {
		var d DeletedSecret
		err := row.Scan(&d.Environment, &d.Path, &d.Key)
		return d, err
	})
	if err != nil {
		return nil, nil, wrapErr(err)
	}

	folderRows, err := tx.Query(ctx,
		"UPDATE folders AS f SET deleted_at = $2 WHERE f.deleted_at IS NULL AND f.project_id = $1 AND "+within+" RETURNING f.path", args...)
	if err != nil {
		return nil, nil, wrapErr(err)
	}
	paths, err := pgx.CollectRows(folderRows, pgx.RowTo[string])
	if err != nil {
		return nil, nil, wrapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, wrapErr(err)
	}
	return paths, addresses, nil
}

// CountFolders returns how many live folders of live projects exist, for the
// metrics gauge. Roots are folders too and are counted: every project has
// exactly one.
func (s *Store) CountFolders(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM folders f JOIN projects p ON p.id = f.project_id "+
			"WHERE f.deleted_at IS NULL AND p.deleted_at IS NULL").Scan(&n)
	return n, wrapErr(err)
}

// folderIsEmpty reports whether a folder holds no live folder and no live
// secret.
func folderIsEmpty(ctx context.Context, q querier, id uuid.UUID) (bool, error) {
	rows, err := q.Query(ctx,
		"SELECT NOT EXISTS (SELECT 1 FROM folders c WHERE c.parent_id = $1 AND c.deleted_at IS NULL)"+
			" AND NOT EXISTS (SELECT 1 FROM secrets s WHERE s.folder_id = $1 AND s.deleted_at IS NULL)", id)
	if err != nil {
		return false, wrapErr(err)
	}
	empty, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[bool])
	return empty, wrapErr(err)
}

// resolveFolder reads the live folder at path, or reports the first level of
// the path that does not exist. One query reads every ancestor, so naming the
// missing level costs no more than looking the folder up.
func resolveFolder(ctx context.Context, q querier, projectID uuid.UUID, path string) (model.Folder, error) {
	ancestors := model.AncestorPaths(path)
	rows, err := q.Query(ctx,
		"SELECT "+folderColumns+" FROM folders f WHERE f.project_id = $1 AND f.deleted_at IS NULL AND f.path = ANY($2)",
		projectID, ancestors)
	if err != nil {
		return model.Folder{}, wrapErr(err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.Folder])
	if err != nil {
		return model.Folder{}, wrapErr(err)
	}
	live := make(map[string]model.Folder, len(found))
	for _, f := range found {
		live[f.Path] = f
	}
	for _, ancestor := range ancestors {
		if _, ok := live[ancestor]; !ok {
			return model.Folder{}, &MissingFolderError{Path: ancestor}
		}
	}
	return live[path], nil
}

// createFolders creates every missing level of path inside a transaction and
// returns the folders it created, outermost first.
func createFolders(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, path string) ([]model.Folder, error) {
	var created []model.Folder
	for {
		var missing *MissingFolderError
		_, err := resolveFolder(ctx, tx, projectID, path)
		switch {
		case err == nil:
			return created, nil
		case !errors.As(err, &missing):
			return nil, err
		}
		parent, err := resolveFolder(ctx, tx, projectID, model.ParentPath(missing.Path))
		if err != nil {
			return nil, err
		}
		folder, err := insertFolder(ctx, tx, projectID, parent.ID, missing.Path)
		if err != nil {
			return nil, err
		}
		created = append(created, folder)
	}
}

// insertFolder adds one level below a parent that exists.
func insertFolder(ctx context.Context, tx pgx.Tx, projectID, parentID uuid.UUID, path string) (model.Folder, error) {
	rows, err := tx.Query(ctx,
		"INSERT INTO folders AS f (project_id, parent_id, name, path) VALUES ($1, $2, $3, $4) RETURNING "+folderColumns,
		projectID, parentID, model.PathName(path), path)
	if err != nil {
		return model.Folder{}, wrapErr(err)
	}
	f, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Folder])
	return f, wrapErr(err)
}

// insertRootFolder gives a new project the one folder it starts with.
func insertRootFolder(ctx context.Context, tx pgx.Tx, projectID uuid.UUID) error {
	_, err := tx.Exec(ctx, "INSERT INTO folders (project_id, parent_id, name, path) VALUES ($1, NULL, '', $2)",
		projectID, model.RootPath)
	return wrapErr(err)
}

func updateDescription(ctx context.Context, tx pgx.Tx, id uuid.UUID, description string) (model.Folder, error) {
	rows, err := tx.Query(ctx, "UPDATE folders AS f SET description = $2 WHERE f.id = $1 RETURNING "+folderColumns, id, description)
	if err != nil {
		return model.Folder{}, wrapErr(err)
	}
	f, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Folder])
	return f, wrapErr(err)
}

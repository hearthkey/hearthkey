package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const folderColumns = "f.id, f.environment_id, f.parent_id, f.name, f.path, f.description, f.deleted_at, f.created_at, f.updated_at"

// counts are subqueries rather than joins so a folder with no children still
// comes back, and so paging is not thrown off by a group by.
const folderCountColumns = "(SELECT count(*) FROM secrets s WHERE s.folder_id = f.id AND s.deleted_at IS NULL) AS secret_count, " +
	"(SELECT count(*) FROM folders c WHERE c.parent_id = f.id AND c.deleted_at IS NULL) AS folder_count"

// FolderInfo is a folder with what it holds, which is what a listing shows.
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

// GetFolder returns one live folder of an environment by path.
// A path that names no live folder is a *MissingFolderError naming the first
// level that is missing.
func (s *Store) GetFolder(ctx context.Context, environmentID uuid.UUID, path string) (model.Folder, error) {
	return resolveFolder(ctx, s.pool, environmentID, path)
}

// GetFolderByID returns one live folder of an environment by id. An id from
// another environment is ErrNotFound, so nothing outside the environment in
// the path is reachable.
func (s *Store) GetFolderByID(ctx context.Context, environmentID, id uuid.UUID) (FolderInfo, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+folderColumns+", "+folderCountColumns+" FROM folders f WHERE f.id = $1 AND f.environment_id = $2 AND f.deleted_at IS NULL",
		id, environmentID)
	if err != nil {
		return FolderInfo{}, wrapErr(err)
	}
	f, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[FolderInfo])
	return f, wrapErr(err)
}

// ListFolders returns the live folders under a path in path order, resuming
// after the cursor path and at most limit rows: the direct children, or the
// whole subtree below it when recursive. The folder itself is never in the
// listing. An unknown path lists nothing; it is not an error, because a read
// of a folder that has been deleted under the caller is an empty folder, not
// a failure.
func (s *Store) ListFolders(ctx context.Context, environmentID uuid.UUID, path string, recursive bool, after string, limit int) ([]FolderInfo, error) {
	args := []any{environmentID}
	var within string
	if recursive {
		within = pathBelow("f.path", path, &args)
	} else {
		within = pathChildOf("f.path", path, &args)
	}
	q := "SELECT " + folderColumns + ", " + folderCountColumns +
		" FROM folders f WHERE f.environment_id = $1 AND f.deleted_at IS NULL AND " + within +
		" AND " + pathAfter("f.path", after, &args) + " ORDER BY f.path LIMIT " + itoa(limit)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[FolderInfo])
	return list, wrapErr(err)
}

// CreateFolder creates the folder at path and any missing level above it, in
// one transaction, and returns every folder it created, root first. The path
// itself is last. ErrConflict when a live folder is already there.
func (s *Store) CreateFolder(ctx context.Context, environmentID uuid.UUID, path, description string) ([]model.Folder, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var missing *MissingFolderError
	switch _, err := resolveFolder(ctx, tx, environmentID, path); {
	case err == nil:
		return nil, ErrConflict
	case !errors.As(err, &missing):
		return nil, err
	}
	created, err := createFolders(ctx, tx, environmentID, path)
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

// UpdateFolderDescription changes only the description of a live folder.
// Renaming and moving wait for TB-03, because until then a sealed value is
// still bound to its address.
func (s *Store) UpdateFolderDescription(ctx context.Context, environmentID, id uuid.UUID, description string) (FolderInfo, error) {
	tag, err := s.pool.Exec(ctx,
		"UPDATE folders SET description = $3 WHERE id = $1 AND environment_id = $2 AND deleted_at IS NULL",
		id, environmentID, description)
	if err != nil {
		return FolderInfo{}, wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return FolderInfo{}, ErrNotFound
	}
	return s.GetFolderByID(ctx, environmentID, id)
}

// SoftDeleteFolder marks a folder deleted. Without recursive it refuses a
// folder that still holds a live folder or secret with ErrNotEmpty; with it,
// the whole subtree and every secret in it go in one transaction. The
// addresses of the deleted secrets and the paths of the deleted folders come
// back so the service can record one audit event for each. The root of an
// environment cannot be deleted: ErrRootFolder.
func (s *Store) SoftDeleteFolder(ctx context.Context, environmentID, id uuid.UUID, recursive bool, at time.Time) ([]string, []model.Address, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		"SELECT "+folderColumns+" FROM folders f WHERE f.id = $1 AND f.environment_id = $2 AND f.deleted_at IS NULL FOR UPDATE",
		id, environmentID)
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

	args := []any{environmentID, at}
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
		"UPDATE secrets AS s SET deleted_at = $2 FROM folders f WHERE f.id = s.folder_id AND s.deleted_at IS NULL"+
			" AND f.environment_id = $1 AND "+within+" RETURNING f.path, s.key", args...)
	if err != nil {
		return nil, nil, wrapErr(err)
	}
	addresses, err := pgx.CollectRows(secretRows, func(row pgx.CollectableRow) (model.Address, error) {
		var a model.Address
		err := row.Scan(&a.Path, &a.Key)
		return a, err
	})
	if err != nil {
		return nil, nil, wrapErr(err)
	}

	folderRows, err := tx.Query(ctx,
		"UPDATE folders AS f SET deleted_at = $2 WHERE f.deleted_at IS NULL AND f.environment_id = $1 AND "+within+" RETURNING f.path", args...)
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

// CountFolders returns how many live folders of live environments and
// projects exist, for the metrics gauge. Roots are folders too and are
// counted: every environment has exactly one.
func (s *Store) CountFolders(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM folders f JOIN environments e ON e.id = f.environment_id JOIN projects p ON p.id = e.project_id "+
			"WHERE f.deleted_at IS NULL AND e.deleted_at IS NULL AND p.deleted_at IS NULL").Scan(&n)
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
func resolveFolder(ctx context.Context, q querier, environmentID uuid.UUID, path string) (model.Folder, error) {
	ancestors := model.AncestorPaths(path)
	rows, err := q.Query(ctx,
		"SELECT "+folderColumns+" FROM folders f WHERE f.environment_id = $1 AND f.deleted_at IS NULL AND f.path = ANY($2)",
		environmentID, ancestors)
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
func createFolders(ctx context.Context, tx pgx.Tx, environmentID uuid.UUID, path string) ([]model.Folder, error) {
	var created []model.Folder
	for {
		var missing *MissingFolderError
		_, err := resolveFolder(ctx, tx, environmentID, path)
		switch {
		case err == nil:
			return created, nil
		case !errors.As(err, &missing):
			return nil, err
		}
		parent, err := resolveFolder(ctx, tx, environmentID, model.ParentPath(missing.Path))
		if err != nil {
			return nil, err
		}
		folder, err := insertFolder(ctx, tx, environmentID, parent.ID, missing.Path)
		if err != nil {
			return nil, err
		}
		created = append(created, folder)
	}
}

// insertFolder adds one level below a parent that exists.
func insertFolder(ctx context.Context, tx pgx.Tx, environmentID, parentID uuid.UUID, path string) (model.Folder, error) {
	rows, err := tx.Query(ctx,
		"INSERT INTO folders AS f (environment_id, parent_id, name, path) VALUES ($1, $2, $3, $4) RETURNING "+folderColumns,
		environmentID, parentID, model.PathName(path), path)
	if err != nil {
		return model.Folder{}, wrapErr(err)
	}
	f, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Folder])
	return f, wrapErr(err)
}

// insertRootFolder gives a new environment the one folder it starts with.
func insertRootFolder(ctx context.Context, tx pgx.Tx, environmentID uuid.UUID) error {
	_, err := tx.Exec(ctx, "INSERT INTO folders (environment_id, parent_id, name, path) VALUES ($1, NULL, '', $2)",
		environmentID, model.RootPath)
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

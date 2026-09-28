package store

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// secrets:overview reads across every environment of a project at once,
// rather than the one Service.Environment would have pinned, so its two
// queries join environments in rather than taking a single environmentID:
// build the scope they take with RuleScopeAcrossEnvironments, and pass only
// the environments the caller may describe something in at the path (the
// service decides that with Scope.Allows before calling either), since a
// query only ever adds rows to what comes back, never a "no access" marker.

// OverviewFolderCount is one child folder's count of describable secrets in
// one environment, for GET /projects/{project}/secrets:overview.
type OverviewFolderCount struct {
	Environment string
	Name        string
	Count       int
}

// OverviewKey is one row saying that a key lives directly at the overview's
// path, in one environment, within the caller's scope.
type OverviewKey struct {
	Environment string
	Key         string
}

// OverviewFolders returns, for the direct child folders of path that folders
// selects, how many secrets directly inside each one the caller may describe
// in each of the environments named. A folder is the project's, so every one
// comes back once per environment named, zero when it holds none the caller
// may describe there; with no environment named it still comes back, once,
// with an empty Environment, so a folder the caller may read is listed even
// where they may describe nothing.
func (s *Store) OverviewFolders(ctx context.Context, projectID uuid.UUID, environmentIDs []uuid.UUID, folders, scope Scope, path string) ([]OverviewFolderCount, error) {
	args := []any{projectID, environmentIDs}
	within := pathChildOf("cf.path", path, &args)
	q := "SELECT coalesce(e.slug, '') AS environment, cf.name AS name, count(s.id) AS count" +
		" FROM folders cf LEFT JOIN environments e ON e.id = ANY($2) AND e.deleted_at IS NULL" +
		" LEFT JOIN secrets s ON s.folder_id = cf.id AND s.environment_id = e.id AND s.deleted_at IS NULL AND " +
		scope.predicateAt(queryColumn("cf.path"), &args) +
		" WHERE cf.project_id = $1 AND cf.deleted_at IS NULL AND " + within +
		" AND " + folders.folderPredicateAt(queryColumn("cf.path"), &args) +
		" GROUP BY e.slug, cf.name ORDER BY cf.name, e.slug"
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[OverviewFolderCount])
	return list, wrapErr(err)
}

// OverviewKeys returns the keys that live directly at path, across the
// environments named, that the caller may describe there.
func (s *Store) OverviewKeys(ctx context.Context, projectID uuid.UUID, environmentIDs []uuid.UUID, scope Scope, path string) ([]OverviewKey, error) {
	if len(environmentIDs) == 0 {
		return nil, nil
	}
	args := []any{projectID, environmentIDs}
	within := pathIs("f.path", path, &args)
	q := "SELECT e.slug AS environment, s.key AS key" +
		" FROM folders f JOIN secrets s ON s.folder_id = f.id AND s.deleted_at IS NULL" +
		" JOIN environments e ON e.id = s.environment_id AND e.id = ANY($2) AND e.deleted_at IS NULL" +
		" WHERE f.project_id = $1 AND f.deleted_at IS NULL AND " + within +
		" AND " + scope.predicateAt(queryColumn("f.path"), &args) +
		" ORDER BY s.key, e.slug"
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[OverviewKey])
	return list, wrapErr(err)
}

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

// OverviewFolders returns, for the direct child folders of path across the
// environments named, how many secrets directly inside each one the caller
// may describe. Every live child folder of one of those environments comes
// back once per environment it exists in, zero when it holds none the caller
// may describe; one that does not exist in a given environment is simply not
// among its rows, which is a zero once the service fills the grid in.
func (s *Store) OverviewFolders(ctx context.Context, environmentIDs []uuid.UUID, scope Scope, path string) ([]OverviewFolderCount, error) {
	if len(environmentIDs) == 0 {
		return nil, nil
	}
	args := []any{environmentIDs}
	within := pathChildOf("cf.path", path, &args)
	q := "SELECT e.slug AS environment, cf.name AS name, count(s.id) AS count" +
		" FROM environments e JOIN folders cf ON cf.environment_id = e.id AND cf.deleted_at IS NULL AND " + within +
		" LEFT JOIN secrets s ON s.folder_id = cf.id AND s.deleted_at IS NULL AND " + scope.predicateAt(queryColumn("cf.path"), &args) +
		" WHERE e.id = ANY($1) AND e.deleted_at IS NULL" +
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
func (s *Store) OverviewKeys(ctx context.Context, environmentIDs []uuid.UUID, scope Scope, path string) ([]OverviewKey, error) {
	if len(environmentIDs) == 0 {
		return nil, nil
	}
	args := []any{environmentIDs}
	within := pathIs("f.path", path, &args)
	q := "SELECT e.slug AS environment, s.key AS key" +
		" FROM environments e JOIN folders f ON f.environment_id = e.id AND f.deleted_at IS NULL AND " + within +
		" JOIN secrets s ON s.folder_id = f.id AND s.deleted_at IS NULL" +
		" WHERE e.id = ANY($1) AND e.deleted_at IS NULL AND " + scope.predicateAt(queryColumn("f.path"), &args) +
		" ORDER BY s.key, e.slug"
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[OverviewKey])
	return list, wrapErr(err)
}

package store

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// secrets:overview reads across every environment of a project at once,
// rather than the one Service.Environment would have pinned, so its queries
// that read secrets join environments in rather than taking a single
// environmentID:
// build the scope they take with RuleScopeAcrossEnvironments, and pass only
// the environments the caller may describe something in at the path (the
// service decides that with Scope.Allows before calling either), since a
// query only ever adds rows to what comes back, never a "no access" marker.

// OverviewFolder is one child folder row of the overview: which folder, and
// nothing it holds.
type OverviewFolder struct {
	ID          uuid.UUID
	Name        string
	Description string
}

// OverviewFolderCount is one child folder's count of describable secrets in
// one environment, for GET /projects/{project}/secrets:overview.
type OverviewFolderCount struct {
	FolderID    uuid.UUID
	Environment string
	Count       int
}

// OverviewKey is one row saying that a key lives directly at the overview's
// path, in one environment, within the caller's scope.
type OverviewKey struct {
	Environment string
	Key         string
}

// overviewFolderListing is the folder rows of the overview: the direct child
// folders of path that folders selects and whose name contains search.
func overviewFolderListing(projectID uuid.UUID, folders Scope, path, search string) *listing {
	l := newListing("folders cf", projectID)
	l.where("cf.project_id = $1", "cf.deleted_at IS NULL", pathChildOf("cf.path", path, &l.args),
		folders.folderPredicateAt(queryColumn("cf.path"), &l.args), containsCI("cf.name", search, &l.args))
	return l
}

const overviewFolderColumns = "cf.id, cf.name, cf.description"

// OverviewFolderPage returns one page of the direct child folders of path
// that folders selects and whose name contains search, in name order after
// the cursor name, and how many there are across every page. A folder is the
// project's, so the rows do not depend on any environment; what a folder
// holds in each is OverviewFolderCounts' question, asked for the page alone.
func (s *Store) OverviewFolderPage(ctx context.Context, projectID uuid.UUID, folders Scope, path, search string, page PageQuery) (Paged[OverviewFolder], error) {
	l := overviewFolderListing(projectID, folders, path, search)
	return listPage(ctx, s, l, columns(overviewFolderColumns), "cf.name", afterOne("cf.name", page.After), page,
		pgx.RowToStructByName[OverviewFolder])
}

// OverviewFolderFromEnd returns the folder row n rows back from the last one
// OverviewFolderPage would list (0 is the last), or nil when there are not
// that many: where a previous page that reaches back from the key rows into
// the folder rows starts after. It reads n+1 rows at most.
func (s *Store) OverviewFolderFromEnd(ctx context.Context, projectID uuid.UUID, folders Scope, path, search string, n int) (*OverviewFolder, error) {
	l := overviewFolderListing(projectID, folders, path, search)
	return rowBefore(ctx, s, l, columns(overviewFolderColumns), "cf.name", nil, n, pgx.RowToStructByName[OverviewFolder])
}

// OverviewFolderCounts returns, for each folder named and each environment
// named, how many secrets directly inside it the caller may describe there,
// zero included. The folders must be ones OverviewFolderPage returned for
// this project.
func (s *Store) OverviewFolderCounts(ctx context.Context, projectID uuid.UUID, environmentIDs, folderIDs []uuid.UUID, scope Scope) ([]OverviewFolderCount, error) {
	if len(environmentIDs) == 0 || len(folderIDs) == 0 {
		return []OverviewFolderCount{}, nil
	}
	args := []any{projectID, environmentIDs, folderIDs}
	q := "SELECT cf.id AS folder_id, e.slug AS environment, count(s.id) AS count" +
		" FROM folders cf JOIN environments e ON e.id = ANY($2) AND e.deleted_at IS NULL" +
		" LEFT JOIN secrets s ON s.folder_id = cf.id AND s.environment_id = e.id AND s.deleted_at IS NULL AND " +
		scope.predicateAt(queryColumn("cf.path"), &args) +
		" WHERE cf.project_id = $1 AND cf.id = ANY($3)" +
		" GROUP BY cf.id, e.slug ORDER BY cf.id, e.slug"
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[OverviewFolderCount])
	return list, wrapErr(err)
}

// overviewKeyListing is the key rows of the overview: the keys that live
// directly at path, in any of the environments named, that the caller may
// describe there and that contain search.
func overviewKeyListing(projectID uuid.UUID, environmentIDs []uuid.UUID, scope Scope, path, search string) *listing {
	l := newListing("folders f JOIN secrets s ON s.folder_id = f.id AND s.deleted_at IS NULL"+
		" JOIN environments e ON e.id = s.environment_id AND e.deleted_at IS NULL", projectID, environmentIDs)
	l.where("f.project_id = $1", "e.id = ANY($2)", "f.deleted_at IS NULL", pathIs("f.path", path, &l.args),
		scope.predicateAt(queryColumn("f.path"), &l.args), containsCI("s.key", search, &l.args))
	return l
}

// OverviewKeyPage returns one page of the distinct keys that live directly at
// path in any of the environments named, that the caller may describe there
// and that contain search, in key order after the cursor key, and how many
// there are across every page. No environment named is no key.
func (s *Store) OverviewKeyPage(ctx context.Context, projectID uuid.UUID, environmentIDs []uuid.UUID, scope Scope, path, search string, page PageQuery) (Paged[string], error) {
	if len(environmentIDs) == 0 {
		return Paged[string]{Rows: []string{}}, nil
	}
	l := overviewKeyListing(projectID, environmentIDs, scope, path, search)
	l.counted = "count(DISTINCT s.key)"
	return listPage(ctx, s, l, columns("DISTINCT s.key AS key"), "s.key", afterOne("s.key", page.After), page, pgx.RowTo[string])
}

// OverviewKeys returns where each of keys lives directly at path, across the
// environments named, that the caller may describe there: one row per key
// and environment, in key then environment order.
func (s *Store) OverviewKeys(ctx context.Context, projectID uuid.UUID, environmentIDs []uuid.UUID, scope Scope, path string, keys []string) ([]OverviewKey, error) {
	if len(environmentIDs) == 0 || len(keys) == 0 {
		return []OverviewKey{}, nil
	}
	l := overviewKeyListing(projectID, environmentIDs, scope, path, "")
	l.where("s.key = ANY(" + l.bind(keys) + ")")
	q, args := l.pageSQL(columns("e.slug AS environment, s.key AS key"), "s.key, e.slug", nil, len(keys)*len(environmentIDs))
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[OverviewKey])
	return list, wrapErr(err)
}

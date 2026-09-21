package store

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

const environmentColumns = "e.id, e.project_id, e.name, e.slug, e.position, e.deleted_at, e.created_at, e.updated_at"

// ListEnvironments returns a project's live environments in position order.
func (s *Store) ListEnvironments(ctx context.Context, projectID uuid.UUID) ([]model.Environment, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+environmentColumns+" FROM environments e WHERE e.project_id = $1 AND e.deleted_at IS NULL ORDER BY e.position", projectID)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.Environment])
	return list, wrapErr(err)
}

// ListEnvironmentsOf returns the live environments of several projects at
// once, in position order, for a listing that carries them inline.
func (s *Store) ListEnvironmentsOf(ctx context.Context, projectIDs []uuid.UUID) (map[uuid.UUID][]model.Environment, error) {
	byProject := map[uuid.UUID][]model.Environment{}
	if len(projectIDs) == 0 {
		return byProject, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT "+environmentColumns+" FROM environments e WHERE e.project_id = ANY($1) AND e.deleted_at IS NULL ORDER BY e.project_id, e.position", projectIDs)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.Environment])
	if err != nil {
		return nil, wrapErr(err)
	}
	for _, e := range list {
		byProject[e.ProjectID] = append(byProject[e.ProjectID], e)
	}
	return byProject, nil
}

// GetEnvironment looks a live environment up by its slug within a project.
func (s *Store) GetEnvironment(ctx context.Context, projectID uuid.UUID, slug string) (model.Environment, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+environmentColumns+" FROM environments e WHERE e.project_id = $1 AND e.slug = $2 AND e.deleted_at IS NULL", projectID, slug)
	if err != nil {
		return model.Environment{}, wrapErr(err)
	}
	e, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Environment])
	return e, wrapErr(err)
}

// CreateEnvironment adds an environment to a project. A nil position appends
// it; otherwise it is inserted there and the ones after it move down. A taken
// slug is ErrConflict.
func (s *Store) CreateEnvironment(ctx context.Context, projectID uuid.UUID, name, slug string, position *int) (model.Environment, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Environment{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, err := lockEnvironments(ctx, tx, projectID)
	if err != nil {
		return model.Environment{}, err
	}
	// Past the last one, so the insert cannot collide on a position however
	// the existing ones are numbered; a requested position renumbers below.
	last := 0
	for _, e := range current {
		last = max(last, e.Position)
	}
	env, err := insertEnvironment(ctx, tx, projectID, name, slug, last+1)
	if err != nil {
		return model.Environment{}, err
	}
	if position != nil {
		order := make([]uuid.UUID, 0, len(current)+1)
		for _, e := range current {
			order = append(order, e.ID)
		}
		at := min(max(*position, 1), len(order)+1) - 1
		order = slices.Insert(order, at, env.ID)
		if err := renumberEnvironments(ctx, tx, append(current, env), order); err != nil {
			return model.Environment{}, err
		}
		env.Position = at + 1
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Environment{}, wrapErr(err)
	}
	return env, nil
}

// UpdateEnvironment renames, re-slugs and/or repositions a live environment;
// a nil argument leaves that field alone. Repositioning moves it within the
// project's order and renumbers the rest, all in one transaction.
// ErrNotFound when the environment is gone, ErrConflict when the new slug is
// taken by another live environment of the project.
//
// rewrite, when the slug is changing, is handed every permission document of
// the project inside this transaction and returns the ones to write back, so
// that the rules and the environment they name change together or not at all;
// the error it returns aborts the rename.
func (s *Store) UpdateEnvironment(ctx context.Context, projectID uuid.UUID, slug string, name, newSlug *string, position *int, rewrite RewriteFunc) (model.Environment, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Environment{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, err := lockEnvironments(ctx, tx, projectID)
	if err != nil {
		return model.Environment{}, err
	}
	at := slices.IndexFunc(current, func(e model.Environment) bool { return e.Slug == slug })
	if at < 0 {
		return model.Environment{}, ErrNotFound
	}
	env := current[at]

	if position != nil && *position != env.Position {
		order := make([]uuid.UUID, 0, len(current))
		for _, e := range current {
			if e.ID != env.ID {
				order = append(order, e.ID)
			}
		}
		to := min(max(*position, 1), len(current)) - 1
		order = slices.Insert(order, to, env.ID)
		if err := renumberEnvironments(ctx, tx, current, order); err != nil {
			return model.Environment{}, err
		}
	}
	if name != nil || newSlug != nil {
		if _, err := tx.Exec(ctx,
			"UPDATE environments AS e SET name = COALESCE($2, e.name), slug = COALESCE($3, e.slug) WHERE e.id = $1",
			env.ID, name, newSlug); err != nil {
			return model.Environment{}, wrapErr(err)
		}
	}
	if rewrite != nil && newSlug != nil && *newSlug != slug {
		docs, err := projectRuleDocuments(ctx, tx, projectID)
		if err != nil {
			return model.Environment{}, err
		}
		rewritten, err := rewrite(docs)
		if err != nil {
			return model.Environment{}, err
		}
		if err := rewriteRuleDocuments(ctx, tx, rewritten); err != nil {
			return model.Environment{}, err
		}
	}
	rows, err := tx.Query(ctx, "SELECT "+environmentColumns+" FROM environments e WHERE e.id = $1", env.ID)
	if err != nil {
		return model.Environment{}, wrapErr(err)
	}
	if env, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Environment]); err != nil {
		return model.Environment{}, wrapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Environment{}, wrapErr(err)
	}
	return env, nil
}

// SoftDeleteEnvironment marks a live environment deleted and closes the gap
// it leaves in the project's order. Its secrets and their history stay in the
// database until the project is purged; every route stops finding them at
// once.
func (s *Store) SoftDeleteEnvironment(ctx context.Context, projectID uuid.UUID, slug string, at time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, err := lockEnvironments(ctx, tx, projectID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(current, func(e model.Environment) bool { return e.Slug == slug })
	if i < 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, "UPDATE environments SET deleted_at = $2 WHERE id = $1", current[i].ID, at); err != nil {
		return wrapErr(err)
	}
	remaining := slices.Delete(slices.Clone(current), i, i+1)
	order := make([]uuid.UUID, 0, len(remaining))
	for _, e := range remaining {
		order = append(order, e.ID)
	}
	if err := renumberEnvironments(ctx, tx, remaining, order); err != nil {
		return err
	}
	return wrapErr(tx.Commit(ctx))
}

// CountEnvironments returns how many live environments of live projects
// exist, for the metrics gauge.
func (s *Store) CountEnvironments(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM environments e JOIN projects p ON p.id = e.project_id WHERE e.deleted_at IS NULL AND p.deleted_at IS NULL").Scan(&n)
	return n, wrapErr(err)
}

// insertEnvironment adds one row at the given position, inside a transaction,
// with the root folder every environment starts with: a secret always has a
// folder to live in, and the tree of an empty environment is one row.
func insertEnvironment(ctx context.Context, tx pgx.Tx, projectID uuid.UUID, name, slug string, position int) (model.Environment, error) {
	rows, err := tx.Query(ctx,
		"INSERT INTO environments AS e (project_id, name, slug, position) VALUES ($1, $2, $3, $4) RETURNING "+environmentColumns,
		projectID, name, slug, position)
	if err != nil {
		return model.Environment{}, wrapErr(err)
	}
	e, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.Environment])
	if err != nil {
		return model.Environment{}, wrapErr(err)
	}
	if err := insertRootFolder(ctx, tx, e.ID); err != nil {
		return model.Environment{}, err
	}
	return e, nil
}

// lockEnvironments reads a project's live environments in position order and
// holds them for the transaction, so two reorders cannot interleave.
func lockEnvironments(ctx context.Context, tx pgx.Tx, projectID uuid.UUID) ([]model.Environment, error) {
	rows, err := tx.Query(ctx,
		"SELECT "+environmentColumns+" FROM environments e WHERE e.project_id = $1 AND e.deleted_at IS NULL ORDER BY e.position FOR UPDATE", projectID)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.Environment])
	return list, wrapErr(err)
}

// renumberEnvironments writes positions 1..n onto order, which lists the ids
// in their new sequence. The position constraint is deferred for the rest of
// the transaction, so the sequence may pass through a duplicate on its way;
// rows already in place are left untouched, which keeps updated_at honest.
func renumberEnvironments(ctx context.Context, tx pgx.Tx, current []model.Environment, order []uuid.UUID) error {
	positions := make(map[uuid.UUID]int, len(current))
	for _, e := range current {
		positions[e.ID] = e.Position
	}
	if _, err := tx.Exec(ctx, "SET CONSTRAINTS environments_position_unique DEFERRED"); err != nil {
		return wrapErr(err)
	}
	for i, id := range order {
		if positions[id] == i+1 {
			continue
		}
		if _, err := tx.Exec(ctx, "UPDATE environments SET position = $2 WHERE id = $1", id, i+1); err != nil {
			return wrapErr(err)
		}
	}
	return nil
}

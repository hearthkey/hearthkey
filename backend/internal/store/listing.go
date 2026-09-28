package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// A listing is the part of a list route's query that decides which rows it
// holds: the FROM clause and the WHERE conditions with the values they bind.
// A page of it and its count are both built from the one listing, so the
// totalCount a route answers can never disagree with the rows a client pages
// through: a filter added here narrows both or neither.
type listing struct {
	from  string
	conds []string
	args  []any
	// counted is what the count counts: count(*) unless a page's rows are
	// DISTINCT over something narrower than the joined rows.
	counted string
}

// newListing starts a listing over from; args are bound first, as $1, $2 and
// so on, for conditions that name them by number.
func newListing(from string, args ...any) *listing {
	return &listing{from: from, args: args, counted: "count(*)"}
}

// bind adds a value and returns its placeholder.
func (l *listing) bind(v any) string {
	l.args = append(l.args, v)
	return fmt.Sprintf("$%d", len(l.args))
}

// where adds conditions, each ANDed with the rest. A condition that needs
// values binds them first, through bind or through l.args with the predicate
// helpers.
func (l *listing) where(conds ...string) *listing {
	l.conds = append(l.conds, conds...)
	return l
}

func (l *listing) whereSQL(extra ...string) string {
	conds := append(append([]string{}, l.conds...), extra...)
	if len(conds) == 0 {
		return ""
	}
	return " WHERE " + join(conds, " AND ")
}

// countSQL is the query for the listing's total.
func (l *listing) countSQL() (string, []any) {
	return "SELECT " + l.counted + " FROM " + l.from + l.whereSQL(), l.args
}

// A selectList builds a page's select list, binding whatever values it needs:
// those are bound for the page only, because a count that bound a value it
// never referred to would be refused by Postgres.
type selectList func(args *[]any) string

// columns is a select list that binds nothing.
func columns(list string) selectList { return func(*[]any) string { return list } }

// pageSQL is the query for one page: the select list in order, strictly after
// the cursor, at most limit rows. The cursor's condition and the select list
// bind against a copy of the arguments, so the listing itself, and therefore
// its count, never carries them.
func (l *listing) pageSQL(sel selectList, order string, after func(args *[]any) string, limit int) (string, []any) {
	args := append([]any{}, l.args...)
	cursor := "TRUE"
	if after != nil {
		cursor = after(&args)
	}
	return "SELECT " + sel(&args) + " FROM " + l.from + l.whereSQL(cursor) +
		" ORDER BY " + order + " LIMIT " + itoa(limit), args
}

// count runs the listing's count.
func (s *Store) count(ctx context.Context, l *listing) (int, error) {
	q, args := l.countSQL()
	var n int
	err := s.pool.QueryRow(ctx, q, args...).Scan(&n)
	return n, wrapErr(err)
}

// listPage runs one page of a listing and its count, and returns the rows
// scanned with scan and the total across every page.
func listPage[T any](ctx context.Context, s *Store, l *listing, sel selectList, order string, after func(args *[]any) string, limit int, scan pgx.RowToFunc[T]) ([]T, int, error) {
	total, err := s.count(ctx, l)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []T{}, 0, nil
	}
	q, args := l.pageSQL(sel, order, after, limit)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, 0, wrapErr(err)
	}
	return list, total, nil
}

// afterPair is the cursor condition of a listing ordered by two columns.
func afterPair(a, b string, va, vb any) func(args *[]any) string {
	return func(args *[]any) string {
		*args = append(*args, va, vb)
		return fmt.Sprintf("(%s, %s) > ($%d, $%d)", a, b, len(*args)-1, len(*args))
	}
}

// afterOne is the cursor condition of a listing ordered by one column.
func afterOne(column string, v any) func(args *[]any) string {
	return func(args *[]any) string {
		*args = append(*args, v)
		return fmt.Sprintf("%s > $%d", column, len(*args))
	}
}

// searchAny is a case-insensitive substring match over several columns, TRUE
// when search is empty: the one shape every list route's ?search= takes.
func searchAny(search string, args *[]any, columns ...string) string {
	if search == "" {
		return "TRUE"
	}
	*args = append(*args, "%"+escapeLike(search)+"%")
	parts := make([]string, 0, len(columns))
	for _, c := range columns {
		parts = append(parts, fmt.Sprintf(`%s ILIKE $%d ESCAPE '\'`, c, len(*args)))
	}
	return "(" + join(parts, " OR ") + ")"
}

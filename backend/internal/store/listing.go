package store

import (
	"context"
	"fmt"
	"strings"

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

// A cursor condition is what a listing's page adds to its WHERE clause: the
// rows strictly after the cursor's sort key, binding whatever values it
// needs. nil is no cursor, every row.
type cursorCond func(args *[]any) string

func (c cursorCond) sql(args *[]any) string {
	if c == nil {
		return "TRUE"
	}
	return c(args)
}

// atOrBefore is the complement of a cursor condition: the rows the page after
// the cursor does not hold, the ones ordered at or before its key. IS NOT
// TRUE rather than NOT, so a row the condition cannot decide is still counted
// somewhere and the two halves always add up to the listing.
func (c cursorCond) atOrBefore(args *[]any) string {
	return "(" + c.sql(args) + ") IS NOT TRUE"
}

// positionSQL is the query for the listing's total and for the offset of the
// page after the cursor: how many of its rows come at or before the cursor's
// key. Both are the one count, filtered, so they can never disagree with each
// other or with the page's rows. The cursor binds against a copy of the
// arguments like a page does.
func (l *listing) positionSQL(after cursorCond) (string, []any) {
	args := append([]any{}, l.args...)
	before := after.atOrBefore(&args)
	return "SELECT " + l.counted + ", " + l.counted + " FILTER (WHERE " + before + ") FROM " + l.from + l.whereSQL(), args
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
func (l *listing) pageSQL(sel selectList, order string, after cursorCond, limit int) (string, []any) {
	args := append([]any{}, l.args...)
	cursor := after.sql(&args)
	return "SELECT " + sel(&args) + " FROM " + l.from + l.whereSQL(cursor) +
		" ORDER BY " + order + " LIMIT " + itoa(limit), args
}

// beforeSQL is the query for the row n rows back from the cursor: of the rows
// at or before its key, in reverse order, the one after the first n. With no
// cursor it counts back from the end of the listing. It reads at most n+1
// rows whatever the listing's size, the page's own keyset in reverse.
func (l *listing) beforeSQL(sel selectList, order string, after cursorCond, n int) (string, []any) {
	args := append([]any{}, l.args...)
	cursor := "TRUE"
	if after != nil {
		cursor = after.atOrBefore(&args)
	}
	return "SELECT " + sel(&args) + " FROM " + l.from + l.whereSQL(cursor) +
		" ORDER BY " + descending(order) + " LIMIT 1 OFFSET " + itoa(n), args
}

// descending reverses an ORDER BY list of plain ascending columns, which is
// the only kind a listing orders by: the reverse of ASC NULLS LAST is DESC
// with Postgres's default NULLS FIRST.
func descending(order string) string {
	cols := strings.Split(order, ",")
	for i, c := range cols {
		cols[i] = strings.TrimSpace(c) + " DESC"
	}
	return join(cols, ", ")
}

// A PageQuery asks a listing for one page: the rows strictly after the sort
// key After (from the start when it is empty), at most Limit of them, and
// where After sits in the listing. The offset is always answered; the row the
// previous page follows only when Back, that page's size, is above zero.
type PageQuery struct {
	After string
	Limit int
	Back  int
}

// PageAt is the query of a list route serving pages of size rows: one row
// more than the page, so the caller can tell whether another follows, and the
// row a page of the same size before it follows.
func PageAt(after string, size int) PageQuery {
	return PageQuery{After: after, Limit: size + 1, Back: size}
}

// Paged is one page of a listing as a list query reads it: the rows after the
// cursor, Total, how many rows the listing holds across every page, Offset,
// how many come at or before the cursor's key, which is before the page's
// first row, and Before, the row Back rows further back than the last of
// those, which the previous page follows. Before is nil when Back was zero
// or when no more than Back rows come before the page, so the previous page,
// if there is one (Offset above zero), is the first.
type Paged[T any] struct {
	Rows   []T
	Total  int
	Offset int
	Before *T
}

// mapPaged converts a page's rows, the Before row included.
func mapPaged[T, U any](p Paged[T], f func(T) U) Paged[U] {
	out := Paged[U]{Rows: make([]U, len(p.Rows)), Total: p.Total, Offset: p.Offset}
	for i, r := range p.Rows {
		out.Rows[i] = f(r)
	}
	if p.Before != nil {
		b := f(*p.Before)
		out.Before = &b
	}
	return out
}

// position runs the listing's count and the offset of the cursor in it.
func (s *Store) position(ctx context.Context, l *listing, after cursorCond) (total, offset int, err error) {
	q, args := l.positionSQL(after)
	err = s.pool.QueryRow(ctx, q, args...).Scan(&total, &offset)
	return total, offset, wrapErr(err)
}

// listPage runs one page of a listing with its count and the cursor's place in
// it, all from the one listing: the rows scanned with scan, the total across
// every page, the offset of the page and, when asked, the row the previous
// page follows.
func listPage[T any](ctx context.Context, s *Store, l *listing, sel selectList, order string, after cursorCond, q PageQuery, scan pgx.RowToFunc[T]) (Paged[T], error) {
	total, offset, err := s.position(ctx, l, after)
	if err != nil {
		return Paged[T]{}, err
	}
	p := Paged[T]{Rows: []T{}, Total: total, Offset: offset}
	if total == 0 {
		return p, nil
	}
	if q.Limit > 0 {
		sql, args := l.pageSQL(sel, order, after, q.Limit)
		if p.Rows, err = collect(ctx, s, sql, args, scan); err != nil {
			return Paged[T]{}, err
		}
	}
	if q.Back > 0 && offset > q.Back {
		if p.Before, err = rowBefore(ctx, s, l, sel, order, after, q.Back, scan); err != nil {
			return Paged[T]{}, err
		}
	}
	return p, nil
}

// rowBefore returns the row n rows back from the cursor, as beforeSQL finds
// it, or nil when there are not that many.
func rowBefore[T any](ctx context.Context, s *Store, l *listing, sel selectList, order string, after cursorCond, n int, scan pgx.RowToFunc[T]) (*T, error) {
	sql, args := l.beforeSQL(sel, order, after, n)
	rows, err := collect(ctx, s, sql, args, scan)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func collect[T any](ctx context.Context, s *Store, sql string, args []any, scan pgx.RowToFunc[T]) ([]T, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, scan)
	return list, wrapErr(err)
}

// afterPair is the cursor condition of a listing ordered by two columns.
func afterPair(a, b string, va, vb any) cursorCond {
	return func(args *[]any) string {
		*args = append(*args, va, vb)
		return fmt.Sprintf("(%s, %s) > ($%d, $%d)", a, b, len(*args)-1, len(*args))
	}
}

// afterOne is the cursor condition of a listing ordered by one column.
func afterOne(column string, v any) cursorCond {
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

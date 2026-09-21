package store

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// keyMatchesAny returns a SQL condition that holds when column matches at
// least one allow pattern, as an OR of LIKE predicates so prefix-anchored
// patterns stay cheap. Bind values are appended to args and referenced by
// position. An empty list yields FALSE: no patterns, no rows.
func keyMatchesAny(column string, patterns model.AllowPatterns, args *[]any) string {
	if len(patterns) == 0 {
		return "FALSE"
	}
	parts := make([]string, 0, len(patterns))
	for _, p := range patterns {
		*args = append(*args, model.ToLike(p))
		parts = append(parts, fmt.Sprintf(`%s LIKE $%d ESCAPE '\'`, column, len(*args)))
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

// addressExpr rebuilds a secret's full address, without its leading slash,
// from the folder path and the key: "jellyfin/db/PASSWORD", or just the key
// at the root. It is model.Address.Name in SQL, and it is what an identity's
// allow patterns are matched against until roles replace them (TB-10c).
func addressExpr(pathColumn, keyColumn string) string {
	return fmt.Sprintf("(CASE WHEN %[1]s = '/' THEN %[2]s ELSE substr(%[1]s, 2) || '/' || %[2]s END)", pathColumn, keyColumn)
}

// pathIs returns a SQL condition that holds for exactly one folder path.
func pathIs(column, path string, args *[]any) string {
	*args = append(*args, path)
	return fmt.Sprintf("%s = $%d", column, len(*args))
}

// pathUnder returns a SQL condition that holds for a folder path and every
// path below it, which is what a recursive listing and a subtree delete
// select. It is model.PathUnder in SQL; one table-driven test runs both.
func pathUnder(column, path string, args *[]any) string {
	if path == model.RootPath {
		// Every path starts at the root, so nothing narrows it.
		return "TRUE"
	}
	*args = append(*args, path)
	self := fmt.Sprintf("%s = $%d", column, len(*args))
	*args = append(*args, escapeLike(path+string(model.PathSeparator))+"%")
	return fmt.Sprintf(`(%s OR %s LIKE $%d ESCAPE '\')`, self, column, len(*args))
}

// pathBelow is pathUnder without the folder itself: its descendants.
func pathBelow(column, path string, args *[]any) string {
	prefix := path
	if prefix != model.RootPath {
		prefix += string(model.PathSeparator)
	}
	*args = append(*args, escapeLike(prefix)+"%")
	below := fmt.Sprintf(`%s LIKE $%d ESCAPE '\'`, column, len(*args))
	if path != model.RootPath {
		return below
	}
	// Every path is under the root, the root's own included; exclude it.
	*args = append(*args, model.RootPath)
	return fmt.Sprintf("(%s AND %s <> $%d)", below, column, len(*args))
}

// pathChildOf returns a SQL condition that holds for the direct children of a
// folder path: below it, with no further separator after the prefix. It is
// model.PathChildOf in SQL, and the same test runs both.
func pathChildOf(column, path string, args *[]any) string {
	prefix := path
	if prefix != model.RootPath {
		prefix += string(model.PathSeparator)
	}
	// substr counts characters, so the offset is a rune count, not a length
	// in bytes: a folder name may be non-ASCII under a relaxed key policy.
	start := utf8.RuneCountInString(prefix) + 1
	return fmt.Sprintf("(%s AND position('/' IN substr(%s, %d)) = 0)", pathBelow(column, path, args), column, start)
}

// addressAfter returns a SQL condition that holds for the secrets strictly
// after the address a page cursor named, in the (f.path, s.key) order the
// listings sort by. Both columns are collated "C", so the comparison is the
// byte order of that sort.
func addressAfter(after string, args *[]any) string {
	if after == "" {
		return "TRUE"
	}
	path, key := splitAddressCursor(after)
	*args = append(*args, path, key)
	return fmt.Sprintf("(f.path, s.key) > ($%d, $%d)", len(*args)-1, len(*args))
}

// pathAfter returns a SQL condition that holds for the folder paths strictly
// after the one a page cursor named.
func pathAfter(column, after string, args *[]any) string {
	if after == "" {
		return "TRUE"
	}
	*args = append(*args, after)
	return fmt.Sprintf("%s > $%d", column, len(*args))
}

// AddressCursorKey is the sort key a secret listing pages on: the folder path
// and the key, which together are unique among the live secrets of one
// environment.
func AddressCursorKey(path, key string) string { return path + "\x1f" + key }

// splitAddressCursor reads a key made by AddressCursorKey. Anything else is
// read as a path with an empty key, so a cursor a client made up resumes
// somewhere in the listing rather than failing: a cursor grants no access.
func splitAddressCursor(after string) (string, string) {
	path, key, _ := strings.Cut(after, "\x1f")
	return path, key
}

// escapeLike makes s match itself literally inside a LIKE pattern.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// scopeColumns says where each property that a rule's conditions test is found
// in a query. A key that is not in the map is a property these rows do not
// carry, and a condition on it never holds, exactly as it never holds for an
// authz.Resource built without it.
type scopeColumns map[authz.ConditionKey]*scopeColumn

// scopeColumn is one such property: a column of the query, a value bound into
// the statement, or an expression that binds values of its own.
type scopeColumn struct {
	// expr is the SQL the property is read from, empty until whatever has to
	// be bound for it has been.
	expr string
	// value is bound on first reference when bind is set; expr is then the
	// placeholder, reused by every later reference.
	value string
	bind  bool
	// build makes the expression on first reference, binding what it needs.
	build func(args *[]any) string
}

// queryColumn is a property the query already selects.
func queryColumn(expr string) *scopeColumn { return &scopeColumn{expr: expr} }

// boundValue is a property that is the same for every row of the query,
// carried as a bind parameter instead of a column.
func boundValue(value string) *scopeColumn { return &scopeColumn{value: value, bind: true} }

// builtExpr is a property read through an expression with values of its own,
// such as the path a row would have after a move. Like every other kind, it
// binds nothing until the compiled predicate refers to it.
func builtExpr(build func(args *[]any) string) *scopeColumn { return &scopeColumn{build: build} }

// reference returns the SQL to read the property, binding its value the first
// time it is asked for. Nothing is bound until the compiled predicate really
// refers to it, because an argument no placeholder refers to is a protocol
// error; the cast is what tells Postgres the type of a parameter that is only
// ever compared with other parameters.
func (c *scopeColumn) reference(args *[]any) string {
	if c.expr != "" {
		return c.expr
	}
	switch {
	case c.build != nil:
		c.expr = c.build(args)
	case c.bind:
		*args = append(*args, c.value)
		c.expr = "$" + itoa(len(*args)) + "::text"
	}
	return c.expr
}

// compileFilter turns a caller's rules for one subject and action into one
// condition: (allow1 OR allow2 …) AND NOT (forbid1 OR …), which is the same
// verdict as authz.Filter.Matches, and one table-driven test runs both. No
// allow group is FALSE, as an empty allow-pattern list is.
//
// Everything a rule carries is a bind parameter. No part of a rule is ever
// written into the SQL: a glob becomes a parameter holding a LIKE pattern or a
// regular expression, never text spliced into the statement.
func compileFilter(f authz.Filter, cols scopeColumns, args *[]any) string {
	// Nothing allows, or something forbids outright: no row can pass.
	if f.AllowsNothing() {
		return "FALSE"
	}
	allow := "TRUE"
	// An allow rule with no conditions holds for every row, so the other allow
	// groups need neither compiling nor binding.
	if !slices.ContainsFunc(f.Allow, func(c authz.Conditions) bool { return len(c) == 0 }) {
		allow = "(" + join(compileGroups(f.Allow, cols, args), " OR ") + ")"
	}
	if len(f.Forbid) == 0 {
		return allow
	}
	return "(" + allow + " AND NOT (" + join(compileGroups(f.Forbid, cols, args), " OR ") + "))"
}

// compileGroups compiles one side of a filter, one condition per rule.
func compileGroups(groups []authz.Conditions, cols scopeColumns, args *[]any) []string {
	parts := make([]string, 0, len(groups))
	for _, c := range groups {
		parts = append(parts, compileConditions(c, cols, args))
	}
	return parts
}

// compileConditions is one rule's conditions, all of which must hold. The keys
// come out in authz.Conditions.Keys order, so one rule always compiles to the
// same predicate.
func compileConditions(c authz.Conditions, cols scopeColumns, args *[]any) string {
	keys := c.Keys()
	for _, key := range keys {
		if cols[key] == nil {
			// These rows carry no such property, so the condition never holds,
			// for an allow group and a forbid group alike.
			return "FALSE"
		}
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, compileCondition(cols[key], c[key], args))
	}
	return conjunction(parts)
}

// compileCondition is the tests on one property: every operator present must
// hold, in the order the operators are declared in. The property is referred
// to only where the operator really needs it, so an operator that compiles to
// a constant binds nothing.
func compileCondition(col *scopeColumn, c authz.Condition, args *[]any) string {
	parts := make([]string, 0, 4)
	if c.Eq != nil {
		expr := col.reference(args)
		*args = append(*args, *c.Eq)
		parts = append(parts, fmt.Sprintf("%s = $%d", expr, len(*args)))
	}
	if c.Neq != nil {
		expr := col.reference(args)
		*args = append(*args, *c.Neq)
		parts = append(parts, fmt.Sprintf("%s <> $%d", expr, len(*args)))
	}
	if c.In != nil {
		parts = append(parts, inPredicate(col, c.In, args))
	}
	if c.Glob != nil {
		parts = append(parts, globPredicate(col, *c.Glob, args))
	}
	return conjunction(parts)
}

// conjunction joins conditions that must all hold. Nothing to require is
// TRUE, which is what a condition with no operator and a rule with no
// condition both mean.
func conjunction(parts []string) string {
	switch len(parts) {
	case 0:
		return "TRUE"
	case 1:
		return parts[0]
	default:
		return "(" + join(parts, " AND ") + ")"
	}
}

// inPredicate is $in: the property is one of the values. An empty list holds
// for nothing, and an empty IN () is not valid SQL, so it is FALSE.
func inPredicate(col *scopeColumn, values []string, args *[]any) string {
	if len(values) == 0 {
		return "FALSE"
	}
	expr := col.reference(args)
	places := make([]string, 0, len(values))
	for _, v := range values {
		*args = append(*args, v)
		places = append(places, "$"+itoa(len(*args)))
	}
	return fmt.Sprintf("%s IN (%s)", expr, join(places, ", "))
}

// globPredicate is $glob: the property matches the glob under model.MatchGlob's
// rules. A literal prefix followed by /** is an equality plus a LIKE, so a
// subtree stays an index range on the path; anything else is an anchored
// regular expression. The pattern is bound, never written into the statement.
func globPredicate(col *scopeColumn, pattern string, args *[]any) string {
	if pattern == globEverything {
		// Any number of segments, including an empty value: every row.
		return "TRUE"
	}
	expr := col.reference(args)
	if prefix, ok := globPrefix(pattern); ok {
		*args = append(*args, prefix)
		self := fmt.Sprintf("%s = $%d", expr, len(*args))
		*args = append(*args, escapeLike(prefix+string(model.PathSeparator))+"%")
		return fmt.Sprintf(`(%s OR %s LIKE $%d ESCAPE '\')`, self, expr, len(*args))
	}
	*args = append(*args, globRegex(pattern))
	return fmt.Sprintf("%s ~ $%d", expr, len(*args))
}

// globEverything is the glob that matches every value.
const globEverything = "**"

// globSuffix is the tail of a subtree glob: /jellyfin/** is /jellyfin and
// everything below it.
const globSuffix = string(model.PathSeparator) + globEverything

// globPrefix returns the literal prefix of a subtree glob, and whether the
// pattern is one. Only a prefix with no wildcard in it qualifies, because only
// then is the glob an equality plus a prefix range.
func globPrefix(pattern string) (string, bool) {
	prefix, ok := strings.CutSuffix(pattern, globSuffix)
	if !ok || strings.Contains(prefix, "*") {
		return "", false
	}
	return prefix, true
}

// globRegex translates a glob into an anchored regular expression that matches
// exactly what model.MatchGlob matches, in Postgres and in Go alike: within a
// segment * is any run of characters other than the separator, and ** as a
// whole segment is any number of segments, including none. Every other
// character is escaped, so a rule that says A.B matches the key A.B and not
// AxB.
//
// A ** takes the separator on one side with it: the one before it when it has
// one, so /a/**/b matches /a/b, and otherwise the one after it, so **/b
// matches b. A ** at the end with no separator before it is the whole value,
// which always has at least one segment.
func globRegex(pattern string) string {
	var b strings.Builder
	b.WriteByte('^')
	segments := strings.Split(pattern, string(model.PathSeparator))
	// separator says that a literal separator is owed before whatever comes
	// next, which is true after every segment that matched one of its own.
	separator := false
	for i, seg := range segments {
		if seg == globEverything {
			switch {
			case separator:
				b.WriteString(`(?:/[^/]*)*`)
			case i == len(segments)-1:
				b.WriteString(`[^/]*(?:/[^/]*)*`)
			default:
				b.WriteString(`(?:[^/]*/)*`)
			}
			continue
		}
		if separator {
			b.WriteByte('/')
		}
		b.WriteString(segmentRegex(seg))
		separator = true
	}
	b.WriteByte('$')
	return b.String()
}

// segmentRegex translates one segment, where * is any run of characters that
// are not the separator and everything else is literal.
func segmentRegex(segment string) string {
	var b strings.Builder
	for i, part := range strings.Split(segment, "*") {
		if i > 0 {
			b.WriteString(`[^/]*`)
		}
		b.WriteString(regexp.QuoteMeta(part))
	}
	return b.String()
}

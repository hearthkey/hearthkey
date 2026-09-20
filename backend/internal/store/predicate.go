package store

import (
	"fmt"
	"strings"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// keyMatchesAny returns a SQL condition that holds when column matches at
// least one allow pattern, as an OR of LIKE predicates so prefix-anchored
// patterns can use the index on secrets.key. Bind values are appended to args
// and referenced by position. An empty list yields FALSE: no patterns, no rows.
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

// keyHasPrefix returns a SQL condition that holds when column starts with the
// literal prefix. An empty prefix matches everything.
func keyHasPrefix(column, prefix string, args *[]any) string {
	if prefix == "" {
		return "TRUE"
	}
	*args = append(*args, escapeLike(prefix)+"%")
	return fmt.Sprintf(`%s LIKE $%d ESCAPE '\'`, column, len(*args))
}

// keyAfter returns a SQL condition that holds for keys strictly after the
// one a page cursor named. An empty cursor is the first page and matches
// everything. The column is collated "C", so the comparison is the byte
// order the listing is sorted by.
func keyAfter(column, after string, args *[]any) string {
	if after == "" {
		return "TRUE"
	}
	*args = append(*args, after)
	return fmt.Sprintf(`%s > $%d`, column, len(*args))
}

// escapeLike makes s match itself literally inside a LIKE pattern.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

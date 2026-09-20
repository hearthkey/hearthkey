package store

import (
	"fmt"
	"strings"
	"unicode/utf8"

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

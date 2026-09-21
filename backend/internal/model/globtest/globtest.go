// Package globtest holds the table that specifies model.MatchGlob: every
// pattern, value and verdict the matcher must give. It is a package rather
// than a table inside one test file because the same table is run against the
// SQL predicate that filters rows by environment, path and key, and the two
// implementations of one rule must never drift apart. Only test files import
// it, so it never links into the server.
package globtest

// Case is one pattern, one value, and the verdict both the Go matcher and the
// SQL predicate must give for them.
type Case struct {
	Pattern string
	Value   string
	Match   bool
}

// Cases is the table. Values are the three things a condition tests: an
// environment slug (one segment), a folder path (leading slash, no trailing
// slash) and a secret key (one segment).
var Cases = []Case{
	// A pattern with no wildcard is an exact, case-sensitive match.
	{"dev", "dev", true},
	{"dev", "prod", false},
	{"dev", "Dev", false},
	{"/jellyfin", "/jellyfin", true},
	{"/jellyfin", "/jellyfin/db", false},
	{"", "", true},
	{"", "x", false},

	// * stays inside one segment.
	{"*", "dev", true},
	{"*", "", true},
	{"*", "a/b", false},
	{"/*", "/jellyfin", true},
	{"/*", "/", true},
	{"/*", "/jellyfin/db", false},
	{"/jellyfin/*", "/jellyfin/db", true},
	{"/jellyfin/*", "/jellyfin", false},
	{"/jellyfin/*", "/jellyfin/db/host", false},
	{"*_ROOT_*", "DB_ROOT_PASSWORD", true},
	{"*_ROOT_*", "_ROOT_", true},
	{"*_ROOT_*", "ROOT", false},
	{"*_ROOT_*", "db/DB_ROOT_PASSWORD", false},
	{"DB_*", "DB_PASSWORD", true},
	{"DB_*", "DB_", true},
	{"DB_*", "API_KEY", false},
	{"a*b*c", "abc", true},
	{"a*b*c", "aXXbYYc", true},
	{"a*b*c", "aXXbYY", false},

	// ** as a whole segment crosses segments, including none at all.
	{"/jellyfin/**", "/jellyfin", true},
	{"/jellyfin/**", "/jellyfin/db", true},
	{"/jellyfin/**", "/jellyfin/db/host", true},
	{"/jellyfin/**", "/jellyfin2", false},
	{"/jellyfin/**", "/", false},
	{"/jellyfin/**", "", false},
	{"**", "dev", true},
	{"**", "a/b/c", true},
	{"**", "", true},
	{"/**", "/", true},
	{"/**", "/a/b", true},
	{"/**", "a/b", false},
	{"/a/**/b", "/a/b", true},
	{"/a/**/b", "/a/x/b", true},
	{"/a/**/b", "/a/x/y/b", true},
	{"/a/**/b", "/a/b/c", false},
	{"/a/**/b", "/a", false},
	{"/**/**", "/a/b", true},
	{"/**/db", "/db", true},

	// ** that shares its segment is two ordinary stars, so it stays inside it.
	{"a**b", "axxb", true},
	{"a**b", "ax/xb", false},
	{"/**x", "/a/bx", false},
	{"/**x", "/bx", true},

	// A trailing separator is a trailing empty segment and does not vanish.
	{"/a/**", "/a/", true},
	{"/a", "/a/", false},
	{"/a/*", "/a/", true},

	// Everything that is not a wildcard is literal, whatever it means to a
	// regular expression or to LIKE. A rule that says A.B is about the key
	// A.B, and one about a folder called 100% is about that folder.
	{"A.B", "A.B", true},
	{"A.B", "AxB", false},
	{"A+B", "A+B", true},
	{"A+B", "AAB", false},
	{"C(D)", "C(D)", true},
	{"a|b", "a|b", true},
	{"a|b", "a", false},
	{"[ab]", "[ab]", true},
	{"[ab]", "a", false},
	{"^a$", "^a$", true},
	{"^a$", "a", false},
	{`a\b`, `a\b`, true},
	{`a\b`, "ab", false},
	{"a{2}", "a{2}", true},
	{"a{2}", "aa", false},
	{"/100%/**", "/100%/db", true},
	{"/100%/**", "/100x/db", false},
	{"/a_b/**", "/a_b/c", true},
	{"/a_b/**", "/axb/c", false},
	{`/a\b/**`, `/a\b/c`, true},
	{"A*.B", "AxY.B", true},
	{"A*.B", "AxYxB", false},
}

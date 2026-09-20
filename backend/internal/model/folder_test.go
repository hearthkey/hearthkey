package model

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestNormalizePath(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
		err  error
	}{
		{"", RootPath, nil},
		{"/", RootPath, nil},
		{"//", RootPath, nil},
		{"jellyfin", "/jellyfin", nil},
		{"/jellyfin", "/jellyfin", nil},
		{"/jellyfin/", "/jellyfin", nil},
		{"jellyfin/db", "/jellyfin/db", nil},
		{"/a/b/c", "/a/b/c", nil},
		{"/dots.and-dashes", "/dots.and-dashes", nil},
		{"/a//b", "", ErrKeyEmpty},
		{"/a/*", "", ErrKeyWildcard},
		{"/a/\x00", "", ErrKeyNotText},
		{"/" + strings.Repeat("s", MaxKeyLength+1), "", ErrKeyTooLong},
		{"/" + strings.Repeat("a/", MaxFolderDepth) + "b", "", ErrFolderTooDeep},
		{"/" + strings.Repeat(strings.Repeat("s", 128)+"/", 8), "", ErrPathTooLong},
	} {
		got, err := NormalizePath(tc.in)
		if !errors.Is(err, tc.err) || (tc.err == nil && got != tc.want) {
			t.Errorf("NormalizePath(%q) = %q, %v; want %q, %v", tc.in, got, err, tc.want, tc.err)
		}
	}
	// The depth limit counts levels, and the last one that fits is accepted.
	deep := RootPath + strings.Repeat("a/", MaxFolderDepth-1) + "b"
	if got, err := NormalizePath(deep); err != nil || got != deep {
		t.Errorf("deepest allowed path: %q %v", got, err)
	}
}

func TestPathParts(t *testing.T) {
	if got := AncestorPaths("/a/b/c"); !slices.Equal(got, []string{"/", "/a", "/a/b", "/a/b/c"}) {
		t.Errorf("AncestorPaths: %v", got)
	}
	if got := AncestorPaths(RootPath); !slices.Equal(got, []string{"/"}) {
		t.Errorf("AncestorPaths(root): %v", got)
	}
	if got := PathSegments("/a/b"); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("PathSegments: %v", got)
	}
	if got := PathSegments(RootPath); got != nil {
		t.Errorf("PathSegments(root): %v", got)
	}
	for _, tc := range []struct {
		path, parent, name string
		depth              int
	}{
		{"/", "/", "", 0},
		{"/a", "/", "a", 1},
		{"/a/b", "/a", "b", 2},
		{"/a/b/c", "/a/b", "c", 3},
	} {
		if got := ParentPath(tc.path); got != tc.parent {
			t.Errorf("ParentPath(%q) = %q, want %q", tc.path, got, tc.parent)
		}
		if got := PathName(tc.path); got != tc.name {
			t.Errorf("PathName(%q) = %q, want %q", tc.path, got, tc.name)
		}
		if got := PathDepth(tc.path); got != tc.depth {
			t.Errorf("PathDepth(%q) = %d, want %d", tc.path, got, tc.depth)
		}
		if tc.path != RootPath {
			if got := JoinPath(tc.parent, tc.name); got != tc.path {
				t.Errorf("JoinPath(%q, %q) = %q", tc.parent, tc.name, got)
			}
		}
	}
}

// PathUnder and PathChildOf are the Go side of the SQL path predicates; the
// same table runs against Postgres in internal/store.
func TestPathUnderAndChildOf(t *testing.T) {
	for _, tc := range []struct {
		path, of     string
		under, child bool
	}{
		{"/", "/", true, false},
		{"/a", "/", true, true},
		{"/a/b", "/", true, false},
		{"/a", "/a", true, false},
		{"/a/b", "/a", true, true},
		{"/a/b/c", "/a", true, false},
		{"/ab", "/a", false, false},
		{"/b", "/a", false, false},
		{"/a", "/a/b", false, false},
	} {
		if got := PathUnder(tc.path, tc.of); got != tc.under {
			t.Errorf("PathUnder(%q, %q) = %v", tc.path, tc.of, got)
		}
		if got := PathChildOf(tc.path, tc.of); got != tc.child {
			t.Errorf("PathChildOf(%q, %q) = %v", tc.path, tc.of, got)
		}
	}
}

func TestParseAddress(t *testing.T) {
	for _, tc := range []struct {
		in         string
		path, key  string
		err        error
		full, name string
	}{
		{in: "KEY", path: "/", key: "KEY", full: "/KEY", name: "KEY"},
		{in: "/KEY", path: "/", key: "KEY", full: "/KEY", name: "KEY"},
		{in: "jellyfin/DB_PASSWORD", path: "/jellyfin", key: "DB_PASSWORD", full: "/jellyfin/DB_PASSWORD", name: "jellyfin/DB_PASSWORD"},
		{in: "/a/b/KEY", path: "/a/b", key: "KEY", full: "/a/b/KEY", name: "a/b/KEY"},
		{in: "/versions", path: "/", key: "versions", full: "/versions", name: "versions"},
		{in: "a/versions", path: "/a", key: "versions", full: "/a/versions", name: "a/versions"},
		{in: "", err: ErrKeyEmpty},
		{in: "a/", err: ErrKeyEmpty},
		{in: "a//KEY", err: ErrKeyEmpty},
		{in: "a/*", err: ErrKeyWildcard},
		{in: "a/" + strings.Repeat("k", MaxKeyLength+1), err: ErrKeyTooLong},
	} {
		got, err := ParseAddress(tc.in)
		if !errors.Is(err, tc.err) {
			t.Errorf("ParseAddress(%q) error = %v, want %v", tc.in, err, tc.err)
			continue
		}
		if tc.err != nil {
			continue
		}
		if got.Path != tc.path || got.Key != tc.key || got.String() != tc.full || got.Name() != tc.name {
			t.Errorf("ParseAddress(%q) = %+v (%q, %q)", tc.in, got, got.String(), got.Name())
		}
	}
	if _, err := NewAddress("/a/b", "K"); err != nil {
		t.Errorf("NewAddress: %v", err)
	}
	if _, err := NewAddress("/a", "a/b"); !errors.Is(err, ErrKeySlash) {
		t.Errorf("NewAddress with a slash in the key: %v", err)
	}
}

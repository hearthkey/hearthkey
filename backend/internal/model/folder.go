package model

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

const (
	// RootPath is the path of an environment's root folder, the one folder
	// that always exists and cannot be deleted.
	RootPath = "/"
	// PathSeparator joins a folder path to the name below it.
	PathSeparator = '/'
	// MaxPathLength bounds a folder path, in characters.
	MaxPathLength = 1024
	// MaxFolderDepth bounds how many levels a folder may sit below the root.
	MaxFolderDepth = 32
)

var (
	// ErrPathTooLong is returned for a path over MaxPathLength.
	ErrPathTooLong = apierr.New("path_too_long", fmt.Sprintf("a path must be at most %d characters", MaxPathLength)).
			With(map[string]any{"max": MaxPathLength})
	// ErrFolderTooDeep is returned for a path with more than MaxFolderDepth levels.
	ErrFolderTooDeep = apierr.New("folder_too_deep", fmt.Sprintf("a folder must be at most %d levels below the root", MaxFolderDepth)).
				With(map[string]any{"max": MaxFolderDepth})
)

// Folder is one level of a project's tree, which every environment of the
// project shares. A secret row names its folder and its environment; the
// project is reached through the folder.
type Folder struct {
	ID        uuid.UUID `json:"id"`
	ProjectID uuid.UUID `json:"projectId"`
	// ParentID is nil only for the root.
	ParentID *uuid.UUID `json:"parentId"`
	// Name is one segment, empty only for the root.
	Name string `json:"name"`
	// Path is the materialised absolute path: "/", "/jellyfin", "/jellyfin/db".
	Path        string `json:"path"`
	Description string `json:"description"`
	// DeletedAt is set by a soft delete, which frees the path.
	DeletedAt *time.Time `json:"deletedAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// IsRoot reports whether f is a project's root folder.
func (f Folder) IsRoot() bool { return f.ParentID == nil }

// CheckFolderName applies the rules on a folder name that no policy can turn
// off, the same set CheckKey applies to a key: a name is one segment, so it
// may not hold the separator either. The key policy's configurable checks are
// KeyPolicy.ValidateFolderName.
func CheckFolderName(name string) error { return CheckKey(name) }

// ValidateFolderName checks a folder name for a write: the fixed rules, then
// the policy's checks over the one segment. Warn-level findings are accepted
// silently, as they are for allow patterns: a folder is named by whoever
// writes into it and there is nothing to acknowledge a warning with.
func (p KeyPolicy) ValidateFolderName(name string) error {
	if err := CheckFolderName(name); err != nil {
		return err
	}
	_, err := p.run(name, modeFolder)
	return err
}

// NormalizePath reads a folder path from a caller: the leading slash is
// optional and trailing slashes are ignored, so "jellyfin/db", "/jellyfin/db"
// and "/jellyfin/db/" are one path. An empty path is the root. Every segment
// is checked with CheckFolderName, and the result obeys the length and depth
// limits the folders_path_format constraint enforces.
func NormalizePath(path string) (string, error) {
	return normalizePath(strings.TrimRight(path, string(PathSeparator)))
}

// normalizePath validates an exact path: no trailing separator, no empty
// segment, leading separator optional.
func normalizePath(path string) (string, error) {
	if path == "" {
		return RootPath, nil
	}
	if path[0] != PathSeparator {
		path = string(PathSeparator) + path
	}
	segments := strings.Split(path[1:], string(PathSeparator))
	for _, segment := range segments {
		if err := CheckFolderName(segment); err != nil {
			return "", err
		}
	}
	if len(segments) > MaxFolderDepth {
		return "", ErrFolderTooDeep
	}
	if utf8.RuneCountInString(path) > MaxPathLength {
		return "", ErrPathTooLong
	}
	return path, nil
}

// PathSegments lists the folder names a path is made of, outermost first.
// The root has none.
func PathSegments(path string) []string {
	if path == RootPath {
		return nil
	}
	return strings.Split(strings.TrimPrefix(path, string(PathSeparator)), string(PathSeparator))
}

// PathDepth is how many levels a path sits below the root; the root is 0.
func PathDepth(path string) int {
	if path == RootPath {
		return 0
	}
	return strings.Count(path, string(PathSeparator))
}

// ParentPath is the path of the folder above, and the root's own path for the
// root.
func ParentPath(path string) string {
	i := strings.LastIndexByte(path, PathSeparator)
	if i <= 0 {
		return RootPath
	}
	return path[:i]
}

// PathName is the last segment of a path: a folder's name. Empty for the root.
func PathName(path string) string {
	if path == RootPath {
		return ""
	}
	return path[strings.LastIndexByte(path, PathSeparator)+1:]
}

// JoinPath is the path of the folder called name inside parent.
func JoinPath(parent, name string) string {
	if parent == RootPath {
		return RootPath + name
	}
	return parent + string(PathSeparator) + name
}

// AncestorPaths lists every level of a path from the root down to the path
// itself: "/a/b" is "/", "/a", "/a/b". It is what a write walks to find the
// first missing folder.
func AncestorPaths(path string) []string {
	out := []string{RootPath}
	if path == RootPath {
		return out
	}
	for i, r := range path {
		if i > 0 && r == PathSeparator {
			out = append(out, path[:i])
		}
	}
	return append(out, path)
}

// PathUnder reports whether path is root or a folder below it. It is the Go
// side of the subtree predicate in internal/store; one table-driven test runs
// both.
func PathUnder(path, root string) bool {
	if path == root {
		return true
	}
	if root == RootPath {
		return strings.HasPrefix(path, RootPath)
	}
	return strings.HasPrefix(path, root+string(PathSeparator))
}

// PathChildOf reports whether path is a direct child of parent. It is the Go
// side of the children predicate in internal/store.
func PathChildOf(path, parent string) bool {
	return path != parent && PathUnder(path, parent) && ParentPath(path) == parent
}

// OverviewFolder is one child folder row of the overview: which folder, and
// nothing it holds.
type OverviewFolder struct {
	ID          uuid.UUID
	Name        string
	Description string
}

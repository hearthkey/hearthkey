package authz

import (
	"go/build"
	"path/filepath"
	"strings"
	"testing"
)

const modulePath = "github.com/hearthkey/hearthkey-backend/"

// The permission engine is the specification everything else is checked
// against, so it stays a library: no HTTP, no database, no store. Anything it
// needs from a request is passed in.
func TestNoHTTPOrDatabaseImports(t *testing.T) {
	forbidden := []string{"net/http", "github.com/jackc/pgx", modulePath + "internal/store"}
	seen := map[string]bool{}
	var walk func(dir, from string)
	walk = func(dir, from string) {
		pkg, err := build.ImportDir(dir, 0)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		for _, path := range pkg.Imports {
			for _, bad := range forbidden {
				if path == bad || strings.HasPrefix(path, bad+"/") {
					t.Errorf("%s imports %s", from, path)
				}
			}
			if !strings.HasPrefix(path, modulePath) || seen[path] {
				continue
			}
			seen[path] = true
			walk(filepath.Join("..", "..", strings.TrimPrefix(path, modulePath)), path)
		}
	}
	walk(".", modulePath+"internal/authz")
	// The walk is only worth anything if it followed the module's own
	// packages: these two are what this one is built on.
	for _, path := range []string{modulePath + "internal/model", modulePath + "internal/apierr"} {
		if !seen[path] {
			t.Errorf("the walk never reached %s", path)
		}
	}
}

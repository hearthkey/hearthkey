package ee

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/hearthkey/hearthkey/backend"

// The open code must build, and mean the same, without the enterprise tree:
// it defines the interfaces and ee/ plugs into them. So no package outside
// ee/ imports one inside it, test files included, with the one exception of
// the server's entry point, which is where the enterprise implementations are
// wired into the seams.
func TestNoOpenPackageImportsEE(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(root, "cmd", "hearthkey-server")
	files := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch {
			case path == filepath.Join(root, "ee"), path == allowed:
				return filepath.SkipDir
			case path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "testdata"):
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		files++
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			if p == modulePath+"/ee" || strings.HasPrefix(p, modulePath+"/ee/") {
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s imports %s; only cmd/hearthkey-server may import the enterprise tree", rel, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// The walk is only worth anything if it read the open code.
	if files < 100 {
		t.Fatalf("the walk read only %d Go files outside ee/", files)
	}
	if _, err := os.Stat(filepath.Join(root, "internal", "server", "server.go")); err != nil {
		t.Fatalf("the walk did not start at the module root: %v", err)
	}
}

// The enterprise tree carries its own licence, and the contribution rules
// that go with it are written down where a contributor looks.
func TestLicenceAndContributionRulesArePresent(t *testing.T) {
	if b, err := os.ReadFile("LICENSE"); err != nil || !strings.Contains(string(b), "All rights reserved") {
		t.Errorf("ee/LICENSE is missing or is not the proprietary notice: %v", err)
	}
	b, err := os.ReadFile(filepath.Join("..", "CONTRIBUTING.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "contributor licence agreement") {
		t.Error("CONTRIBUTING.md does not say that contributions to ee/ need a signed contributor licence agreement")
	}
}

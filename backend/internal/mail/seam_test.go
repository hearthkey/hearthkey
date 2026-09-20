package mail

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// Mail leaves the server through Mailer and nowhere else: nothing outside
// this package may reach for the transport, and a link is built from the
// configured public URL rather than from whatever a request claimed its host
// was. Both are structural, so they are checked rather than remembered.
func TestNothingOutsideThisPackageSends(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && (d.Name() == ".git" || d.Name() == "dist"):
			return fs.SkipDir
		case d.IsDir() && filepath.Base(filepath.Dir(path)) == "internal" && d.Name() == "mail":
			// This package is the seam itself.
			return fs.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, ".go"):
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range file.Imports {
			if imp.Path.Value == `"net/smtp"` {
				t.Errorf("%s imports net/smtp: mail goes through mail.Mailer", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// The link builder takes a token and nothing else, so no caller can hand
	// it a host from a request.
	for _, method := range []string{"Invitation", "PasswordReset", "EmailConfirm"} {
		if !hasOneStringParameter(t, method) {
			t.Errorf("Links.%s takes something other than one token", method)
		}
	}
}

// hasOneStringParameter reports whether the named method of Links takes
// exactly one string.
func hasOneStringParameter(t *testing.T, method string) bool {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "links.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || fn.Name.Name != method {
			continue
		}
		params := fn.Type.Params.List
		if len(params) != 1 || len(params[0].Names) != 1 {
			return false
		}
		ident, ok := params[0].Type.(*ast.Ident)
		return ok && ident.Name == "string"
	}
	t.Errorf("Links has no method %s", method)
	return false
}

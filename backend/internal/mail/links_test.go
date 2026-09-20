package mail

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestLinks(t *testing.T) {
	l := NewLinks("https://hearthkey.example/")
	if got := l.Invitation("hki_abc"); got != "https://hearthkey.example/invite/hki_abc" {
		t.Errorf("invitation: %q", got)
	}
	if got := l.PasswordReset("hkr_abc"); got != "https://hearthkey.example/reset-password/hkr_abc" {
		t.Errorf("password reset: %q", got)
	}
	if got := l.EmailConfirm("hke_abc"); got != "https://hearthkey.example/account/email/confirm/hke_abc" {
		t.Errorf("email confirm: %q", got)
	}

	// With no public URL configured, a link is a path only: some other
	// caller (the browser's own origin, for instance) makes it absolute.
	// It is never built from a request either way.
	none := NewLinks("")
	if got := none.Invitation("hki_abc"); got != "/invite/hki_abc" {
		t.Errorf("no base: %q", got)
	}
}

// TestLinksTakeNoRequest is the type-level half of the acceptance
// criterion "a request with a forged Host header cannot influence any
// link": every exported method of Links takes only strings, so there is
// no request parameter for a forged header to reach.
func TestLinksTakeNoRequest(t *testing.T) {
	typ := reflect.TypeOf(Links{})
	if typ.NumMethod() == 0 {
		t.Fatal("Links has no exported methods to check")
	}
	for i := 0; i < typ.NumMethod(); i++ {
		m := typ.Method(i)
		for j := 1; j < m.Type.NumIn(); j++ { // index 0 is the receiver
			if in := m.Type.In(j); in.Kind() != reflect.String {
				t.Errorf("Links.%s takes a %s, not a string", m.Name, in)
			}
		}
	}
}

// hostHeaderRead matches a read of a request's Host field through the
// receiver name every handler in this repository uses for *http.Request.
var hostHeaderRead = regexp.MustCompile(`\br\.Host\b`)

// requestHostAllowed is the one place in the repository that reads a
// request's Host header today, and why it is not a link: the same-site
// check compares it with the browser's own Origin (see requestOrigin in
// internal/server/cookie.go) and never builds a URL from it. Nothing else
// may be added here — a link comes only from mail.Links, built from
// HEARTHKEY_PUBLIC_URL, never from a request.
var requestHostAllowed = map[string]bool{
	"server/cookie.go": true,
}

// TestRequestHostNeverBuildsALink is the repository-wide half of the same
// acceptance criterion: it greps internal/ for r.Host so that code built
// from a forged Host header fails this test, however it is written or
// where it lands, rather than relying on every future task to remember.
func TestRequestHostNeverBuildsALink(t *testing.T) {
	root := ".." // internal/, from internal/mail
	if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		// Only production code can build a link; a _test.go file's own
		// fixtures (and this file's comments, which must say "r.Host" to
		// explain themselves) are not in scope.
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if requestHostAllowed[rel] {
			return nil
		}
		src, err := os.ReadFile(path) //nolint:gosec // path is from walking this repository's own internal/ tree
		if err != nil {
			return err
		}
		if hostHeaderRead.Match(src) {
			t.Errorf("%s reads r.Host; a link must come from mail.Links, never a request", rel)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

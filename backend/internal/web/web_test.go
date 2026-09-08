package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var fakeUI = fstest.MapFS{
	"index.html":         {Data: []byte("<html>app</html>")},
	"VERSION":            {Data: []byte("1.2.3\n")},
	"favicon.svg":        {Data: []byte("<svg/>")},
	"assets/index-a1.js": {Data: []byte("console.log(1)")},
}

func get(t *testing.T, h http.Handler, method, target string) *http.Response {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec.Result()
}

func body(t *testing.T, res *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestVersion(t *testing.T) {
	if got := Version(nil); got != "none" {
		t.Fatalf("nil: %q", got)
	}
	if got := Version(fakeUI); got != "1.2.3" {
		t.Fatalf("fake: %q", got)
	}
	if got := Version(fstest.MapFS{"index.html": {}}); got != "unknown" {
		t.Fatalf("missing: %q", got)
	}
}

func TestHandlerServesAssetsWithCacheHeaders(t *testing.T) {
	h := Handler(fakeUI)
	res := get(t, h, http.MethodGet, "/assets/index-a1.js")
	if res.StatusCode != 200 || body(t, res) != "console.log(1)" {
		t.Fatalf("asset: %d", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("asset cache-control %q", cc)
	}
	res = get(t, h, http.MethodGet, "/favicon.svg")
	if cc := res.Header.Get("Cache-Control"); cc != "public, max-age=3600" {
		t.Fatalf("favicon cache-control %q", cc)
	}
}

func TestHandlerFallsBackToIndex(t *testing.T) {
	h := Handler(fakeUI)
	for _, p := range []string{"/", "/index.html", "/projects/abc/secrets", "/assets/", "/assets/missing.js"} {
		res := get(t, h, http.MethodGet, p)
		if res.StatusCode != 200 || body(t, res) != "<html>app</html>" {
			t.Fatalf("%s: status %d", p, res.StatusCode)
		}
		if cc := res.Header.Get("Cache-Control"); cc != "no-cache" {
			t.Fatalf("%s: cache-control %q", p, cc)
		}
	}
}

func TestHandlerRejectsWrites(t *testing.T) {
	for _, h := range []http.Handler{Handler(fakeUI), Handler(nil)} {
		if res := get(t, h, http.MethodPost, "/"); res.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("status %d", res.StatusCode)
		}
	}
}

func TestStubWhenNoUI(t *testing.T) {
	for _, h := range []http.Handler{Handler(nil), Handler(fstest.MapFS{})} {
		res := get(t, h, http.MethodGet, "/anything")
		if res.StatusCode != 200 || !strings.Contains(body(t, res), "does not include the web UI") {
			t.Fatalf("stub not served: %d", res.StatusCode)
		}
	}
}

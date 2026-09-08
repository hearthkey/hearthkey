// Package web serves the built frontend from the binary.
//
// The frontend is developed in a separate repository (hearthkey/hearthkey-frontend)
// and released as a tarball of its Vite build. `make ui` unpacks the pinned
// release into dist/ before `go build`, and go:embed picks it up. When dist/
// holds no index.html, the server serves a small placeholder page instead, so
// backend-only builds keep working.
package web

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed all:dist
var embedded embed.FS

//go:embed stub.html
var stubHTML []byte

// Bundled returns the embedded UI, or false if this binary was built without one.
func Bundled() (fs.FS, bool) {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		return nil, false
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil, false
	}
	return sub, true
}

// Version reads the VERSION file the release tarball carries. It returns
// "none" for a nil filesystem and "unknown" when the file is absent.
func Version(fsys fs.FS) string {
	if fsys == nil {
		return "none"
	}
	b, err := fs.ReadFile(fsys, "VERSION")
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(b))
}

// Handler serves a single-page app from fsys: real files as-is with cache
// headers, everything else as index.html. A nil fsys serves the placeholder.
func Handler(fsys fs.FS) http.Handler {
	if fsys == nil {
		return page(stubHTML)
	}
	index, err := fs.ReadFile(fsys, "index.html")
	if err != nil {
		return page(stubHTML)
	}
	files := http.FileServerFS(fsys)
	fallback := page(index)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if p != "" && p != "index.html" {
			if st, err := fs.Stat(fsys, p); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, "assets/") {
					// Vite content-hashes everything under assets/.
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "public, max-age=3600")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		fallback.ServeHTTP(w, r)
	})
}

// page serves one HTML document for any path, uncached so deploys take effect on reload.
func page(html []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(html))
	})
}

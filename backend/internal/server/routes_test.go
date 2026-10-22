package server

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey/backend/internal/config"
)

// The README's route table is what a client is written from, so it must name
// every route the router serves and no others. The table writes a project
// route's common prefix as "…" and a secret's address as "{path}/{key}",
// which is the chi wildcard; both are resolved here rather than in the prose.
func TestREADMEDocumentsEveryRoute(t *testing.T) {
	served := servedRoutes(t)
	documented := readmeRoutes(t)

	for _, route := range served {
		if !matchedBy(documented, route) {
			t.Errorf("%s is served but missing from the README's route table", route)
		}
	}
	for _, row := range documented {
		if !matches(served, row) {
			t.Errorf("%s is in the README's route table but no route serves it", row)
		}
	}
}

// servedRoute is one method and path the router registers, without the
// /api/v1 prefix every API route carries.
type servedRoute struct{ method, route string }

func (s servedRoute) String() string { return s.method + " " + s.route }

// documentedRoute is one method and path from the README. Suffix says the path
// was written with a leading "…", so it stands for the end of a route rather
// than the whole of it.
type documentedRoute struct {
	method string
	path   string
	suffix bool
}

func (d documentedRoute) String() string {
	if d.suffix {
		return d.method + " …" + d.path
	}
	return d.method + " " + d.path
}

// servedRoutes walks the chi tree for the API routes. /healthz and /readyz sit
// outside the prefix and are described in the section's prose.
func servedRoutes(t *testing.T) []servedRoute {
	t.Helper()
	h := New(config.Config{}, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{})
	routes, ok := h.(chi.Routes)
	if !ok {
		t.Fatalf("the handler is a %T, not a chi router", h)
	}
	var served []servedRoute
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if after, found := strings.CutPrefix(route, "/api/v1"); found {
			served = append(served, servedRoute{method, after})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(served) < 100 {
		t.Fatalf("the walk found only %d API routes", len(served))
	}
	return served
}

// readmeRoutes reads the first column of every route table: the one under API
// and the one under Organizations. A cell is a list of methods and one path: "GET · PATCH · DELETE …/roles/{slug}".
func readmeRoutes(t *testing.T) []documentedRoute {
	t.Helper()
	readme, err := os.ReadFile("../../README.md") //nolint:gosec // a path from this test, not from input
	if err != nil {
		t.Fatal(err)
	}
	var out []documentedRoute
	inTable := false
	for _, line := range strings.Split(string(readme), "\n") {
		switch {
		case strings.HasPrefix(line, "| Method and path | Who |"):
			inTable = true
			continue
		case !inTable:
			continue
		case !strings.HasPrefix(line, "|"):
			inTable = false
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		cell := strings.Trim(strings.TrimSpace(cells[0]), "`")
		if cell == "" || strings.HasPrefix(cell, "-") {
			continue
		}
		parts := strings.Split(cell, " · ")
		last := parts[len(parts)-1]
		method, path, ok := strings.Cut(last, " ")
		if !ok {
			t.Fatalf("route cell %q names no path", cell)
		}
		suffix := strings.HasPrefix(path, "…")
		path = canonicalRoute(strings.TrimPrefix(path, "…"))
		methods := append([]string{}, parts[:len(parts)-1]...)
		for _, m := range append(methods, method) {
			out = append(out, documentedRoute{method: strings.TrimSpace(m), path: path, suffix: suffix})
		}
	}
	if len(out) == 0 {
		t.Fatal("no route rows under a route table header")
	}
	return out
}

// canonicalRoute rewrites the README's way of writing a secret's address into
// the chi wildcard the router registers. The history sub-resource is part of
// the same route: the server looks for the "/versions" suffix itself.
func canonicalRoute(path string) string {
	path = strings.ReplaceAll(path, "{path}/{key}/versions", "*")
	return strings.ReplaceAll(path, "{path}/{key}", "*")
}

func matchedBy(documented []documentedRoute, served servedRoute) bool {
	for _, d := range documented {
		if d.method != served.method {
			continue
		}
		if d.path == served.route || (d.suffix && strings.HasSuffix(served.route, d.path)) {
			return true
		}
	}
	return false
}

func matches(served []servedRoute, d documentedRoute) bool {
	for _, s := range served {
		if matchedBy([]documentedRoute{d}, s) {
			return true
		}
	}
	return false
}

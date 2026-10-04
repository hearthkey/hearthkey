package server

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/server"
)

// The README's enterprise route table is what a client is written from, so it
// must name every route these handlers mount and no others: every route the
// server serves with them that it does not serve without. The open table is
// held to the open router by the open server's own test.
func TestREADMEDocumentsEveryOrganizationRoute(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	open := walk(t, server.New(config.Config{}, nil, nil, log, server.Options{}))
	var served []string
	for _, r := range walk(t, server.New(config.Config{}, nil, nil, log, server.Options{Extensions: []server.Extension{New(nil, nil, log)}})) {
		if !slices.Contains(open, r) {
			served = append(served, r)
		}
	}
	if len(served) == 0 {
		t.Fatal("the walk found no enterprise routes")
	}
	documented := enterpriseRoutes(t)
	for _, r := range served {
		if !slices.Contains(documented, r) {
			t.Errorf("%s is served but missing from the README's enterprise route table", r)
		}
	}
	for _, r := range documented {
		if !slices.Contains(served, r) {
			t.Errorf("%s is in the README's enterprise route table but nothing serves it", r)
		}
	}
}

// walk lists the API routes a handler serves, as "METHOD /path" below /api/v1.
func walk(t *testing.T, h http.Handler) []string {
	t.Helper()
	routes, ok := h.(chi.Routes)
	if !ok {
		t.Fatalf("the handler is a %T, not a chi router", h)
	}
	var out []string
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if after, found := strings.CutPrefix(route, "/api/v1"); found {
			out = append(out, method+" "+after)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// enterpriseRoutes reads the first column of the table under Organizations. A
// cell is a list of methods and one path: "GET · PATCH /organizations/{org}".
func enterpriseRoutes(t *testing.T) []string {
	t.Helper()
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	inTable := false
	for _, line := range strings.Split(string(readme), "\n") {
		switch {
		case strings.HasPrefix(line, "| Method and path (enterprise) | Who |"):
			inTable = true
			continue
		case !inTable:
			continue
		case !strings.HasPrefix(line, "|"):
			return out
		}
		cell := strings.Trim(strings.TrimSpace(strings.Split(strings.Trim(line, "|"), "|")[0]), "`")
		if cell == "" || strings.HasPrefix(cell, "-") {
			continue
		}
		parts := strings.Split(cell, " · ")
		method, path, ok := strings.Cut(parts[len(parts)-1], " ")
		if !ok {
			t.Fatalf("route cell %q names no path", cell)
		}
		for _, m := range append(parts[:len(parts)-1], method) {
			out = append(out, strings.TrimSpace(m)+" "+path)
		}
	}
	if len(out) == 0 {
		t.Fatal("no enterprise route table in README.md")
	}
	return out
}

package server

import (
	"os"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"

	// The permission engine registers its codes like any other package, and
	// the table must name them; it is linked here until a route asks it
	// something.
	_ "github.com/hearthkey/hearthkey-backend/internal/authz"
)

// The README's code table is the contract clients copy, so it must name
// every registered code and no others. Every package that defines codes is
// linked into this one, so the registry is complete here.
func TestREADMEDocumentsEveryCode(t *testing.T) {
	documented := readmeCodes(t)
	registered := map[string]bool{}
	for _, code := range apierr.Codes() {
		registered[code] = true
		if !documented[code] {
			t.Errorf("code %q is registered but missing from the README table", code)
		}
	}
	for code := range documented {
		if !registered[code] {
			t.Errorf("code %q is in the README table but registered nowhere", code)
		}
	}
	if len(documented) != len(registered) {
		t.Errorf("README documents %d codes, %d are registered", len(documented), len(registered))
	}
}

// readmeCodes reads the Code column of the table under Conventions.
func readmeCodes(t *testing.T) map[string]bool {
	t.Helper()
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	codes, inTable := map[string]bool{}, false
	for _, line := range strings.Split(string(readme), "\n") {
		switch {
		case strings.HasPrefix(line, "| Status | Code |"):
			inTable = true
		case !inTable:
		case !strings.HasPrefix(line, "|"):
			return codes
		default:
			cells := strings.Split(strings.Trim(line, "|"), "|")
			if len(cells) < 2 {
				t.Fatalf("malformed table row %q", line)
			}
			if code := strings.Trim(strings.TrimSpace(cells[1]), "`"); code != "" && code != "Code" && !strings.HasPrefix(code, "-") {
				if codes[code] {
					t.Errorf("code %q is documented twice", code)
				}
				codes[code] = true
			}
		}
	}
	return codes
}

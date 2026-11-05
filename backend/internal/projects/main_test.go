package projects

import (
	"os"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

// TestMain drops the tests' databases once they have all finished.
func TestMain(m *testing.M) { os.Exit(testdb.Main(m)) }

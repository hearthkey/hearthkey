// Package version holds build information injected at link time.
package version

import "runtime"

// Set with -ldflags "-X github.com/hearthkey/hearthkey-backend/internal/version.Version=..." (see the root Makefile).
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// GoVersion is the toolchain the binary was built with.
func GoVersion() string { return runtime.Version() }

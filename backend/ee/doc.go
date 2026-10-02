// Package ee is the root of the enterprise tree. Everything under ee/ is
// proprietary, under ee/LICENSE rather than the licence of the rest of the
// repository, and contributions to it need a signed contributor licence
// agreement (see CONTRIBUTING.md).
//
// The dependency runs one way: ee/ imports the open packages, and no package
// outside ee/ imports ee/. The open code defines the interfaces a licensed
// feature plugs into, with community implementations that answer no to every
// licensed question, and cmd/hearthkey-server is the one place that wires the
// enterprise implementations in. imports_test.go holds the rule.
//
// One build carries both halves; the licence an instance holds, not the
// build, decides what runs.
package ee

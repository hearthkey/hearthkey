// Package telemetry is the seam product telemetry goes through. The default
// reporter discards everything and the server then makes no outbound
// request of its own. The only event today is a version ping at start-up;
// the log reporter prints exactly the payload an HTTP reporter would send,
// so an operator can see what opting in would share before there is
// anything to opt in to.
package telemetry

import (
	"context"
	"encoding/json"
	"log/slog"
	"runtime"

	"github.com/hearthkey/hearthkey-backend/internal/version"
)

// Event is one telemetry payload. The JSON field names are the wire
// format and are documented in the README; do not add a field without
// documenting it there.
type Event struct {
	// Event names the event; the only value so far is "version_ping".
	Event string `json:"event"`
	// Version is the server's build version.
	Version string `json:"version"`
	// OS and Arch are the Go runtime's GOOS and GOARCH.
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

// VersionPing is the start-up event: which build runs on what.
func VersionPing() Event {
	return Event{Event: "version_ping", Version: version.Version, OS: runtime.GOOS, Arch: runtime.GOARCH}
}

// Reporter receives events. A reporter must not block start-up or fail
// the server; it reports its own problems and returns.
type Reporter interface {
	Report(ctx context.Context, e Event)
}

// New returns the reporter for a HEARTHKEY_TELEMETRY mode: "log" prints
// payloads, anything else discards them.
func New(mode string, log *slog.Logger) Reporter {
	if mode == "log" {
		return &LogReporter{log: log}
	}
	return Noop{}
}

// Noop discards events. It is the default.
type Noop struct{}

// Report does nothing.
func (Noop) Report(context.Context, Event) {}

// LogReporter writes each event's JSON payload to the log.
type LogReporter struct {
	log *slog.Logger
}

// Report logs the payload as it would be sent.
func (r *LogReporter) Report(ctx context.Context, e Event) {
	payload, err := json.Marshal(e)
	if err != nil {
		r.log.WarnContext(ctx, "telemetry payload", "err", err)
		return
	}
	r.log.InfoContext(ctx, "telemetry", "event", e.Event, "payload", string(payload))
}

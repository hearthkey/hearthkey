package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestVersionPingPayload(t *testing.T) {
	var buf bytes.Buffer
	r := New("log", slog.New(slog.NewTextHandler(&buf, nil)))
	if _, ok := r.(*LogReporter); !ok {
		t.Fatalf("mode log gave %T", r)
	}
	r.Report(context.Background(), VersionPing())
	line := buf.String()
	if !strings.Contains(line, "msg=telemetry") || !strings.Contains(line, "event=version_ping") {
		t.Fatalf("line %q", line)
	}
	// The text handler quotes the JSON payload; unquote it before parsing.
	_, quoted, _ := strings.Cut(line, "payload=")
	payload, err := strconv.Unquote(strings.TrimSpace(quoted))
	if err != nil {
		t.Fatalf("payload %q: %v", quoted, err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(payload), &got); err != nil {
		t.Fatalf("payload %q: %v", payload, err)
	}
	// Exactly the documented fields, nothing else.
	if len(got) != 4 || got["event"] != "version_ping" || got["version"] != "dev" || got["os"] != runtime.GOOS || got["arch"] != runtime.GOARCH {
		t.Fatalf("payload %v", got)
	}
}

func TestNoopIsDefault(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	for _, mode := range []string{"off", "", "http"} {
		r := New(mode, log)
		if _, ok := r.(Noop); !ok {
			t.Errorf("mode %q gave %T", mode, r)
		}
		r.Report(context.Background(), VersionPing())
	}
	if buf.Len() != 0 {
		t.Fatalf("noop logged: %q", buf.String())
	}
}

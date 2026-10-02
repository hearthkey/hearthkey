package metrics

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// The repository's rule is that an instrument is three things at once: the
// package, the README's table and the Grafana dashboard in deploy/. This walks
// a real scrape and holds the three together.
//
// A new counter needs a line in recordOneOfEach below, because a counter with
// no sample is not in a scrape at all; a new gauge needs one in fakeCounts.
func TestEveryInstrumentIsInTheREADMEAndTheDashboard(t *testing.T) {
	scraped := scrapeNames(t)
	readme := readFile(t, "../../README.md")
	dashboard := readFile(t, "../../deploy/metrics/grafana/hearthkey.json")
	table := metricsTable(t, readme)

	for _, name := range scraped {
		if !strings.Contains(table, "`"+name+"`") {
			t.Errorf("%s is registered but missing from the README's metrics table", name)
		}
		if !mentions(dashboard, name) {
			t.Errorf("%s is registered but no panel in deploy/metrics/grafana/hearthkey.json reads it", name)
		}
	}
	for _, name := range tableNames(table) {
		if !mentions(dashboard, name) {
			t.Errorf("the README's metrics table names %s, which no panel reads", name)
		}
		// The pool gauges need a live pool, which this scrape has none of;
		// TestPoolGauges registers them against a real one.
		if strings.HasPrefix(name, "hearthkey_db_pool") {
			continue
		}
		if !contains(scraped, name) {
			t.Errorf("the README's metrics table names %s, which nothing registers", name)
		}
	}
	// The listener the metrics are served on is a setting like any other, so
	// it is in .env.example beside internal/config.
	if !strings.Contains(readFile(t, "../../.env.example"), "HEARTHKEY_METRICS_ADDR") {
		t.Error(".env.example does not document HEARTHKEY_METRICS_ADDR")
	}
}

// scrapeNames records one sample of every instrument and returns the
// hearthkey_ metric names a scrape then carries, a histogram or a counter
// under its base name.
func scrapeNames(t *testing.T) []string {
	t.Helper()
	m, err := New(nil, fakeCounts{byStatus: map[model.UserStatus]int{model.UserActive: 1}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })
	recordOneOfEach(m)

	seen := map[string]bool{}
	for _, line := range strings.Split(scrape(t, m), "\n") {
		if !strings.HasPrefix(line, "hearthkey_") {
			continue
		}
		name, _, _ := strings.Cut(line, "{")
		name, _, _ = strings.Cut(name, " ")
		for _, suffix := range []string{"_bucket", "_sum", "_count"} {
			if base := strings.TrimSuffix(name, suffix); base != name && seen[base+"_bucket"] {
				name = base
			}
		}
		seen[name] = true
	}
	// A histogram's own base name is only reachable from its _bucket series,
	// which the loop above saw first.
	for name := range seen {
		if base := strings.TrimSuffix(name, "_bucket"); base != name {
			delete(seen, name)
			delete(seen, base+"_sum")
			delete(seen, base+"_count")
			seen[base] = true
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// recordOneOfEach puts a sample through every counter the package exposes, so
// that the scrape carries them all.
func recordOneOfEach(m *Metrics) {
	m.RecordMailAttempt("invitation", "sent")
	m.RecordPhotoUpload("stored")
	m.RecordMFAAttempt("otp", "accepted")
	m.RecordInvitation("issued")
	m.RecordResetLink("issued")
	m.RecordPermissionDecision("secrets", "readValue", "allowed")
	m.RecordPermissionResolution(0.001, false)
	m.RecordLicenseCheckIn("ok")
}

// metricsTable is the body of the README's metrics table.
func metricsTable(t *testing.T, readme string) string {
	t.Helper()
	var b strings.Builder
	in := false
	for _, line := range strings.Split(readme, "\n") {
		switch {
		case strings.HasPrefix(line, "| Metric | Labels |"):
			in = true
		case !in:
		case !strings.HasPrefix(line, "|"):
			return b.String()
		default:
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	if b.Len() == 0 {
		t.Fatal("no metrics table in README.md")
	}
	return b.String()
}

// tableNames is every hearthkey_ name the table mentions, in its Metric column
// or in the prose of a row.
func tableNames(table string) []string {
	seen := map[string]bool{}
	for _, part := range strings.Split(table, "`") {
		if strings.HasPrefix(part, "hearthkey_") {
			seen[part] = true
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// mentions reports whether text names this metric: the name itself, or a
// histogram's _bucket, _sum or _count series, and not merely a longer name
// that starts the same way.
func mentions(text, name string) bool {
	for _, want := range []string{name, name + "_bucket", name + "_sum", name + "_count"} {
		for at := 0; ; {
			i := strings.Index(text[at:], want)
			if i < 0 {
				break
			}
			end := at + i + len(want)
			if end == len(text) || !wordByte(text[end]) {
				return true
			}
			at += i + len(want)
		}
	}
	return false
}

func wordByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	}
	return b == '_'
}

func contains(list []string, want string) bool {
	for _, name := range list {
		if name == want {
			return true
		}
	}
	return false
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // a path from this test, not from input
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

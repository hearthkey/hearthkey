package mail

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fixedExpiry is used by every golden file so they do not depend on where
// or when the test runs.
var fixedExpiry = time.Date(2026, 9, 21, 15, 4, 0, 0, time.UTC)

// TestTemplatesMatchGoldenFiles renders each of the seven templates with
// fixed sample parameters and compares the result byte for byte with
// testdata/<name>.golden.
func TestTemplatesMatchGoldenFiles(t *testing.T) {
	for _, tc := range []struct {
		name string
		tmpl Template
	}{
		{"invitation", InvitationParams{
			InviterName: "Erik Steinke",
			Link:        "https://hearthkey.example/invite/hki_abc123",
			ExpiresAt:   fixedExpiry,
		}},
		{"password_reset", PasswordResetParams{
			Link:      "https://hearthkey.example/reset-password/hkr_abc123",
			ExpiresAt: fixedExpiry,
		}},
		{"email_confirm", EmailConfirmParams{
			Link:      "https://hearthkey.example/account/email/confirm/hke_abc123",
			ExpiresAt: fixedExpiry,
		}},
		{"password_changed", PasswordChangedParams{}},
		{"email_change_requested", EmailChangeRequestedParams{NewEmail: "new@example.com"}},
		{"email_changed", EmailChangedParams{NewEmail: "new@example.com"}},
		{"mfa_reset", MFAResetParams{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.tmpl.Name(); got != tc.name {
				t.Fatalf("Name() = %q, want %q", got, tc.name)
			}
			msg := tc.tmpl.Render()
			got := "Subject: " + msg.Subject + "\n\n" + msg.Text
			want, err := os.ReadFile(filepath.Join("testdata", tc.name+".golden"))
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("%s:\ngot:\n%s\nwant:\n%s", tc.name, got, want)
			}
		})
	}
}

// TestNoticesCarryNoLink is the acceptance criterion directly: none of the
// four notices ever contains a link, however their params are filled in.
func TestNoticesCarryNoLink(t *testing.T) {
	for _, tmpl := range []Template{
		PasswordChangedParams{},
		EmailChangeRequestedParams{NewEmail: "new@example.com"},
		EmailChangedParams{NewEmail: "new@example.com"},
		MFAResetParams{},
	} {
		msg := tmpl.Render()
		if strings.Contains(msg.Subject, "http") || strings.Contains(msg.Text, "http") {
			t.Errorf("%s contains a link:\n%s\n%s", tmpl.Name(), msg.Subject, msg.Text)
		}
	}
}

// TestTemplatesCarryAtMostOneLink covers the templates that do carry one.
func TestTemplatesCarryAtMostOneLink(t *testing.T) {
	for _, tmpl := range []Template{
		InvitationParams{InviterName: "Erik", Link: "https://hearthkey.example/invite/hki_1", ExpiresAt: fixedExpiry},
		PasswordResetParams{Link: "https://hearthkey.example/reset-password/hkr_1", ExpiresAt: fixedExpiry},
		EmailConfirmParams{Link: "https://hearthkey.example/account/email/confirm/hke_1", ExpiresAt: fixedExpiry},
	} {
		if n := strings.Count(tmpl.Render().Text, "http"); n != 1 {
			t.Errorf("%s: %d links, want 1", tmpl.Name(), n)
		}
	}
}

// TestTestTemplate covers the eighth, unlisted template -send-test-mail
// uses, so it goes through the exact path real mail takes.
func TestTestTemplate(t *testing.T) {
	tmpl := TestParams{Version: "1.2.3"}
	if tmpl.Name() != "test" {
		t.Fatalf("Name() = %q", tmpl.Name())
	}
	msg := tmpl.Render()
	if !strings.Contains(msg.Text, "1.2.3") || !strings.Contains(msg.Subject, "test") {
		t.Fatalf("rendered %+v", msg)
	}
}

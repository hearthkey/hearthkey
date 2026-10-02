package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/crypto"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

func TestLoadRootKey(t *testing.T) {
	key, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "root.key")
	if err := os.WriteFile(path, []byte(key.String()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := loadRootKey("", path)
	if err != nil || *got != *key {
		t.Fatalf("from file: %v", err)
	}
	got, err = loadRootKey(key.String(), "")
	if err != nil || *got != *key {
		t.Fatalf("inline: %v", err)
	}
	if _, err := loadRootKey(key.String(), path); err == nil || !strings.Contains(err.Error(), "only one") {
		t.Fatalf("both set: %v", err)
	}
	if _, err := loadRootKey("", ""); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("neither set: %v", err)
	}
	if _, err := loadRootKey("", filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing file accepted")
	}
	if err := os.WriteFile(path, []byte("not base64!"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadRootKey("", path); err == nil {
		t.Fatal("garbage file accepted")
	}
}

func TestParseWebURL(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{"http://localhost:5173", "http://localhost:5173", true},
		{"https://hearthkey.example/", "https://hearthkey.example", true},
		{"https://hearthkey.example/ui/", "https://hearthkey.example/ui", true},
		{"localhost:5173", "", false},
		{"ftp://x", "", false},
		{"http://x/?a=b", "", false},
	} {
		got, err := parseWebURL(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("parseWebURL(%q) = %q, %v; want %q ok=%v", tc.in, got, err, tc.want, tc.ok)
		}
	}
}

func TestParsePublicURL(t *testing.T) {
	for _, tc := range []struct {
		in, smtpHost, want string
		ok                 bool
	}{
		{"", "", "", true},
		{"", "smtp.example.com", "", false},
		{"https://hearthkey.example", "smtp.example.com", "https://hearthkey.example", true},
		{"https://hearthkey.example/", "", "https://hearthkey.example", true},
		{"http://localhost:8080", "", "http://localhost:8080", true},
		{"localhost", "", "", false},
		{"ftp://hearthkey.example", "", "", false},
		{"https://hearthkey.example?x=1", "", "", false},
		{"https://hearthkey.example#frag", "", "", false},
	} {
		got, err := parsePublicURL(tc.in, tc.smtpHost)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("parsePublicURL(%q, %q) = %q, %v; want %q ok=%v", tc.in, tc.smtpHost, got, err, tc.want, tc.ok)
		}
	}
}

func TestLoadRequiresPublicURLWithSMTP(t *testing.T) {
	t.Setenv("HEARTHKEY_DATABASE_URL", "postgres://x")
	t.Setenv("HEARTHKEY_ROOT_ENCRYPTION_KEY", mustKey(t))
	t.Setenv("HEARTHKEY_SMTP_HOST", "smtp.example.com")
	t.Setenv("HEARTHKEY_SMTP_FROM", "hearthkey@example.com")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "PUBLIC_URL") {
		t.Fatalf("smtp host without a public url accepted: %v", err)
	}
	t.Setenv("HEARTHKEY_PUBLIC_URL", "https://hearthkey.example/")
	cfg, err := Load()
	if err != nil || cfg.PublicURL != "https://hearthkey.example" {
		t.Fatalf("cfg %+v err %v", cfg, err)
	}
}

func TestSetupToken(t *testing.T) {
	key := mustKey(t)
	t.Setenv("HEARTHKEY_DATABASE_URL", "postgres://x")
	t.Setenv("HEARTHKEY_ROOT_ENCRYPTION_KEY", key)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RequireSetupToken || cfg.SetupToken() != "" {
		t.Fatalf("setup is not open by default: %v %q", cfg.RequireSetupToken, cfg.SetupToken())
	}

	t.Setenv("HEARTHKEY_REQUIRE_SETUP_TOKEN", "true")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.RequireSetupToken || cfg.SetupToken() != crypto.SetupToken(cfg.RootKey) {
		t.Fatalf("token %q from key %v", cfg.SetupToken(), cfg.RequireSetupToken)
	}

	t.Setenv("HEARTHKEY_REQUIRE_SETUP_TOKEN", "maybe")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "REQUIRE_SETUP_TOKEN") {
		t.Fatalf("a value that is not a boolean was accepted: %v", err)
	}
}

func TestLoadTrustedProxies(t *testing.T) {
	t.Setenv("HEARTHKEY_DATABASE_URL", "postgres://x")
	t.Setenv("HEARTHKEY_ROOT_ENCRYPTION_KEY", mustKey(t))
	t.Setenv("HEARTHKEY_TRUSTED_PROXIES", "private")
	cfg, err := Load()
	if err != nil || len(cfg.TrustedProxies) == 0 {
		t.Fatalf("private: %v %v", cfg.TrustedProxies, err)
	}
	t.Setenv("HEARTHKEY_TRUSTED_PROXIES", "")
	if cfg, err := Load(); err != nil || cfg.TrustedProxies != nil {
		t.Fatalf("unset: %v %v", cfg.TrustedProxies, err)
	}
	t.Setenv("HEARTHKEY_TRUSTED_PROXIES", "caddy")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
		t.Fatalf("hostname accepted: %v", err)
	}
}

func mustKey(t *testing.T) string {
	t.Helper()
	key, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return key.String()
}

func TestLoadSMTP(t *testing.T) {
	unsetAll := func() {
		for _, k := range []string{"HOST", "PORT", "USERNAME", "PASSWORD", "PASSWORD_FILE", "FROM", "TLS"} {
			t.Setenv("HEARTHKEY_SMTP_"+k, "")
			_ = os.Unsetenv("HEARTHKEY_SMTP_" + k)
		}
	}
	unsetAll()
	cfg, err := loadSMTP()
	if err != nil || cfg.Host != "" || cfg.Port != 587 || cfg.TLS != "starttls" {
		t.Fatalf("defaults: %+v %v", cfg, err)
	}

	t.Setenv("HEARTHKEY_SMTP_FROM", "x@example.com")
	if _, err := loadSMTP(); err == nil || !strings.Contains(err.Error(), "SMTP_HOST is required") {
		t.Fatalf("from without host: %v", err)
	}
	t.Setenv("HEARTHKEY_SMTP_HOST", "smtp.example.com")
	if _, err := loadSMTP(); err != nil {
		t.Fatalf("host and from: %v", err)
	}

	pw := filepath.Join(t.TempDir(), "smtp_password")
	if err := os.WriteFile(pw, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HEARTHKEY_SMTP_PASSWORD_FILE", pw)
	t.Setenv("HEARTHKEY_SMTP_USERNAME", "hearthkey")
	t.Setenv("HEARTHKEY_SMTP_PORT", "465")
	t.Setenv("HEARTHKEY_SMTP_TLS", "TLS")
	cfg, err = loadSMTP()
	if err != nil || cfg.Password != "s3cret" || cfg.Username != "hearthkey" || cfg.Port != 465 || cfg.TLS != "tls" {
		t.Fatalf("full: %+v %v", cfg, err)
	}
	t.Setenv("HEARTHKEY_SMTP_PASSWORD", "inline")
	if _, err := loadSMTP(); err == nil || !strings.Contains(err.Error(), "only one") {
		t.Fatalf("both password forms: %v", err)
	}
	t.Setenv("HEARTHKEY_SMTP_PASSWORD_FILE", "")
	t.Setenv("HEARTHKEY_SMTP_PORT", "seventy")
	if _, err := loadSMTP(); err == nil || !strings.Contains(err.Error(), "SMTP_PORT") {
		t.Fatalf("bad port: %v", err)
	}
	t.Setenv("HEARTHKEY_SMTP_PORT", "70000")
	t.Setenv("HEARTHKEY_SMTP_TLS", "ssl")
	t.Setenv("HEARTHKEY_SMTP_FROM", "nope")
	_, err = loadSMTP()
	for _, want := range []string{"out of range", "tls mode", "from address"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q missing from %v", want, err)
		}
	}
}

func TestLoadKeyPolicy(t *testing.T) {
	t.Setenv("HEARTHKEY_DATABASE_URL", "postgres://x")
	t.Setenv("HEARTHKEY_ROOT_ENCRYPTION_KEY", mustKey(t))
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range model.Checks {
		want := model.LevelError
		if check == model.CheckUppercase {
			want = model.LevelOff
		}
		if cfg.KeyPolicy[check] != want {
			t.Errorf("default %s = %q, want %q", check, cfg.KeyPolicy[check], want)
		}
	}
	t.Setenv("HEARTHKEY_KEY_CHECK_COLON", "warn")
	t.Setenv("HEARTHKEY_KEY_CHECK_NON_ASCII", "OFF")
	t.Setenv("HEARTHKEY_KEY_CHECK_UPPERCASE", "error")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.KeyPolicy[model.CheckColon] != model.LevelWarn || cfg.KeyPolicy[model.CheckNonASCII] != model.LevelOff || cfg.KeyPolicy[model.CheckUppercase] != model.LevelError || cfg.KeyPolicy[model.CheckShell] != model.LevelError {
		t.Fatalf("policy %v", cfg.KeyPolicy)
	}
	t.Setenv("HEARTHKEY_KEY_CHECK_SHELL", "loud")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "HEARTHKEY_KEY_CHECK_SHELL") {
		t.Fatalf("bad level accepted: %v", err)
	}
}

// The licence key and the service override come from the environment; a
// service address that is not one is refused at start rather than at the
// first check-in.
func TestLoadLicence(t *testing.T) {
	t.Setenv("HEARTHKEY_DATABASE_URL", "postgres://x")
	t.Setenv("HEARTHKEY_ROOT_ENCRYPTION_KEY", mustKey(t))
	t.Setenv("HEARTHKEY_LICENSE_KEY", "  hk-licence-key \n")
	t.Setenv("HEARTHKEY_LICENSE_SERVICE_URL", "http://localhost:8181/")
	cfg, err := Load()
	if err != nil || cfg.LicenseKey != "hk-licence-key" || cfg.LicenseServiceURL != "http://localhost:8181" {
		t.Fatalf("cfg %+v err %v", cfg, err)
	}
	for _, bad := range []string{"localhost:8181", "ftp://x", "https://x/?a=b"} {
		t.Setenv("HEARTHKEY_LICENSE_SERVICE_URL", bad)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "LICENSE_SERVICE_URL") {
			t.Errorf("%q accepted: %v", bad, err)
		}
	}
}

// Package config loads server settings from HEARTHKEY_* environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/crypto"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/mail"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

const envPrefix = "HEARTHKEY_"

// Config is the fully resolved server configuration.
type Config struct {
	// Addr is the listen address, e.g. ":8080".
	Addr string
	// DatabaseURL is a PostgreSQL connection string.
	DatabaseURL string
	// RootKey wraps every other key in the system. It comes from
	// HEARTHKEY_ROOT_ENCRYPTION_KEY or from the file named by
	// HEARTHKEY_ROOT_ENCRYPTION_KEY_FILE (Docker and systemd secrets).
	RootKey *crypto.Key
	// AutoMigrate applies pending migrations on startup.
	AutoMigrate bool
	// RequireSetupToken makes POST /setup ask for the token derived from the
	// root key, from HEARTHKEY_REQUIRE_SETUP_TOKEN. Off by default, which
	// leaves a fresh instance to whoever reaches it first; on, the instance
	// can only be claimed by someone who has the root key or the server log.
	RequireSetupToken bool
	// LogLevel is one of debug, info, warn, error.
	LogLevel string
	// LogFormat is text or json.
	LogFormat string
	// StaticDir, when set, is a built frontend to serve from the same process.
	StaticDir string
	// WebURL, when set, is where the web UI is served from instead of this
	// process: a Vite dev server, or a separate host. Non-API requests
	// redirect there, the status endpoint reports it, and the CLI builds its
	// browser links from it.
	WebURL string
	// SMTP is the relay outbound mail goes through, from HEARTHKEY_SMTP_*.
	// With no host set, mail is written to the log instead.
	SMTP mail.SMTPConfig
	// PublicURL is where a mailed or displayed link points, from
	// HEARTHKEY_PUBLIC_URL: absolute, http or https, a host, no query or
	// fragment, trailing slash trimmed. Optional with no SMTP host set;
	// required once one is, since a mailed link needs a known origin.
	// mail.Links builds every such link from this and never from a
	// request.
	PublicURL string
	// Telemetry is off (the default) or log: the reporter that receives the
	// start-up version ping.
	Telemetry string
	// TrustedProxies are the peers whose X-Forwarded-For is believed, from
	// HEARTHKEY_TRUSTED_PROXIES: CIDR ranges, addresses, or "private". The
	// client address feeds the login failure limits, so it is only taken
	// from the header when a proxy the operator named put it there.
	TrustedProxies httpx.TrustedProxies
	// MetricsAddr, when set, serves Prometheus metrics on its own listener.
	// Empty disables metrics; they are never served on the API port.
	MetricsAddr string
	// KeyPolicy is the level of each secret-key check, from
	// HEARTHKEY_KEY_CHECK_<CHECK>: error (refuse the write), warn (accept it
	// and report), or off. Every check but uppercase defaults to error.
	KeyPolicy model.KeyPolicy
	// LicenseKey, from HEARTHKEY_LICENSE_KEY, is a licence key that wins over
	// the one stored from the licence page, which is then read-only. Empty
	// leaves the stored one, if any, in force.
	LicenseKey string
	// LicenseServiceURL, from HEARTHKEY_LICENSE_SERVICE_URL, replaces the
	// licence service address compiled into the server, for testing against
	// a stand-in. Empty uses the compiled-in one.
	LicenseServiceURL string
	// ShutdownTimeout bounds graceful shutdown.
	ShutdownTimeout time.Duration
}

// Load reads configuration from the environment and validates it.
func Load() (Config, error) {
	cfg := Config{
		Addr:            getenv("ADDR", ":8080"),
		DatabaseURL:     getenv("DATABASE_URL", ""),
		LogLevel:        strings.ToLower(getenv("LOG_LEVEL", "info")),
		LogFormat:       strings.ToLower(getenv("LOG_FORMAT", "text")),
		StaticDir:       getenv("STATIC_DIR", ""),
		Telemetry:       strings.ToLower(getenv("TELEMETRY", "off")),
		MetricsAddr:     getenv("METRICS_ADDR", ""),
		LicenseKey:      strings.TrimSpace(getenv("LICENSE_KEY", "")),
		ShutdownTimeout: 15 * time.Second,
	}

	var errs []error

	if cfg.DatabaseURL == "" {
		errs = append(errs, fmt.Errorf("%sDATABASE_URL is required", envPrefix))
	}

	key, err := loadRootKey(getenv("ROOT_ENCRYPTION_KEY", ""), getenv("ROOT_ENCRYPTION_KEY_FILE", ""))
	if err != nil {
		errs = append(errs, err)
	}
	cfg.RootKey = key

	autoMigrate, err := strconv.ParseBool(getenv("AUTO_MIGRATE", "true"))
	if err != nil {
		errs = append(errs, fmt.Errorf("%sAUTO_MIGRATE: %w", envPrefix, err))
	}
	cfg.AutoMigrate = autoMigrate

	requireSetupToken, err := strconv.ParseBool(getenv("REQUIRE_SETUP_TOKEN", "false"))
	if err != nil {
		errs = append(errs, fmt.Errorf("%sREQUIRE_SETUP_TOKEN: %w", envPrefix, err))
	}
	cfg.RequireSetupToken = requireSetupToken

	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("%sLOG_LEVEL must be debug, info, warn or error", envPrefix))
	}
	switch cfg.LogFormat {
	case "text", "json":
	default:
		errs = append(errs, fmt.Errorf("%sLOG_FORMAT must be text or json", envPrefix))
	}

	if cfg.WebURL, err = parseWebURL(getenv("WEB_URL", "")); err != nil {
		errs = append(errs, err)
	}

	if cfg.TrustedProxies, err = httpx.ParseTrustedProxies(getenv("TRUSTED_PROXIES", "")); err != nil {
		errs = append(errs, fmt.Errorf("%sTRUSTED_PROXIES: %w", envPrefix, err))
	}

	if cfg.SMTP, err = loadSMTP(); err != nil {
		errs = append(errs, err)
	}

	if cfg.PublicURL, err = parsePublicURL(getenv("PUBLIC_URL", ""), cfg.SMTP.Host); err != nil {
		errs = append(errs, err)
	}

	switch cfg.Telemetry {
	case "off", "log":
	default:
		errs = append(errs, fmt.Errorf("%sTELEMETRY must be off or log", envPrefix))
	}

	if cfg.LicenseServiceURL, err = parseServiceURL(getenv("LICENSE_SERVICE_URL", "")); err != nil {
		errs = append(errs, err)
	}

	if cfg.KeyPolicy, err = loadKeyPolicy(); err != nil {
		errs = append(errs, err)
	}

	if d := getenv("SHUTDOWN_TIMEOUT", ""); d != "" {
		if cfg.ShutdownTimeout, err = time.ParseDuration(d); err != nil {
			errs = append(errs, fmt.Errorf("%sSHUTDOWN_TIMEOUT: %w", envPrefix, err))
		}
	}

	return cfg, errors.Join(errs...)
}

// SetupToken is what POST /setup asks for, or "" when it asks for nothing.
// It is derived from the root key rather than generated and stored, so it
// needs no row, every replica of one deployment agrees on it, and whoever
// provisioned the key can compute it without reading the server log.
func (c Config) SetupToken() string {
	if !c.RequireSetupToken || c.RootKey == nil {
		return ""
	}
	return crypto.SetupToken(c.RootKey)
}

func getenv(name, fallback string) string {
	if v, ok := os.LookupEnv(envPrefix + name); ok {
		return v
	}
	return fallback
}

// loadRootKey resolves the root key from exactly one of the inline value and
// the file path. Surrounding whitespace in the file, such as a trailing
// newline, is ignored.
func loadRootKey(inline, file string) (*crypto.Key, error) {
	switch {
	case inline != "" && file != "":
		return nil, fmt.Errorf("set only one of %sROOT_ENCRYPTION_KEY and %sROOT_ENCRYPTION_KEY_FILE", envPrefix, envPrefix)
	case inline == "" && file == "":
		return nil, fmt.Errorf("%sROOT_ENCRYPTION_KEY or %sROOT_ENCRYPTION_KEY_FILE is required (generate a key with: openssl rand -base64 32)", envPrefix, envPrefix)
	case file != "":
		raw, err := os.ReadFile(file) //nolint:gosec // the path is operator configuration
		if err != nil {
			return nil, fmt.Errorf("%sROOT_ENCRYPTION_KEY_FILE: %w", envPrefix, err)
		}
		key, err := crypto.ParseKey(strings.TrimSpace(string(raw)))
		if err != nil {
			return nil, fmt.Errorf("%sROOT_ENCRYPTION_KEY_FILE: %w", envPrefix, err)
		}
		return key, nil
	default:
		key, err := crypto.ParseKey(inline)
		if err != nil {
			return nil, fmt.Errorf("%sROOT_ENCRYPTION_KEY: %w", envPrefix, err)
		}
		return key, nil
	}
}

// loadKeyPolicy reads HEARTHKEY_KEY_CHECK_<CHECK> for every key check, with
// the check name upper-cased: HEARTHKEY_KEY_CHECK_SHELL, ..._NON_ASCII,
// ..._UPPERCASE. Unset keeps the default level.
func loadKeyPolicy() (model.KeyPolicy, error) {
	policy := model.DefaultKeyPolicy()
	var errs []error
	for _, check := range model.Checks {
		name := "KEY_CHECK_" + strings.ToUpper(string(check))
		v := getenv(name, "")
		if v == "" {
			continue
		}
		level, err := model.ParseLevel(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s%s: %w", envPrefix, name, err))
			continue
		}
		policy[check] = level
	}
	return policy, errors.Join(errs...)
}

// loadSMTP reads HEARTHKEY_SMTP_*. Everything but the host is optional
// until the host is set; then the from address is required and the port
// and TLS mode take their defaults for the submission port.
func loadSMTP() (mail.SMTPConfig, error) {
	cfg := mail.SMTPConfig{
		Host:     strings.TrimSpace(getenv("SMTP_HOST", "")),
		Port:     mail.DefaultSMTPPort,
		Username: getenv("SMTP_USERNAME", ""),
		From:     strings.TrimSpace(getenv("SMTP_FROM", "")),
		TLS:      strings.ToLower(getenv("SMTP_TLS", mail.TLSStartTLS)),
	}
	var errs []error
	if p := getenv("SMTP_PORT", ""); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil {
			errs = append(errs, fmt.Errorf("%sSMTP_PORT: %w", envPrefix, err))
		}
		cfg.Port = n
	}
	password, err := secretValue("SMTP_PASSWORD")
	if err != nil {
		errs = append(errs, err)
	}
	cfg.Password = password
	if cfg.Host == "" {
		if cfg.From != "" || cfg.Username != "" || cfg.Password != "" {
			errs = append(errs, fmt.Errorf("%sSMTP_HOST is required when other %sSMTP_* settings are set", envPrefix, envPrefix))
		}
		return cfg, errors.Join(errs...)
	}
	if err := cfg.Validate(); err != nil {
		errs = append(errs, fmt.Errorf("%sSMTP_*: %w", envPrefix, err))
	}
	return cfg, errors.Join(errs...)
}

// secretValue reads HEARTHKEY_<name> or the file named by HEARTHKEY_<name>_FILE,
// for settings that Docker and systemd secrets supply as files. Surrounding
// whitespace in the file is ignored. Empty when neither is set.
func secretValue(name string) (string, error) {
	inline, file := getenv(name, ""), getenv(name+"_FILE", "")
	switch {
	case inline != "" && file != "":
		return "", fmt.Errorf("set only one of %s%s and %s%s_FILE", envPrefix, name, envPrefix, name)
	case file != "":
		raw, err := os.ReadFile(file) //nolint:gosec // the path is operator configuration
		if err != nil {
			return "", fmt.Errorf("%s%s_FILE: %w", envPrefix, name, err)
		}
		return strings.TrimSpace(string(raw)), nil
	default:
		return inline, nil
	}
}

// parseWebURL accepts an absolute http(s) origin, with or without a path,
// and normalises it without a trailing slash. Empty means same-origin.
func parseWebURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%sWEB_URL must be an absolute http(s) URL such as http://localhost:5173", envPrefix)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

// parseServiceURL validates HEARTHKEY_LICENSE_SERVICE_URL: empty, or an
// absolute http(s) URL with no query or fragment; a trailing slash is
// trimmed. Plain http is allowed because the override exists for a stand-in
// service on a developer's machine.
func parseServiceURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%sLICENSE_SERVICE_URL must be an absolute http(s) URL with no query or fragment", envPrefix)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

// parsePublicURL validates HEARTHKEY_PUBLIC_URL: absolute, http or https,
// a host, no query or fragment; a trailing slash is trimmed. Empty is
// fine unless smtpHost is set, since a link mailed out is useless with no
// known origin in front of it.
func parsePublicURL(raw, smtpHost string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if smtpHost != "" {
			return "", fmt.Errorf("%sPUBLIC_URL is required when %sSMTP_HOST is set", envPrefix, envPrefix)
		}
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%sPUBLIC_URL must be an absolute http(s) URL with no query or fragment, such as https://hearthkey.example.com", envPrefix)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

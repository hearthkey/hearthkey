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

	"github.com/hearthkey/hearthkey-backend/internal/crypto"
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

	if d := getenv("SHUTDOWN_TIMEOUT", ""); d != "" {
		if cfg.ShutdownTimeout, err = time.ParseDuration(d); err != nil {
			errs = append(errs, fmt.Errorf("%sSHUTDOWN_TIMEOUT: %w", envPrefix, err))
		}
	}

	return cfg, errors.Join(errs...)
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

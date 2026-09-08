// Package config loads server settings from HEARTHKEY_* environment variables.
package config

import (
	"errors"
	"fmt"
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
	// RootKey wraps every other key in the system.
	RootKey *crypto.Key
	// AutoMigrate applies pending migrations on startup.
	AutoMigrate bool
	// LogLevel is one of debug, info, warn, error.
	LogLevel string
	// LogFormat is text or json.
	LogFormat string
	// StaticDir, when set, is a built frontend to serve from the same process.
	StaticDir string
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

	switch raw := getenv("ROOT_ENCRYPTION_KEY", ""); raw {
	case "":
		errs = append(errs, fmt.Errorf("%sROOT_ENCRYPTION_KEY is required (generate one with: openssl rand -base64 32)", envPrefix))
	default:
		key, err := crypto.ParseKey(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("%sROOT_ENCRYPTION_KEY: %w", envPrefix, err))
		}
		cfg.RootKey = key
	}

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

package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log/slog"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// MigrationsTable is where goose records applied versions. It is deliberately
// not the default name so it never collides with another tool's bookkeeping.
const MigrationsTable = "hearthkey_migrations"

// MigrationsDigest is a short hex digest of the embedded migrations, names and
// contents both, so it changes whenever a migration does. Test helpers name a
// migrated template database after it.
func MigrationsDigest() string {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		panic(err) // the embed directive guarantees the directory
	}
	h := sha256.New()
	for _, e := range entries {
		b, err := fs.ReadFile(migrationFS, "migrations/"+e.Name())
		if err != nil {
			panic(err)
		}
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", e.Name(), len(b))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Migrate applies all pending migrations embedded in the binary.
func Migrate(ctx context.Context, databaseURL string, log *slog.Logger) error {
	sqlDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}

	defer func() {
		if err := sqlDB.Close(); err != nil {
			log.Warn("closing migration db", "err", err)
		}
	}()

	provider, err := newProvider(sqlDB)
	if err != nil {
		return err
	}

	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	for _, r := range results {
		log.Info("migration applied", "version", r.Source.Version, "path", r.Source.Path, "duration", r.Duration)
	}
	version, err := provider.GetDBVersion(ctx)
	if err != nil {
		return err
	}
	log.Info("database schema ready", "version", version, "applied", len(results))
	return nil
}

// newProvider builds a goose provider over the embedded migrations.
func newProvider(sqlDB *sql.DB) (*goose.Provider, error) {
	fsys, err := fs.Sub(migrationFS, "migrations")
	if err != nil {
		return nil, err
	}
	provider, err := goose.NewProvider(database.DialectPostgres, sqlDB, fsys, goose.WithTableName(MigrationsTable))
	if err != nil {
		return nil, fmt.Errorf("init migrations: %w", err)
	}
	return provider, nil
}

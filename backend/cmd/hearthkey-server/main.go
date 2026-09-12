// Command hearthkey-server runs the Hearthkey API.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/config"
	"github.com/hearthkey/hearthkey-backend/internal/db"
	"github.com/hearthkey/hearthkey-backend/internal/kms"
	"github.com/hearthkey/hearthkey-backend/internal/logging"
	"github.com/hearthkey/hearthkey-backend/internal/server"
	"github.com/hearthkey/hearthkey-backend/internal/store"
	"github.com/hearthkey/hearthkey-backend/internal/version"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "hearthkey-server:", err)
		os.Exit(1)
	}
}

func run() error {
	migrateOnly := flag.Bool("migrate", false, "apply pending migrations and exit")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("hearthkey-server %s (%s, %s, %s)\n", version.Version, version.Commit, version.Date, version.GoVersion())
		return nil
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(cfg.LogLevel, cfg.LogFormat)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.AutoMigrate || *migrateOnly {
		if err := db.Migrate(ctx, cfg.DatabaseURL, log); err != nil {
			return err
		}
		if *migrateOnly {
			return nil
		}
	}

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Refuse to start if the root key cannot open the stored data key; better a
	// clear message now than a decryption failure on the first read.
	ring, err := kms.Load(ctx, store.New(pool), cfg.RootKey, log)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.New(cfg, pool, ring, log, server.Options{}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("hearthkey-server listening", "addr", cfg.Addr, "version", version.Version)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down", "timeout", cfg.ShutdownTimeout)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

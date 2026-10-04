// Command hearthkey-server runs the Hearthkey API.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	eelicense "github.com/hearthkey/hearthkey/backend/ee/license"
	eeorgs "github.com/hearthkey/hearthkey/backend/ee/organizations"
	eeserver "github.com/hearthkey/hearthkey/backend/ee/server"
	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/crypto"
	"github.com/hearthkey/hearthkey/backend/internal/db"
	"github.com/hearthkey/hearthkey/backend/internal/kms"
	"github.com/hearthkey/hearthkey/backend/internal/logging"
	"github.com/hearthkey/hearthkey/backend/internal/mail"
	"github.com/hearthkey/hearthkey/backend/internal/metrics"
	"github.com/hearthkey/hearthkey/backend/internal/server"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/telemetry"
	"github.com/hearthkey/hearthkey/backend/internal/version"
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
	testMail := flag.String("send-test-mail", "", "send a test message to this `address` through the configured mail transport and exit")
	resetLink := flag.String("reset-link", "", "print a password reset link for this `address`, revoke its sessions, and exit")
	resetMFA := flag.String("reset-mfa", "", "remove every second factor from this `address`, revoke its sessions, and exit")
	printToken := flag.Bool("setup-token", false, "print the setup token derived from the root key and exit")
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

	// The token comes from the root key alone, so this answers before the
	// database is touched: it is what an operator runs on a host that has the
	// key file, and it works while the server is down.
	if *printToken {
		return printSetupToken(cfg)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mailer := mail.NewMailer(mail.NewSender(cfg.SMTP, log), nil, log)
	if *testMail != "" {
		return sendTestMail(ctx, mailer, cfg, *testMail)
	}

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

	if *resetLink != "" {
		return printResetLink(ctx, pool, cfg, mailer, log, *resetLink)
	}
	if *resetMFA != "" {
		return resetTwoStep(ctx, pool, cfg, mailer, log, *resetMFA)
	}

	// Refuse to start if the root key cannot open the stored data key; better a
	// clear message now than a decryption failure on the first read.
	ring, err := kms.Load(ctx, store.New(pool), cfg.RootKey, log)
	if err != nil {
		return err
	}

	if cfg.SMTP.Host != "" {
		log.Info("mail", "transport", "smtp", "host", cfg.SMTP.Host, "port", cfg.SMTP.Port, "tls", cfg.SMTP.TLS, "from", cfg.SMTP.From)
	} else {
		log.Info("mail", "transport", "log", "hint", "set HEARTHKEY_SMTP_HOST to send mail")
	}

	announceSetupToken(ctx, store.New(pool), cfg, log)

	sink := audit.NewLogSink(log)
	opts := server.Options{Mail: mailer, Audit: sink}
	errCh := make(chan error, 2)

	// Metrics live on their own listener, so an operator can expose the API
	// through a proxy and keep /metrics on an internal address.
	var metricsSrv *http.Server
	if cfg.MetricsAddr != "" {
		m, err := metrics.New(pool, store.New(pool), log)
		if err != nil {
			return err
		}
		defer func() { _ = m.Shutdown(context.Background()) }()
		mailer.SetMetrics(m)
		opts.Metrics = m
		mux := http.NewServeMux()
		mux.Handle("GET /metrics", m.Handler())
		metricsSrv = &http.Server{Addr: cfg.MetricsAddr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
		go func() {
			log.Info("metrics listening", "addr", cfg.MetricsAddr)
			if err := metricsSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("metrics listener: %w", err)
			}
		}()
	}

	// The licence: the enterprise implementation of the seam the open server
	// defines, and the one place it is wired in. With no key it contacts
	// nothing; with one it checks in now and daily until shutdown.
	st := store.New(pool)
	licenseOpts := eelicense.Options{
		Settings: st, Sealer: ring, Counter: st, Audit: sink, Log: log,
		EnvKey: cfg.LicenseKey, ServiceURL: cfg.LicenseServiceURL, ServerVersion: version.Version,
		// A check-in reports the live organizations.
		Organizations: st.CountOrganizations,
	}
	if opts.Metrics != nil {
		licenseOpts.Metrics = opts.Metrics
	}
	lic := eelicense.New(licenseOpts)
	// A licence that cannot be read is no licence, never a server that will
	// not start: a licence may refuse growth and nothing else.
	if err := lic.Load(ctx); err != nil {
		log.Warn("licence not read; running unlicensed", "err", err)
	}
	opts.License = lic
	go lic.Run(ctx)

	// Organizations: the enterprise implementation of the organization seam
	// (the door at an organization's projects, what organizations require at
	// sign-in, placing and moving projects) and the /organizations routes,
	// mounted into the open router. Whether organizations may grow is the
	// licence's answer, asked by name; everything that exists keeps working
	// whatever it says.
	orgs := eeorgs.New(eeorgs.Options{Store: st, Audit: sink, License: lic, Log: log})
	opts.Organizations = orgs
	opts.Extensions = append(opts.Extensions, eeserver.New(orgs, lic, log))

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.New(cfg, pool, ring, log, opts),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Info("hearthkey-server listening", "addr", cfg.Addr, "version", version.Version)
		errCh <- srv.ListenAndServe()
	}()
	// The one telemetry event: which build runs on what. Off by default,
	// in which case nothing leaves the process.
	telemetry.New(cfg.Telemetry, log).Report(ctx, telemetry.VersionPing())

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
	if metricsSrv != nil {
		_ = metricsSrv.Shutdown(shutdownCtx)
	}
	err = srv.Shutdown(shutdownCtx)
	// Wait for any /auth/password/forgot that kicked off a detached send,
	// so an in-flight message is not dropped mid-shutdown.
	mailer.Shutdown(shutdownCtx)
	return err
}

// printSetupToken writes the token POST /setup asks for to standard output,
// for an operator who has the root key but not the server log. It prints one
// even when the requirement is off, saying so, because the answer to "what
// would it be" is the same either way and a silent exit looks like a failure.
func printSetupToken(cfg config.Config) error {
	token := cfg.SetupToken()
	if token == "" {
		fmt.Println(crypto.SetupToken(cfg.RootKey))
		fmt.Println()
		fmt.Println("This server does not ask for it: setup is open to whoever reaches it first.")
		fmt.Println("Set HEARTHKEY_REQUIRE_SETUP_TOKEN=true to require it.")
		return nil
	}
	fmt.Println(token)
	fmt.Println()
	fmt.Println("The setup page asks for this. It is derived from the root key, so it does not")
	fmt.Println("change and nothing stores it; setup closes for good once the admin account exists.")
	return nil
}

// announceSetupToken puts the token in the log at start-up, where the operator
// who just ran docker compose is already looking. It is logged only while the
// instance is unclaimed: once a user exists the token opens nothing, and a
// credential that grants nothing is still not worth repeating every restart.
func announceSetupToken(ctx context.Context, st *store.Store, cfg config.Config, log *slog.Logger) {
	token := cfg.SetupToken()
	if token == "" {
		return
	}
	n, err := st.CountUsers(ctx)
	if err != nil {
		log.Warn("setup token not announced: counting users failed", "err", err)
		return
	}
	if n > 0 {
		return
	}
	log.Info("setup token", "token", token, "hint", "the setup page asks for this; run with -setup-token to print it again")
}

// printResetLink is the recovery path for an operator who can reach the
// database but cannot sign in: it prints a one-hour link, revokes that
// user's sessions, records who it was for, and exits without listening. It
// belongs to the server rather than to hk because it needs the database, and
// it never mails anything: whoever runs it is reading the answer.
func printResetLink(ctx context.Context, pool *pgxpool.Pool, cfg config.Config, mailer *mail.Mailer, log *slog.Logger, email string) error {
	st := store.New(pool)
	sink := audit.NewLogSink(log)
	svc := auth.NewService(st, nil, sink, mailer, log, cfg.KeyPolicy, auth.NewRelyingParty(cfg.PublicURL, cfg.WebURL), "")
	users := auth.NewUsers(st, svc, sink, mailer, mail.NewLinks(cfg.PublicURL), log)
	user, link, err := users.ResetLinkFor(ctx, email)
	if err != nil {
		return fmt.Errorf("%s: %w", email, err)
	}
	fmt.Printf("Password reset link for %s, valid for 1 hour, usable once:\n\n%s\n\n", user.Email, link.URL)
	if cfg.PublicURL == "" {
		fmt.Println("That is a path, not an address: open it on whatever host you reach Hearthkey at,")
		fmt.Println("or set HEARTHKEY_PUBLIC_URL so links come out absolute.")
		fmt.Println()
	}
	fmt.Println("All of this user's sessions have been revoked. Two-step verification, if set up, still applies.")
	return nil
}

// resetTwoStep is the counterpart of -reset-link, for the only administrator
// of an instance that requires a second factor and has lost theirs: it removes
// every factor, revokes their sessions and the half-finished sign-ins with
// them, records the server itself as the actor, and exits without listening.
// It never prints a credential, because there is none to print: the person
// signs in with the password they already have, and enrols again at that
// sign-in where the instance requires one.
func resetTwoStep(ctx context.Context, pool *pgxpool.Pool, cfg config.Config, mailer *mail.Mailer, log *slog.Logger, email string) error {
	st := store.New(pool)
	sink := audit.NewLogSink(log)
	svc := auth.NewService(st, nil, sink, mailer, log, cfg.KeyPolicy, auth.NewRelyingParty(cfg.PublicURL, cfg.WebURL), "")
	users := auth.NewUsers(st, svc, sink, mailer, mail.NewLinks(cfg.PublicURL), log)
	user, err := users.ResetMFAFor(ctx, email)
	if err != nil {
		return fmt.Errorf("%s: %w", email, err)
	}
	fmt.Printf("Two-step verification has been reset for %s:\n", user.Email)
	fmt.Println("the authenticator, every passkey and the recovery codes are gone.")
	fmt.Println()
	fmt.Println("All of this user's sessions have been revoked. They sign in with their password,")
	fmt.Println("and are asked to set a second step up again if this instance requires one.")
	return nil
}

// sendTestMail is the operator's check of HEARTHKEY_SMTP_*: one message
// through mail.Mailer, the same path every other caller's mail takes.
func sendTestMail(ctx context.Context, mailer *mail.Mailer, cfg config.Config, to string) error {
	sent := mailer.Send(ctx, mail.Recipient{Address: to}, mail.TestParams{Version: version.Version})
	if !sent {
		if cfg.SMTP.Host == "" {
			fmt.Println("no SMTP host configured; the message was written to the log")
			return nil
		}
		return errors.New("sending failed; see the server log for details")
	}
	fmt.Printf("sent to %s via %s:%d\n", to, cfg.SMTP.Host, cfg.SMTP.Port)
	return nil
}

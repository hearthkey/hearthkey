// Package testdb gives each test that needs real PostgreSQL a database to
// itself. Only test files import it, so it never links into the server.
//
// The schema is migrated once into a template database named after the
// migrations' digest, reused across packages and runs until the migrations
// change. A test binary copies the template (CREATE DATABASE ... TEMPLATE)
// whenever every database it already has is in use, and a finished test's
// database is emptied with TRUNCATE and handed to the next test. Dropping a
// database per test would cost a checkpoint each, which is slow when many
// tests write at once; emptying one costs none. So each binary holds about as
// many databases as it runs tests at once, and tests share nothing while they
// run and may call t.Parallel. A test must not change the schema, because the
// next test inherits it.
//
// A package that uses Open drops its databases from its TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(testdb.Main(m)) }
//
// A binary that dies before then leaves them behind; the next run on the same
// host drops them.
package testdb

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hearthkey/hearthkey/backend/internal/db"
)

// EnvVar names the connection string the database-backed tests use. Its
// database is only connected to; the tests create and drop their own beside
// it, so the role needs CREATEDB.
const EnvVar = "HEARTHKEY_TEST_DATABASE_URL"

const (
	templatePrefix = "hk_template_"
	testPrefix     = "hk_test_"
	// templateIdle is how long a template for other migrations may go unused
	// before a run drops it. Another checkout may be testing a different
	// schema against the same server, so a template is not dropped merely
	// for being someone else's.
	templateIdle = 24 * time.Hour
	// maxConns caps each test's pool, so that many tests in parallel stay
	// well inside the server's connection limit; adminConns caps the pool
	// that creates and drops databases, which is mostly idle.
	maxConns   = 4
	adminConns = 2
	// setupLock is the advisory lock that serialises building the template
	// across test binaries running at once.
	setupLock = 0x686b5f74706c // "hk_tpl"
)

// seed is the rows the migrations put in one table, which every reset puts
// back.
type seed struct {
	table, columns string
	rows           []byte // a JSON array of the rows
}

var shared struct {
	once     sync.Once
	err      error
	base     *url.URL
	admin    *pgxpool.Pool
	template string
	// host tells this machine's test databases apart from another's on a
	// shared server, so a sweep only ever judges its own.
	host string

	// shape is what a reset needs to know about the schema, read from the
	// first database this binary makes.
	shape    sync.Once
	shapeErr error
	truncate string
	seeds    []seed

	mu   sync.Mutex
	free []string // emptied and ready for the next test
	all  []string // every database this binary made, for Main to drop
}

// Main runs a package's tests, then drops every database they used. Call it
// from TestMain.
func Main(m *testing.M) int {
	code := m.Run()
	shared.mu.Lock()
	all := shared.all
	shared.mu.Unlock()
	// Concurrently, so that the drops share their checkpoints.
	var wg sync.WaitGroup
	for _, name := range all {
		wg.Go(func() {
			if _, err := shared.admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
				fmt.Fprintf(os.Stderr, "testdb: drop %s: %v\n", name, err)
			}
		})
	}
	wg.Wait()
	return code
}

// Open returns a pool on an empty database holding the migrated schema and
// what the migrations seed, for this test alone. It skips the test when
// EnvVar is unset.
func Open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	raw := os.Getenv(EnvVar)
	if raw == "" {
		t.Skipf("%s not set", EnvVar)
	}
	shared.once.Do(func() { shared.err = setup(raw) })
	if shared.err != nil {
		t.Fatalf("test database: %v", shared.err)
	}

	ctx := context.Background()
	name, err := take(ctx)
	if err != nil {
		t.Fatalf("test database: %v", err)
	}
	cfg, err := pgxpool.ParseConfig(dsnFor(name))
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = maxConns
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if err := reset(context.Background(), name); err != nil {
			// Main still drops it; it is just not handed out again.
			t.Errorf("empty test database %s: %v", name, err)
			return
		}
		shared.mu.Lock()
		shared.free = append(shared.free, name)
		shared.mu.Unlock()
	})
	return pool
}

// take hands out an emptied database, or copies the template when none is
// free.
func take(ctx context.Context) (string, error) {
	shared.mu.Lock()
	if n := len(shared.free); n > 0 {
		name := shared.free[n-1]
		shared.free = shared.free[:n-1]
		shared.mu.Unlock()
		return name, nil
	}
	shared.mu.Unlock()

	name := fmt.Sprintf("%s%s_%d_%s", testPrefix, shared.host, os.Getpid(), randomHex(6))
	if _, err := shared.admin.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+shared.template); err != nil {
		return "", fmt.Errorf("create database: %w", err)
	}
	shared.mu.Lock()
	shared.all = append(shared.all, name)
	shared.mu.Unlock()
	shared.shape.Do(func() { shared.shapeErr = readShape(ctx, name) })
	return name, shared.shapeErr
}

// readShape learns, from a fresh copy of the template, which tables a reset
// empties and which rows it puts back. Reading the template itself would
// block other binaries from copying it.
func readShape(ctx context.Context, name string) error {
	conn, err := pgx.Connect(ctx, dsnFor(name))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	rows, err := conn.Query(ctx, `SELECT c.oid::regclass::text FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema() AND c.relkind IN ('r', 'p') AND c.relname <> $1
		ORDER BY 1`, db.MigrationsTable)
	if err != nil {
		return err
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if len(tables) == 0 {
		return errors.New("the template has no tables")
	}
	shared.truncate = "TRUNCATE " + strings.Join(tables, ", ") + " RESTART IDENTITY CASCADE"
	for _, table := range tables {
		var data []byte
		if err := conn.QueryRow(ctx, "SELECT json_agg(t) FROM "+table+" t").Scan(&data); err != nil {
			return err
		}
		if data == nil {
			continue
		}
		var columns string
		if err := conn.QueryRow(ctx, `SELECT string_agg(quote_ident(attname), ', ' ORDER BY attnum)
			FROM pg_attribute WHERE attrelid = $1::regclass AND attnum > 0 AND NOT attisdropped AND attgenerated = ''`,
			table).Scan(&columns); err != nil {
			return err
		}
		shared.seeds = append(shared.seeds, seed{table: table, columns: columns, rows: data})
	}
	return nil
}

// reset empties a database and puts the seeded rows back, in one transaction.
func reset(ctx context.Context, name string) error {
	conn, err := pgx.Connect(ctx, dsnFor(name))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, shared.truncate); err != nil {
			return err
		}
		for _, s := range shared.seeds {
			if _, err := tx.Exec(ctx, "INSERT INTO "+s.table+" ("+s.columns+") SELECT "+s.columns+
				" FROM json_populate_recordset(NULL::"+s.table+", $1)", s.rows); err != nil {
				return err
			}
		}
		return nil
	})
}

// setup connects once per test binary, drops what dead runs on this host
// left behind, and makes sure the template for these migrations exists.
func setup(raw string) error {
	base, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", EnvVar, err)
	}
	shared.base = base
	hostname, _ := os.Hostname()
	sum := sha256.Sum256([]byte(hostname))
	shared.host = hex.EncodeToString(sum[:3])
	shared.template = templatePrefix + db.MigrationsDigest()

	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return err
	}
	cfg.MaxConns = adminConns
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	shared.admin = admin

	conn, err := admin.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", setupLock); err != nil {
		return err
	}
	defer func() { _, _ = conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", setupLock) }()

	if err := sweep(ctx); err != nil {
		return err
	}
	return ensureTemplate(ctx)
}

// ensureTemplate builds the template under a scratch name and renames it into
// place, so a run that dies half-way never leaves a broken template behind.
// It also records the template as used now, and drops templates for other
// migrations that have gone unused for templateIdle.
func ensureTemplate(ctx context.Context) error {
	var exists bool
	if err := shared.admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", shared.template).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		build := shared.template + "_build"
		if _, err := shared.admin.Exec(ctx, "DROP DATABASE IF EXISTS "+build+" WITH (FORCE)"); err != nil {
			return err
		}
		if _, err := shared.admin.Exec(ctx, "CREATE DATABASE "+build); err != nil {
			return fmt.Errorf("create template: %w", err)
		}
		if err := db.Migrate(ctx, dsnFor(build), slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
			_, _ = shared.admin.Exec(ctx, "DROP DATABASE IF EXISTS "+build+" WITH (FORCE)")
			return fmt.Errorf("migrate template: %w", err)
		}
		if _, err := shared.admin.Exec(ctx, "ALTER DATABASE "+build+" RENAME TO "+shared.template); err != nil {
			return fmt.Errorf("rename template: %w", err)
		}
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	if _, err := shared.admin.Exec(ctx, "COMMENT ON DATABASE "+shared.template+" IS '"+now+"'"); err != nil {
		return err
	}

	rows, err := shared.admin.Query(ctx,
		`SELECT datname, coalesce(shobj_description(oid, 'pg_database'), '') FROM pg_database
		 WHERE datname LIKE 'hk\_template\_%' AND datname <> $1`, shared.template)
	if err != nil {
		return err
	}
	var stale []string
	for rows.Next() {
		var name, used string
		if err := rows.Scan(&name, &used); err != nil {
			rows.Close()
			return err
		}
		if at, err := strconv.ParseInt(used, 10, 64); err != nil || time.Since(time.Unix(at, 0)) > templateIdle {
			stale = append(stale, name)
		}
	}
	rows.Close()
	for _, name := range stale {
		// Not FORCE: a template somebody is copying right now stays.
		_, _ = shared.admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name)
	}
	return nil
}

// sweep drops the test databases of runs on this host whose process is gone:
// a test binary that is killed or panics never reaches Main's drops.
func sweep(ctx context.Context) error {
	rows, err := shared.admin.Query(ctx, `SELECT datname FROM pg_database WHERE datname LIKE $1`,
		strings.ReplaceAll(testPrefix, "_", `\_`)+shared.host+`\_%`)
	if err != nil {
		return err
	}
	var dead []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		parts := strings.Split(strings.TrimPrefix(name, testPrefix+shared.host+"_"), "_")
		pid, err := strconv.Atoi(parts[0])
		if err == nil && pid != os.Getpid() && !alive(pid) {
			dead = append(dead, name)
		}
	}
	rows.Close()
	var wg sync.WaitGroup
	errs := make([]error, len(dead))
	for i, name := range dead {
		wg.Go(func() {
			if _, err := shared.admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
				errs[i] = fmt.Errorf("drop leftover %s: %w", name, err)
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// alive reports whether a process with this id exists on this host.
func alive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

func dsnFor(name string) string {
	u := *shared.base
	u.Path = "/" + name
	return u.String()
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// testDB returns a connection to a fresh schema in the database named by
// HEARTHKEY_TEST_DATABASE_URL, or skips. This mirrors internal/testdb, which
// cannot be imported here without an import cycle.
func testDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	base := os.Getenv("HEARTHKEY_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("HEARTHKEY_TEST_DATABASE_URL not set")
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	var suffix [6]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	schema := "test_" + hex.EncodeToString(suffix[:])
	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Errorf("drop schema: %v", err)
		}
	})
	q := u.Query()
	q.Set("options", "-c search_path="+schema)
	u.RawQuery = q.Encode()
	dsn := u.String()

	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return sqlDB, dsn
}

func TestMigrateUpDownUp(t *testing.T) {
	sqlDB, dsn := testDB(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	if err := Migrate(ctx, dsn, log); err != nil {
		t.Fatalf("first up: %v", err)
	}
	for _, table := range []string{"instance_settings", "users", "identities", "access_tokens", "kms_keys", "secrets", "secret_versions", "cli_logins"} {
		var n int
		if err := sqlDB.QueryRow("SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1", table).Scan(&n); err != nil || n != 1 {
			t.Errorf("table %s missing after up (n=%d, err=%v)", table, n, err)
		}
	}

	provider, err := newProvider(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	var n int
	if err := sqlDB.QueryRow("SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name <> $1", MigrationsTable).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d tables left after down", n)
	}
	if err := Migrate(ctx, dsn, log); err != nil {
		t.Fatalf("second up: %v", err)
	}
}

func TestSchemaConstraints(t *testing.T) {
	sqlDB, dsn := testDB(t)
	ctx := context.Background()
	if err := Migrate(ctx, dsn, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	mustExec := func(t *testing.T, q string, args ...any) {
		t.Helper()
		if _, err := sqlDB.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// wantViolation asserts the statement fails with the named constraint.
	wantViolation := func(t *testing.T, constraint, q string, args ...any) {
		t.Helper()
		_, err := sqlDB.Exec(q, args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Fatalf("%s: expected constraint violation, got %v", q, err)
		}
		if pgErr.ConstraintName != constraint {
			t.Fatalf("%s: violated %q, want %q", q, pgErr.ConstraintName, constraint)
		}
	}

	t.Run("instance id seeded", func(t *testing.T) {
		var id string
		if err := sqlDB.QueryRow("SELECT value #>> '{}' FROM instance_settings WHERE key = 'instance_id'").Scan(&id); err != nil {
			t.Fatal(err)
		}
		if len(id) != 36 {
			t.Fatalf("instance_id %q is not a uuid", id)
		}
	})

	t.Run("users", func(t *testing.T) {
		mustExec(t, "INSERT INTO users (email, password_hash, first_name, last_name) VALUES ('admin@example.com', 'h', 'Ada', 'Lovelace')")
		wantViolation(t, "users_email_unique", "INSERT INTO users (email, password_hash, first_name, last_name) VALUES ('admin@example.com', 'h', 'Ada', 'Lovelace')")
		wantViolation(t, "users_email_lowercase", "INSERT INTO users (email, password_hash, first_name, last_name) VALUES ('Admin@example.com', 'h', 'Ada', 'Lovelace')")

		var before, after string
		mustQuery(t, sqlDB, "SELECT updated_at::text FROM users", &before)
		mustExec(t, "UPDATE users SET display_name = 'Admin'")
		mustQuery(t, sqlDB, "SELECT updated_at::text FROM users", &after)
		if before == after {
			t.Error("updated_at was not bumped by the trigger")
		}
	})

	t.Run("identities", func(t *testing.T) {
		mustExec(t, "INSERT INTO identities (name, client_secret_hash, allow_patterns) VALUES ('jellyfin', 'h', '{\"jellyfin/*\",\"shared/TZ\"}')")
		wantViolation(t, "identities_name_unique", "INSERT INTO identities (name, client_secret_hash) VALUES ('jellyfin', 'h')")
		var clientID, patterns string
		mustQuery(t, sqlDB, "SELECT client_id::text, array_to_string(allow_patterns, ',') FROM identities", &clientID, &patterns)
		if len(clientID) != 36 {
			t.Errorf("client_id %q is not a uuid", clientID)
		}
		if patterns != "jellyfin/*,shared/TZ" {
			t.Errorf("allow_patterns round trip: %q", patterns)
		}
	})

	t.Run("access tokens", func(t *testing.T) {
		const q = "INSERT INTO access_tokens (token_hash, principal_type, principal_id, expires_at) VALUES ($1, $2, gen_random_uuid(), now() + interval '1 hour')"
		hash := make([]byte, 32)
		mustExec(t, q, hash, "user")
		wantViolation(t, "access_tokens_token_hash_unique", q, hash, "identity")
		wantViolation(t, "access_tokens_token_hash_sha256", q, []byte("short"), "user")
		wantViolation(t, "access_tokens_principal_type", q, append([]byte{1}, hash[1:]...), "robot")
	})

	t.Run("kms keys", func(t *testing.T) {
		mustExec(t, "INSERT INTO kms_keys (version, wrapped_key, active) VALUES (1, '\\x00', true)")
		wantViolation(t, "kms_keys_version_unique", "INSERT INTO kms_keys (version, wrapped_key) VALUES (1, '\\x00')")
		wantViolation(t, "kms_keys_version_positive", "INSERT INTO kms_keys (version, wrapped_key) VALUES (0, '\\x00')")
		wantViolation(t, "kms_keys_one_active_idx", "INSERT INTO kms_keys (version, wrapped_key, active) VALUES (2, '\\x00', true)")
		mustExec(t, "INSERT INTO kms_keys (version, wrapped_key, active) VALUES (2, '\\x00', false)")
	})

	t.Run("secrets", func(t *testing.T) {
		mustExec(t, "INSERT INTO secrets (key) VALUES ('jellyfin/DB_PASSWORD')")
		wantViolation(t, "secrets_key_live_idx", "INSERT INTO secrets (key) VALUES ('jellyfin/DB_PASSWORD')")
		// Only the rules no policy can turn off are in the constraint; the
		// rest is HEARTHKEY_KEY_CHECK_* and lives in model.KeyPolicy.
		for _, bad := range []string{"", "a/*", strings.Repeat("k", 257)} {
			wantViolation(t, "secrets_key_format", "INSERT INTO secrets (key) VALUES ($1)", bad)
		}
		for _, loose := range []string{"has space", "a//b", "db:host", "ünicode", strings.Repeat("ü", 256)} {
			mustExec(t, "INSERT INTO secrets (key) VALUES ($1)", loose)
		}
		wantViolation(t, "secrets_current_version_nonnegative", "INSERT INTO secrets (key, current_version) VALUES ('neg', -1)")

		// Soft delete frees the key for a new live row and keeps the old one.
		mustExec(t, "UPDATE secrets SET deleted_at = now() WHERE key = 'jellyfin/DB_PASSWORD'")
		mustExec(t, "INSERT INTO secrets (key) VALUES ('jellyfin/DB_PASSWORD')")
		var n int
		mustQuery(t, sqlDB, "SELECT count(*) FROM secrets WHERE key = 'jellyfin/DB_PASSWORD'", &n)
		if n != 2 {
			t.Errorf("expected deleted and live rows, got %d", n)
		}
	})

	t.Run("secret versions", func(t *testing.T) {
		const q = "INSERT INTO secret_versions (secret_id, version, ciphertext, kms_key_version, created_by_type, created_by_id) " +
			"SELECT id, $1, '\\x00', $2, $3, gen_random_uuid() FROM secrets WHERE deleted_at IS NULL"
		mustExec(t, q, 1, 1, "user")
		mustExec(t, q, 2, 2, "identity")
		wantViolation(t, "secret_versions_secret_version_unique", q, 1, 1, "user")
		wantViolation(t, "secret_versions_version_positive", q, 0, 1, "user")
		wantViolation(t, "secret_versions_kms_key_version_fkey", q, 3, 99, "user")
		wantViolation(t, "secret_versions_created_by_type", q, 3, 1, "robot")

		// Hard-deleting a secret takes its history with it; the wrapped key stays referenced otherwise.
		wantViolation(t, "secret_versions_kms_key_version_fkey", "DELETE FROM kms_keys WHERE version = 2")
		mustExec(t, "DELETE FROM secrets WHERE deleted_at IS NULL")
		var n int
		mustQuery(t, sqlDB, "SELECT count(*) FROM secret_versions", &n)
		if n != 0 {
			t.Errorf("versions survived cascade: %d", n)
		}
	})
}

func mustQuery(t *testing.T, sqlDB *sql.DB, q string, dest ...any) {
	t.Helper()
	if err := sqlDB.QueryRow(q).Scan(dest...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

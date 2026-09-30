package db

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"
)

// Milestone 1 is not carried over. A database holding its flat secrets
// migrates to the new schema with no projects and no secrets left, and the
// Down of that migration restores the previous schema, data or no data.
func TestProjectsMigrationCarriesNothingOver(t *testing.T) {
	sqlDB, dsn := testDB(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// A milestone 1 install: the schema before projects, with secrets in it.
	provider, err := newProvider(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 5); err != nil {
		t.Fatalf("up to 00005: %v", err)
	}
	for _, q := range []string{
		"INSERT INTO users (email, password_hash, first_name, last_name) VALUES ('admin@example.com', '$h', 'Ada', 'Lovelace')",
		"INSERT INTO kms_keys (version, wrapped_key, active) VALUES (1, '\\x00', true)",
		"INSERT INTO secrets (key) VALUES ('jellyfin/DB_PASSWORD'), ('shared/TZ')",
		"INSERT INTO secret_versions (secret_id, version, ciphertext, kms_key_version, created_by_type, created_by_id) " +
			"SELECT id, 1, '\\x01', 1, 'user', (SELECT id FROM users) FROM secrets",
	} {
		if _, err := sqlDB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if n := countRows(t, sqlDB, "secrets"); n != 2 {
		t.Fatalf("seeded %d secrets", n)
	}

	// Migrating leaves no project, no folder and no secret, and keeps the
	// people.
	if err := Migrate(ctx, dsn, log); err != nil {
		t.Fatalf("up: %v", err)
	}
	for table, want := range map[string]int{"projects": 0, "environments": 0, "folders": 0, "secrets": 0, "secret_versions": 0, "users": 1} {
		if n := countRows(t, sqlDB, table); n != want {
			t.Errorf("%s: %d rows, want %d", table, n, want)
		}
	}
	// The person who ran setup is the instance administrator, and the
	// migration is what gives an existing install that membership.
	var status, role string
	if err := sqlDB.QueryRow("SELECT u.status, mr.role FROM users u "+
		"JOIN memberships m ON m.user_id = u.id AND m.project_id IS NULL "+
		"JOIN membership_roles mr ON mr.membership_id = m.id").Scan(&status, &role); err != nil {
		t.Fatalf("instance membership: %v", err)
	}
	if status != "active" || role != "admin" {
		t.Errorf("existing user is %q with role %q, want active admin", status, role)
	}

	// The Down of the folders migration restores the environment on a secret
	// and the key that carries its path.
	// Each step names its target version, so that migrations added after
	// folders come off first instead of being mistaken for it.
	provider, err = newProvider(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 6); err != nil {
		t.Fatalf("down from folders: %v", err)
	}
	if tableExists(t, sqlDB, "folders") {
		t.Error("folders survived its down migration")
	}
	if !columnExists(t, sqlDB, "secrets", "environment_id") || columnExists(t, sqlDB, "secrets", "folder_id") {
		t.Error("the environment column was not restored on secrets")
	}
	if !indexExists(t, sqlDB, "secrets_env_key_live_idx") || indexExists(t, sqlDB, "secrets_folder_key_live_idx") {
		t.Error("the environment-scoped index was not restored")
	}

	// And the Down below it restores the schema before projects: no
	// projects, no environment on a secret, and the flat unique index back
	// in force.
	if _, err := provider.DownTo(ctx, 5); err != nil {
		t.Fatalf("down from projects: %v", err)
	}
	for _, table := range []string{"projects", "environments"} {
		if tableExists(t, sqlDB, table) {
			t.Errorf("%s survived the down migration", table)
		}
	}
	if columnExists(t, sqlDB, "secrets", "environment_id") {
		t.Error("secrets.environment_id survived the down migration")
	}
	if !indexExists(t, sqlDB, "secrets_key_live_idx") {
		t.Error("the flat unique index was not restored")
	}
	if indexExists(t, sqlDB, "secrets_env_key_live_idx") {
		t.Error("the environment-scoped index survived the down migration")
	}
	if _, err := sqlDB.Exec("INSERT INTO secrets (key) VALUES ('back/TO_FLAT')"); err != nil {
		t.Fatalf("insert into the restored schema: %v", err)
	}
	if _, err := sqlDB.Exec("INSERT INTO secrets (key) VALUES ('back/TO_FLAT')"); err == nil {
		t.Error("the restored schema accepts a duplicate live key")
	}

	// And up again, from a database that is not empty.
	if err := Migrate(ctx, dsn, log); err != nil {
		t.Fatalf("second up: %v", err)
	}
	if n := countRows(t, sqlDB, "secrets"); n != 0 {
		t.Errorf("%d secrets survived the second up", n)
	}
}

// Projects made before colours were stored are each given one of the ten,
// so the column can be NOT NULL from the start.
func TestProjectColorMigrationFillsExisting(t *testing.T) {
	sqlDB, dsn := testDB(t)
	ctx := context.Background()
	provider, err := newProvider(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 21); err != nil {
		t.Fatalf("up to 00021: %v", err)
	}
	for _, q := range []string{
		"INSERT INTO users (email, password_hash, first_name, last_name) VALUES ('admin@example.com', '$h', 'Ada', 'Lovelace')",
		"INSERT INTO projects (name, slug, created_by) SELECT 'Homelab', 'homelab', id FROM users",
		"INSERT INTO projects (name, slug, created_by, deleted_at) SELECT 'Old', 'old', id, now() FROM users",
	} {
		if _, err := sqlDB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := Migrate(ctx, dsn, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("up: %v", err)
	}
	var n int
	mustQuery(t, sqlDB, "SELECT count(*) FROM projects WHERE color IN "+
		"('red', 'orange', 'amber', 'lime', 'green', 'teal', 'sky', 'blue', 'violet', 'pink')", &n)
	if n != 2 {
		t.Fatalf("%d of 2 projects have a colour", n)
	}
}

func countRows(t *testing.T, sqlDB *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := sqlDB.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func tableExists(t *testing.T, sqlDB *sql.DB, table string) bool {
	t.Helper()
	var n int
	if err := sqlDB.QueryRow("SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1", table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func columnExists(t *testing.T, sqlDB *sql.DB, table, column string) bool {
	t.Helper()
	var n int
	if err := sqlDB.QueryRow("SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2", table, column).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func indexExists(t *testing.T, sqlDB *sql.DB, name string) bool {
	t.Helper()
	var n int
	if err := sqlDB.QueryRow("SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1", name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

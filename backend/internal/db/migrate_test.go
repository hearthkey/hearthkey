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
	// Every column a later migration adds to an existing table, so that a step
	// down and up again cannot quietly lose one.
	for _, col := range [][2]string{
		{"access_tokens", "kind"}, {"users", "locale"},
		{"access_tokens", "auth_methods"}, {"access_tokens", "mfa_at"}, {"access_tokens", "stepped_up_at"},
		{"projects", "organization_id"}, {"memberships", "organization_id"},
		{"memberships", "group_id"}, {"instance_privileges", "group_id"},
		{"membership_roles", "custom_role_id"}, {"projects", "hidden_roles"},
		{"users", "organization_id"}, {"identities", "organization_id"}, {"groups", "organization_id"},
	} {
		table, column := col[0], col[1]
		var n int
		if err := sqlDB.QueryRow("SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2",
			table, column).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s.%s missing after up (n=%d, err=%v)", table, column, n, err)
		}
	}
	for _, table := range []string{"instance_settings", "users", "identities", "access_tokens", "kms_keys", "secrets", "secret_versions", "cli_logins", "projects", "environments", "folders", "user_action_tokens", "memberships", "membership_roles", "additional_privileges", "user_photos", "instance_privileges", "auth_challenges", "user_totp", "user_recovery_codes", "user_passkeys", "groups", "group_members", "project_roles", "organizations"} {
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
		mustExec(t, "INSERT INTO identities (name, client_secret_hash) VALUES ('jellyfin', 'h')")
		wantViolation(t, "identities_name_unique", "INSERT INTO identities (name, client_secret_hash) VALUES ('jellyfin', 'h')")
		var clientID string
		mustQuery(t, sqlDB, "SELECT client_id::text FROM identities", &clientID)
		if len(clientID) != 36 {
			t.Errorf("client_id %q is not a uuid", clientID)
		}
		// An identity's row is a name, a credential and who owns it, and
		// carries no access of its own: what it may do is its memberships'
		// answer. The whole column list is pinned, so the column it once kept
		// its access in cannot come back and nothing can replace it unnoticed.
		var columns string
		mustQuery(t, sqlDB, "SELECT string_agg(column_name, ',' ORDER BY column_name)"+
			" FROM information_schema.columns WHERE table_schema = current_schema()"+
			" AND table_name = 'identities'", &columns)
		if columns != "client_id,client_secret_hash,created_at,created_by,id,last_login_at,name,organization_id,updated_at" {
			t.Errorf("identities columns: %s", columns)
		}
	})

	t.Run("access tokens", func(t *testing.T) {
		const q = "INSERT INTO access_tokens (token_hash, principal_type, principal_id, kind, expires_at) VALUES ($1, $2, gen_random_uuid(), 'browser', now() + interval '1 hour')"
		hash := make([]byte, 32)
		mustExec(t, q, hash, "user")
		wantViolation(t, "access_tokens_token_hash_unique", q, hash, "identity")
		wantViolation(t, "access_tokens_token_hash_sha256", q, []byte("short"), "user")
		wantViolation(t, "access_tokens_principal_type", q, append([]byte{1}, hash[1:]...), "robot")
		// How a session came about is a fixed enumeration, and what it keeps
		// of a user agent is bounded, since the string comes from a client.
		wantViolation(t, "access_tokens_kind",
			"INSERT INTO access_tokens (token_hash, principal_type, principal_id, kind, expires_at) "+
				"VALUES ($1, 'user', gen_random_uuid(), 'carrier-pigeon', now())", append([]byte{2}, hash[1:]...))
		wantViolation(t, "access_tokens_user_agent_length",
			"INSERT INTO access_tokens (token_hash, principal_type, principal_id, kind, user_agent, expires_at) "+
				"VALUES ($1, 'user', gen_random_uuid(), 'browser', $2, now())", append([]byte{3}, hash[1:]...), strings.Repeat("u", 257))
	})

	t.Run("users locale", func(t *testing.T) {
		const q = "UPDATE users SET locale = $1 WHERE email = 'admin@example.com'"
		for _, good := range []string{"en", "pt-BR", "en-XA", "zh-Hans-CN"} {
			mustExec(t, q, good)
		}
		// The grammar is model.ValidateLocale's, and the two must stay in step.
		for _, bad := range []string{"", "e", "english-", "en_US", "en-", strings.Repeat("e", 36)} {
			wantViolation(t, "users_locale_format", q, bad)
		}
		mustExec(t, "UPDATE users SET locale = NULL WHERE email = 'admin@example.com'")
	})

	t.Run("user action tokens", func(t *testing.T) {
		const q = "INSERT INTO user_action_tokens (user_id, purpose, token_hash, expires_at) " +
			"SELECT id, $1, $2, now() + interval '1 hour' FROM users WHERE email = 'admin@example.com'"
		hash := make([]byte, 32)
		mustExec(t, q, "invite", hash)
		// One link per user and purpose: issuing a new one replaces it.
		wantViolation(t, "user_action_tokens_user_purpose_unique", q, "invite", append([]byte{1}, hash[1:]...))
		wantViolation(t, "user_action_tokens_token_hash_unique", q, "password_reset", hash)
		wantViolation(t, "user_action_tokens_token_hash_sha256", q, "password_reset", []byte("short"))
		wantViolation(t, "user_action_tokens_purpose", q, "something_else", append([]byte{2}, hash[1:]...))
		wantViolation(t, "user_action_tokens_new_email_lowercase",
			"INSERT INTO user_action_tokens (user_id, purpose, token_hash, new_email, expires_at) "+
				"SELECT id, 'email_change', $1, 'Mixed@example.com', now() FROM users WHERE email = 'admin@example.com'",
			append([]byte{3}, hash[1:]...))

		// Deleting the person takes their links with them.
		mustExec(t, "INSERT INTO users (email, password_hash, first_name, last_name) VALUES ('temp@example.com', 'h', 'T', 'U')")
		mustExec(t, "INSERT INTO user_action_tokens (user_id, purpose, token_hash, expires_at) "+
			"SELECT id, 'invite', $1, now() FROM users WHERE email = 'temp@example.com'", append([]byte{4}, hash[1:]...))
		mustExec(t, "DELETE FROM users WHERE email = 'temp@example.com'")
		var n int
		mustQuery(t, sqlDB, "SELECT count(*) FROM user_action_tokens", &n)
		if n != 1 {
			t.Errorf("%d tokens after the cascade, want 1", n)
		}
		// An invited user has no password hash; that is why the column is nullable.
		mustExec(t, "INSERT INTO users (email, first_name, last_name, status) VALUES ('invited@example.com', '', '', 'invited')")
		wantViolation(t, "users_status", "INSERT INTO users (email, first_name, last_name, status) VALUES ('odd@example.com', '', '', 'somewhere')")
		mustExec(t, "DELETE FROM users WHERE email = 'invited@example.com'")
	})

	t.Run("memberships", func(t *testing.T) {
		// One membership per scope and principal: the instance scope is a
		// NULL project, and NULLS NOT DISTINCT is what makes it collide with
		// itself.
		const instance = "INSERT INTO memberships (project_id, user_id) SELECT NULL, id FROM users"
		mustExec(t, instance)
		wantViolation(t, "memberships_user_scope_idx", instance)
		wantViolation(t, "memberships_one_principal", "INSERT INTO memberships (project_id) VALUES (NULL)")
		wantViolation(t, "memberships_one_principal",
			"INSERT INTO memberships (user_id, identity_id) VALUES ((SELECT id FROM users), (SELECT id FROM identities))")

		mustExec(t, "INSERT INTO identities (name, client_secret_hash) VALUES ('throwaway', 'h')")
		const attach = "INSERT INTO memberships (project_id, identity_id) SELECT NULL, id FROM identities WHERE name = 'throwaway'"
		mustExec(t, attach)
		wantViolation(t, "memberships_identity_scope_idx", attach)

		const roles = "INSERT INTO membership_roles (membership_id, role) SELECT id, $1 FROM memberships WHERE identity_id IS NOT NULL"
		mustExec(t, roles, "member")
		wantViolation(t, "membership_roles_membership_role_unique", roles, "member")
		wantViolation(t, "membership_roles_temporary_window",
			"INSERT INTO membership_roles (membership_id, role, is_temporary) SELECT id, 'viewer', true FROM memberships WHERE identity_id IS NOT NULL")
		// The marker and the id go together: 'custom' means nothing without a
		// role behind it, and a role behind anything else would be ignored.
		wantViolation(t, "membership_roles_custom_role", roles, "custom")

		// Deleting the identity takes its membership and its roles with it,
		// leaving the user's.
		mustExec(t, "DELETE FROM identities WHERE name = 'throwaway'")
		var n int
		mustQuery(t, sqlDB, "SELECT count(*) FROM memberships", &n)
		if n != 1 {
			t.Errorf("%d memberships after the cascade, want only the user's", n)
		}
		mustQuery(t, sqlDB, "SELECT count(*) FROM membership_roles", &n)
		if n != 0 {
			t.Errorf("%d role rows survived the cascade", n)
		}
	})

	t.Run("additional privileges", func(t *testing.T) {
		// A privilege hangs off a membership, whichever principal holds it,
		// and carries a slug that is unique on that membership.
		mustExec(t, "INSERT INTO identities (name, client_secret_hash) VALUES ('privileged', 'h')")
		mustExec(t, "INSERT INTO memberships (project_id, identity_id) SELECT NULL, id FROM identities WHERE name = 'privileged'")
		const holder = "(SELECT id FROM memberships WHERE identity_id = (SELECT id FROM identities WHERE name = 'privileged'))"
		const grant = "INSERT INTO additional_privileges (membership_id, slug, permissions) VALUES (" + holder + ", $1, $2)"
		mustExec(t, grant, "shared-tz", `[{"subject": "secrets", "action": ["readValue"]}]`)
		wantViolation(t, "additional_privileges_membership_slug_unique", grant, "shared-tz", `[]`)
		// The slug grammar is model.ValidateSlug's, as a project's is.
		for _, bad := range []string{"", "-lead", "Upper", "has space", strings.Repeat("s", 65),
			"3f2504e0-4f89-11d3-9a0c-0305e82c3301"} {
			wantViolation(t, "additional_privileges_slug_format", grant, bad, `[]`)
		}
		// A temporary privilege carries the whole window or none of it, and an
		// expired one is a row like any other: expiry is a filter in the query
		// that reads it, never a constraint and never a job.
		wantViolation(t, "additional_privileges_temporary_window",
			"INSERT INTO additional_privileges (membership_id, slug, permissions, is_temporary)"+
				" VALUES ("+holder+", 'half-a-window', '[]'::jsonb, true)")
		mustExec(t, "INSERT INTO additional_privileges (membership_id, slug, permissions, is_temporary, temporary_mode,"+
			" temporary_range, temporary_access_start_time, temporary_access_end_time)"+
			" VALUES ("+holder+", 'lapsed', '[]'::jsonb, true, 'relative', '1m',"+
			" now() - interval '2 minutes', now() - interval '1 minute')")

		var before, after string
		mustQuery(t, sqlDB, "SELECT updated_at::text FROM additional_privileges WHERE slug = 'lapsed'", &before)
		mustExec(t, "UPDATE additional_privileges SET permissions = '[]'::jsonb WHERE slug = 'lapsed'")
		mustQuery(t, sqlDB, "SELECT updated_at::text FROM additional_privileges WHERE slug = 'lapsed'", &after)
		if before == after {
			t.Error("updated_at was not bumped by the trigger")
		}

		// Removing the principal removes the membership and the privileges on it.
		mustExec(t, "DELETE FROM identities WHERE name = 'privileged'")
		var n int
		mustQuery(t, sqlDB, "SELECT count(*) FROM additional_privileges", &n)
		if n != 0 {
			t.Errorf("%d privileges survived the cascade", n)
		}
	})

	t.Run("instance privileges", func(t *testing.T) {
		const grant = "INSERT INTO instance_privileges (user_id, permissions, created_by) " +
			"SELECT id, $1, id FROM users WHERE email = 'admin@example.com'"
		mustExec(t, grant, `[{"subject": "project", "action": ["create"]}]`)
		// Exactly one holder column is set; group_id widens this check.
		wantViolation(t, "instance_privileges_one_holder",
			"INSERT INTO instance_privileges (permissions) VALUES ('[]'::jsonb)")
		// A temporary grant carries the whole window or none of it.
		wantViolation(t, "instance_privileges_temporary_window",
			"INSERT INTO instance_privileges (user_id, permissions, is_temporary) "+
				"SELECT id, '[]'::jsonb, true FROM users WHERE email = 'admin@example.com'")
		// An expired window is a row like any other: expiry is a filter in the
		// query that reads it, never a constraint and never a job.
		mustExec(t, "INSERT INTO instance_privileges (user_id, permissions, created_by, is_temporary, temporary_mode,"+
			" temporary_range, temporary_access_start_time, temporary_access_end_time)"+
			" SELECT id, '[]'::jsonb, id, true, 'relative', '1m', now() - interval '2 minutes', now() - interval '1 minute'"+
			" FROM users WHERE email = 'admin@example.com'")

		// Deleting the holder takes the grant with it; deleting whoever
		// granted it leaves the grant and clears the attribution.
		mustExec(t, "INSERT INTO users (email, password_hash, first_name, last_name) VALUES ('holder@example.com', 'h', 'H', 'R')")
		mustExec(t, "INSERT INTO instance_privileges (user_id, permissions, created_by)"+
			" SELECT h.id, '[]'::jsonb, a.id FROM users h, users a"+
			" WHERE h.email = 'holder@example.com' AND a.email = 'admin@example.com'")
		mustExec(t, "INSERT INTO instance_privileges (user_id, permissions, created_by)"+
			" SELECT a.id, '[]'::jsonb, h.id FROM users h, users a"+
			" WHERE h.email = 'holder@example.com' AND a.email = 'admin@example.com'")
		mustExec(t, "DELETE FROM users WHERE email = 'holder@example.com'")
		var n int
		mustQuery(t, sqlDB, "SELECT count(*) FROM instance_privileges", &n)
		if n != 3 {
			t.Errorf("%d grants after the holder went, want the three held by the administrator", n)
		}
		mustQuery(t, sqlDB, "SELECT count(*) FROM instance_privileges WHERE created_by IS NULL", &n)
		if n != 1 {
			t.Errorf("%d grants outlived their granter with the attribution cleared, want 1", n)
		}
		mustExec(t, "DELETE FROM instance_privileges")
	})

	t.Run("groups", func(t *testing.T) {
		mustExec(t, "INSERT INTO groups (name, slug) VALUES ('Platform', 'platform')")
		wantViolation(t, "groups_slug_unique", "INSERT INTO groups (name, slug) VALUES ('Again', 'platform')")
		for _, bad := range []string{"", "-lead", "Upper", "has space", strings.Repeat("s", 65),
			"3f2504e0-4f89-11d3-9a0c-0305e82c3301"} {
			wantViolation(t, "groups_slug_format", "INSERT INTO groups (name, slug) VALUES ('X', $1)", bad)
		}
		wantViolation(t, "groups_name_length", "INSERT INTO groups (name, slug) VALUES ('', 'empty-name')")
		// Only a group made here exists; the directory sources are reserved so
		// that a synced group can be told apart and refused every write.
		wantViolation(t, "groups_source", "INSERT INTO groups (name, slug, source) VALUES ('X', 'elsewhere', 'carrier-pigeon')")
		mustExec(t, "INSERT INTO groups (name, slug, source, external_id) VALUES ('Synced', 'synced', 'oidc', 'abc')")

		// Exactly one principal per member row, one row per pair, and a group
		// holds users and identities alike.
		const member = "INSERT INTO group_members (group_id, user_id) SELECT g.id, u.id FROM groups g, users u WHERE g.slug = 'platform' AND u.email = 'admin@example.com'"
		mustExec(t, member)
		wantViolation(t, "group_members_group_user_unique", member)
		wantViolation(t, "group_members_one_principal",
			"INSERT INTO group_members (group_id) SELECT id FROM groups WHERE slug = 'platform'")
		wantViolation(t, "group_members_one_principal",
			"INSERT INTO group_members (group_id, user_id, identity_id) SELECT g.id, u.id, i.id FROM groups g, users u, identities i WHERE g.slug = 'platform' AND u.email = 'admin@example.com'")
		mustExec(t, "INSERT INTO group_members (group_id, identity_id) SELECT g.id, i.id FROM groups g, identities i WHERE g.slug = 'platform'")

		// Groups do not nest, and the schema is what says so: a member row has
		// a column for a user and one for an identity, and none for a group.
		var columns string
		mustQuery(t, sqlDB, "SELECT string_agg(column_name, ',' ORDER BY column_name) FROM information_schema.columns "+
			"WHERE table_schema = current_schema() AND table_name = 'group_members'", &columns)
		if columns != "created_at,group_id,id,identity_id,user_id" {
			t.Errorf("group_members columns %q: a member is a user or an identity, never a group", columns)
		}

		// A group joins a project exactly as a principal does, and holds at
		// most one instance role.
		const joins = "INSERT INTO memberships (project_id, group_id) SELECT NULL, id FROM groups WHERE slug = 'platform'"
		mustExec(t, joins)
		wantViolation(t, "memberships_group_scope_idx", joins)
		wantViolation(t, "memberships_one_principal",
			"INSERT INTO memberships (user_id, group_id) SELECT u.id, g.id FROM users u, groups g WHERE u.email = 'admin@example.com' AND g.slug = 'platform'")

		// And can hold an instance privilege, which is the other holder column
		// the widened check covers.
		mustExec(t, "INSERT INTO instance_privileges (group_id, permissions) SELECT id, '[]'::jsonb FROM groups WHERE slug = 'platform'")
		wantViolation(t, "instance_privileges_one_holder",
			"INSERT INTO instance_privileges (user_id, group_id, permissions) SELECT u.id, g.id, '[]'::jsonb FROM users u, groups g WHERE u.email = 'admin@example.com' AND g.slug = 'platform'")

		// Deleting the group takes its members, its memberships and its grants
		// with it, and leaves the people and identities themselves alone.
		mustExec(t, "DELETE FROM groups WHERE slug = 'platform'")
		var n int
		for _, table := range []string{"group_members", "instance_privileges"} {
			mustQuery(t, sqlDB, "SELECT count(*) FROM "+table, &n) //nolint:gosec // table is one of the two literals above
			if n != 0 {
				t.Errorf("%d rows left in %s after the group went", n, table)
			}
		}
		mustQuery(t, sqlDB, "SELECT count(*) FROM memberships WHERE group_id IS NOT NULL", &n)
		if n != 0 {
			t.Errorf("%d group memberships survived the cascade", n)
		}
		mustQuery(t, sqlDB, "SELECT count(*) FROM identities", &n)
		if n != 1 {
			t.Errorf("%d identities after the group went, want the one it held", n)
		}
		mustExec(t, "DELETE FROM groups")
	})

	t.Run("kms keys", func(t *testing.T) {
		mustExec(t, "INSERT INTO kms_keys (version, wrapped_key, active) VALUES (1, '\\x00', true)")
		wantViolation(t, "kms_keys_version_unique", "INSERT INTO kms_keys (version, wrapped_key) VALUES (1, '\\x00')")
		wantViolation(t, "kms_keys_version_positive", "INSERT INTO kms_keys (version, wrapped_key) VALUES (0, '\\x00')")
		wantViolation(t, "kms_keys_one_active_idx", "INSERT INTO kms_keys (version, wrapped_key, active) VALUES (2, '\\x00', true)")
		mustExec(t, "INSERT INTO kms_keys (version, wrapped_key, active) VALUES (2, '\\x00', false)")
	})

	t.Run("projects", func(t *testing.T) {
		mustExec(t, "INSERT INTO projects (name, slug, created_by, color) SELECT 'Homelab', 'homelab', id, 'blue' FROM users")
		wantViolation(t, "projects_slug_live_idx", "INSERT INTO projects (name, slug, created_by, color) SELECT 'Again', 'homelab', id, 'blue' FROM users")
		// The slug grammar is model.ValidateSlug's; a UUID in either spelling
		// is refused so a path segment is a slug or an id, never both.
		for _, bad := range []string{"", "-lead", "trail-", "Upper", "has space", "under_score", strings.Repeat("s", 65),
			"3f2504e0-4f89-11d3-9a0c-0305e82c3301", "3f2504e04f8911d39a0c0305e82c3301"} {
			wantViolation(t, "projects_slug_format", "INSERT INTO projects (name, slug, created_by, color) SELECT 'X', $1, id, 'blue' FROM users", bad)
		}
		wantViolation(t, "projects_name_length", "INSERT INTO projects (name, slug, created_by, color) SELECT '', 'empty-name', id, 'blue' FROM users")
		wantViolation(t, "projects_name_length", "INSERT INTO projects (name, slug, created_by, color) SELECT $1, 'long-name', id, 'blue' FROM users", strings.Repeat("n", 65))
		wantViolation(t, "projects_description_length", "INSERT INTO projects (name, slug, description, created_by, color) SELECT 'X', 'long-desc', $1, id, 'blue' FROM users", strings.Repeat("d", 257))
		// The colour is one of the ten, and there is always one: the service
		// chooses it, so the column has no default.
		wantViolation(t, "projects_color_value", "INSERT INTO projects (name, slug, created_by, color) SELECT 'X', 'mauve', id, 'mauve' FROM users")

		// Soft delete frees the slug and keeps the row.
		mustExec(t, "INSERT INTO projects (name, slug, created_by, deleted_at, color) SELECT 'Old', 'old', id, now(), 'blue' FROM users")
		mustExec(t, "INSERT INTO projects (name, slug, created_by, color) SELECT 'New', 'old', id, 'blue' FROM users")
		// A new project hides no role: hiding is a choice removed, and the
		// column starts empty rather than null.
		var hidden string
		mustQuery(t, sqlDB, "SELECT hidden_roles::text FROM projects WHERE slug = 'homelab'", &hidden)
		if hidden != "{}" {
			t.Errorf("hidden_roles %q on a new project", hidden)
		}
	})

	// A custom role belongs to one project, and an assignment that names one
	// keeps it: the foreign key is RESTRICT, so a role that is assigned cannot
	// be deleted out from under it.
	t.Run("project roles", func(t *testing.T) {
		const project = "(SELECT id FROM projects WHERE slug = 'homelab')"
		const role = "INSERT INTO project_roles (project_id, name, slug, permissions) VALUES (" + project + ", $1, $2, '[]'::jsonb)"
		mustExec(t, role, "Operator", "operator")
		wantViolation(t, "project_roles_project_slug_unique", role, "Again", "operator")
		for _, bad := range []string{"", "-lead", "Upper", "has space", strings.Repeat("s", 65),
			"3f2504e0-4f89-11d3-9a0c-0305e82c3301"} {
			wantViolation(t, "project_roles_slug_format", role, "X", bad)
		}
		wantViolation(t, "project_roles_name_length", role, "", "empty-name")
		wantViolation(t, "project_roles_description_length",
			"INSERT INTO project_roles (project_id, name, slug, description, permissions) VALUES ("+project+", 'X', 'long-desc', $1, '[]'::jsonb)",
			strings.Repeat("d", 257))
		mustExec(t, role, "Deployer", "deployer")

		mustExec(t, "INSERT INTO memberships (project_id, user_id) SELECT "+project+", id FROM users WHERE email = 'admin@example.com'")
		const holder = "(SELECT id FROM memberships WHERE project_id = " + project + ")"
		const assign = "INSERT INTO membership_roles (membership_id, role, custom_role_id) SELECT " + holder +
			", 'custom', id FROM project_roles WHERE slug = $1"
		// Two custom roles on one membership are two rows; the same one twice
		// is not, which is what widening the unique key with the role keeps.
		mustExec(t, assign, "operator")
		mustExec(t, assign, "deployer")
		wantViolation(t, "membership_roles_membership_role_unique", assign, "operator")
		wantViolation(t, "membership_roles_custom_role",
			"INSERT INTO membership_roles (membership_id, role, custom_role_id) SELECT "+holder+
				", 'member', id FROM project_roles WHERE slug = 'operator'")
		wantViolation(t, "membership_roles_custom_role_id_fkey", "DELETE FROM project_roles WHERE slug = 'operator'")

		// Deleting the project takes its roles and the assignments with it in
		// one cascade, so the RESTRICT never stands in the way of a purge.
		mustExec(t, "INSERT INTO projects (name, slug, created_by, color) SELECT 'Rolesy', 'rolesy', id, 'blue' FROM users WHERE email = 'admin@example.com'")
		const other = "(SELECT id FROM projects WHERE slug = 'rolesy')"
		mustExec(t, "INSERT INTO project_roles (project_id, name, slug, permissions) VALUES ("+other+", 'Operator', 'operator', '[]'::jsonb)")
		mustExec(t, "INSERT INTO memberships (project_id, user_id) SELECT "+other+", id FROM users WHERE email = 'admin@example.com'")
		mustExec(t, "INSERT INTO membership_roles (membership_id, role, custom_role_id) SELECT m.id, 'custom', r.id"+
			" FROM memberships m, project_roles r WHERE m.project_id = "+other+" AND r.project_id = "+other)
		mustExec(t, "DELETE FROM projects WHERE slug = 'rolesy'")
		var n int
		mustQuery(t, sqlDB, "SELECT count(*) FROM project_roles WHERE slug = 'operator'", &n)
		if n != 1 {
			t.Errorf("%d roles named operator after the cascade, want the one homelab holds", n)
		}

		// Tidy up: the later subtests work in homelab and a purge must not be
		// held up by an assignment this one made.
		mustExec(t, "DELETE FROM memberships WHERE project_id = "+project)
		mustExec(t, "DELETE FROM project_roles WHERE project_id = "+project)
	})

	t.Run("environments", func(t *testing.T) {
		const q = "INSERT INTO environments (project_id, name, slug, position) SELECT id, $1, $2, $3 FROM projects WHERE slug = 'homelab'"
		mustExec(t, q, "Development", "dev", 1)
		mustExec(t, q, "Production", "prod", 2)
		wantViolation(t, "environments_slug_live_idx", q, "Again", "dev", 3)
		wantViolation(t, "environments_position_unique", q, "Staging", "staging", 2)
		wantViolation(t, "environments_position_positive", q, "Staging", "staging", 0)
		wantViolation(t, "environments_slug_format", q, "Staging", "Staging", 3)
		// The same slug and position in another project are free.
		mustExec(t, "INSERT INTO environments (project_id, name, slug, position) SELECT id, 'Development', 'dev', 1 FROM projects WHERE slug = 'old' AND deleted_at IS NULL")

		// A reorder is one transaction: deferring the constraint lets the two
		// rows swap without a spare position in between.
		tx, err := sqlDB.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec("SET CONSTRAINTS environments_position_unique DEFERRED"); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec("UPDATE environments SET position = 3 - position WHERE slug IN ('dev', 'prod') AND position IN (1, 2)"); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("deferred reorder: %v", err)
		}

		// A soft delete releases the position for a live row to take, and two
		// rows deleted at the very same instant from the same position do not
		// collide with each other either.
		mustExec(t, "UPDATE environments SET deleted_at = '2026-01-01 00:00:00+00' WHERE slug = 'prod'")
		mustExec(t, q, "Staging", "staging", 1)
		mustExec(t, "UPDATE environments SET deleted_at = '2026-01-01 00:00:00+00' WHERE slug = 'staging'")
		mustExec(t, q, "Staging", "staging", 1)
	})

	t.Run("folders", func(t *testing.T) {
		// project is the project every folder below belongs to; the tree is
		// the project's, and every environment of it shares it.
		const project = "(SELECT id FROM projects WHERE slug = 'homelab')"
		// Every project has exactly one root. The project above was inserted
		// by hand after the migration ran, so it gets its root here, the way
		// store.CreateProject gives one to every new project.
		mustExec(t, "INSERT INTO folders (project_id, name, path) VALUES ("+project+", '', '/')")
		wantViolation(t, "folders_root_idx", "INSERT INTO folders (project_id, name, path) VALUES ("+project+", '', '/')")

		const root = "(SELECT id FROM folders WHERE project_id = " + project + " AND parent_id IS NULL)"
		const q = "INSERT INTO folders (project_id, parent_id, name, path) VALUES (" + project + ", " + root + ", $1, '/' || $1)"
		mustExec(t, q, "jellyfin")
		wantViolation(t, "folders_path_live_idx", q, "jellyfin")
		// A folder name is one segment: what a key may hold, minus / and *.
		for _, bad := range []string{"", "a/b", "a*", strings.Repeat("n", 257)} {
			wantViolation(t, "folders_name_format", q, bad)
		}
		for _, loose := range []string{"has space", "db:host", "ünicode"} {
			mustExec(t, q, loose)
		}
		// Only the root has no parent, and only the root is "/".
		wantViolation(t, "folders_path_format",
			"INSERT INTO folders (project_id, parent_id, name, path) VALUES ("+project+", "+root+", 'x', 'x')")
		wantViolation(t, "folders_path_format",
			"INSERT INTO folders (project_id, parent_id, name, path) VALUES ("+project+", "+root+", 'x', '/x/')")
		wantViolation(t, "folders_path_format",
			"INSERT INTO folders (project_id, parent_id, name, path) VALUES ("+project+", "+root+", 'x', '//x')")
		wantViolation(t, "folders_path_format",
			"INSERT INTO folders (project_id, name, path) VALUES ("+project+", '', '/x')")
		// A path over 1,024 characters, with names and a depth that both fit.
		wantViolation(t, "folders_path_format",
			"INSERT INTO folders (project_id, parent_id, name, path) VALUES ("+project+", "+root+", 'd', $1)",
			"/"+strings.TrimSuffix(strings.Repeat(strings.Repeat("d", 50)+"/", 32), "/"))
		// 32 levels fit; the one below does not.
		mustExec(t, "INSERT INTO folders (project_id, parent_id, name, path) VALUES ("+project+", "+root+", 'deep', $1)",
			"/"+strings.Repeat("d/", 31)+"deep")
		wantViolation(t, "folders_path_format",
			"INSERT INTO folders (project_id, parent_id, name, path) VALUES ("+project+", "+root+", 'deep', $1)",
			"/"+strings.Repeat("d/", 32)+"deep")

		// A soft delete frees the path for a new live row.
		mustExec(t, "UPDATE folders SET deleted_at = now() WHERE path = '/jellyfin' AND project_id = "+project)
		mustExec(t, q, "jellyfin")
	})

	t.Run("secrets", func(t *testing.T) {
		const env = "(SELECT e.id FROM environments e JOIN projects p ON p.id = e.project_id " +
			"WHERE p.slug = 'homelab' AND e.deleted_at IS NULL AND e.slug = "
		const dev, staging = env + "'dev')", env + "'staging')"
		const project = "(SELECT id FROM projects WHERE slug = 'homelab')"
		const folder = "(SELECT id FROM folders WHERE project_id = " + project +
			" AND path = '/jellyfin' AND deleted_at IS NULL)"
		const q = "INSERT INTO secrets (environment_id, folder_id, key) VALUES (" + dev + ", " + folder + ", $1)"
		mustExec(t, q, "DB_PASSWORD")
		wantViolation(t, "secrets_env_folder_key_live_idx", q, "DB_PASSWORD")
		// Only the rules no policy can turn off are in the constraint; the
		// rest is HEARTHKEY_KEY_CHECK_* and lives in model.KeyPolicy. The key
		// is the last segment now, so it cannot carry a separator either.
		for _, bad := range []string{"", "a*", "a/b", strings.Repeat("k", 257)} {
			wantViolation(t, "secrets_key_format", q, bad)
		}
		for _, loose := range []string{"has space", "db:host", "ünicode", strings.Repeat("ü", 256)} {
			mustExec(t, q, loose)
		}
		wantViolation(t, "secrets_current_version_nonnegative",
			"INSERT INTO secrets (environment_id, folder_id, key, current_version) VALUES ("+dev+", "+folder+", 'neg', -1)")
		wantViolation(t, "secrets_folder_id_fkey",
			"INSERT INTO secrets (environment_id, folder_id, key) VALUES ("+dev+", gen_random_uuid(), 'orphan')")
		wantViolation(t, "secrets_environment_id_fkey",
			"INSERT INTO secrets (environment_id, folder_id, key) VALUES (gen_random_uuid(), "+folder+", 'orphan')")

		// The same key in the root folder, and in the same folder of another
		// environment, are different secrets.
		mustExec(t, "INSERT INTO secrets (environment_id, folder_id, key) SELECT "+dev+", id, 'DB_PASSWORD' FROM folders WHERE project_id = "+project+" AND parent_id IS NULL")
		mustExec(t, "INSERT INTO secrets (environment_id, folder_id, key) VALUES ("+staging+", "+folder+", 'DB_PASSWORD')")

		// Soft delete frees the key for a new live row and keeps the old one.
		mustExec(t, "UPDATE secrets SET deleted_at = now() WHERE key = 'DB_PASSWORD' AND folder_id = "+folder+" AND environment_id = "+dev)
		mustExec(t, q, "DB_PASSWORD")
		var n int
		mustQuery(t, sqlDB, "SELECT count(*) FROM secrets WHERE key = 'DB_PASSWORD'", &n)
		if n != 4 {
			t.Errorf("expected the deleted row, its replacement, the root's and the other environment's, got %d", n)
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

	// Purging a project is the only operation that destroys ciphertext: the
	// cascade reaches its folders and its environments, the secrets in them
	// and every version.
	t.Run("purge cascades", func(t *testing.T) {
		mustExec(t, "INSERT INTO projects (name, slug, created_by, color) SELECT 'Purge', 'purge-me', id, 'blue' FROM users")
		mustExec(t, "INSERT INTO environments (project_id, name, slug, position) SELECT id, 'Development', 'dev', 1 FROM projects WHERE slug = 'purge-me'")
		const purged = "(SELECT id FROM projects WHERE slug = 'purge-me')"
		const purgedEnv = "(SELECT e.id FROM environments e JOIN projects p ON p.id = e.project_id WHERE p.slug = 'purge-me')"
		mustExec(t, "INSERT INTO folders (project_id, name, path) VALUES ("+purged+", '', '/')")
		mustExec(t, "INSERT INTO folders (project_id, parent_id, name, path) SELECT project_id, id, 'jellyfin', '/jellyfin'"+
			" FROM folders WHERE project_id = "+purged+" AND parent_id IS NULL")
		mustExec(t, "INSERT INTO secrets (environment_id, folder_id, key) SELECT "+purgedEnv+", id, 'K' FROM folders WHERE project_id = "+purged+" AND path = '/jellyfin'")
		mustExec(t, "INSERT INTO secret_versions (secret_id, version, ciphertext, kms_key_version, created_by_type, created_by_id) "+
			"SELECT id, 1, '\\x00', 1, 'user', gen_random_uuid() FROM secrets WHERE key = 'K'")
		mustExec(t, "DELETE FROM projects WHERE slug = 'purge-me'")
		var n int
		mustQuery(t, sqlDB, "SELECT count(*) FROM secrets WHERE key = 'K'", &n)
		if n != 0 {
			t.Errorf("%d secrets survived the purge", n)
		}
		mustQuery(t, sqlDB, "SELECT count(*) FROM folders WHERE path = '/jellyfin' AND project_id NOT IN (SELECT id FROM projects)", &n)
		if n != 0 {
			t.Errorf("%d folders survived the purge", n)
		}
		mustQuery(t, sqlDB, "SELECT count(*) FROM secret_versions", &n)
		if n != 0 {
			t.Errorf("%d versions survived the purge", n)
		}
	})

	// A profile photo is one row per person, holding only what the server
	// re-encoded, and it goes when the row it belongs to really does.
	t.Run("user photos", func(t *testing.T) {
		mustExec(t, "INSERT INTO users (email, password_hash, first_name, last_name) VALUES ('photo@example.com', 'h', 'P', 'Q')")
		const q = "INSERT INTO user_photos (user_id, content_type, bytes, sha256) " +
			"SELECT id, $1, $2, $3 FROM users WHERE email = 'photo@example.com'"
		hash := make([]byte, 32)
		jpg := []byte{0xff, 0xd8, 0xff}
		mustExec(t, q, "image/jpeg", jpg, hash)
		// One photo per person: a second one replaces it, it does not join it.
		wantViolation(t, "user_photos_pkey", q, "image/jpeg", jpg, hash)

		const other = "INSERT INTO user_photos (user_id, content_type, bytes, sha256) " +
			"SELECT id, $1, $2, $3 FROM users WHERE email = 'admin@example.com'"
		// Only the server's own re-encoding is ever stored.
		wantViolation(t, "user_photos_content_type", other, "image/png", jpg, hash)
		wantViolation(t, "user_photos_sha256", other, "image/jpeg", jpg, []byte("short"))
		wantViolation(t, "user_photos_bytes_present", other, "image/jpeg", []byte{}, hash)

		var before, after string
		mustQuery(t, sqlDB, "SELECT updated_at::text FROM user_photos", &before)
		mustExec(t, "UPDATE user_photos SET bytes = '\\xffd8ffdb'")
		mustQuery(t, sqlDB, "SELECT updated_at::text FROM user_photos", &after)
		if before == after {
			t.Error("updated_at was not bumped by the trigger")
		}

		mustExec(t, "DELETE FROM users WHERE email = 'photo@example.com'")
		var n int
		mustQuery(t, sqlDB, "SELECT count(*) FROM user_photos", &n)
		if n != 0 {
			t.Errorf("%d photos survived the cascade", n)
		}
	})

	// Two-step verification: one authenticator per person, ten recovery codes
	// replaced together, and challenges that are not sessions. Everything here
	// goes when the person does.
	t.Run("second factors", func(t *testing.T) {
		mustExec(t, "INSERT INTO users (email, password_hash, first_name, last_name) VALUES ('mfa@example.com', 'h', 'M', 'F')")
		const who = "(SELECT id FROM users WHERE email = 'mfa@example.com')"
		mustExec(t, "INSERT INTO user_totp (user_id, sealed_secret, kms_key_version) VALUES ("+who+", '\\x00', 1)")
		// One per person: the primary key is the user.
		wantViolation(t, "user_totp_pkey",
			"INSERT INTO user_totp (user_id, sealed_secret, kms_key_version) VALUES ("+who+", '\\x01', 1)")
		wantViolation(t, "user_totp_last_used_step", "UPDATE user_totp SET last_used_step = 0")

		const code = "INSERT INTO user_recovery_codes (user_id, code_hash) VALUES (" + who + ", $1)"
		hash := make([]byte, 32)
		mustExec(t, code, hash)
		// Only the SHA-256 is ever stored, and a person holds each code once.
		wantViolation(t, "user_recovery_codes_user_code_unique", code, hash)
		wantViolation(t, "user_recovery_codes_code_hash_sha256", code, []byte("short"))

		const challenge = "INSERT INTO auth_challenges (user_id, purpose, secret_hash, expires_at) VALUES (" +
			who + ", $1, $2, now() + interval '5 minutes')"
		mustExec(t, challenge, "mfa_login", hash)
		wantViolation(t, "auth_challenges_purpose", challenge, "something_else", make([]byte, 32))
		wantViolation(t, "auth_challenges_secret_hash_unique", challenge, "mfa_login", hash)
		wantViolation(t, "auth_challenges_attempts", "UPDATE auth_challenges SET attempts = -1")
		// A passkey-first sign-in names no user until the credential does.
		other := make([]byte, 32)
		other[0] = 1
		mustExec(t, "INSERT INTO auth_challenges (user_id, purpose, secret_hash, expires_at) "+
			"VALUES (NULL, 'passkey_login', $1, now() + interval '5 minutes')", other)

		// Passkeys hold public keys and counters, nothing secret. The
		// credential id is unique across the instance rather than per person,
		// because a passkey-first sign-in finds the person from it.
		const passkey = "INSERT INTO user_passkeys (user_id, credential_id, public_key, name) VALUES (" +
			who + ", $1, '\\x01', 'ThinkPad')"
		mustExec(t, passkey, []byte("cred-1"))
		wantViolation(t, "user_passkeys_credential_id_unique", passkey, []byte("cred-1"))
		wantViolation(t, "user_passkeys_credential_id_length", passkey, []byte{})
		wantViolation(t, "user_passkeys_public_key_present",
			"INSERT INTO user_passkeys (user_id, credential_id, public_key, name) VALUES ("+who+", $1, '\\x', 'x')",
			[]byte("cred-2"))
		wantViolation(t, "user_passkeys_aaguid_length", "UPDATE user_passkeys SET aaguid = '\\x0102'")
		wantViolation(t, "user_passkeys_sign_count", "UPDATE user_passkeys SET sign_count = -1")
		wantViolation(t, "user_passkeys_name_present", "UPDATE user_passkeys SET name = ''")

		// A session says how it was made, from a fixed vocabulary.
		wantViolation(t, "access_tokens_auth_methods", "UPDATE access_tokens SET auth_methods = ARRAY['sms']")

		mustExec(t, "DELETE FROM users WHERE email = 'mfa@example.com'")
		var n int
		for _, table := range []string{"user_totp", "user_recovery_codes", "user_passkeys"} {
			mustQuery(t, sqlDB, "SELECT count(*) FROM "+table, &n)
			if n != 0 {
				t.Errorf("%d rows survived the cascade in %s", n, table)
			}
		}
		mustQuery(t, sqlDB, "SELECT count(*) FROM auth_challenges", &n)
		if n != 1 {
			t.Errorf("%d challenges left, want the one that names nobody", n)
		}
	})
}

func mustQuery(t *testing.T, sqlDB *sql.DB, q string, dest ...any) {
	t.Helper()
	if err := sqlDB.QueryRow(q).Scan(dest...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

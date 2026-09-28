package db

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"reflect"
	"testing"
)

// Folders become the project's. Each environment's copy of a path is merged
// into one folder, every secret keeps its environment and follows its folder,
// and a stored secret-folders rule loses its environment condition without
// ever allowing more than it did.
func TestProjectFoldersMigrationMergesByPath(t *testing.T) {
	sqlDB, dsn := testDB(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	provider, err := newProvider(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 19); err != nil {
		t.Fatalf("up to 00019: %v", err)
	}

	const env = "(SELECT id FROM environments WHERE slug = "
	const dev, prod = env + "'dev')", env + "'prod')"
	folderIn := func(e, path string) string {
		return "(SELECT id FROM folders WHERE environment_id = " + e + " AND path = '" + path + "' AND deleted_at IS NULL)"
	}
	for _, q := range []string{
		"INSERT INTO users (email, password_hash, first_name, last_name) VALUES ('admin@example.com', '$h', 'Ada', 'Lovelace')",
		"INSERT INTO kms_keys (version, wrapped_key, active) VALUES (1, '\\x00', true)",
		"INSERT INTO projects (name, slug, created_by) SELECT 'Homelab', 'homelab', id FROM users",
		// prod comes first by position, so its copies are the ones kept.
		"INSERT INTO environments (project_id, name, slug, position) SELECT id, 'Production', 'prod', 1 FROM projects",
		"INSERT INTO environments (project_id, name, slug, position) SELECT id, 'Development', 'dev', 2 FROM projects",
		"INSERT INTO folders (environment_id, name, path) SELECT id, '', '/' FROM environments",
		// /jellyfin is in both, described only in dev; /jellyfin/db only in
		// dev, below dev's copy; /old was deleted in prod.
		"INSERT INTO folders (environment_id, parent_id, name, path, description) SELECT environment_id, id, 'jellyfin', '/jellyfin', '' FROM folders WHERE path = '/'",
		"UPDATE folders SET description = 'media server' WHERE path = '/jellyfin' AND environment_id = " + dev,
		"INSERT INTO folders (environment_id, parent_id, name, path) VALUES (" + dev + ", " + folderIn(dev, "/jellyfin") + ", 'db', '/jellyfin/db')",
		"INSERT INTO folders (environment_id, parent_id, name, path, deleted_at) VALUES (" + prod + ", " + folderIn(prod, "/") + ", 'old', '/old', now())",
		// The same key in /jellyfin of both environments, and one in dev's /jellyfin/db.
		"INSERT INTO secrets (folder_id, key) VALUES (" + folderIn(prod, "/jellyfin") + ", 'DB_PASSWORD')",
		"INSERT INTO secrets (folder_id, key) VALUES (" + folderIn(dev, "/jellyfin") + ", 'DB_PASSWORD')",
		"INSERT INTO secrets (folder_id, key) VALUES (" + folderIn(dev, "/jellyfin/db") + ", 'HOST')",
		"INSERT INTO secret_versions (secret_id, version, ciphertext, kms_key_version, created_by_type, created_by_id) " +
			"SELECT id, 1, '\\x01', 1, 'user', (SELECT id FROM users) FROM secrets",
		`INSERT INTO project_roles (project_id, name, slug, permissions) SELECT id, 'Folders', 'folders', '[
			{"subject": "secret-folders", "action": "create", "conditions": {"environment": "dev"}},
			{"subject": "secret-folders", "action": ["read"], "conditions": {"environment": "dev", "secretPath": {"$glob": "/jellyfin/**"}}},
			{"subject": "secret-folders", "action": "delete", "inverted": true, "conditions": {"environment": "prod"}},
			{"subject": "secret-folders", "action": "edit", "inverted": true, "conditions": {"environment": "prod", "secretPath": "/old"}},
			{"subject": "secret-folders", "action": "read", "conditions": {"secretPath": "/"}},
			{"subject": "secrets", "action": "readValue", "conditions": {"environment": "dev"}}
		]' FROM projects`,
	} {
		if _, err := sqlDB.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	if err := Migrate(ctx, dsn, log); err != nil {
		t.Fatalf("up: %v", err)
	}

	// One root, one live /jellyfin carrying the description dev had, and
	// dev's /jellyfin/db below it; the deleted /old moved to the project.
	type folder struct{ Path, Parent, Description string }
	rows, err := sqlDB.Query("SELECT f.path, coalesce(p.path, ''), f.description FROM folders f " +
		"LEFT JOIN folders p ON p.id = f.parent_id WHERE f.deleted_at IS NULL ORDER BY f.path")
	if err != nil {
		t.Fatal(err)
	}
	var live []folder
	for rows.Next() {
		var f folder
		if err := rows.Scan(&f.Path, &f.Parent, &f.Description); err != nil {
			t.Fatal(err)
		}
		live = append(live, f)
	}
	want := []folder{{"/", "", ""}, {"/jellyfin", "/", "media server"}, {"/jellyfin/db", "/jellyfin", ""}}
	if !reflect.DeepEqual(live, want) {
		t.Fatalf("live folders: %+v, want %+v", live, want)
	}
	var n int
	mustQuery(t, sqlDB, "SELECT count(*) FROM folders WHERE path = '/old' AND deleted_at IS NOT NULL AND project_id = (SELECT id FROM projects)", &n)
	if n != 1 {
		t.Errorf("the deleted folder: %d rows", n)
	}

	// Every secret keeps its environment and its versions, in the merged folder.
	type secret struct{ Env, Path, Key string }
	rows, err = sqlDB.Query("SELECT e.slug, f.path, s.key FROM secrets s JOIN environments e ON e.id = s.environment_id " +
		"JOIN folders f ON f.id = s.folder_id ORDER BY f.path, s.key, e.slug")
	if err != nil {
		t.Fatal(err)
	}
	var secrets []secret
	for rows.Next() {
		var s secret
		if err := rows.Scan(&s.Env, &s.Path, &s.Key); err != nil {
			t.Fatal(err)
		}
		secrets = append(secrets, s)
	}
	wantSecrets := []secret{{"dev", "/jellyfin", "DB_PASSWORD"}, {"prod", "/jellyfin", "DB_PASSWORD"}, {"dev", "/jellyfin/db", "HOST"}}
	if !reflect.DeepEqual(secrets, wantSecrets) {
		t.Fatalf("secrets: %+v, want %+v", secrets, wantSecrets)
	}
	if n := countRows(t, sqlDB, "secret_versions"); n != 3 {
		t.Errorf("%d versions, want 3", n)
	}

	// Allows narrowed to an environment are dropped, forbids lose the
	// condition, and everything else is untouched.
	var raw []byte
	mustQuery(t, sqlDB, "SELECT permissions FROM project_roles WHERE slug = 'folders'", &raw)
	var got, wantRules any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`[
		{"subject": "secret-folders", "action": "delete", "inverted": true},
		{"subject": "secret-folders", "action": "edit", "inverted": true, "conditions": {"secretPath": "/old"}},
		{"subject": "secret-folders", "action": "read", "conditions": {"secretPath": "/"}},
		{"subject": "secrets", "action": "readValue", "conditions": {"environment": "dev"}}
	]`), &wantRules); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, wantRules) {
		t.Errorf("rules: %s", raw)
	}

	// A second root for the project, and a second live copy of a key in one
	// environment's folder, are refused.
	if _, err := sqlDB.Exec("INSERT INTO folders (project_id, name, path) SELECT id, '', '/' FROM projects"); err == nil {
		t.Error("a second root was accepted")
	}
	if _, err := sqlDB.Exec("INSERT INTO secrets (environment_id, folder_id, key) SELECT environment_id, folder_id, key FROM secrets WHERE key = 'HOST'"); err == nil {
		t.Error("a duplicate live key was accepted")
	}

	// The Down restores one tree per environment, with a root each and
	// nothing in it.
	provider, err = newProvider(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 19); err != nil {
		t.Fatalf("down: %v", err)
	}
	if !columnExists(t, sqlDB, "folders", "environment_id") || columnExists(t, sqlDB, "folders", "project_id") ||
		columnExists(t, sqlDB, "secrets", "environment_id") {
		t.Error("the per-environment schema was not restored")
	}
	if n := countRows(t, sqlDB, "folders"); n != 2 {
		t.Errorf("%d folders after the down, want one root per environment", n)
	}
	if n := countRows(t, sqlDB, "secrets"); n != 0 {
		t.Errorf("%d secrets survived the down", n)
	}
	if err := Migrate(ctx, dsn, log); err != nil {
		t.Fatalf("second up: %v", err)
	}
}

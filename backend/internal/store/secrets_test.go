package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
)

// secretsFixture is a store with a data key, a user, and two environments of
// one project plus one of another, so every read can be shown to stop at the
// environment it was given.
func secretsFixture(t *testing.T) (st *Store, by model.Principal, dev, prod, other uuid.UUID) {
	t.Helper()
	st = New(testdb.Open(t))
	ctx := context.Background()
	if _, err := st.InsertKMSKey(ctx, 1, []byte("wrapped"), true); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace")
	if err != nil {
		t.Fatal(err)
	}
	project := func(slug string) []model.Environment {
		_, envs, err := st.CreateProject(ctx, NewProject{Name: slug, Slug: slug, CreatedBy: u.ID,
			Environments: []NewEnvironment{{Name: "Development", Slug: "dev"}, {Name: "Production", Slug: "prod"}}})
		if err != nil {
			t.Fatal(err)
		}
		return envs
	}
	homelab, billing := project("homelab"), project("billing")
	return st, model.Principal{Type: model.PrincipalUser, ID: u.ID}, homelab[0].ID, homelab[1].ID, billing[0].ID
}

func TestPutGetDeleteSecret(t *testing.T) {
	st, by, dev, _, _ := secretsFixture(t)
	ctx := context.Background()
	comment := "database password"

	sec, ver, created, err := st.PutSecret(ctx, dev, "jellyfin/DB_PASSWORD", &comment, []byte("c1"), 1, by)
	if err != nil {
		t.Fatal(err)
	}
	if !created || sec.CurrentVersion != 1 || sec.Comment != comment || sec.EnvironmentID != dev ||
		ver.Version != 1 || ver.SecretID != sec.ID || ver.CreatedBy != by || ver.KMSKeyVersion != 1 {
		t.Fatalf("first put: %+v %+v created=%v", sec, ver, created)
	}
	sec2, ver2, created, err := st.PutSecret(ctx, dev, "jellyfin/DB_PASSWORD", nil, []byte("c2"), 1, by)
	if err != nil {
		t.Fatal(err)
	}
	if created || sec2.ID != sec.ID || sec2.CurrentVersion != 2 || sec2.Comment != comment || ver2.Version != 2 {
		t.Fatalf("second put: %+v %+v created=%v", sec2, ver2, created)
	}
	if _, _, _, err := st.PutSecret(ctx, dev, "bad*key", nil, []byte("x"), 1, by); err == nil {
		t.Fatal("invalid key accepted by the database")
	}
	if _, _, _, err := st.PutSecret(ctx, dev, "k", nil, []byte("x"), 99, by); err == nil {
		t.Fatal("unknown kms key version accepted")
	}
	if _, _, _, err := st.PutSecret(ctx, uuid.New(), "k", nil, []byte("x"), 1, by); err == nil {
		t.Fatal("unknown environment accepted")
	}

	cur, err := st.GetSecretValue(ctx, dev, UserScope, "jellyfin/DB_PASSWORD", 0)
	if err != nil || cur.Version.Version != 2 || string(cur.Version.Ciphertext) != "c2" || cur.Secret.Key != "jellyfin/DB_PASSWORD" {
		t.Fatalf("current: %+v %v", cur, err)
	}
	old, err := st.GetSecretValue(ctx, dev, UserScope, "jellyfin/DB_PASSWORD", 1)
	if err != nil || old.Version.Version != 1 || string(old.Version.Ciphertext) != "c1" || old.Secret.CurrentVersion != 2 {
		t.Fatalf("v1: %+v %v", old, err)
	}
	if _, err := st.GetSecretValue(ctx, dev, UserScope, "jellyfin/DB_PASSWORD", 3); !errors.Is(err, ErrNotFound) {
		t.Fatalf("v3: %v", err)
	}
	if _, err := st.GetSecretValue(ctx, dev, UserScope, "nope", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}

	got, err := st.UpdateSecretComment(ctx, dev, "jellyfin/DB_PASSWORD", "changed")
	if err != nil || got.Comment != "changed" || got.CurrentVersion != 2 {
		t.Fatalf("comment: %+v %v", got, err)
	}

	history, err := st.ListSecretVersions(ctx, sec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].Version != 2 || history[1].Version != 1 || history[0].CreatedByName != "Ada Lovelace" || history[0].Ciphertext != nil {
		t.Fatalf("history %+v", history)
	}
	// A display name, once set, wins over the full name; the email never
	// stands in for either.
	if _, err := st.pool.Exec(ctx, "UPDATE users SET display_name = 'Countess' WHERE id = $1", by.ID); err != nil {
		t.Fatal(err)
	}
	history, err = st.ListSecretVersions(ctx, sec.ID)
	if err != nil || history[0].CreatedByName != "Countess" {
		t.Fatalf("history %+v", history)
	}
	if _, err := st.pool.Exec(ctx, "UPDATE users SET display_name = '', first_name = '', last_name = '' WHERE id = $1", by.ID); err != nil {
		t.Fatal(err)
	}
	history, err = st.ListSecretVersions(ctx, sec.ID)
	if err != nil || history[0].CreatedByName != "" {
		t.Fatalf("history %+v", history)
	}

	if err := st.DeleteSecret(ctx, dev, "jellyfin/DB_PASSWORD", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteSecret(ctx, dev, "jellyfin/DB_PASSWORD", time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := st.GetSecret(ctx, dev, UserScope, "jellyfin/DB_PASSWORD"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted still readable: %v", err)
	}
	if _, err := st.GetSecretValue(ctx, dev, UserScope, "jellyfin/DB_PASSWORD", 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted history readable by key: %v", err)
	}
	// The key can be created again as a fresh secret; the old row keeps its history.
	again, _, created, err := st.PutSecret(ctx, dev, "jellyfin/DB_PASSWORD", nil, []byte("c3"), 1, by)
	if err != nil || !created || again.ID == sec.ID || again.CurrentVersion != 1 {
		t.Fatalf("recreate: %+v created=%v %v", again, created, err)
	}
	if history, _ := st.ListSecretVersions(ctx, sec.ID); len(history) != 2 {
		t.Fatalf("old history lost: %d", len(history))
	}
}

// Every secret query is pinned to one environment, so the same key in two of
// them is two secrets and neither read, write nor delete crosses over.
func TestSecretsAreBoundToTheirEnvironment(t *testing.T) {
	st, by, dev, prod, other := secretsFixture(t)
	ctx := context.Background()
	for _, env := range []uuid.UUID{dev, prod, other} {
		if _, _, created, err := st.PutSecret(ctx, env, "DB_PASSWORD", nil, []byte("c:"+env.String()), 1, by); err != nil || !created {
			t.Fatalf("put in %s: created=%v %v", env, created, err)
		}
	}
	for _, env := range []uuid.UUID{dev, prod, other} {
		v, err := st.GetSecretValue(ctx, env, UserScope, "DB_PASSWORD", 0)
		if err != nil || string(v.Version.Ciphertext) != "c:"+env.String() || v.Secret.EnvironmentID != env {
			t.Fatalf("get in %s: %+v %v", env, v, err)
		}
		list, err := st.ListSecrets(ctx, env, UserScope, "", "", 100)
		if err != nil || len(list) != 1 {
			t.Fatalf("list in %s: %+v %v", env, list, err)
		}
		exp, err := st.ExportSecrets(ctx, env, UserScope, nil, "", 100)
		if err != nil || len(exp) != 1 || string(exp[0].Version.Ciphertext) != "c:"+env.String() {
			t.Fatalf("export in %s: %+v %v", env, exp, err)
		}
	}
	if _, _, _, err := st.PutSecret(ctx, dev, "ONLY_DEV", nil, []byte("x"), 1, by); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetSecret(ctx, prod, UserScope, "ONLY_DEV"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another environment's key is visible: %v", err)
	}
	if err := st.DeleteSecret(ctx, prod, "ONLY_DEV", time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another environment's key is deletable: %v", err)
	}
	if _, err := st.UpdateSecretComment(ctx, prod, "ONLY_DEV", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another environment's comment is writable: %v", err)
	}
	if err := st.DeleteSecret(ctx, other, "DB_PASSWORD", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetSecret(ctx, dev, UserScope, "DB_PASSWORD"); err != nil {
		t.Fatalf("a delete in another project reached this one: %v", err)
	}
}

func TestListAndExportSecretsHonourScopeAndPrefix(t *testing.T) {
	st, by, dev, _, _ := secretsFixture(t)
	ctx := context.Background()
	keys := []string{"jellyfin/DB_PASSWORD", "jellyfin/API_KEY", "homeassistant/TOKEN", "shared/TZ", "shared/TZ2", "jellyfin2/X"}
	for _, k := range keys {
		if _, _, _, err := st.PutSecret(ctx, dev, k, nil, []byte("v:"+k), 1, by); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, _, err := st.PutSecret(ctx, dev, "shared/TZ", nil, []byte("v2:shared/TZ"), 1, by); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteSecret(ctx, dev, "jellyfin2/X", time.Now()); err != nil {
		t.Fatal(err)
	}
	jellyfin := IdentityScope(model.AllowPatterns{"jellyfin/*", "shared/TZ"})

	cases := []struct {
		scope  Scope
		prefix string
		want   []string
	}{
		{UserScope, "", []string{"homeassistant/TOKEN", "jellyfin/API_KEY", "jellyfin/DB_PASSWORD", "shared/TZ", "shared/TZ2"}},
		{UserScope, "jellyfin/", []string{"jellyfin/API_KEY", "jellyfin/DB_PASSWORD"}},
		{UserScope, "shared/TZ", []string{"shared/TZ", "shared/TZ2"}},
		{jellyfin, "", []string{"jellyfin/API_KEY", "jellyfin/DB_PASSWORD", "shared/TZ"}},
		{jellyfin, "shared/", []string{"shared/TZ"}},
		{jellyfin, "homeassistant/", nil},
		{IdentityScope(nil), "", nil},
	}
	for _, tc := range cases {
		list, err := st.ListSecrets(ctx, dev, tc.scope, tc.prefix, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(list))
		for _, s := range list {
			got = append(got, s.Key)
		}
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("list scope=%+v prefix=%q: got %v want %v", tc.scope, tc.prefix, got, tc.want)
		}
	}

	if _, err := st.GetSecret(ctx, dev, jellyfin, "homeassistant/TOKEN"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("out of scope get: %v", err)
	}
	if _, err := st.GetSecretValue(ctx, dev, jellyfin, "homeassistant/TOKEN", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("out of scope value: %v", err)
	}
	if v, err := st.GetSecretValue(ctx, dev, jellyfin, "shared/TZ", 0); err != nil || string(v.Version.Ciphertext) != "v2:shared/TZ" {
		t.Fatalf("in scope value: %+v %v", v, err)
	}

	exp, err := st.ExportSecrets(ctx, dev, jellyfin, nil, "", 100)
	if err != nil || len(exp) != 3 || exp[2].Secret.Key != "shared/TZ" || string(exp[2].Version.Ciphertext) != "v2:shared/TZ" {
		t.Fatalf("export all in scope: %+v %v", exp, err)
	}
	exp, err = st.ExportSecrets(ctx, dev, UserScope, []string{"jellyfin/", "shared/TZ2"}, "", 100)
	if err != nil || len(exp) != 3 || exp[0].Secret.Key != "jellyfin/API_KEY" || exp[2].Secret.Key != "shared/TZ2" {
		t.Fatalf("export prefixes: %+v %v", exp, err)
	}
	exp, err = st.ExportSecrets(ctx, dev, UserScope, []string{"nothing/"}, "", 100)
	if err != nil || len(exp) != 0 {
		t.Fatalf("export none: %+v %v", exp, err)
	}
	// An empty prefix matches everything, however many others sit beside it.
	exp, err = st.ExportSecrets(ctx, dev, UserScope, []string{"nothing/", "", "jellyfin/"}, "", 100)
	if err != nil || len(exp) != 5 {
		t.Fatalf("export empty prefix: %d %v", len(exp), err)
	}
}

// A page is limit rows in key order, resuming strictly after the cursor key.
func TestListAndExportSecretsPage(t *testing.T) {
	st, by, dev, _, _ := secretsFixture(t)
	ctx := context.Background()
	for i := range 5 {
		if _, _, _, err := st.PutSecret(ctx, dev, fmt.Sprintf("bulk/k%02d", i), nil, []byte("v"), 1, by); err != nil {
			t.Fatal(err)
		}
	}
	list, err := st.ListSecrets(ctx, dev, UserScope, "bulk/", "", 2)
	if err != nil || len(list) != 2 || list[0].Key != "bulk/k00" || list[1].Key != "bulk/k01" {
		t.Fatalf("first page: %+v %v", list, err)
	}
	list, err = st.ListSecrets(ctx, dev, UserScope, "bulk/", "bulk/k03", 10)
	if err != nil || len(list) != 1 || list[0].Key != "bulk/k04" {
		t.Fatalf("after cursor: %+v %v", list, err)
	}
	exp, err := st.ExportSecrets(ctx, dev, UserScope, nil, "bulk/k02", 10)
	if err != nil || len(exp) != 2 || exp[0].Secret.Key != "bulk/k03" {
		t.Fatalf("export after cursor: %+v %v", exp, err)
	}
}

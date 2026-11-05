package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

// at is the address of key inside path, for the tables below.
func at(path, key string) model.Address { return model.Address{Path: path, Key: key} }

// root is the address of key in the root folder.
func root(key string) model.Address { return at(model.RootPath, key) }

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
	u, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	project := func(slug string) []model.Environment {
		_, envs, err := st.CreateProject(ctx, NewProject{Name: slug, Slug: slug, CreatedBy: u.ID, Color: model.ColorBlue,
			Environments: []NewEnvironment{{Name: "Development", Slug: "dev"}, {Name: "Production", Slug: "prod"}}})
		if err != nil {
			t.Fatal(err)
		}
		return envs
	}
	homelab, billing := project("homelab"), project("billing")
	return st, model.Principal{Type: model.PrincipalUser, ID: u.ID}, homelab[0].ID, homelab[1].ID, billing[0].ID
}

// sealing is a SealFunc that stores fixed bytes under a fixed data key
// version: these tests are about rows, so nothing here is really sealed.
func sealing(ciphertext string, kmsKeyVersion int) SealFunc {
	return func(uuid.UUID, int) ([]byte, int, error) { return []byte(ciphertext), kmsKeyVersion, nil }
}

// put writes one version, creating the folders of the address.
// projectOf is the project an environment belongs to, whose folder tree its
// secrets live in.
func projectOf(t *testing.T, st *Store, env uuid.UUID) uuid.UUID {
	t.Helper()
	var project uuid.UUID
	if err := st.pool.QueryRow(context.Background(), "SELECT project_id FROM environments WHERE id = $1", env).Scan(&project); err != nil {
		t.Fatal(err)
	}
	return project
}

func put(t *testing.T, st *Store, env uuid.UUID, addr model.Address, by model.Principal, ciphertext string) model.Secret {
	t.Helper()
	sec, _, _, _, err := st.PutSecret(context.Background(), projectOf(t, st, env), env, addr, true, nil, by, sealing(ciphertext, 1))
	if err != nil {
		t.Fatalf("put %s: %v", addr, err)
	}
	return sec
}

func TestPutGetDeleteSecret(t *testing.T) {
	t.Parallel()
	st, by, dev, _, _ := secretsFixture(t)
	ctx := context.Background()
	project := projectOf(t, st, dev)
	comment := "database password"
	addr := at("/jellyfin", "DB_PASSWORD")

	sec, ver, created, folders, err := st.PutSecret(ctx, project, dev, addr, true, &comment, by, sealing("c1", 1))
	if err != nil {
		t.Fatal(err)
	}
	if !created || sec.CurrentVersion != 1 || sec.Comment != comment || sec.Key != "DB_PASSWORD" ||
		ver.Version != 1 || ver.SecretID != sec.ID || ver.CreatedBy != by || ver.KMSKeyVersion != 1 {
		t.Fatalf("first put: %+v %+v created=%v", sec, ver, created)
	}
	if len(folders) != 1 || folders[0].Path != "/jellyfin" || folders[0].Name != "jellyfin" {
		t.Fatalf("created folders: %+v", folders)
	}
	sec2, ver2, created, folders, err := st.PutSecret(ctx, project, dev, addr, false, nil, by, sealing("c2", 1))
	if err != nil {
		t.Fatal(err)
	}
	if created || sec2.ID != sec.ID || sec2.CurrentVersion != 2 || sec2.Comment != comment || ver2.Version != 2 || len(folders) != 0 {
		t.Fatalf("second put: %+v %+v created=%v %+v", sec2, ver2, created, folders)
	}

	// A write into a folder that is not there names the first missing level
	// and creates nothing, unless it asked to.
	var missing *MissingFolderError
	_, _, _, _, err = st.PutSecret(ctx, project, dev, at("/new/deep", "K"), false, nil, by, sealing("x", 1))
	if !errors.As(err, &missing) || missing.Path != "/new" {
		t.Fatalf("missing folder: %v", err)
	}
	if _, err := st.GetFolder(ctx, project, "/new"); !errors.As(err, &missing) {
		t.Fatalf("a refused write created a folder: %v", err)
	}

	if _, _, _, _, err := st.PutSecret(ctx, project, dev, root("bad*key"), false, nil, by, sealing("x", 1)); err == nil {
		t.Fatal("invalid key accepted by the database")
	}
	if _, _, _, _, err := st.PutSecret(ctx, project, dev, root("k"), false, nil, by, sealing("x", 99)); err == nil {
		t.Fatal("unknown kms key version accepted")
	}
	if _, _, _, _, err := st.PutSecret(ctx, project, uuid.New(), root("k"), false, nil, by, sealing("x", 1)); err == nil {
		t.Fatal("unknown environment accepted")
	}

	cur, err := st.GetSecretValue(ctx, dev, Unscoped(), addr, 0)
	if err != nil || cur.Version.Version != 2 || string(cur.Version.Ciphertext) != "c2" ||
		cur.Secret.Key != "DB_PASSWORD" || cur.Secret.Path != "/jellyfin" || cur.Secret.UpdatedBy != by || cur.Secret.UpdatedByName != "Ada Lovelace" {
		t.Fatalf("current: %+v %v", cur, err)
	}
	old, err := st.GetSecretValue(ctx, dev, Unscoped(), addr, 1)
	if err != nil || old.Version.Version != 1 || string(old.Version.Ciphertext) != "c1" || old.Secret.CurrentVersion != 2 {
		t.Fatalf("v1: %+v %v", old, err)
	}
	if _, err := st.GetSecretValue(ctx, dev, Unscoped(), addr, 3); !errors.Is(err, ErrNotFound) {
		t.Fatalf("v3: %v", err)
	}
	if _, err := st.GetSecretValue(ctx, dev, Unscoped(), root("nope"), 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	// The same key in another folder is another secret, and one in a folder
	// that does not exist is simply not found.
	if _, err := st.GetSecret(ctx, dev, Unscoped(), root("DB_PASSWORD")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("same key at the root: %v", err)
	}
	if _, err := st.GetSecret(ctx, dev, Unscoped(), at("/nothing", "DB_PASSWORD")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("key in a missing folder: %v", err)
	}

	got, err := st.UpdateSecretComment(ctx, dev, addr, "changed")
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

	if err := st.DeleteSecret(ctx, dev, addr, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteSecret(ctx, dev, addr, time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := st.GetSecret(ctx, dev, Unscoped(), addr); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted still readable: %v", err)
	}
	if _, err := st.GetSecretValue(ctx, dev, Unscoped(), addr, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted history readable by address: %v", err)
	}
	// The address can be used again as a fresh secret; the old row keeps its history.
	again, _, created, _, err := st.PutSecret(ctx, project, dev, addr, false, nil, by, sealing("c3", 1))
	if err != nil || !created || again.ID == sec.ID || again.CurrentVersion != 1 {
		t.Fatalf("recreate: %+v created=%v %v", again, created, err)
	}
	if history, _ := st.ListSecretVersions(ctx, sec.ID); len(history) != 2 {
		t.Fatalf("old history lost: %d", len(history))
	}
}

// A move changes the folder a secret hangs on and nothing else, all the keys
// or none of them.
func TestMoveSecrets(t *testing.T) {
	t.Parallel()
	st, by, dev, prod, other := secretsFixture(t)
	ctx := context.Background()
	project := projectOf(t, st, dev)
	for _, addr := range []model.Address{at("/jellyfin", "API_KEY"), at("/jellyfin", "DB_PASSWORD"), at("/jellyfin", "TZ"), at("/media", "TZ")} {
		put(t, st, dev, addr, by, "c:"+addr.Name())
	}
	// prod keeps its own copies in the same folder, which a move in dev
	// leaves where they are.
	for _, addr := range []model.Address{at("/jellyfin", "API_KEY"), at("/jellyfin", "TZ")} {
		put(t, st, prod, addr, by, "p:"+addr.Name())
	}
	before, err := st.GetSecret(ctx, dev, Unscoped(), at("/jellyfin", "API_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	// A second version, so the history can be shown to come along.
	put(t, st, dev, at("/jellyfin", "API_KEY"), by, "c2")

	if err := st.MoveSecrets(ctx, project, dev, "/jellyfin", "/media", []string{"API_KEY", "DB_PASSWORD"}); err != nil {
		t.Fatal(err)
	}
	moved, err := st.GetSecretValue(ctx, dev, Unscoped(), at("/media", "API_KEY"), 0)
	if err != nil || moved.Secret.ID != before.ID || moved.Version.Version != 2 || string(moved.Version.Ciphertext) != "c2" {
		t.Fatalf("moved: %+v %v", moved, err)
	}
	if history, err := st.ListSecretVersions(ctx, before.ID); err != nil || len(history) != 2 {
		t.Fatalf("history: %+v %v", history, err)
	}
	if _, err := st.GetSecret(ctx, dev, Unscoped(), at("/jellyfin", "API_KEY")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("still at the old address: %v", err)
	}
	// The key left behind stays where it is, and so does the one at the
	// destination that was already there.
	if _, err := st.GetSecret(ctx, dev, Unscoped(), at("/jellyfin", "TZ")); err != nil {
		t.Fatalf("a key that was not named moved: %v", err)
	}
	if v, err := st.GetSecretValue(ctx, dev, Unscoped(), at("/media", "TZ"), 0); err != nil || string(v.Version.Ciphertext) != "c:media/TZ" {
		t.Fatalf("the destination's own key: %+v %v", v, err)
	}

	// The refusals, each leaving everything where it is.
	var missingFolder *MissingFolderError
	if err := st.MoveSecrets(ctx, project, dev, "/jellyfin", "/nope", []string{"TZ"}); !errors.As(err, &missingFolder) || missingFolder.Path != "/nope" {
		t.Errorf("missing destination: %v", err)
	}
	if err := st.MoveSecrets(ctx, project, dev, "/nope", "/media", []string{"TZ"}); !errors.As(err, &missingFolder) {
		t.Errorf("missing source: %v", err)
	}
	var absent *MissingSecretError
	if err := st.MoveSecrets(ctx, project, dev, "/jellyfin", "/media", []string{"TZ", "GONE"}); !errors.As(err, &absent) || absent.Key != "GONE" {
		t.Errorf("missing key: %v", err)
	}
	var exists *SecretExistsError
	if err := st.MoveSecrets(ctx, project, dev, "/jellyfin", "/media", []string{"TZ"}); !errors.As(err, &exists) || exists.Key != "TZ" || exists.Path != "/media" {
		t.Errorf("collision: %v", err)
	}
	// Moving a folder onto itself is that same collision.
	if err := st.MoveSecrets(ctx, project, dev, "/media", "/media", []string{"TZ"}); !errors.As(err, &exists) {
		t.Errorf("same folder: %v", err)
	}
	if _, err := st.GetSecret(ctx, dev, Unscoped(), at("/jellyfin", "TZ")); err != nil {
		t.Fatalf("a refused move took something with it: %v", err)
	}
	// Only dev's copies moved: prod's are still where they were.
	if v, err := st.GetSecretValue(ctx, prod, Unscoped(), at("/jellyfin", "API_KEY"), 0); err != nil || string(v.Version.Ciphertext) != "p:jellyfin/API_KEY" {
		t.Fatalf("another environment's copy moved: %+v %v", v, err)
	}
	if _, err := st.GetSecret(ctx, prod, Unscoped(), at("/media", "API_KEY")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another environment's copy arrived: %v", err)
	}
	// A collision is per environment: dev's TZ at the destination is no
	// obstacle to prod's, and moving prod's leaves dev's behind.
	if err := st.MoveSecrets(ctx, project, prod, "/jellyfin", "/media", []string{"TZ"}); err != nil {
		t.Fatalf("move in prod: %v", err)
	}
	if v, err := st.GetSecretValue(ctx, prod, Unscoped(), at("/media", "TZ"), 0); err != nil || string(v.Version.Ciphertext) != "p:jellyfin/TZ" {
		t.Fatalf("prod's moved copy: %+v %v", v, err)
	}
	if _, err := st.GetSecret(ctx, dev, Unscoped(), at("/jellyfin", "TZ")); err != nil {
		t.Fatalf("dev's copy moved with prod's: %v", err)
	}
	// Another project's folders are not reachable from this one.
	if err := st.MoveSecrets(ctx, projectOf(t, st, other), other, "/jellyfin", "/media", []string{"TZ"}); !errors.As(err, &missingFolder) {
		t.Errorf("across projects: %v", err)
	}
	// Nothing to move is nothing to do, once both folders are known.
	if err := st.MoveSecrets(ctx, project, dev, "/jellyfin", "/media", nil); err != nil {
		t.Errorf("no keys: %v", err)
	}
}

// The value is sealed inside the transaction, against the row that is about
// to hold it: the callback is handed the secret's id and the version number,
// and a value that cannot be sealed leaves nothing behind.
func TestPutSecretSealsAgainstTheRow(t *testing.T) {
	t.Parallel()
	st, by, dev, _, _ := secretsFixture(t)
	ctx := context.Background()
	project := projectOf(t, st, dev)
	addr := at("/jellyfin", "DB_PASSWORD")

	var sealedFor []string
	record := func(id uuid.UUID, version int) ([]byte, int, error) {
		sealedFor = append(sealedFor, fmt.Sprintf("%s:%d", id, version))
		return []byte("c"), 1, nil
	}
	sec, _, _, _, err := st.PutSecret(ctx, project, dev, addr, true, nil, by, record)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := st.PutSecret(ctx, project, dev, addr, false, nil, by, record); err != nil {
		t.Fatal(err)
	}
	want := []string{fmt.Sprintf("%s:1", sec.ID), fmt.Sprintf("%s:2", sec.ID)}
	if fmt.Sprint(sealedFor) != fmt.Sprint(want) {
		t.Fatalf("sealed for %v, want %v", sealedFor, want)
	}

	// A sealing failure rolls the whole write back, new row and all.
	refuse := errors.New("no key")
	fresh := at("/jellyfin", "OTHER")
	if _, _, _, _, err := st.PutSecret(ctx, project, dev, fresh, false, nil, by, func(uuid.UUID, int) ([]byte, int, error) {
		return nil, 0, refuse
	}); !errors.Is(err, refuse) {
		t.Fatalf("seal failure: %v", err)
	}
	if _, err := st.GetSecret(ctx, dev, Unscoped(), fresh); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a failed seal left a row: %v", err)
	}
	if v, err := st.GetSecretValue(ctx, dev, Unscoped(), addr, 0); err != nil || v.Version.Version != 2 {
		t.Fatalf("the existing secret changed: %+v %v", v, err)
	}
}

// Every secret query is pinned to one environment, so the same address in two
// of them is two secrets and neither read, write nor delete crosses over.
func TestSecretsAreBoundToTheirEnvironment(t *testing.T) {
	t.Parallel()
	st, by, dev, prod, other := secretsFixture(t)
	ctx := context.Background()
	addr := at("/jellyfin", "DB_PASSWORD")
	for _, env := range []uuid.UUID{dev, prod, other} {
		if _, _, created, _, err := st.PutSecret(ctx, projectOf(t, st, env), env, addr, true, nil, by, sealing("c:"+env.String(), 1)); err != nil || !created {
			t.Fatalf("put in %s: created=%v %v", env, created, err)
		}
	}
	// An environment of one project cannot write into another project's
	// folder, whatever the caller pairs them with.
	if _, _, _, _, err := st.PutSecret(ctx, projectOf(t, st, other), dev, at("/", "STRAY"), true, nil, by, sealing("x", 1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("mismatched project and environment: %v", err)
	}
	// dev and prod share the project's folder, and each has its own secret in
	// it; the other project has a folder of its own.
	devSecret, err := st.GetSecret(ctx, dev, Unscoped(), addr)
	if err != nil {
		t.Fatal(err)
	}
	prodSecret, err := st.GetSecret(ctx, prod, Unscoped(), addr)
	if err != nil {
		t.Fatal(err)
	}
	otherSecret, err := st.GetSecret(ctx, other, Unscoped(), addr)
	if err != nil {
		t.Fatal(err)
	}
	if devSecret.ID == prodSecret.ID || devSecret.FolderID != prodSecret.FolderID || otherSecret.FolderID == devSecret.FolderID {
		t.Fatalf("dev %+v, prod %+v, other %+v", devSecret.Secret, prodSecret.Secret, otherSecret.Secret)
	}
	for _, env := range []uuid.UUID{dev, prod, other} {
		v, err := st.GetSecretValue(ctx, env, Unscoped(), addr, 0)
		if err != nil || string(v.Version.Ciphertext) != "c:"+env.String() {
			t.Fatalf("get in %s: %+v %v", env, v, err)
		}
		list, _, err := rowsOf(st.ListSecrets(ctx, env, Unscoped(), model.RootPath, true, "", PageQuery{Limit: 100}))
		if err != nil || len(list) != 1 {
			t.Fatalf("list in %s: %+v %v", env, list, err)
		}
		exp, _, err := rowsOf(st.ExportSecrets(ctx, env, Unscoped(), nil, true, PageQuery{Limit: 100}))
		if err != nil || len(exp) != 1 || string(exp[0].Version.Ciphertext) != "c:"+env.String() {
			t.Fatalf("export in %s: %+v %v", env, exp, err)
		}
	}
	// One folder per project, counting the secrets of every environment in it.
	for project, count := range map[uuid.UUID]int{projectOf(t, st, dev): 2, projectOf(t, st, other): 1} {
		folders, _, err := rowsOf(st.ListFolders(ctx, project, Unscoped(), Unscoped(), model.RootPath, true, "", PageQuery{Limit: 100}))
		if err != nil || len(folders) != 1 || folders[0].Path != "/jellyfin" || folders[0].SecretCount != count {
			t.Fatalf("folders in %s: %+v %v", project, folders, err)
		}
	}
	put(t, st, dev, root("ONLY_DEV"), by, "x")
	if _, err := st.GetSecret(ctx, prod, Unscoped(), root("ONLY_DEV")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another environment's key is visible: %v", err)
	}
	if err := st.DeleteSecret(ctx, prod, root("ONLY_DEV"), time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another environment's key is deletable: %v", err)
	}
	if _, err := st.UpdateSecretComment(ctx, prod, root("ONLY_DEV"), "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another environment's comment is writable: %v", err)
	}
	if err := st.DeleteSecret(ctx, other, addr, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetSecret(ctx, dev, Unscoped(), addr); err != nil {
		t.Fatalf("a delete in another project reached this one: %v", err)
	}
}

func TestListAndExportSecretsHonourScopeAndPath(t *testing.T) {
	t.Parallel()
	st, by, dev, _, _ := secretsFixture(t)
	ctx := context.Background()
	addresses := []model.Address{
		at("/jellyfin", "DB_PASSWORD"), at("/jellyfin", "API_KEY"), at("/jellyfin/db", "PORT"),
		at("/homeassistant", "TOKEN"), at("/shared", "TZ"), at("/shared", "TZ2"), root("TOP"),
	}
	for _, addr := range addresses {
		put(t, st, dev, addr, by, "v:"+addr.Name())
	}
	put(t, st, dev, at("/shared", "TZ"), by, "v2:shared/TZ")
	gone := at("/jellyfin2", "X")
	put(t, st, dev, gone, by, "x")
	if err := st.DeleteSecret(ctx, dev, gone, time.Now()); err != nil {
		t.Fatal(err)
	}
	// The rules identities' old allow patterns became: a subtree and one key.
	jellyfin := ruleScope(t, "dev", `[{"subject":"secrets","action":["describeSecret","readValue"],
		"conditions":{"secretPath":{"$glob":"/jellyfin/**"}}},
		{"subject":"secrets","action":["describeSecret","readValue"],
		 "conditions":{"secretPath":"/shared","secretName":"TZ"}}]`, authz.ActionReadValue)

	cases := []struct {
		scope     Scope
		path      string
		recursive bool
		want      []string
	}{
		{Unscoped(), "/", true, []string{"TOP", "homeassistant/TOKEN", "jellyfin/API_KEY", "jellyfin/DB_PASSWORD", "jellyfin/db/PORT", "shared/TZ", "shared/TZ2"}},
		{Unscoped(), "/", false, []string{"TOP"}},
		{Unscoped(), "/jellyfin", false, []string{"jellyfin/API_KEY", "jellyfin/DB_PASSWORD"}},
		{Unscoped(), "/jellyfin", true, []string{"jellyfin/API_KEY", "jellyfin/DB_PASSWORD", "jellyfin/db/PORT"}},
		{Unscoped(), "/nothing", true, nil},
		// A /** glob reaches the folder and everything below it.
		{jellyfin, "/", true, []string{"jellyfin/API_KEY", "jellyfin/DB_PASSWORD", "jellyfin/db/PORT", "shared/TZ"}},
		{jellyfin, "/shared", false, []string{"shared/TZ"}},
		{jellyfin, "/homeassistant", true, nil},
		// A scope nothing was handed down for allows nothing, never everything.
		{Scope{}, "/", true, nil},
	}
	for _, tc := range cases {
		list, _, err := rowsOf(st.ListSecrets(ctx, dev, tc.scope, tc.path, tc.recursive, "", PageQuery{Limit: 100}))
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(list))
		for _, s := range list {
			got = append(got, s.Address().Name())
		}
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("list scope=%+v path=%q recursive=%v: got %v want %v", tc.scope, tc.path, tc.recursive, got, tc.want)
		}
	}

	if _, err := st.GetSecret(ctx, dev, jellyfin, at("/homeassistant", "TOKEN")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("out of scope get: %v", err)
	}
	if _, err := st.GetSecretValue(ctx, dev, jellyfin, at("/homeassistant", "TOKEN"), 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("out of scope value: %v", err)
	}
	if v, err := st.GetSecretValue(ctx, dev, jellyfin, at("/shared", "TZ"), 0); err != nil || string(v.Version.Ciphertext) != "v2:shared/TZ" {
		t.Fatalf("in scope value: %+v %v", v, err)
	}

	exp, _, err := rowsOf(st.ExportSecrets(ctx, dev, jellyfin, nil, true, PageQuery{Limit: 100}))
	if err != nil || len(exp) != 4 || exp[3].Secret.Address().Name() != "shared/TZ" || string(exp[3].Version.Ciphertext) != "v2:shared/TZ" {
		t.Fatalf("export all in scope: %+v %v", exp, err)
	}
	exp, _, err = rowsOf(st.ExportSecrets(ctx, dev, Unscoped(), []string{"/jellyfin", "/shared"}, false, PageQuery{Limit: 100}))
	if err != nil || len(exp) != 4 || exp[0].Secret.Key != "API_KEY" || exp[3].Secret.Key != "TZ2" {
		t.Fatalf("export paths: %+v %v", exp, err)
	}
	exp, _, err = rowsOf(st.ExportSecrets(ctx, dev, Unscoped(), []string{"/jellyfin"}, true, PageQuery{Limit: 100}))
	if err != nil || len(exp) != 3 || exp[2].Secret.Path != "/jellyfin/db" {
		t.Fatalf("export recursive: %+v %v", exp, err)
	}
	exp, _, err = rowsOf(st.ExportSecrets(ctx, dev, Unscoped(), []string{"/nothing"}, true, PageQuery{Limit: 100}))
	if err != nil || len(exp) != 0 {
		t.Fatalf("export none: %+v %v", exp, err)
	}
	// No paths is everything readable in the environment.
	exp, _, err = rowsOf(st.ExportSecrets(ctx, dev, Unscoped(), nil, false, PageQuery{Limit: 100}))
	if err != nil || len(exp) != 7 {
		t.Fatalf("export everything: %d %v", len(exp), err)
	}
}

// A page is limit rows in (path, key) order, resuming strictly after the
// cursor address.
func TestListAndExportSecretsPage(t *testing.T) {
	t.Parallel()
	st, by, dev, _, _ := secretsFixture(t)
	ctx := context.Background()
	for i := range 5 {
		put(t, st, dev, at("/bulk", fmt.Sprintf("k%02d", i)), by, "v")
	}
	list, _, err := rowsOf(st.ListSecrets(ctx, dev, Unscoped(), "/bulk", false, "", PageQuery{Limit: 2}))
	if err != nil || len(list) != 2 || list[0].Key != "k00" || list[1].Key != "k01" {
		t.Fatalf("first page: %+v %v", list, err)
	}
	list, _, err = rowsOf(st.ListSecrets(ctx, dev, Unscoped(), "/bulk", false, "", PageQuery{After: AddressCursorKey("/bulk", "k03"), Limit: 10}))
	if err != nil || len(list) != 1 || list[0].Key != "k04" {
		t.Fatalf("after cursor: %+v %v", list, err)
	}
	exp, _, err := rowsOf(st.ExportSecrets(ctx, dev, Unscoped(), nil, true, PageQuery{After: AddressCursorKey("/bulk", "k02"), Limit: 10}))
	if err != nil || len(exp) != 2 || exp[0].Secret.Key != "k03" {
		t.Fatalf("export after cursor: %+v %v", exp, err)
	}
}

package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// Every environment is created with its root folder, and nothing else.
func TestEnvironmentsStartWithARoot(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	_, envs := newProject(t, st, by, "homelab", "dev", "prod")
	for _, env := range envs {
		folder, err := st.GetFolder(ctx, env.ID, model.RootPath)
		if err != nil || !folder.IsRoot() || folder.Name != "" || folder.Path != model.RootPath || folder.EnvironmentID != env.ID {
			t.Fatalf("root of %s: %+v %v", env.Slug, folder, err)
		}
		list, err := st.ListFolders(ctx, env.ID, model.RootPath, true, "", 100)
		if err != nil || len(list) != 0 {
			t.Fatalf("empty tree of %s: %+v %v", env.Slug, list, err)
		}
	}
	// One added later gets one too, and there is exactly one per environment.
	added, err := st.CreateEnvironment(ctx, envs[0].ProjectID, "QA", "qa", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetFolder(ctx, added.ID, model.RootPath); err != nil {
		t.Fatalf("root of a new environment: %v", err)
	}
	if _, err := st.pool.Exec(ctx, "INSERT INTO folders (environment_id, parent_id, name, path) VALUES ($1, NULL, '', '/')", added.ID); err == nil {
		t.Fatal("a second root was accepted")
	}
	if n, err := st.CountFolders(ctx); err != nil || n != 3 {
		t.Fatalf("count: %d %v", n, err)
	}
}

func TestCreateAndListFolders(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	_, envs := newProject(t, st, by, "homelab", "dev")
	env := envs[0].ID

	// Creating a level creates the ones above it, outermost first.
	created, err := st.CreateFolder(ctx, env, "/jellyfin/db/backups", "nightly")
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 3 || created[0].Path != "/jellyfin" || created[2].Path != "/jellyfin/db/backups" ||
		created[2].Name != "backups" || created[2].Description != "nightly" || created[0].Description != "" {
		t.Fatalf("created: %+v", created)
	}
	if *created[1].ParentID != created[0].ID || *created[2].ParentID != created[1].ID {
		t.Fatalf("parents: %+v", created)
	}
	// The same path again is a conflict, and creates nothing.
	if _, err := st.CreateFolder(ctx, env, "/jellyfin/db/backups", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate: %v", err)
	}
	// One that only shares a prefix is a different folder.
	if _, err := st.CreateFolder(ctx, env, "/jellyfin2", ""); err != nil {
		t.Fatal(err)
	}

	children, err := st.ListFolders(ctx, env, model.RootPath, false, "", 100)
	if err != nil || len(children) != 2 || children[0].Path != "/jellyfin" || children[1].Path != "/jellyfin2" {
		t.Fatalf("children of the root: %+v %v", children, err)
	}
	if children[0].FolderCount != 1 || children[0].SecretCount != 0 {
		t.Fatalf("counts: %+v", children[0])
	}
	subtree, err := st.ListFolders(ctx, env, "/jellyfin", true, "", 100)
	if err != nil || len(subtree) != 2 || subtree[0].Path != "/jellyfin/db" || subtree[1].Path != "/jellyfin/db/backups" {
		t.Fatalf("subtree: %+v %v", subtree, err)
	}
	// A path that names no folder lists nothing rather than failing.
	if list, err := st.ListFolders(ctx, env, "/nothing", true, "", 100); err != nil || len(list) != 0 {
		t.Fatalf("unknown path: %+v %v", list, err)
	}
	// Paging is on the path.
	page, err := st.ListFolders(ctx, env, "/jellyfin", true, "/jellyfin/db", 100)
	if err != nil || len(page) != 1 || page[0].Path != "/jellyfin/db/backups" {
		t.Fatalf("after cursor: %+v %v", page, err)
	}

	folder, err := st.GetFolderByID(ctx, env, created[1].ID)
	if err != nil || folder.Path != "/jellyfin/db" || folder.FolderCount != 1 {
		t.Fatalf("by id: %+v %v", folder, err)
	}
	described, err := st.UpdateFolderDescription(ctx, env, created[1].ID, "the database")
	if err != nil || described.Description != "the database" {
		t.Fatalf("describe: %+v %v", described, err)
	}
	// Another environment's id is not found, so nothing outside the
	// environment in the path is reachable.
	other, err := st.CreateEnvironment(ctx, envs[0].ProjectID, "QA", "qa", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetFolderByID(ctx, other.ID, created[1].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("across environments: %v", err)
	}
	if _, err := st.UpdateFolderDescription(ctx, other.ID, created[1].ID, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("describe across environments: %v", err)
	}
	// The same paths exist independently in each environment.
	if _, err := st.CreateFolder(ctx, other.ID, "/jellyfin/db", ""); err != nil {
		t.Fatalf("same path in another environment: %v", err)
	}
}

func TestDeleteFolder(t *testing.T) {
	st, by, dev, _, _ := secretsFixture(t)
	ctx := context.Background()
	now := time.Now()
	for _, addr := range []model.Address{at("/jellyfin", "DB_PASSWORD"), at("/jellyfin/db", "PORT"), at("/shared", "TZ")} {
		put(t, st, dev, addr, by, "v")
	}
	jellyfin, err := st.GetFolder(ctx, dev, "/jellyfin")
	if err != nil {
		t.Fatal(err)
	}

	// A folder that still holds something is refused, and nothing changes.
	if _, _, err := st.SoftDeleteFolder(ctx, dev, jellyfin.ID, false, now); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("non-empty: %v", err)
	}
	if _, err := st.GetSecret(ctx, dev, UserScope, at("/jellyfin", "DB_PASSWORD")); err != nil {
		t.Fatalf("the refusal deleted something: %v", err)
	}
	// An empty one goes on its own.
	if _, err := st.CreateFolder(ctx, dev, "/empty", ""); err != nil {
		t.Fatal(err)
	}
	empty, _ := st.GetFolder(ctx, dev, "/empty")
	paths, addresses, err := st.SoftDeleteFolder(ctx, dev, empty.ID, false, now)
	if err != nil || len(paths) != 1 || paths[0] != "/empty" || len(addresses) != 0 {
		t.Fatalf("empty folder: %v %v %v", paths, addresses, err)
	}

	// Recursive takes the subtree and every secret in it, in one go.
	paths, addresses, err = st.SoftDeleteFolder(ctx, dev, jellyfin.ID, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(paths) != "[/jellyfin /jellyfin/db]" {
		t.Fatalf("deleted folders: %v", paths)
	}
	if len(addresses) != 2 || addresses[0].Name() != "jellyfin/DB_PASSWORD" || addresses[1].Name() != "jellyfin/db/PORT" {
		t.Fatalf("deleted secrets: %v", addresses)
	}
	var missing *MissingFolderError
	if _, err := st.GetFolder(ctx, dev, "/jellyfin/db"); !errors.As(err, &missing) {
		t.Fatalf("subtree still there: %v", err)
	}
	if _, err := st.GetSecret(ctx, dev, UserScope, at("/jellyfin", "DB_PASSWORD")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("secret still readable: %v", err)
	}
	// Everything outside it is untouched, and the path is free again.
	if _, err := st.GetSecret(ctx, dev, UserScope, at("/shared", "TZ")); err != nil {
		t.Fatalf("a delete reached outside the subtree: %v", err)
	}
	if _, err := st.CreateFolder(ctx, dev, "/jellyfin", ""); err != nil {
		t.Fatalf("recreate the path: %v", err)
	}
	// A deleted folder is gone for a second delete, and the root is never
	// deletable at all.
	if _, _, err := st.SoftDeleteFolder(ctx, dev, jellyfin.ID, true, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	rootFolder, _ := st.GetFolder(ctx, dev, model.RootPath)
	if _, _, err := st.SoftDeleteFolder(ctx, dev, rootFolder.ID, true, now); !errors.Is(err, ErrRootFolder) {
		t.Fatalf("root delete: %v", err)
	}
}

// A path names the first level that is missing, which is what a write
// reports rather than "somewhere in here".
func TestResolveFolderNamesTheFirstMissingLevel(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	_, envs := newProject(t, st, by, "homelab", "dev")
	env := envs[0].ID
	if _, err := st.CreateFolder(ctx, env, "/a/b", ""); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/a/b/c/d": "/a/b/c",
		"/x/y":     "/x",
		"/x":       "/x",
	} {
		var missing *MissingFolderError
		if _, err := st.GetFolder(ctx, env, path); !errors.As(err, &missing) || missing.Path != want {
			t.Errorf("GetFolder(%q): %v, want the first missing level %q", path, err, want)
		}
	}
	if folder, err := st.GetFolder(ctx, env, "/a/b"); err != nil || folder.Path != "/a/b" {
		t.Errorf("existing path: %+v %v", folder, err)
	}
}

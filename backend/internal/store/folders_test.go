package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// field is one field of a FolderUpdate; a nil one is left alone.
func field(s string) *string { return &s }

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
		list, err := st.ListFolders(ctx, env.ID, Unscoped(), model.RootPath, true, "", "", 100)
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

	children, err := st.ListFolders(ctx, env, Unscoped(), model.RootPath, false, "", "", 100)
	if err != nil || len(children) != 2 || children[0].Path != "/jellyfin" || children[1].Path != "/jellyfin2" {
		t.Fatalf("children of the root: %+v %v", children, err)
	}
	if children[0].FolderCount != 1 || children[0].SecretCount != 0 {
		t.Fatalf("counts: %+v", children[0])
	}
	subtree, err := st.ListFolders(ctx, env, Unscoped(), "/jellyfin", true, "", "", 100)
	if err != nil || len(subtree) != 2 || subtree[0].Path != "/jellyfin/db" || subtree[1].Path != "/jellyfin/db/backups" {
		t.Fatalf("subtree: %+v %v", subtree, err)
	}
	// A path that names no folder lists nothing rather than failing.
	if list, err := st.ListFolders(ctx, env, Unscoped(), "/nothing", true, "", "", 100); err != nil || len(list) != 0 {
		t.Fatalf("unknown path: %+v %v", list, err)
	}
	// Paging is on the path.
	page, err := st.ListFolders(ctx, env, Unscoped(), "/jellyfin", true, "", "/jellyfin/db", 100)
	if err != nil || len(page) != 1 || page[0].Path != "/jellyfin/db/backups" {
		t.Fatalf("after cursor: %+v %v", page, err)
	}

	folder, err := st.GetFolderByID(ctx, env, created[1].ID, Unscoped())
	if err != nil || folder.Path != "/jellyfin/db" || folder.FolderCount != 1 {
		t.Fatalf("by id: %+v %v", folder, err)
	}
	described, from, moved, err := st.UpdateFolder(ctx, env, created[1].ID, FolderUpdate{Description: field("the database")})
	if err != nil || moved || from != "/jellyfin/db" || described.Description != "the database" {
		t.Fatalf("describe: %+v %q moved=%v %v", described, from, moved, err)
	}
	// Another environment's id is not found, so nothing outside the
	// environment in the path is reachable.
	other, err := st.CreateEnvironment(ctx, envs[0].ProjectID, "QA", "qa", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetFolderByID(ctx, other.ID, created[1].ID, Unscoped()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("across environments: %v", err)
	}
	if _, _, _, err := st.UpdateFolder(ctx, other.ID, created[1].ID, FolderUpdate{Description: field("x")}); !errors.Is(err, ErrNotFound) {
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
	if _, err := st.GetSecret(ctx, dev, Unscoped(), at("/jellyfin", "DB_PASSWORD")); err != nil {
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
	if _, err := st.GetSecret(ctx, dev, Unscoped(), at("/jellyfin", "DB_PASSWORD")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("secret still readable: %v", err)
	}
	// Everything outside it is untouched, and the path is free again.
	if _, err := st.GetSecret(ctx, dev, Unscoped(), at("/shared", "TZ")); err != nil {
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

// A rename and a move rewrite the subtree's paths in one statement: the rows
// below keep their names, their parents and their secrets, and no ciphertext
// is read or written.
func TestUpdateFolderRenamesAndMoves(t *testing.T) {
	st, by, dev, _, _ := secretsFixture(t)
	ctx := context.Background()
	for _, addr := range []model.Address{at("/jellyfin", "DB_PASSWORD"), at("/jellyfin/db", "PORT"), at("/media", "TZ")} {
		put(t, st, dev, addr, by, "c:"+addr.Name())
	}
	jellyfin, err := st.GetFolder(ctx, dev, "/jellyfin")
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := st.CreateFolder(ctx, dev, "/jellyfin/old", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SoftDeleteFolder(ctx, dev, deleted[0].ID, false, time.Now()); err != nil {
		t.Fatal(err)
	}

	// A rename: the last segment changes and the subtree follows.
	folder, from, moved, err := st.UpdateFolder(ctx, dev, jellyfin.ID, FolderUpdate{Name: field("video")})
	if err != nil || !moved || from != "/jellyfin" || folder.Path != "/video" || folder.Name != "video" {
		t.Fatalf("rename: %+v %q moved=%v %v", folder, from, moved, err)
	}
	below, err := st.GetFolder(ctx, dev, "/video/db")
	if err != nil || below.Name != "db" || *below.ParentID != folder.ID {
		t.Fatalf("subtree: %+v %v", below, err)
	}
	if v, err := st.GetSecretValue(ctx, dev, Unscoped(), at("/video/db", "PORT"), 0); err != nil ||
		string(v.Version.Ciphertext) != "c:jellyfin/db/PORT" {
		t.Fatalf("the secret under it: %+v %v", v, err)
	}
	var missing *MissingFolderError
	if _, err := st.GetFolder(ctx, dev, "/jellyfin"); !errors.As(err, &missing) {
		t.Fatalf("the old path is still there: %v", err)
	}
	// A deleted folder keeps the path it was deleted at: it is the location
	// its secrets' history names.
	if gone, err := st.GetFolderByID(ctx, dev, deleted[0].ID, Unscoped()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted folder came back: %+v %v", gone, err)
	}
	var path string
	if err := st.pool.QueryRow(ctx, "SELECT path FROM folders WHERE id = $1", deleted[0].ID).Scan(&path); err != nil || path != "/jellyfin/old" {
		t.Fatalf("deleted row path %q: %v", path, err)
	}

	// A move: the folder changes parent and the subtree follows again.
	folder, from, moved, err = st.UpdateFolder(ctx, dev, jellyfin.ID, FolderUpdate{ParentPath: field("/media")})
	if err != nil || !moved || from != "/video" || folder.Path != "/media/video" || folder.Name != "video" {
		t.Fatalf("move: %+v %q moved=%v %v", folder, from, moved, err)
	}
	if _, err := st.GetFolder(ctx, dev, "/media/video/db"); err != nil {
		t.Fatalf("subtree after the move: %v", err)
	}
	if v, err := st.GetSecretValue(ctx, dev, Unscoped(), at("/media", "TZ"), 0); err != nil || string(v.Version.Ciphertext) != "c:media/TZ" {
		t.Fatalf("the destination's own secret: %+v %v", v, err)
	}
	// Renaming to the name it already has changes nothing at all.
	_, _, moved, err = st.UpdateFolder(ctx, dev, jellyfin.ID, FolderUpdate{Name: field("video")})
	if err != nil || moved {
		t.Fatalf("rename to the same name: moved=%v %v", moved, err)
	}
	// Name and parent together, in one call.
	folder, from, moved, err = st.UpdateFolder(ctx, dev, jellyfin.ID, FolderUpdate{Name: field("tv"), ParentPath: field("/"), Description: field("telly")})
	if err != nil || !moved || from != "/media/video" || folder.Path != "/tv" || folder.Description != "telly" {
		t.Fatalf("rename and move: %+v %q moved=%v %v", folder, from, moved, err)
	}
}

// What a move refuses, and refuses whole.
func TestUpdateFolderRefusals(t *testing.T) {
	st, by, dev, prod, _ := secretsFixture(t)
	ctx := context.Background()
	for _, path := range []string{"/media/video", "/other"} {
		if _, err := st.CreateFolder(ctx, dev, path, ""); err != nil {
			t.Fatal(err)
		}
	}
	media, _ := st.GetFolder(ctx, dev, "/media")
	other, _ := st.GetFolder(ctx, dev, "/other")
	rootFolder, _ := st.GetFolder(ctx, dev, model.RootPath)

	for _, tc := range []struct {
		name string
		id   uuid.UUID
		env  uuid.UUID
		in   FolderUpdate
		want error
	}{
		{"into itself", media.ID, dev, FolderUpdate{ParentPath: field("/media")}, ErrFolderIntoSelf},
		{"into its own subtree", media.ID, dev, FolderUpdate{ParentPath: field("/media/video")}, ErrFolderIntoSelf},
		{"onto a path that is taken", other.ID, dev, FolderUpdate{Name: field("media")}, ErrConflict},
		{"the root", rootFolder.ID, dev, FolderUpdate{Name: field("x")}, ErrRootFolder},
		{"another environment's folder", media.ID, prod, FolderUpdate{Name: field("x")}, ErrNotFound},
		{"a folder that is not there", uuid.New(), dev, FolderUpdate{Name: field("x")}, ErrNotFound},
	} {
		if _, _, _, err := st.UpdateFolder(ctx, tc.env, tc.id, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	// A destination that does not exist names the first missing level.
	var missing *MissingFolderError
	if _, _, _, err := st.UpdateFolder(ctx, dev, other.ID, FolderUpdate{ParentPath: field("/nope/deeper")}); !errors.As(err, &missing) || missing.Path != "/nope" {
		t.Errorf("missing destination: %v", err)
	}
	// Nothing above was written.
	if folder, err := st.GetFolder(ctx, dev, "/media"); err != nil || folder.ID != media.ID {
		t.Fatalf("a refusal moved something: %+v %v", folder, err)
	}
	if _, err := st.GetFolder(ctx, dev, "/other"); err != nil {
		t.Fatalf("a refusal moved something: %v", err)
	}
	put(t, st, dev, at("/other", "K"), by, "c")

	// A subtree that would be pushed past the depth or the length limit is
	// refused before anything is written.
	// /media is two levels deep, so the deepest destination that still fits
	// is MaxFolderDepth-2; one below that pushes its child over.
	deep := strings.TrimSuffix(model.RootPath+strings.Repeat("d/", model.MaxFolderDepth-1), "/")
	if _, err := st.CreateFolder(ctx, dev, deep, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := st.UpdateFolder(ctx, dev, media.ID, FolderUpdate{ParentPath: field(deep)}); !errors.Is(err, model.ErrFolderTooDeep) {
		t.Errorf("too deep: %v", err)
	}
	long := strings.Repeat("l", 250)
	if _, err := st.CreateFolder(ctx, dev, "/"+long+"/"+long+"/"+long+"/"+long, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateFolder(ctx, dev, "/"+long+"x", ""); err != nil {
		t.Fatal(err)
	}
	wide, _ := st.GetFolder(ctx, dev, "/"+long)
	if _, _, _, err := st.UpdateFolder(ctx, dev, wide.ID, FolderUpdate{ParentPath: field("/" + long + "x")}); !errors.Is(err, model.ErrPathTooLong) {
		t.Errorf("too long: %v", err)
	}
	if _, err := st.GetFolder(ctx, dev, "/"+long+"/"+long+"/"+long+"/"+long); err != nil {
		t.Fatalf("a refused move rewrote a path: %v", err)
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

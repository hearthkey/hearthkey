package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// field is one field of a FolderUpdate; a nil one is left alone.
func field(s string) *string { return &s }

// Every project is created with its root folder and nothing else, and its
// environments share that root rather than having one each.
func TestProjectsStartWithARoot(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	project, envs := newProject(t, st, by, "homelab", "dev", "prod")
	folder, err := st.GetFolder(ctx, project.ID, model.RootPath)
	if err != nil || !folder.IsRoot() || folder.Name != "" || folder.Path != model.RootPath || folder.ProjectID != project.ID {
		t.Fatalf("root: %+v %v", folder, err)
	}
	list, _, err := rowsOf(st.ListFolders(ctx, project.ID, Unscoped(), Unscoped(), model.RootPath, true, "", PageQuery{Limit: 100}))
	if err != nil || len(list) != 0 {
		t.Fatalf("empty tree: %+v %v", list, err)
	}
	// Adding an environment adds no folder, and a second root for the same
	// project is refused.
	if _, err := st.CreateEnvironment(ctx, envs[0].ProjectID, "QA", "qa", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, "INSERT INTO folders (project_id, parent_id, name, path) VALUES ($1, NULL, '', '/')", project.ID); err == nil {
		t.Fatal("a second root was accepted")
	}
	// A project with no environment at all has its root too.
	bare, _, err := st.CreateProject(ctx, NewProject{Name: "bare", Slug: "bare", CreatedBy: by, Color: model.ColorBlue})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetFolder(ctx, bare.ID, model.RootPath); err != nil {
		t.Fatalf("root of a project with no environment: %v", err)
	}
	if n, err := st.CountFolders(ctx); err != nil || n != 2 {
		t.Fatalf("count: %d %v", n, err)
	}
}

func TestCreateAndListFolders(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	homelab, _ := newProject(t, st, by, "homelab", "dev")
	project := homelab.ID

	// Creating a level creates the ones above it, outermost first.
	created, err := st.CreateFolder(ctx, project, "/jellyfin/db/backups", "nightly")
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
	if _, err := st.CreateFolder(ctx, project, "/jellyfin/db/backups", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate: %v", err)
	}
	// One that only shares a prefix is a different folder.
	if _, err := st.CreateFolder(ctx, project, "/jellyfin2", ""); err != nil {
		t.Fatal(err)
	}

	children, _, err := rowsOf(st.ListFolders(ctx, project, Unscoped(), Unscoped(), model.RootPath, false, "", PageQuery{Limit: 100}))
	if err != nil || len(children) != 2 || children[0].Path != "/jellyfin" || children[1].Path != "/jellyfin2" {
		t.Fatalf("children of the root: %+v %v", children, err)
	}
	if children[0].FolderCount != 1 || children[0].SecretCount != 0 {
		t.Fatalf("counts: %+v", children[0])
	}
	subtree, _, err := rowsOf(st.ListFolders(ctx, project, Unscoped(), Unscoped(), "/jellyfin", true, "", PageQuery{Limit: 100}))
	if err != nil || len(subtree) != 2 || subtree[0].Path != "/jellyfin/db" || subtree[1].Path != "/jellyfin/db/backups" {
		t.Fatalf("subtree: %+v %v", subtree, err)
	}
	// A path that names no folder lists nothing rather than failing.
	if list, _, err := rowsOf(st.ListFolders(ctx, project, Unscoped(), Unscoped(), "/nothing", true, "", PageQuery{Limit: 100})); err != nil || len(list) != 0 {
		t.Fatalf("unknown path: %+v %v", list, err)
	}
	// Paging is on the path.
	page, _, err := rowsOf(st.ListFolders(ctx, project, Unscoped(), Unscoped(), "/jellyfin", true, "", PageQuery{After: "/jellyfin/db", Limit: 100}))
	if err != nil || len(page) != 1 || page[0].Path != "/jellyfin/db/backups" {
		t.Fatalf("after cursor: %+v %v", page, err)
	}

	folder, err := st.GetFolderByID(ctx, project, created[1].ID, Unscoped(), Unscoped())
	if err != nil || folder.Path != "/jellyfin/db" || folder.FolderCount != 1 || folder.ProjectID != project {
		t.Fatalf("by id: %+v %v", folder, err)
	}
	described, from, moved, err := st.UpdateFolder(ctx, project, created[1].ID, FolderUpdate{Description: field("the database")}, Unscoped())
	if err != nil || moved || from != "/jellyfin/db" || described.Description != "the database" {
		t.Fatalf("describe: %+v %q moved=%v %v", described, from, moved, err)
	}
	// An environment added later sees the whole tree: there is one, and it
	// is the project's.
	if _, err := st.CreateEnvironment(ctx, project, "QA", "qa", nil); err != nil {
		t.Fatal(err)
	}
	if again, _, err := rowsOf(st.ListFolders(ctx, project, Unscoped(), Unscoped(), model.RootPath, true, "", PageQuery{Limit: 100})); err != nil || len(again) != 4 {
		t.Fatalf("tree after adding an environment: %+v %v", again, err)
	}
	// Another project's id is not found, so nothing outside the project in
	// the path is reachable, and the same paths exist independently there.
	billing, _ := newProject(t, st, by, "billing", "dev")
	if _, err := st.GetFolderByID(ctx, billing.ID, created[1].ID, Unscoped(), Unscoped()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("across projects: %v", err)
	}
	if _, _, _, err := st.UpdateFolder(ctx, billing.ID, created[1].ID, FolderUpdate{Description: field("x")}, Unscoped()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("describe across projects: %v", err)
	}
	if _, err := st.CreateFolder(ctx, billing.ID, "/jellyfin/db", ""); err != nil {
		t.Fatalf("same path in another project: %v", err)
	}
}

// A folder's secret count spans every environment of the project, and counts
// only what the describe scope selects, each row judged in its own
// environment.
func TestFolderSecretCountFollowsDescribe(t *testing.T) {
	t.Parallel()
	st, by, dev, prod, _ := secretsFixture(t)
	ctx := context.Background()
	project := projectOf(t, st, dev)
	put(t, st, dev, at("/jellyfin", "DB_PASSWORD"), by, "v")
	put(t, st, dev, at("/jellyfin", "TZ"), by, "v")
	put(t, st, prod, at("/jellyfin", "DB_PASSWORD"), by, "v")
	jellyfin, err := st.GetFolder(ctx, project, "/jellyfin")
	if err != nil {
		t.Fatal(err)
	}
	across := func(doc string) Scope {
		t.Helper()
		var parsed authz.Document
		if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
			t.Fatal(err)
		}
		return RuleScopeAcrossEnvironments("e.slug", authz.Reduce(parsed, authz.SubjectSecrets, authz.ActionDescribeSecret))
	}
	for _, tc := range []struct {
		name     string
		describe Scope
		want     int
	}{
		{"everything", Unscoped(), 3},
		{"only dev", across(`[{"subject":"secrets","action":["describeSecret"],"conditions":{"environment":"dev"}}]`), 2},
		{"only prod", across(`[{"subject":"secrets","action":["describeSecret"],"conditions":{"environment":"prod"}}]`), 1},
		{"one key everywhere", across(`[{"subject":"secrets","action":["describeSecret"],"conditions":{"secretName":"TZ"}}]`), 1},
		{"nothing", Scope{}, 0},
	} {
		folder, err := st.GetFolderByID(ctx, project, jellyfin.ID, Unscoped(), tc.describe)
		if err != nil || folder.SecretCount != tc.want {
			t.Errorf("%s by id: %d, want %d (%v)", tc.name, folder.SecretCount, tc.want, err)
		}
		list, _, err := rowsOf(st.ListFolders(ctx, project, Unscoped(), tc.describe, model.RootPath, false, "", PageQuery{Limit: 100}))
		if err != nil || len(list) != 1 || list[0].SecretCount != tc.want {
			t.Errorf("%s listed: %+v, want %d (%v)", tc.name, list, tc.want, err)
		}
	}
}

func TestDeleteFolder(t *testing.T) {
	t.Parallel()
	st, by, dev, prod, _ := secretsFixture(t)
	ctx := context.Background()
	project := projectOf(t, st, dev)
	now := time.Now()
	for _, addr := range []model.Address{at("/jellyfin", "DB_PASSWORD"), at("/jellyfin/db", "PORT"), at("/shared", "TZ")} {
		put(t, st, dev, addr, by, "v")
	}
	put(t, st, prod, at("/jellyfin/db", "PORT"), by, "v")
	put(t, st, prod, at("/prodonly", "TZ"), by, "v")
	jellyfin, err := st.GetFolder(ctx, project, "/jellyfin")
	if err != nil {
		t.Fatal(err)
	}

	// A folder that still holds something is refused, and nothing changes.
	if _, _, err := st.SoftDeleteFolder(ctx, project, jellyfin.ID, false, now); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("non-empty: %v", err)
	}
	if _, err := st.GetSecret(ctx, dev, Unscoped(), at("/jellyfin", "DB_PASSWORD")); err != nil {
		t.Fatalf("the refusal deleted something: %v", err)
	}
	// A folder whose only secret is in another environment is not empty
	// either: it holds something, only not in dev.
	prodOnly, _ := st.GetFolder(ctx, project, "/prodonly")
	if _, _, err := st.SoftDeleteFolder(ctx, project, prodOnly.ID, false, now); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("holding a prod secret: %v", err)
	}
	// An empty one goes on its own.
	if _, err := st.CreateFolder(ctx, project, "/empty", ""); err != nil {
		t.Fatal(err)
	}
	empty, _ := st.GetFolder(ctx, project, "/empty")
	paths, addresses, err := st.SoftDeleteFolder(ctx, project, empty.ID, false, now)
	if err != nil || len(paths) != 1 || paths[0] != "/empty" || len(addresses) != 0 {
		t.Fatalf("empty folder: %v %v %v", paths, addresses, err)
	}

	// Recursive takes the subtree and every secret in it, in every
	// environment, in one go, and names each with its environment.
	paths, addresses, err = st.SoftDeleteFolder(ctx, project, jellyfin.ID, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(paths) != "[/jellyfin /jellyfin/db]" {
		t.Fatalf("deleted folders: %v", paths)
	}
	got := make([]string, 0, len(addresses))
	for _, d := range addresses {
		got = append(got, d.Environment+":"+d.Name())
	}
	slices.Sort(got)
	if fmt.Sprint(got) != "[dev:jellyfin/DB_PASSWORD dev:jellyfin/db/PORT prod:jellyfin/db/PORT]" {
		t.Fatalf("deleted secrets: %v", got)
	}
	var missing *MissingFolderError
	if _, err := st.GetFolder(ctx, project, "/jellyfin/db"); !errors.As(err, &missing) {
		t.Fatalf("subtree still there: %v", err)
	}
	if _, err := st.GetSecret(ctx, dev, Unscoped(), at("/jellyfin", "DB_PASSWORD")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("secret still readable: %v", err)
	}
	if _, err := st.GetSecret(ctx, prod, Unscoped(), at("/jellyfin/db", "PORT")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("prod's secret still readable: %v", err)
	}
	// Everything outside it is untouched, and the path is free again.
	if _, err := st.GetSecret(ctx, dev, Unscoped(), at("/shared", "TZ")); err != nil {
		t.Fatalf("a delete reached outside the subtree: %v", err)
	}
	if _, err := st.CreateFolder(ctx, project, "/jellyfin", ""); err != nil {
		t.Fatalf("recreate the path: %v", err)
	}
	// A deleted folder is gone for a second delete, and the root is never
	// deletable at all.
	if _, _, err := st.SoftDeleteFolder(ctx, project, jellyfin.ID, true, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	rootFolder, _ := st.GetFolder(ctx, project, model.RootPath)
	if _, _, err := st.SoftDeleteFolder(ctx, project, rootFolder.ID, true, now); !errors.Is(err, ErrRootFolder) {
		t.Fatalf("root delete: %v", err)
	}
}

// A rename and a move rewrite the subtree's paths in one statement: the rows
// below keep their names, their parents and their secrets, and no ciphertext
// is read or written.
func TestUpdateFolderRenamesAndMoves(t *testing.T) {
	t.Parallel()
	st, by, dev, prod, _ := secretsFixture(t)
	ctx := context.Background()
	project := projectOf(t, st, dev)
	for _, addr := range []model.Address{at("/jellyfin", "DB_PASSWORD"), at("/jellyfin/db", "PORT"), at("/media", "TZ")} {
		put(t, st, dev, addr, by, "c:"+addr.Name())
	}
	put(t, st, prod, at("/jellyfin/db", "PORT"), by, "p:jellyfin/db/PORT")
	jellyfin, err := st.GetFolder(ctx, project, "/jellyfin")
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := st.CreateFolder(ctx, project, "/jellyfin/old", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SoftDeleteFolder(ctx, project, deleted[0].ID, false, time.Now()); err != nil {
		t.Fatal(err)
	}

	// A rename: the last segment changes and the subtree follows.
	folder, from, moved, err := st.UpdateFolder(ctx, project, jellyfin.ID, FolderUpdate{Name: field("video")}, Unscoped())
	if err != nil || !moved || from != "/jellyfin" || folder.Path != "/video" || folder.Name != "video" {
		t.Fatalf("rename: %+v %q moved=%v %v", folder, from, moved, err)
	}
	below, err := st.GetFolder(ctx, project, "/video/db")
	if err != nil || below.Name != "db" || *below.ParentID != folder.ID {
		t.Fatalf("subtree: %+v %v", below, err)
	}
	if v, err := st.GetSecretValue(ctx, dev, Unscoped(), at("/video/db", "PORT"), 0); err != nil ||
		string(v.Version.Ciphertext) != "c:jellyfin/db/PORT" {
		t.Fatalf("the secret under it: %+v %v", v, err)
	}
	// The folder is every environment's, so prod's secret moved with it.
	if v, err := st.GetSecretValue(ctx, prod, Unscoped(), at("/video/db", "PORT"), 0); err != nil ||
		string(v.Version.Ciphertext) != "p:jellyfin/db/PORT" {
		t.Fatalf("prod's secret under it: %+v %v", v, err)
	}
	var missing *MissingFolderError
	if _, err := st.GetFolder(ctx, project, "/jellyfin"); !errors.As(err, &missing) {
		t.Fatalf("the old path is still there: %v", err)
	}
	// A deleted folder keeps the path it was deleted at: it is the location
	// its secrets' history names.
	if gone, err := st.GetFolderByID(ctx, project, deleted[0].ID, Unscoped(), Unscoped()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted folder came back: %+v %v", gone, err)
	}
	var path string
	if err := st.pool.QueryRow(ctx, "SELECT path FROM folders WHERE id = $1", deleted[0].ID).Scan(&path); err != nil || path != "/jellyfin/old" {
		t.Fatalf("deleted row path %q: %v", path, err)
	}

	// A move: the folder changes parent and the subtree follows again.
	folder, from, moved, err = st.UpdateFolder(ctx, project, jellyfin.ID, FolderUpdate{ParentPath: field("/media")}, Unscoped())
	if err != nil || !moved || from != "/video" || folder.Path != "/media/video" || folder.Name != "video" {
		t.Fatalf("move: %+v %q moved=%v %v", folder, from, moved, err)
	}
	if _, err := st.GetFolder(ctx, project, "/media/video/db"); err != nil {
		t.Fatalf("subtree after the move: %v", err)
	}
	if v, err := st.GetSecretValue(ctx, dev, Unscoped(), at("/media", "TZ"), 0); err != nil || string(v.Version.Ciphertext) != "c:media/TZ" {
		t.Fatalf("the destination's own secret: %+v %v", v, err)
	}
	// Renaming to the name it already has changes nothing at all.
	_, _, moved, err = st.UpdateFolder(ctx, project, jellyfin.ID, FolderUpdate{Name: field("video")}, Unscoped())
	if err != nil || moved {
		t.Fatalf("rename to the same name: moved=%v %v", moved, err)
	}
	// Name and parent together, in one call.
	folder, from, moved, err = st.UpdateFolder(ctx, project, jellyfin.ID, FolderUpdate{Name: field("tv"), ParentPath: field("/"), Description: field("telly")}, Unscoped())
	if err != nil || !moved || from != "/media/video" || folder.Path != "/tv" || folder.Description != "telly" {
		t.Fatalf("rename and move: %+v %q moved=%v %v", folder, from, moved, err)
	}
}

// What a move refuses, and refuses whole.
func TestUpdateFolderRefusals(t *testing.T) {
	t.Parallel()
	st, by, dev, _, billing := secretsFixture(t)
	ctx := context.Background()
	project, otherProject := projectOf(t, st, dev), projectOf(t, st, billing)
	for _, path := range []string{"/media/video", "/other"} {
		if _, err := st.CreateFolder(ctx, project, path, ""); err != nil {
			t.Fatal(err)
		}
	}
	media, _ := st.GetFolder(ctx, project, "/media")
	other, _ := st.GetFolder(ctx, project, "/other")
	rootFolder, _ := st.GetFolder(ctx, project, model.RootPath)

	for _, tc := range []struct {
		name string
		id   uuid.UUID
		in   uuid.UUID
		up   FolderUpdate
		want error
	}{
		{"into itself", media.ID, project, FolderUpdate{ParentPath: field("/media")}, ErrFolderIntoSelf},
		{"into its own subtree", media.ID, project, FolderUpdate{ParentPath: field("/media/video")}, ErrFolderIntoSelf},
		{"onto a path that is taken", other.ID, project, FolderUpdate{Name: field("media")}, ErrConflict},
		{"the root", rootFolder.ID, project, FolderUpdate{Name: field("x")}, ErrRootFolder},
		{"another project's folder", media.ID, otherProject, FolderUpdate{Name: field("x")}, ErrNotFound},
		{"a folder that is not there", uuid.New(), project, FolderUpdate{Name: field("x")}, ErrNotFound},
	} {
		if _, _, _, err := st.UpdateFolder(ctx, tc.in, tc.id, tc.up, Unscoped()); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	// A destination that does not exist names the first missing level.
	var missing *MissingFolderError
	if _, _, _, err := st.UpdateFolder(ctx, project, other.ID, FolderUpdate{ParentPath: field("/nope/deeper")}, Unscoped()); !errors.As(err, &missing) || missing.Path != "/nope" {
		t.Errorf("missing destination: %v", err)
	}
	// Nothing above was written.
	if folder, err := st.GetFolder(ctx, project, "/media"); err != nil || folder.ID != media.ID {
		t.Fatalf("a refusal moved something: %+v %v", folder, err)
	}
	if _, err := st.GetFolder(ctx, project, "/other"); err != nil {
		t.Fatalf("a refusal moved something: %v", err)
	}
	put(t, st, dev, at("/other", "K"), by, "c")

	// A subtree that would be pushed past the depth or the length limit is
	// refused before anything is written.
	// /media is two levels deep, so the deepest destination that still fits
	// is MaxFolderDepth-2; one below that pushes its child over.
	deep := strings.TrimSuffix(model.RootPath+strings.Repeat("d/", model.MaxFolderDepth-1), "/")
	if _, err := st.CreateFolder(ctx, project, deep, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := st.UpdateFolder(ctx, project, media.ID, FolderUpdate{ParentPath: field(deep)}, Unscoped()); !errors.Is(err, model.ErrFolderTooDeep) {
		t.Errorf("too deep: %v", err)
	}
	long := strings.Repeat("l", 250)
	if _, err := st.CreateFolder(ctx, project, "/"+long+"/"+long+"/"+long+"/"+long, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateFolder(ctx, project, "/"+long+"x", ""); err != nil {
		t.Fatal(err)
	}
	wide, _ := st.GetFolder(ctx, project, "/"+long)
	if _, _, _, err := st.UpdateFolder(ctx, project, wide.ID, FolderUpdate{ParentPath: field("/" + long + "x")}, Unscoped()); !errors.Is(err, model.ErrPathTooLong) {
		t.Errorf("too long: %v", err)
	}
	if _, err := st.GetFolder(ctx, project, "/"+long+"/"+long+"/"+long+"/"+long); err != nil {
		t.Fatalf("a refused move rewrote a path: %v", err)
	}
}

// A path names the first level that is missing, which is what a write
// reports rather than "somewhere in here".
func TestResolveFolderNamesTheFirstMissingLevel(t *testing.T) {
	t.Parallel()
	st, by := projectsFixture(t)
	ctx := context.Background()
	project, _ := newProject(t, st, by, "homelab", "dev")
	env := project.ID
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

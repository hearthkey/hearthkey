package secrets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/crypto"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/kms"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

// page is the default page every test that does not care about paging asks for.
var page = httpx.Page{Limit: httpx.DefaultLimit}

// at is the address of key inside path; root is the same at the root folder.
func at(path, key string) model.Address { return model.Address{Path: path, Key: key} }
func root(key string) model.Address     { return at(model.RootPath, key) }

type fixture struct {
	svc      *Service
	st       *store.Store
	audit    *audit.Memory
	admin    Caller
	jellyfin Caller
	// dev and prod are two environments of one project; other is an
	// environment of a second project.
	dev, prod, other Location
	// project is dev and prod's project with no environment, which is where
	// a folder call works.
	project Location
}

// as is the fixture's administrator with somebody else's permissions: the
// principal is a real person, because a write records who made it, and what
// they may do is the document under test.
func (f *fixture) as(access Access) Caller {
	return Caller{Caller: f.admin.Caller, Access: access}
}

// accessFor is what internal/server builds from a resolution: one scope per
// subject and action, all pinned to one environment. The tests build it from a
// document directly, which is the same thing with the resolution left out.
func accessFor(environment string, doc authz.Document) Access {
	scope := func(subject authz.Subject, action authz.Action) store.Scope {
		return store.RuleScope(environment, authz.Reduce(doc, subject, action))
	}
	return Access{
		Describe: scope(authz.SubjectSecrets, authz.ActionDescribeSecret),
		Read:     scope(authz.SubjectSecrets, authz.ActionReadValue),
		Create:   scope(authz.SubjectSecrets, authz.ActionCreate),
		Edit:     scope(authz.SubjectSecrets, authz.ActionEdit),
		Delete:   scope(authz.SubjectSecrets, authz.ActionDelete),
		Folders: FolderAccess{
			Read:   scope(authz.SubjectSecretFolders, authz.ActionRead),
			Create: scope(authz.SubjectSecretFolders, authz.ActionCreate),
			Edit:   scope(authz.SubjectSecretFolders, authz.ActionEdit),
			Delete: scope(authz.SubjectSecretFolders, authz.ActionDelete),
		},
	}
}

// projectAccessFor is what internal/server builds for a folder route: the
// same scopes, each built across environments, so that every secret a folder
// call reaches is judged against its own environment.
func projectAccessFor(doc authz.Document) Access {
	scope := func(subject authz.Subject, action authz.Action) store.Scope {
		return store.RuleScopeAcrossEnvironments("e.slug", authz.Reduce(doc, subject, action))
	}
	return Access{
		Describe: scope(authz.SubjectSecrets, authz.ActionDescribeSecret),
		Read:     scope(authz.SubjectSecrets, authz.ActionReadValue),
		Create:   scope(authz.SubjectSecrets, authz.ActionCreate),
		Edit:     scope(authz.SubjectSecrets, authz.ActionEdit),
		Delete:   scope(authz.SubjectSecrets, authz.ActionDelete),
		Folders: FolderAccess{
			Read:   scope(authz.SubjectSecretFolders, authz.ActionRead),
			Create: scope(authz.SubjectSecretFolders, authz.ActionCreate),
			Edit:   scope(authz.SubjectSecretFolders, authz.ActionEdit),
			Delete: scope(authz.SubjectSecretFolders, authz.ActionDelete),
		},
	}
}

// adminAccess is everything on everything, which is what an admin membership
// resolves to. Its rules carry no condition, so the environment never matters
// and one of these serves every location of the fixture.
func adminAccess() Access {
	admin, _ := authz.BuiltInProjectRole(authz.RoleAdmin)
	return accessFor("", admin.Permissions)
}

// documentAccess parses a document written the way a role stores one.
func documentAccess(t *testing.T, environment, doc string) Access {
	t.Helper()
	var parsed authz.Document
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("document: %v", err)
	}
	return accessFor(environment, parsed)
}

// projectDocumentAccess is documentAccess for a folder call.
func projectDocumentAccess(t *testing.T, doc string) Access {
	t.Helper()
	var parsed authz.Document
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("document: %v", err)
	}
	return projectAccessFor(parsed)
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	st := store.New(testdb.Open(t))
	root, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	ring, err := kms.Load(ctx, st, root, log)
	if err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	locations := func(slug string) []Location {
		p, envs, err := st.CreateProject(ctx, store.NewProject{Name: slug, Slug: slug, CreatedBy: u.ID, Color: model.ColorBlue,
			Environments: []store.NewEnvironment{{Name: "Development", Slug: "dev"}, {Name: "Production", Slug: "prod"}}})
		if err != nil {
			t.Fatal(err)
		}
		out := make([]Location, 0, len(envs))
		for _, e := range envs {
			out = append(out, Location{ProjectID: p.ID, EnvironmentID: e.ID, Environment: e.Slug})
		}
		return out
	}
	homelab := locations("homelab")
	billing := locations("billing")
	identity := model.Identity{ID: uuid.New(), Name: "jellyfin"}
	// The identity holds what a membership of its own would give it: one
	// folder and one key of another, in the development environment.
	jellyfinRules := documentAccess(t, "dev", `[
		{"subject":"secrets","action":["describeSecret","readValue"],
		 "conditions":{"environment":"dev","secretPath":{"$glob":"/jellyfin/**"}}},
		{"subject":"secrets","action":["describeSecret","readValue"],
		 "conditions":{"environment":"dev","secretPath":"/shared","secretName":"TZ"}}]`)
	sink := &audit.Memory{}
	return &fixture{
		svc:   NewService(st, ring, sink, nil),
		st:    st,
		audit: sink,
		admin: Caller{
			Caller: auth.Caller{Principal: model.Principal{Type: model.PrincipalUser, ID: u.ID}, User: &u},
			Access: adminAccess(),
		},
		jellyfin: Caller{
			Caller: auth.Caller{Principal: model.Principal{Type: model.PrincipalIdentity, ID: identity.ID}, Identity: &identity},
			Access: jellyfinRules,
		},
		dev:     homelab[0],
		prod:    homelab[1],
		other:   billing[0],
		project: Location{ProjectID: homelab[0].ProjectID},
	}
}

// errParams is the params of a coded error, for the assertions below.
func errParams(t *testing.T, err error) map[string]any {
	t.Helper()
	var coded *apierr.Error
	if !errors.As(err, &coded) {
		t.Fatalf("not a coded error: %v", err)
	}
	return coded.Params
}

// field is one field of a folder update; a nil one is left alone.
func field(s string) *string { return &s }

// blobs reads the stored ciphertext of every version of an address in dev,
// which is what a rename or a move must leave untouched.
func (f *fixture) blobs(t *testing.T, addr model.Address) [][]byte {
	t.Helper()
	ctx := context.Background()
	sec, err := f.st.GetSecret(ctx, f.dev.EnvironmentID, store.Unscoped(), addr)
	if err != nil {
		t.Fatalf("read %s: %v", addr, err)
	}
	out := make([][]byte, 0, sec.CurrentVersion)
	for version := 1; version <= sec.CurrentVersion; version++ {
		sv, err := f.st.GetSecretValue(ctx, f.dev.EnvironmentID, store.Unscoped(), addr, version)
		if err != nil {
			t.Fatalf("read %s v%d: %v", addr, version, err)
		}
		out = append(out, sv.Version.Ciphertext)
	}
	return out
}

// put writes a value, creating the folders of the address.
func (f *fixture) put(t *testing.T, loc Location, addr model.Address, value string) PutResult {
	t.Helper()
	res, err := f.svc.Put(context.Background(), f.admin, loc, addr, PutInput{Value: value, CreateFolders: true})
	if err != nil {
		t.Fatalf("put %s: %v", addr, err)
	}
	return res
}

func TestPutGetRoundTrip(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	comment := "db"
	addr := at("/jellyfin", "DB_PASSWORD")

	res, err := f.svc.Put(ctx, f.admin, f.dev, addr, PutInput{Value: "hunter2", Comment: &comment, CreateFolders: true})
	if err != nil || !res.Created || !res.Changed || res.Secret.CurrentVersion != 1 || res.Secret.Path != "/jellyfin" {
		t.Fatalf("create: %+v %v", res, err)
	}
	if len(res.CreatedFolders) != 1 || res.CreatedFolders[0].Path != "/jellyfin" {
		t.Fatalf("created folders: %+v", res.CreatedFolders)
	}
	if res.Secret.UpdatedBy != f.admin.Principal || res.Secret.UpdatedByName != "Ada Lovelace" {
		t.Fatalf("updated by: %+v", res.Secret)
	}
	// One event for the folder, one for the secret.
	if len(f.audit.Events) != 2 {
		t.Fatalf("audit events: %+v", f.audit.Events)
	}
	if e := f.audit.Events[0]; e.Action != audit.FolderCreated || e.Path != "/jellyfin" || e.Key != "" || e.Environment != "dev" {
		t.Fatalf("folder event: %+v", e)
	}
	if e := f.audit.Events[1]; e.Action != audit.SecretCreated || e.Actor != f.admin.Principal || e.ActorName != "Ada Lovelace" ||
		e.Path != "/jellyfin" || e.Key != "DB_PASSWORD" || e.Version != 1 || e.At.IsZero() || e.ProjectID != f.dev.ProjectID || e.Environment != "dev" {
		t.Fatalf("audit event: %+v", e)
	}

	v, err := f.svc.Get(ctx, f.admin, f.dev, addr, 0)
	if err != nil || v.Value != "hunter2" || v.Version.Version != 1 || v.Secret.Comment != "db" || v.Version.CreatedBy != f.admin.Principal {
		t.Fatalf("get: %+v %v", v, err)
	}

	// Same value again: no new version, and no folder is created either.
	f.audit.Events = nil
	res, err = f.svc.Put(ctx, f.admin, f.dev, addr, PutInput{Value: "hunter2"})
	if err != nil || res.Created || res.Changed || res.Secret.CurrentVersion != 1 || len(res.CreatedFolders) != 0 {
		t.Fatalf("idempotent put: %+v %v", res, err)
	}
	if len(f.audit.Events) != 0 {
		t.Fatalf("no-op recorded: %+v", f.audit.Events)
	}
	// Same value, new comment: comment changes, still no version.
	other := "database password"
	res, err = f.svc.Put(ctx, f.admin, f.dev, addr, PutInput{Value: "hunter2", Comment: &other})
	if err != nil || res.Changed != true || res.Secret.CurrentVersion != 1 || res.Secret.Comment != other {
		t.Fatalf("comment-only put: %+v %v", res, err)
	}
	if n := len(f.audit.Events); n != 1 || f.audit.Events[0].Action != audit.SecretCommentUpdated || f.audit.Events[0].Version != 1 {
		t.Fatalf("comment-only audit: %+v", f.audit.Events)
	}

	res, err = f.svc.Put(ctx, f.admin, f.dev, addr, PutInput{Value: "hunter3"})
	if err != nil || res.Created || !res.Changed || res.Secret.CurrentVersion != 2 || res.Secret.Comment != other {
		t.Fatalf("update: %+v %v", res, err)
	}
	if v, _ := f.svc.Get(ctx, f.admin, f.dev, addr, 1); v.Value != "hunter2" || v.Secret.CurrentVersion != 2 {
		t.Fatalf("history value: %+v", v)
	}
	if _, err := f.svc.Get(ctx, f.admin, f.dev, addr, 9); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing version: %v", err)
	}
	if _, err := f.svc.Get(ctx, f.admin, f.dev, addr, -1); !errors.Is(err, ErrInvalidVersion) {
		t.Fatalf("negative version: %v", err)
	}

	sec, versions, err := f.svc.Versions(ctx, f.admin, f.dev, addr)
	if err != nil || sec.CurrentVersion != 2 || sec.Path != "/jellyfin" || len(versions) != 2 ||
		versions[0].Version != 2 || versions[0].CreatedByName != "Ada Lovelace" {
		t.Fatalf("versions: %+v %+v %v", sec, versions, err)
	}
}

// Three addresses, the folders that appear, and every value opening again.
func TestWritingBuildsTheTree(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	writes := map[model.Address]string{
		root("a"):          "value-a",
		at("/x", "b"):      "value-b",
		at("/x/y", "c"):    "value-c",
		at("/x/y/z", "d"):  "value-d",
		at("/other", "e"):  "value-e",
		at("/x", "SECOND"): "value-f",
	}
	for addr, value := range writes {
		f.put(t, f.dev, addr, value)
	}
	folders, _, err := unpage(f.svc.ListFolders(ctx, f.admin, f.project, model.RootPath, true, "", page))
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(folders))
	for _, folder := range folders {
		got = append(got, folder.Path)
	}
	if fmt.Sprint(got) != "[/other /x /x/y /x/y/z]" {
		t.Fatalf("tree: %v", got)
	}
	for addr, value := range writes {
		v, err := f.svc.Get(ctx, f.admin, f.dev, addr, 0)
		if err != nil || v.Value != value || v.Secret.Key != addr.Key || v.Secret.Path != addr.Path {
			t.Fatalf("get %s: %+v %v", addr, v, err)
		}
	}
	// Listing a folder is its own secrets; recursive reaches below it.
	list, _, err := unpage(f.svc.List(ctx, f.admin, f.dev, "/x", false, "", page))
	if err != nil || len(list) != 2 || list[0].Key != "SECOND" || list[1].Key != "b" {
		t.Fatalf("list /x: %+v %v", list, err)
	}
	list, _, err = unpage(f.svc.List(ctx, f.admin, f.dev, "/x", true, "", page))
	if err != nil || len(list) != 4 {
		t.Fatalf("list /x recursive: %+v %v", list, err)
	}
	// The same key in two folders is two secrets.
	if v, _ := f.svc.Get(ctx, f.admin, f.dev, root("a"), 0); v.Value != "value-a" {
		t.Fatalf("root value: %+v", v)
	}
}

// A write into a folder that is not there is refused, naming the first
// missing level, and creates nothing at all.
func TestPutCreatesFoldersOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	addr := at("/new/deep", "KEY")

	_, err := f.svc.Put(ctx, f.admin, f.dev, addr, PutInput{Value: "x"})
	if !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("missing folder: %v", err)
	}
	if got := errParams(t, err)["path"]; got != "/new" {
		t.Fatalf("params.path = %v, want /new", got)
	}
	if folders, _, _ := unpage(f.svc.ListFolders(ctx, f.admin, f.project, model.RootPath, true, "", page)); len(folders) != 0 {
		t.Fatalf("a refused write created %+v", folders)
	}
	if len(f.audit.Events) != 0 {
		t.Fatalf("a refused write was audited: %+v", f.audit.Events)
	}

	res, err := f.svc.Put(ctx, f.admin, f.dev, addr, PutInput{Value: "x", CreateFolders: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.CreatedFolders) != 2 || res.CreatedFolders[0].Path != "/new" || res.CreatedFolders[1].Path != "/new/deep" {
		t.Fatalf("created folders: %+v", res.CreatedFolders)
	}
	// A second write into the same folders creates none.
	res, err = f.svc.Put(ctx, f.admin, f.dev, at("/new/deep", "OTHER"), PutInput{Value: "y", CreateFolders: true})
	if err != nil || len(res.CreatedFolders) != 0 {
		t.Fatalf("second write: %+v %v", res, err)
	}
}

// Nothing in one project, or one environment, is visible from another: the
// same address is a separate secret with its own value and history.
func TestEnvironmentsAndProjectsAreSeparate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	addr := at("/jellyfin", "DB_PASSWORD")
	for _, tc := range []struct {
		loc   Location
		value string
	}{{f.dev, "in-dev"}, {f.prod, "in-prod"}, {f.other, "in-billing"}} {
		f.put(t, tc.loc, addr, tc.value)
	}
	for _, tc := range []struct {
		loc   Location
		value string
	}{{f.dev, "in-dev"}, {f.prod, "in-prod"}, {f.other, "in-billing"}} {
		v, err := f.svc.Get(ctx, f.admin, tc.loc, addr, 0)
		if err != nil || v.Value != tc.value {
			t.Fatalf("%s: %+v %v", tc.loc.Environment, v, err)
		}
		list, _, err := unpage(f.svc.List(ctx, f.admin, tc.loc, model.RootPath, true, "", page))
		if err != nil || len(list) != 1 {
			t.Fatalf("%s list: %+v %v", tc.loc.Environment, list, err)
		}
	}
	// An address written only in the other project is missing here, and
	// deleting it there leaves this one alone.
	only := at("/jellyfin", "ONLY_BILLING")
	f.put(t, f.other, only, "x")
	if _, err := f.svc.Get(ctx, f.admin, f.dev, only, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another project's key is readable: %v", err)
	}
	if err := f.svc.Delete(ctx, f.admin, f.dev, only); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another project's key is deletable: %v", err)
	}
	if err := f.svc.Delete(ctx, f.admin, f.other, addr); err != nil {
		t.Fatal(err)
	}
	if v, err := f.svc.Get(ctx, f.admin, f.dev, addr, 0); err != nil || v.Value != "in-dev" {
		t.Fatalf("delete reached across projects: %+v %v", v, err)
	}
}

func TestPutValidates(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Put(ctx, f.admin, f.dev, root("bad key"), PutInput{Value: "v"}); !errors.Is(err, model.ErrKeyWhitespace) {
		t.Errorf("key: %v", err)
	}
	if _, err := f.svc.Put(ctx, f.admin, f.dev, at("/bad folder", "K"), PutInput{Value: "v", CreateFolders: true}); !errors.Is(err, model.ErrKeyWhitespace) {
		t.Errorf("folder name: %v", err)
	}
	if _, err := f.svc.Put(ctx, f.admin, f.dev, root("k"), PutInput{Value: strings.Repeat("x", model.MaxValueSize+1)}); !errors.Is(err, model.ErrValueTooLarge) {
		t.Errorf("size: %v", err)
	}
	if _, err := f.svc.Put(ctx, f.admin, f.dev, root("k"), PutInput{Value: ""}); err != nil {
		t.Errorf("empty value should be allowed: %v", err)
	}
	// The identity may read where its rules reach and write nowhere, which is
	// a permission now rather than a rule about what identities are.
	if _, err := f.svc.Put(ctx, f.jellyfin, f.dev, at("/jellyfin", "X"), PutInput{Value: "v"}); !errors.Is(err, authz.ErrPermissionDenied) {
		t.Errorf("write without create: %v", err)
	}
	if err := f.svc.Delete(ctx, f.jellyfin, f.dev, at("/jellyfin", "DB_PASSWORD")); !errors.Is(err, authz.ErrPermissionDenied) {
		t.Errorf("delete without delete: %v", err)
	}
	// A key it may not even describe is one that is not there.
	if err := f.svc.Delete(ctx, f.jellyfin, f.dev, root("k")); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete out of scope: %v", err)
	}
}

// An identity is scoped by the rules its memberships resolve to, like every
// other principal: its allow patterns are not consulted anywhere.
func TestACallerSeesOnlyWhatTheirRulesReach(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	for _, addr := range []model.Address{
		at("/jellyfin", "DB_PASSWORD"), at("/jellyfin", "API_KEY"),
		at("/homeassistant", "TOKEN"), at("/shared", "TZ"), at("/shared", "OTHER"),
	} {
		f.put(t, f.dev, addr, "v:"+addr.Name())
	}
	list, _, err := unpage(f.svc.List(ctx, f.jellyfin, f.dev, model.RootPath, true, "", page))
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %+v %v", list, err)
	}
	if _, err := f.svc.Get(ctx, f.jellyfin, f.dev, at("/homeassistant", "TOKEN"), 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("out of scope reads as: %v", err)
	}
	if _, _, err := f.svc.Versions(ctx, f.jellyfin, f.dev, at("/homeassistant", "TOKEN")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("out of scope versions: %v", err)
	}
	if v, err := f.svc.Get(ctx, f.jellyfin, f.dev, at("/shared", "TZ"), 0); err != nil || v.Value != "v:shared/TZ" {
		t.Fatalf("in scope: %+v %v", v, err)
	}
	exp, next, err := unpage(f.svc.Export(ctx, f.jellyfin, f.dev, nil, true, page))
	if err != nil || next != "" || len(exp) != 3 || exp[0].Value != "v:jellyfin/API_KEY" {
		t.Fatalf("export: %+v %v", exp, err)
	}
	exp, _, err = unpage(f.svc.Export(ctx, f.admin, f.dev, []string{"/shared"}, false, page))
	if err != nil || len(exp) != 2 {
		t.Fatalf("export path: %+v %v", exp, err)
	}
	if list, _, _ := unpage(f.svc.List(ctx, Caller{}, f.dev, model.RootPath, true, "", page)); len(list) != 0 {
		t.Fatalf("a caller with no rules at all sees %d", len(list))
	}
	// The rules name the development environment, and the scope carries the
	// slug of the environment being read, so they select nothing in another.
	prod := Caller{Caller: f.jellyfin.Caller, Access: accessFor(f.prod.Environment, nil)}
	if list, _, _ := unpage(f.svc.List(ctx, prod, f.prod, model.RootPath, true, "", page)); len(list) != 0 {
		t.Fatalf("the identity sees %d rows in another environment", len(list))
	}
}

// A listing and an export page through the environment in address order.
func TestListAndExportPage(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	for _, k := range []string{"A", "B", "C", "D", "E"} {
		f.put(t, f.dev, at("/bulk", k), "v:"+k)
	}
	cursor := func(key string) httpx.Page {
		return httpx.Page{Limit: 2, After: store.AddressCursorKey("/bulk", key)}
	}
	first, next, err := unpage(f.svc.List(ctx, f.admin, f.dev, "/bulk", false, "", httpx.Page{Limit: 2}))
	if err != nil || len(first) != 2 || first[0].Key != "A" || first[1].Key != "B" || next == "" {
		t.Fatalf("first page: %+v %q %v", first, next, err)
	}
	second, next, err := unpage(f.svc.List(ctx, f.admin, f.dev, "/bulk", false, "", cursor("B")))
	if err != nil || len(second) != 2 || second[0].Key != "C" || next == "" {
		t.Fatalf("second page: %+v %q %v", second, next, err)
	}
	last, next, err := unpage(f.svc.List(ctx, f.admin, f.dev, "/bulk", false, "", cursor("D")))
	if err != nil || len(last) != 1 || last[0].Key != "E" || next != "" {
		t.Fatalf("last page: %+v %q %v", last, next, err)
	}
	exp, next, err := unpage(f.svc.Export(ctx, f.admin, f.dev, nil, true, httpx.Page{Limit: 3}))
	if err != nil || len(exp) != 3 || exp[2].Value != "v:C" || next == "" {
		t.Fatalf("export page: %+v %q %v", exp, next, err)
	}
	exp, next, err = unpage(f.svc.Export(ctx, f.admin, f.dev, nil, true, httpx.Page{Limit: 3, After: store.AddressCursorKey("/bulk", "C")}))
	if err != nil || len(exp) != 2 || next != "" {
		t.Fatalf("export last page: %+v %q %v", exp, next, err)
	}
}

func TestDeleteAndRecreate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	addr := at("/jellyfin", "k")
	f.put(t, f.dev, addr, "one")
	if err := f.svc.Delete(ctx, f.admin, f.dev, addr); err != nil {
		t.Fatal(err)
	}
	if n := len(f.audit.Events); n != 3 || f.audit.Events[2].Action != audit.SecretDeleted || f.audit.Events[2].Key != "k" ||
		f.audit.Events[2].Path != "/jellyfin" || f.audit.Events[2].Version != 0 || f.audit.Events[2].Environment != "dev" {
		t.Fatalf("audit events: %+v", f.audit.Events)
	}
	if err := f.svc.Delete(ctx, f.admin, f.dev, addr); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := f.svc.Get(ctx, f.admin, f.dev, addr, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted readable: %v", err)
	}
	// The folder stays: deleting the last secret in it does not remove it.
	if folders, _, _ := unpage(f.svc.ListFolders(ctx, f.admin, f.project, model.RootPath, true, "", page)); len(folders) != 1 {
		t.Fatalf("the folder went with the secret: %+v", folders)
	}
	res, err := f.svc.Put(ctx, f.admin, f.dev, addr, PutInput{Value: "two"})
	if err != nil || !res.Created || res.Secret.CurrentVersion != 1 {
		t.Fatalf("recreate: %+v %v", res, err)
	}
	if v, _ := f.svc.Get(ctx, f.admin, f.dev, addr, 0); v.Value != "two" {
		t.Fatalf("recreated value %q", v.Value)
	}
}

// Folders are created, described and deleted, and a delete takes the subtree
// only when it is asked to.
func TestFolderLifecycle(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()

	folder, parents, err := f.svc.CreateFolder(ctx, f.admin, f.project, "/jellyfin", "db", "the database")
	if err != nil || folder.Path != "/jellyfin/db" || folder.Name != "db" || folder.Description != "the database" {
		t.Fatalf("create: %+v %v", folder, err)
	}
	if len(parents) != 1 || parents[0].Path != "/jellyfin" {
		t.Fatalf("parents: %+v", parents)
	}
	if n := len(f.audit.Events); n != 2 || f.audit.Events[0].Action != audit.FolderCreated || f.audit.Events[0].Path != "/jellyfin" ||
		f.audit.Events[1].Path != "/jellyfin/db" {
		t.Fatalf("audit: %+v", f.audit.Events)
	}
	if _, _, err := f.svc.CreateFolder(ctx, f.admin, f.project, "/jellyfin", "db", ""); !errors.Is(err, ErrFolderExists) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, _, err := f.svc.CreateFolder(ctx, f.admin, f.project, "/jellyfin", "bad name", ""); !errors.Is(err, model.ErrKeyWhitespace) {
		t.Fatalf("bad name: %v", err)
	}
	if _, _, err := f.svc.CreateFolder(ctx, f.admin, f.project, "/jellyfin", "sub", strings.Repeat("d", model.MaxDescriptionLength+1)); !errors.Is(err, model.ErrDescriptionTooLong) {
		t.Fatalf("long description: %v", err)
	}

	described, err := f.svc.UpdateFolder(ctx, f.admin, f.project, folder.ID, store.FolderUpdate{Description: field("changed")})
	if err != nil || described.Description != "changed" {
		t.Fatalf("describe: %+v %v", described, err)
	}
	if _, err := f.svc.UpdateFolder(ctx, f.admin, f.project, uuid.New(), store.FolderUpdate{Description: field("x")}); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("describe missing: %v", err)
	}
	if got, err := f.svc.Folder(ctx, f.admin, f.project, folder.ID); err != nil || got.Path != "/jellyfin/db" {
		t.Fatalf("describe by id: %+v %v", got, err)
	}

	// A folder with something in it is refused, then deleted with its
	// subtree, one audit event per secret, each under its own environment.
	f.put(t, f.dev, at("/jellyfin/db", "PASSWORD"), "x")
	f.put(t, f.prod, at("/jellyfin/db", "PASSWORD"), "y")
	parent, err := f.svc.Folder(ctx, f.admin, f.project, *folder.ParentID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteFolder(ctx, f.admin, f.project, parent.ID, false); !errors.Is(err, ErrFolderNotEmpty) {
		t.Fatalf("non-empty: %v", err)
	}
	f.audit.Events = nil
	if err := f.svc.DeleteFolder(ctx, f.admin, f.project, parent.ID, true); err != nil {
		t.Fatal(err)
	}
	if n := len(f.audit.Events); n != 4 {
		t.Fatalf("delete audit: %+v", f.audit.Events)
	}
	secretEvents := []string{}
	for _, e := range f.audit.Events[:2] {
		if e.Action != audit.SecretDeleted || e.Key != "PASSWORD" || e.Path != "/jellyfin/db" || e.ProjectID != f.dev.ProjectID {
			t.Fatalf("secret delete event: %+v", e)
		}
		secretEvents = append(secretEvents, e.Environment)
	}
	slices.Sort(secretEvents)
	if fmt.Sprint(secretEvents) != "[dev prod]" {
		t.Fatalf("secret delete events name %v", secretEvents)
	}
	if e := f.audit.Events[2]; e.Action != audit.FolderDeleted || e.Path != "/jellyfin" || e.Environment != "" {
		t.Fatalf("folder delete event: %+v", e)
	}
	if e := f.audit.Events[3]; e.Action != audit.FolderDeleted || e.Path != "/jellyfin/db" {
		t.Fatalf("folder delete event: %+v", e)
	}
	for _, loc := range []Location{f.dev, f.prod} {
		if _, err := f.svc.Get(ctx, f.admin, loc, at("/jellyfin/db", "PASSWORD"), 0); !errors.Is(err, ErrNotFound) {
			t.Fatalf("secret in %s survived: %v", loc.Environment, err)
		}
	}
	if folders, _, _ := unpage(f.svc.ListFolders(ctx, f.admin, f.project, model.RootPath, true, "", page)); len(folders) != 0 {
		t.Fatalf("tree survived: %+v", folders)
	}
	if err := f.svc.DeleteFolder(ctx, f.admin, f.project, parent.ID, true); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

// Renaming and moving a folder change no ciphertext byte, and every version
// still opens at the new address.
func TestFolderRenameAndMoveKeepEveryValue(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	deep := at("/jellyfin/db", "PASSWORD")
	f.put(t, f.dev, deep, "one")
	f.put(t, f.dev, deep, "two")
	f.put(t, f.dev, at("/jellyfin", "API_KEY"), "key")
	if _, _, err := f.svc.CreateFolder(ctx, f.admin, f.project, model.RootPath, "media", ""); err != nil {
		t.Fatal(err)
	}
	before := f.blobs(t, deep)
	jellyfin, err := f.st.GetFolder(ctx, f.dev.ProjectID, "/jellyfin")
	if err != nil {
		t.Fatal(err)
	}

	f.audit.Events = nil
	renamed, err := f.svc.UpdateFolder(ctx, f.admin, f.project, jellyfin.ID, store.FolderUpdate{Name: field("video")})
	if err != nil || renamed.Path != "/video" {
		t.Fatalf("rename: %+v %v", renamed, err)
	}
	moved, err := f.svc.UpdateFolder(ctx, f.admin, f.project, jellyfin.ID, store.FolderUpdate{ParentPath: field("/media")})
	if err != nil || moved.Path != "/media/video" {
		t.Fatalf("move: %+v %v", moved, err)
	}

	// Two events, each naming both places, and no version written.
	if n := len(f.audit.Events); n != 2 {
		t.Fatalf("audit: %+v", f.audit.Events)
	}
	if e := f.audit.Events[0]; e.Action != audit.FolderMoved || e.FromPath != "/jellyfin" || e.Path != "/video" ||
		e.Key != "" || e.Version != 0 || e.Environment != "" || e.ProjectID != f.dev.ProjectID || e.Actor != f.admin.Principal {
		t.Fatalf("rename event: %+v", e)
	}
	if e := f.audit.Events[1]; e.Action != audit.FolderMoved || e.FromPath != "/video" || e.Path != "/media/video" {
		t.Fatalf("move event: %+v", e)
	}

	// Not one byte of ciphertext changed, and both versions still open.
	after := f.blobs(t, at("/media/video/db", "PASSWORD"))
	if len(before) != 2 || len(after) != len(before) {
		t.Fatalf("versions: %d before, %d after", len(before), len(after))
	}
	for i := range before {
		if !bytes.Equal(before[i], after[i]) {
			t.Fatalf("version %d was rewritten", i+1)
		}
	}
	for version, want := range map[int]string{1: "one", 2: "two"} {
		if v, err := f.svc.Get(ctx, f.admin, f.dev, at("/media/video/db", "PASSWORD"), version); err != nil || v.Value != want {
			t.Fatalf("v%d after the move: %+v %v", version, v, err)
		}
	}
	if v, err := f.svc.Get(ctx, f.admin, f.dev, at("/media/video", "API_KEY"), 0); err != nil || v.Value != "key" {
		t.Fatalf("the secret in the folder itself: %+v %v", v, err)
	}
	// The old addresses are gone, and the moved folder is still one folder.
	if _, err := f.svc.Get(ctx, f.admin, f.dev, deep, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the old address still reads: %v", err)
	}
	folders, _, err := unpage(f.svc.ListFolders(ctx, f.admin, f.project, model.RootPath, true, "", page))
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(folders))
	for _, folder := range folders {
		got = append(got, folder.Path)
	}
	if fmt.Sprint(got) != "[/media /media/video /media/video/db]" {
		t.Fatalf("tree: %v", got)
	}
}

// Moving a secret changes no ciphertext byte, every version still opens, and
// the call is all or nothing.
func TestMoveSecretsKeepsEveryValue(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	addr := at("/jellyfin", "API_KEY")
	f.put(t, f.dev, addr, "one")
	f.put(t, f.dev, addr, "two")
	f.put(t, f.dev, at("/jellyfin", "TZ"), "Europe/Berlin")
	f.put(t, f.dev, at("/media", "TZ"), "UTC")
	f.put(t, f.prod, addr, "in prod")
	before := f.blobs(t, addr)

	f.audit.Events = nil
	moved, err := f.svc.MoveSecrets(ctx, f.admin, f.dev, "/jellyfin", "/media", []string{"API_KEY", "API_KEY"})
	if err != nil || moved != 1 {
		t.Fatalf("move: %d %v", moved, err)
	}
	if n := len(f.audit.Events); n != 1 {
		t.Fatalf("audit: %+v", f.audit.Events)
	}
	if e := f.audit.Events[0]; e.Action != audit.SecretMoved || e.FromPath != "/jellyfin" || e.Path != "/media" ||
		e.Key != "API_KEY" || e.Environment != "dev" || e.ProjectID != f.dev.ProjectID {
		t.Fatalf("move event: %+v", e)
	}
	after := f.blobs(t, at("/media", "API_KEY"))
	if len(before) != 2 || len(after) != len(before) {
		t.Fatalf("versions: %d before, %d after", len(before), len(after))
	}
	for i := range before {
		if !bytes.Equal(before[i], after[i]) {
			t.Fatalf("version %d was rewritten", i+1)
		}
	}
	for version, want := range map[int]string{1: "one", 2: "two"} {
		if v, err := f.svc.Get(ctx, f.admin, f.dev, at("/media", "API_KEY"), version); err != nil || v.Value != want {
			t.Fatalf("v%d after the move: %+v %v", version, v, err)
		}
	}
	if _, err := f.svc.Get(ctx, f.admin, f.dev, addr, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the old address still reads: %v", err)
	}
	// The move was dev's: prod's copy of the key is where it was.
	if v, err := f.svc.Get(ctx, f.admin, f.prod, addr, 0); err != nil || v.Value != "in prod" {
		t.Fatalf("prod's copy after dev's move: %+v %v", v, err)
	}
	if _, err := f.svc.Get(ctx, f.admin, f.prod, at("/media", "API_KEY"), 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("prod's copy moved with dev's: %v", err)
	}

	// A collision fails the whole call: the key that would have moved stays.
	f.audit.Events = nil
	_, err = f.svc.MoveSecrets(ctx, f.admin, f.dev, "/jellyfin", "/media", []string{"TZ"})
	if !errors.Is(err, ErrSecretExists) {
		t.Fatalf("collision: %v", err)
	}
	if params := errParams(t, err); params["key"] != "TZ" || params["path"] != "/media" {
		t.Fatalf("params: %+v", params)
	}
	if v, err := f.svc.Get(ctx, f.admin, f.dev, at("/jellyfin", "TZ"), 0); err != nil || v.Value != "Europe/Berlin" {
		t.Fatalf("a refused move took it anyway: %+v %v", v, err)
	}
	// A key that is not there names itself, and a folder that is not there
	// is not created.
	_, err = f.svc.MoveSecrets(ctx, f.admin, f.dev, "/jellyfin", "/media", []string{"TZ", "GONE"})
	if !errors.Is(err, ErrNotFound) || errParams(t, err)["key"] != "GONE" {
		t.Fatalf("missing key: %v", err)
	}
	_, err = f.svc.MoveSecrets(ctx, f.admin, f.dev, "/jellyfin", "/new", []string{"TZ"})
	if !errors.Is(err, ErrFolderNotFound) || errParams(t, err)["path"] != "/new" {
		t.Fatalf("missing destination: %v", err)
	}
	if folders, _, _ := unpage(f.svc.ListFolders(ctx, f.admin, f.project, model.RootPath, true, "", page)); len(folders) != 2 {
		t.Fatalf("a move created a folder: %+v", folders)
	}
	// A move names keys that already exist, so it checks only the rules no
	// policy can turn off, as a read and a delete do.
	if _, err := f.svc.MoveSecrets(ctx, f.admin, f.dev, "/jellyfin", "/media", []string{"a/b"}); !errors.Is(err, model.ErrKeySlash) {
		t.Fatalf("bad key: %v", err)
	}
	// A move is a delete where the key is and a create where it is going, and
	// the identity holds neither.
	if _, err := f.svc.MoveSecrets(ctx, f.jellyfin, f.dev, "/jellyfin", "/media", []string{"TZ"}); !errors.Is(err, authz.ErrPermissionDenied) {
		t.Fatalf("move without delete: %v", err)
	}
	if len(f.audit.Events) != 0 {
		t.Fatalf("a refusal was audited: %+v", f.audit.Events)
	}
}

// The refusals a rename or a move answers, each leaving the tree alone.
func TestFolderMoveRefusals(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	f.put(t, f.dev, at("/media/video", "K"), "v")
	f.put(t, f.dev, at("/other", "K"), "v")
	media, err := f.st.GetFolder(ctx, f.dev.ProjectID, "/media")
	if err != nil {
		t.Fatal(err)
	}
	rootFolder, err := f.st.GetFolder(ctx, f.dev.ProjectID, model.RootPath)
	if err != nil {
		t.Fatal(err)
	}
	f.audit.Events = nil
	for _, tc := range []struct {
		name string
		id   uuid.UUID
		in   store.FolderUpdate
		want error
	}{
		{"into its own subtree", media.ID, store.FolderUpdate{ParentPath: field("/media/video")}, ErrFolderIntoSelf},
		{"onto a path that is taken", media.ID, store.FolderUpdate{Name: field("other")}, ErrFolderExists},
		{"into a folder that is not there", media.ID, store.FolderUpdate{ParentPath: field("/nope")}, ErrFolderNotFound},
		{"the root", rootFolder.ID, store.FolderUpdate{Name: field("x")}, ErrFolderIsRoot},
		{"a name that is not one", media.ID, store.FolderUpdate{Name: field("bad name")}, model.ErrKeyWhitespace},
		{"a name with a slash in it", media.ID, store.FolderUpdate{Name: field("a/b")}, model.ErrKeySlash},
	} {
		if _, err := f.svc.UpdateFolder(ctx, f.admin, f.project, tc.id, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
	_, err = f.svc.UpdateFolder(ctx, f.admin, f.project, media.ID, store.FolderUpdate{ParentPath: field("/nope/deeper")})
	if got := errParams(t, err)["path"]; got != "/nope" {
		t.Errorf("params.path = %v, want /nope", got)
	}
	if len(f.audit.Events) != 0 {
		t.Fatalf("a refusal was audited: %+v", f.audit.Events)
	}
	if v, err := f.svc.Get(ctx, f.admin, f.dev, at("/media/video", "K"), 0); err != nil || v.Value != "v" {
		t.Fatalf("a refusal moved something: %+v %v", v, err)
	}
	// A caller who may not read the folder is told it is not there; one who
	// may read but not edit it is told they may not.
	if _, err := f.svc.UpdateFolder(ctx, f.jellyfin, f.project, media.ID, store.FolderUpdate{Name: field("x")}); !errors.Is(err, ErrFolderNotFound) {
		t.Errorf("a folder outside the rules: %v", err)
	}
	reader := Caller{Caller: f.jellyfin.Caller, Access: projectDocumentAccess(t,
		`[{"subject":"secret-folders","action":["read"]}]`)}
	if _, err := f.svc.UpdateFolder(ctx, reader, f.project, media.ID, store.FolderUpdate{Name: field("x")}); !errors.Is(err, authz.ErrPermissionDenied) {
		t.Errorf("a folder they may read and not edit: %v", err)
	}
}

// A value is bound to the row that holds it: the secret's id and the version
// number. A blob copied onto another secret, or onto another version of the
// same secret, must not open.
func TestValueBoundToItsRow(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	a, b := at("/jellyfin", "A"), at("/jellyfin", "B")
	f.put(t, f.dev, a, "secret-a")
	f.put(t, f.dev, b, "secret-b")

	stored, _ := f.st.GetSecretValue(ctx, f.dev.EnvironmentID, store.Unscoped(), a, 0)
	// steal writes A's blob as the next version of another address, which is
	// what an attacker with write access to the database can do.
	steal := func(addr model.Address) {
		t.Helper()
		if _, _, _, _, err := f.st.PutSecret(ctx, f.dev.ProjectID, f.dev.EnvironmentID, addr, false, nil, f.admin.Principal,
			func(uuid.UUID, int) ([]byte, int, error) {
				return stored.Version.Ciphertext, stored.Version.KMSKeyVersion, nil
			}); err != nil {
			t.Fatal(err)
		}
	}

	// Onto another secret.
	steal(b)
	if _, err := f.svc.Get(ctx, f.admin, f.dev, b, 0); err == nil {
		t.Fatal("a blob copied onto another secret opened")
	}
	// Onto another version of the secret it came from.
	steal(a)
	if v, err := f.svc.Get(ctx, f.admin, f.dev, a, 0); err == nil {
		t.Fatalf("a blob copied onto another version of the same secret opened: %q", v.Value)
	}
	// The version it was written as is still readable, so the failures above
	// are the binding and not a broken blob.
	if v, err := f.svc.Get(ctx, f.admin, f.dev, a, 1); err != nil || v.Value != "secret-a" {
		t.Fatalf("the original version: %+v %v", v, err)
	}
}

// A warned key is written only when acknowledged; the refusal carries the
// warnings and records nothing.
func TestPutAcknowledgesWarnings(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.svc.policy[model.CheckColon] = model.LevelWarn
	ctx := context.Background()

	res, err := f.svc.Put(ctx, f.admin, f.dev, root("db:HOST"), PutInput{Value: "h"})
	if !errors.Is(err, ErrAcknowledgementRequired) || len(res.Warnings) != 1 || !errors.Is(res.Warnings[0], model.ErrKeyColon) {
		t.Fatalf("unacknowledged: %+v %v", res, err)
	}
	if _, err := f.svc.Get(ctx, f.admin, f.dev, root("db:HOST"), 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("refused write stored something: %v", err)
	}
	if len(f.audit.Events) != 0 {
		t.Fatalf("refused write was audited: %+v", f.audit.Events)
	}
	res, err = f.svc.Put(ctx, f.admin, f.dev, root("db:HOST"), PutInput{Value: "h", Acknowledge: true})
	if err != nil || !res.Created || len(res.Warnings) != 1 {
		t.Fatalf("acknowledged: %+v %v", res, err)
	}
	// A clean key needs no acknowledgement and reports none.
	res, err = f.svc.Put(ctx, f.admin, f.dev, root("DB_HOST"), PutInput{Value: "h"})
	if err != nil || len(res.Warnings) != 0 {
		t.Fatalf("clean key: %+v %v", res, err)
	}
	// A folder name follows the same policy, but silently: there is nothing
	// to acknowledge a warning with.
	if _, err := f.svc.Put(ctx, f.admin, f.dev, at("/db:host", "K"), PutInput{Value: "h", CreateFolders: true}); err != nil {
		t.Fatalf("warn-level folder name: %v", err)
	}
	f.svc.policy[model.CheckColon] = model.LevelError
	if _, err := f.svc.Put(ctx, f.admin, f.dev, at("/db:other", "K"), PutInput{Value: "h", CreateFolders: true}); !errors.Is(err, model.ErrKeyColon) {
		t.Fatalf("error-level folder name: %v", err)
	}
}

// An add of a key that is there is answered by the project's setting; a
// write that is not an add, or a caller who may not describe the key, is an
// upsert whatever it says.
func TestPutAddFollowsTheOverwriteSetting(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	f.put(t, f.dev, root("TZ"), "UTC")
	at := func(o model.SecretOverwrite) Location { loc := f.dev; loc.Overwrite = o; return loc }
	value := func() string {
		v, err := f.svc.Get(ctx, f.admin, f.dev, root("TZ"), 0)
		if err != nil {
			t.Fatal(err)
		}
		return v.Value
	}

	if _, err := f.svc.Put(ctx, f.admin, at(model.OverwriteError), root("TZ"), PutInput{Value: "a", Add: true}); !errors.Is(err, ErrSecretExists) {
		t.Fatalf("error: %v", err)
	}
	if _, err := f.svc.Put(ctx, f.admin, at(model.OverwriteError), root("TZ"), PutInput{Value: "a", Add: true, Acknowledge: true}); !errors.Is(err, ErrSecretExists) {
		t.Fatalf("error, acknowledged: %v", err)
	}
	if value() != "UTC" {
		t.Fatalf("a refused add wrote %q", value())
	}

	res, err := f.svc.Put(ctx, f.admin, at(model.OverwriteWarn), root("TZ"), PutInput{Value: "b", Add: true})
	if !errors.Is(err, ErrAcknowledgementRequired) || len(res.Warnings) != 1 || !errors.Is(res.Warnings[0], ErrSecretExists) {
		t.Fatalf("warn: %+v %v", res, err)
	}
	if res, err := f.svc.Put(ctx, f.admin, at(model.OverwriteWarn), root("TZ"), PutInput{Value: "b", Add: true, Acknowledge: true}); err != nil || res.Created {
		t.Fatalf("warn, acknowledged: %+v %v", res, err)
	}
	if value() != "b" {
		t.Fatalf("acknowledged add: %q", value())
	}

	if _, err := f.svc.Put(ctx, f.admin, at(model.OverwriteSilently), root("TZ"), PutInput{Value: "c", Add: true}); err != nil || value() != "c" {
		t.Fatalf("overwrite: %v %q", err, value())
	}
	if _, err := f.svc.Put(ctx, f.admin, at(model.OverwriteError), root("TZ"), PutInput{Value: "d"}); err != nil || value() != "d" {
		t.Fatalf("not an add: %v %q", err, value())
	}
	// An add of a key that is not there is a create under every setting.
	if res, err := f.svc.Put(ctx, f.admin, at(model.OverwriteError), root("LANG"), PutInput{Value: "en", Add: true}); err != nil || !res.Created {
		t.Fatalf("new key: %+v %v", res, err)
	}
	// A caller who may not describe the key learns nothing from an add.
	blind := everythingBut(t, "dev", []string{"describeSecret", "readValue"}, "TZ")
	if _, err := f.svc.Put(ctx, blind, at(model.OverwriteError), root("TZ"), PutInput{Value: "e", Add: true}); err != nil || value() != "e" {
		t.Fatalf("blind add: %v %q", err, value())
	}
}

// everythingBut is a document granting every action on secrets and folders,
// with one forbid rule on top of it: the shape a project has when one key is
// taken out of somebody's reach.
func everythingBut(t *testing.T, environment string, forbidden []string, glob string) Caller {
	t.Helper()
	actions, _ := json.Marshal(forbidden)
	doc := `[{"subject":"secrets","action":["describeSecret","readValue","create","edit","delete"]},
		 {"subject":"secret-folders","action":["read","create","edit","delete"]},
		 {"subject":"secrets","inverted":true,"action":` + string(actions) +
		`,"conditions":{"secretName":{"$glob":"` + glob + `"}}}]`
	return Caller{Caller: auth.Caller{Principal: model.Principal{Type: model.PrincipalUser, ID: uuid.New()}},
		Access: documentAccess(t, environment, doc)}

}

// A forbid rule about a key's name bites on every route that reaches a
// secret, not only the listing: a rule whose condition names secretName is
// evaluated because every question is built with SecretResource, which
// carries one.
func TestASecretNameForbidBitesOnEveryRoute(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	for _, addr := range []model.Address{
		at("/jellyfin", "DB_PASSWORD"), at("/jellyfin", "DB_ROOT_PASSWORD"),
		at("/jellyfin", "MOVABLE"), at("/media", "TZ"),
	} {
		f.put(t, f.dev, addr, "v:"+addr.Name())
	}
	root := at("/jellyfin", "DB_ROOT_PASSWORD")
	ordinary := at("/jellyfin", "DB_PASSWORD")

	// Forbidding every action: the key is one that does not exist.
	blind := everythingBut(t, "dev", []string{"describeSecret", "readValue", "create", "edit", "delete"}, "*_ROOT_*")
	list, _, err := unpage(f.svc.List(ctx, blind, f.dev, model.RootPath, true, "", page))
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %d rows %v", len(list), err)
	}
	for _, sec := range list {
		if sec.Key == root.Key {
			t.Fatalf("a forbidden key was listed: %+v", list)
		}
	}
	if _, err := f.svc.Get(ctx, blind, f.dev, root, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("get: %v", err)
	}
	if _, _, err := f.svc.Versions(ctx, blind, f.dev, root); !errors.Is(err, ErrNotFound) {
		t.Errorf("versions: %v", err)
	}
	if err := f.svc.Delete(ctx, blind, f.dev, root); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete: %v", err)
	}
	if _, err := f.svc.Put(ctx, blind, f.dev, root, PutInput{Value: "x"}); !errors.Is(err, authz.ErrPermissionDenied) {
		t.Errorf("write to a forbidden key: %v", err)
	}
	if _, err := f.svc.Put(ctx, blind, f.dev, at("/jellyfin", "NEW_ROOT_KEY"), PutInput{Value: "x"}); !errors.Is(err, authz.ErrPermissionDenied) {
		t.Errorf("create a forbidden key: %v", err)
	}
	if _, err := f.svc.MoveSecrets(ctx, blind, f.dev, "/jellyfin", "/media", []string{root.Key}); !errors.Is(err, ErrNotFound) {
		t.Errorf("move a forbidden key: %v", err)
	}
	if _, err := f.svc.MoveSecrets(ctx, blind, f.dev, "/jellyfin", "/media", []string{"MOVABLE"}); err != nil {
		t.Errorf("move an ordinary key: %v", err)
	}
	exported, _, err := unpage(f.svc.Export(ctx, blind, f.dev, nil, true, page))
	if err != nil || len(exported) != 3 {
		t.Fatalf("export: %d rows %v", len(exported), err)
	}
	for _, v := range exported {
		if v.Secret.Key == root.Key {
			t.Fatalf("a forbidden key was exported: %+v", exported)
		}
	}

	// Forbidding only the value: the key is seen and its value is not, which
	// is what secretValueHidden says.
	seen := everythingBut(t, "dev", []string{"readValue"}, "*_ROOT_*")
	list, _, err = unpage(f.svc.List(ctx, seen, f.dev, model.RootPath, true, "", page))
	if err != nil || len(list) != 4 {
		t.Fatalf("list with only the value forbidden: %d rows %v", len(list), err)
	}
	for _, sec := range list {
		if hidden := seen.Hides(f.dev, sec.Address()); hidden != (sec.Key == root.Key) {
			t.Errorf("%s hidden = %v", sec.Address(), hidden)
		}
	}
	v, err := f.svc.Get(ctx, seen, f.dev, root, 0)
	if err != nil || !v.Hidden || v.Value != "" || v.Secret.Key != root.Key {
		t.Fatalf("get a describable key whose value is forbidden: %+v %v", v, err)
	}
	if len(v.Version.Ciphertext) != 0 {
		t.Errorf("the ciphertext of a hidden value travelled: %v", v.Version.Ciphertext)
	}
	if v, err := f.svc.Get(ctx, seen, f.dev, ordinary, 0); err != nil || v.Hidden || v.Value == "" {
		t.Fatalf("get an ordinary key: %+v %v", v, err)
	}
	if _, _, err := f.svc.Versions(ctx, seen, f.dev, root); err != nil {
		t.Errorf("history of a describable key: %v", err)
	}
	exported, _, err = unpage(f.svc.Export(ctx, seen, f.dev, nil, true, page))
	if err != nil || len(exported) != 3 {
		t.Fatalf("export leaves out what it may not read: %d rows %v", len(exported), err)
	}
}

// Every scope is built with the slug of the environment the request resolved
// to. The slug is not a column of the queries, so a scope built without one
// would compare a rule against the empty string: a $neq rule would then match
// everywhere, which is the opposite of what it says.
func TestAScopeCarriesTheEnvironmentItWasResolvedIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	f.put(t, f.dev, at("/jellyfin", "DB_PASSWORD"), "dev value")
	f.put(t, f.prod, at("/jellyfin", "DB_PASSWORD"), "prod value")

	const everywhereBut = `[{"subject":"secrets","action":["describeSecret","readValue"],
		"conditions":{"environment":{"$neq":"prod"}}}]`
	inDev := Caller{Access: documentAccess(t, f.dev.Environment, everywhereBut)}
	inProd := Caller{Access: documentAccess(t, f.prod.Environment, everywhereBut)}

	if list, _, err := unpage(f.svc.List(ctx, inDev, f.dev, model.RootPath, true, "", page)); err != nil || len(list) != 1 {
		t.Fatalf("development: %d rows %v", len(list), err)
	}
	if list, _, err := unpage(f.svc.List(ctx, inProd, f.prod, model.RootPath, true, "", page)); err != nil || len(list) != 0 {
		t.Fatalf("production: %d rows %v", len(list), err)
	}
	// The mistake the slug prevents, named so that it stays prevented: with no
	// environment the rule holds, and production reads as one more environment
	// that is not production.
	blank := Caller{Access: documentAccess(t, "", everywhereBut)}
	if list, _, err := unpage(f.svc.List(ctx, blank, f.prod, model.RootPath, true, "", page)); err != nil || len(list) != 1 {
		t.Fatalf("an empty slug must make the $neq rule match: %d rows %v", len(list), err)
	}
	// A question about one address does not go through the scope's slug at
	// all: the resource carries the environment it is in, and Location builds
	// every one of them, so the Go side is right either way.
	if !blank.Read.Allows(f.dev.resource(at("/jellyfin", "DB_PASSWORD"))) ||
		inProd.Read.Allows(f.prod.resource(at("/jellyfin", "DB_PASSWORD"))) {
		t.Error("a single-address question reads the environment from the resource")
	}
}

// Moving or renaming a folder changes which rules apply to everything
// underneath, so it is checked as what it is: the caller needs edit on the
// folder, delete on the subtree where it is and create on it where it is
// going. A recursive delete asks the first half of the same question.
func TestASubtreeChangeIsCheckedOnEverythingUnderneath(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	f.put(t, f.dev, at("/jellyfin/db", "PORT"), "5432")
	f.put(t, f.dev, at("/media", "TZ"), "UTC")
	db, err := f.st.GetFolder(ctx, f.dev.ProjectID, "/jellyfin/db")
	if err != nil {
		t.Fatal(err)
	}

	// Everything inside /jellyfin, and nothing outside it.
	inside := f.as(projectDocumentAccess(t, `[
		{"subject":"secrets","action":["describeSecret","readValue","create","edit","delete"],
		 "conditions":{"secretPath":{"$glob":"/jellyfin/**"}}},
		{"subject":"secret-folders","action":["read","create","edit","delete"],
		 "conditions":{"secretPath":{"$glob":"/jellyfin/**"}}}]`))

	// Out of the subtree they hold: the destination refuses it.
	_, err = f.svc.UpdateFolder(ctx, inside, f.project, db.ID, store.FolderUpdate{ParentPath: field("/media")})
	if !errors.Is(err, authz.ErrPermissionDenied) {
		t.Fatalf("moving a subtree somewhere they may not create: %v", err)
	}
	// Inside it, both ends are theirs.
	if _, err := f.svc.UpdateFolder(ctx, inside, f.project, db.ID, store.FolderUpdate{Name: field("database")}); err != nil {
		t.Fatalf("renaming inside the subtree: %v", err)
	}
	if v, err := f.svc.Get(ctx, f.admin, f.dev, at("/jellyfin/database", "PORT"), 0); err != nil || v.Value != "5432" {
		t.Fatalf("the rename did not happen: %+v %v", v, err)
	}

	// A recursive delete needs delete on every secret and folder inside.
	readOnlyInside := f.as(projectDocumentAccess(t, `[
		{"subject":"secrets","action":["describeSecret","readValue"],
		 "conditions":{"secretPath":{"$glob":"/jellyfin/**"}}},
		{"subject":"secret-folders","action":["read","delete"],
		 "conditions":{"secretPath":{"$glob":"/jellyfin/**"}}}]`))
	jellyfin, err := f.st.GetFolder(ctx, f.dev.ProjectID, "/jellyfin")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteFolder(ctx, readOnlyInside, f.project, jellyfin.ID, true); !errors.Is(err, authz.ErrPermissionDenied) {
		t.Fatalf("a recursive delete without delete on the secrets: %v", err)
	}
	if err := f.svc.DeleteFolder(ctx, inside, f.project, jellyfin.ID, true); err != nil {
		t.Fatalf("a recursive delete of what they hold: %v", err)
	}
	if list, _, _ := unpage(f.svc.List(ctx, f.admin, f.dev, "/jellyfin", true, "", page)); len(list) != 0 {
		t.Fatalf("the subtree is still there: %+v", list)
	}
}

// A write that asks to create the folders of its address needs create on each
// level it would create, and creates nothing when it may not.
func TestCreatingFoldersNeedsPermissionOnEachLevel(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	// May write anywhere, and may create folders only under /jellyfin.
	narrow := f.as(documentAccess(t, "dev", `[
		{"subject":"secrets","action":["describeSecret","readValue","create","edit","delete"]},
		{"subject":"secret-folders","action":["read","create"],
		 "conditions":{"secretPath":{"$glob":"/jellyfin/**"}}}]`))

	if _, err := f.svc.Put(ctx, narrow, f.dev, at("/jellyfin/db", "PORT"), PutInput{Value: "5432", CreateFolders: true}); err != nil {
		t.Fatalf("creating folders they may create: %v", err)
	}
	_, err := f.svc.Put(ctx, narrow, f.dev, at("/media/video", "TZ"), PutInput{Value: "UTC", CreateFolders: true})
	if !errors.Is(err, authz.ErrPermissionDenied) {
		t.Fatalf("creating folders they may not: %v", err)
	}
	if folders, _, _ := unpage(f.svc.ListFolders(ctx, f.admin, f.project, model.RootPath, true, "", page)); len(folders) != 2 {
		t.Fatalf("a refused write created a folder: %+v", folders)
	}
	// The same question on the folder route itself.
	if _, _, err := f.svc.CreateFolder(ctx, narrow, f.project, "/", "media", ""); !errors.Is(err, authz.ErrPermissionDenied) {
		t.Fatalf("creating a folder they may not: %v", err)
	}
	if _, _, err := f.svc.CreateFolder(ctx, narrow, f.project, "/jellyfin", "plugins", ""); err != nil {
		t.Fatalf("creating a folder they may: %v", err)
	}
	// Writing into a folder that is already there needs no folder permission
	// at all: nothing would be created.
	plain := f.as(documentAccess(t, "dev", `[
		{"subject":"secrets","action":["describeSecret","readValue","create","edit","delete"]}]`))
	if _, err := f.svc.Put(ctx, plain, f.dev, at("/jellyfin/db", "HOST"), PutInput{Value: "db", CreateFolders: true}); err != nil {
		t.Fatalf("writing into a folder that exists: %v", err)
	}
}

// The folder tree is the project's: a folder created once is there in every
// environment, and what a listing counts in it is what the caller may
// describe, each secret judged in its own environment.
func TestAFolderIsEveryEnvironments(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	folder, _, err := f.svc.CreateFolder(ctx, f.admin, f.project, model.RootPath, "jellyfin", "")
	if err != nil {
		t.Fatal(err)
	}
	if folder.ProjectID != f.dev.ProjectID {
		t.Fatalf("folder: %+v", folder)
	}
	// Both environments write into it without creating anything.
	for _, loc := range []Location{f.dev, f.prod} {
		res, err := f.svc.Put(ctx, f.admin, loc, at("/jellyfin", "DB_PASSWORD"), PutInput{Value: "v-" + loc.Environment})
		if err != nil || len(res.CreatedFolders) != 0 {
			t.Fatalf("put in %s: %+v %v", loc.Environment, res, err)
		}
	}
	f.put(t, f.dev, at("/jellyfin", "TZ"), "UTC")
	// Another project has no such folder.
	if _, err := f.svc.Put(ctx, f.admin, f.other, at("/jellyfin", "K"), PutInput{Value: "v"}); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("another project's tree: %v", err)
	}

	for _, tc := range []struct {
		name   string
		caller Caller
		want   int
	}{
		{"everything", f.admin, 3},
		{"describing dev alone", f.as(projectDocumentAccess(t, `[
			{"subject":"secret-folders","action":["read"]},
			{"subject":"secrets","action":["describeSecret"],"conditions":{"environment":"dev"}}]`)), 2},
		{"describing prod alone", f.as(projectDocumentAccess(t, `[
			{"subject":"secret-folders","action":["read"]},
			{"subject":"secrets","action":["describeSecret"],"conditions":{"environment":"prod"}}]`)), 1},
		{"describing nothing", f.as(projectDocumentAccess(t, `[
			{"subject":"secret-folders","action":["read"]}]`)), 0},
	} {
		folders, _, err := unpage(f.svc.ListFolders(ctx, tc.caller, f.project, model.RootPath, false, "", page))
		if err != nil || len(folders) != 1 || folders[0].SecretCount != tc.want {
			t.Errorf("%s listed: %+v %v, want a count of %d", tc.name, folders, err, tc.want)
		}
		got, err := f.svc.Folder(ctx, tc.caller, f.project, folder.ID)
		if err != nil || got.SecretCount != tc.want {
			t.Errorf("%s by id: %+v %v, want a count of %d", tc.name, got, err, tc.want)
		}
	}
	// A folder id is the project's: from another project it is not there.
	if _, err := f.svc.Folder(ctx, f.admin, Location{ProjectID: f.other.ProjectID}, folder.ID); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("across projects: %v", err)
	}
}

// A change to a subtree reaches every environment's secrets under it, so a
// caller who may act on them in one environment only is refused as soon as
// another environment holds something there.
func TestASubtreeChangeIsCheckedInEveryEnvironment(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	f.put(t, f.dev, at("/jellyfin/db", "PORT"), "5432")
	f.put(t, f.prod, at("/jellyfin/db", "PORT"), "5433")
	f.put(t, f.dev, at("/media", "TZ"), "UTC")
	jellyfin, err := f.st.GetFolder(ctx, f.dev.ProjectID, "/jellyfin")
	if err != nil {
		t.Fatal(err)
	}
	db, err := f.st.GetFolder(ctx, f.dev.ProjectID, "/jellyfin/db")
	if err != nil {
		t.Fatal(err)
	}
	// Every folder action anywhere, and every secret action in dev alone.
	devOnly := f.as(projectDocumentAccess(t, `[
		{"subject":"secret-folders","action":["read","create","edit","delete"]},
		{"subject":"secrets","action":["describeSecret","readValue","create","edit","delete"],
		 "conditions":{"environment":"dev"}}]`))

	// prod's PORT is under the folder and outside their reach.
	if err := f.svc.DeleteFolder(ctx, devOnly, f.project, jellyfin.ID, true); !errors.Is(err, authz.ErrPermissionDenied) {
		t.Fatalf("a recursive delete over a prod secret: %v", err)
	}
	if _, err := f.svc.UpdateFolder(ctx, devOnly, f.project, db.ID, store.FolderUpdate{ParentPath: field("/media")}); !errors.Is(err, authz.ErrPermissionDenied) {
		t.Fatalf("a move over a prod secret: %v", err)
	}
	for _, loc := range []Location{f.dev, f.prod} {
		if _, err := f.svc.Get(ctx, f.admin, loc, at("/jellyfin/db", "PORT"), 0); err != nil {
			t.Fatalf("a refusal touched %s: %v", loc.Environment, err)
		}
	}
	// A folder holding a secret only in prod is not empty either.
	if err := f.svc.Delete(ctx, f.admin, f.dev, at("/jellyfin/db", "PORT")); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteFolder(ctx, f.admin, f.project, db.ID, false); !errors.Is(err, ErrFolderNotEmpty) {
		t.Fatalf("a folder with a prod secret: %v", err)
	}
	// Once prod holds nothing there, the same caller may do both.
	if err := f.svc.Delete(ctx, f.admin, f.prod, at("/jellyfin/db", "PORT")); err != nil {
		t.Fatal(err)
	}
	f.put(t, f.dev, at("/jellyfin/db", "PORT"), "5432")
	if _, err := f.svc.UpdateFolder(ctx, devOnly, f.project, db.ID, store.FolderUpdate{ParentPath: field("/media")}); err != nil {
		t.Fatalf("a move over dev's secrets alone: %v", err)
	}
	if err := f.svc.DeleteFolder(ctx, devOnly, f.project, jellyfin.ID, true); err != nil {
		t.Fatalf("a recursive delete over dev's secrets alone: %v", err)
	}
}

// unpage takes a listing apart into the rows, the cursor and the error, which
// is the shape these tests were written against.
func unpage[T any](l httpx.Listing[T], err error) ([]T, string, error) { return l.Rows, l.Next, err }

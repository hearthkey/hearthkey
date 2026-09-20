package secrets

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/crypto"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/kms"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
)

// page is the default page every test that does not care about paging asks for.
var page = httpx.Page{Limit: httpx.DefaultLimit}

type fixture struct {
	svc      *Service
	st       *store.Store
	audit    *audit.Memory
	admin    auth.Caller
	jellyfin auth.Caller
	// dev and prod are two environments of one project; other is an
	// environment of a second project.
	dev, prod, other Location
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
	u, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace")
	if err != nil {
		t.Fatal(err)
	}
	locations := func(slug string) []Location {
		p, envs, err := st.CreateProject(ctx, store.NewProject{Name: slug, Slug: slug, CreatedBy: u.ID,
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
	identity := model.Identity{ID: uuid.New(), Name: "jellyfin", AllowPatterns: model.AllowPatterns{"jellyfin/*", "shared/TZ"}}
	sink := &audit.Memory{}
	return &fixture{
		svc:      NewService(st, ring, sink, nil),
		st:       st,
		audit:    sink,
		admin:    auth.Caller{Principal: model.Principal{Type: model.PrincipalUser, ID: u.ID}, User: &u},
		jellyfin: auth.Caller{Principal: model.Principal{Type: model.PrincipalIdentity, ID: identity.ID}, Identity: &identity},
		dev:      homelab[0],
		prod:     homelab[1],
		other:    billing[0],
	}
}

func TestPutGetRoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	comment := "db"

	res, err := f.svc.Put(ctx, f.admin, f.dev, "jellyfin/DB_PASSWORD", "hunter2", &comment, false)
	if err != nil || !res.Created || !res.Changed || res.Secret.CurrentVersion != 1 {
		t.Fatalf("create: %+v %v", res, err)
	}
	if len(f.audit.Events) != 1 {
		t.Fatalf("audit events: %+v", f.audit.Events)
	}
	if e := f.audit.Events[0]; e.Action != audit.SecretCreated || e.Actor != f.admin.Principal || e.ActorName != "Ada Lovelace" ||
		e.Key != "jellyfin/DB_PASSWORD" || e.Version != 1 || e.At.IsZero() || e.ProjectID != f.dev.ProjectID || e.Environment != "dev" {
		t.Fatalf("audit event: %+v", e)
	}

	v, err := f.svc.Get(ctx, f.admin, f.dev, "jellyfin/DB_PASSWORD", 0)
	if err != nil || v.Value != "hunter2" || v.Version.Version != 1 || v.Secret.Comment != "db" || v.Version.CreatedBy != f.admin.Principal {
		t.Fatalf("get: %+v %v", v, err)
	}

	// Same value again: no new version.
	f.audit.Events = nil
	res, err = f.svc.Put(ctx, f.admin, f.dev, "jellyfin/DB_PASSWORD", "hunter2", nil, false)
	if err != nil || res.Created || res.Changed || res.Secret.CurrentVersion != 1 {
		t.Fatalf("idempotent put: %+v %v", res, err)
	}
	if len(f.audit.Events) != 0 {
		t.Fatalf("no-op recorded: %+v", f.audit.Events)
	}
	// Same value, new comment: comment changes, still no version.
	other := "database password"
	res, err = f.svc.Put(ctx, f.admin, f.dev, "jellyfin/DB_PASSWORD", "hunter2", &other, false)
	if err != nil || res.Changed != true || res.Secret.CurrentVersion != 1 || res.Secret.Comment != other {
		t.Fatalf("comment-only put: %+v %v", res, err)
	}
	if n := len(f.audit.Events); n != 1 || f.audit.Events[0].Action != audit.SecretCommentUpdated || f.audit.Events[0].Version != 1 {
		t.Fatalf("comment-only audit: %+v", f.audit.Events)
	}

	res, err = f.svc.Put(ctx, f.admin, f.dev, "jellyfin/DB_PASSWORD", "hunter3", nil, false)
	if err != nil || res.Created || !res.Changed || res.Secret.CurrentVersion != 2 || res.Secret.Comment != other {
		t.Fatalf("update: %+v %v", res, err)
	}
	if v, _ := f.svc.Get(ctx, f.admin, f.dev, "jellyfin/DB_PASSWORD", 1); v.Value != "hunter2" || v.Secret.CurrentVersion != 2 {
		t.Fatalf("history value: %+v", v)
	}
	if _, err := f.svc.Get(ctx, f.admin, f.dev, "jellyfin/DB_PASSWORD", 9); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing version: %v", err)
	}
	if _, err := f.svc.Get(ctx, f.admin, f.dev, "jellyfin/DB_PASSWORD", -1); !errors.Is(err, ErrInvalidVersion) {
		t.Fatalf("negative version: %v", err)
	}

	sec, versions, err := f.svc.Versions(ctx, f.admin, f.dev, "jellyfin/DB_PASSWORD")
	if err != nil || sec.CurrentVersion != 2 || len(versions) != 2 || versions[0].Version != 2 || versions[0].CreatedByName != "Ada Lovelace" {
		t.Fatalf("versions: %+v %+v %v", sec, versions, err)
	}
}

// Nothing in one project, or one environment, is visible from another: the
// same key is a separate secret with its own value and history.
func TestEnvironmentsAndProjectsAreSeparate(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, tc := range []struct {
		loc   Location
		value string
	}{{f.dev, "in-dev"}, {f.prod, "in-prod"}, {f.other, "in-billing"}} {
		if _, err := f.svc.Put(ctx, f.admin, tc.loc, "DB_PASSWORD", tc.value, nil, false); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		loc   Location
		value string
	}{{f.dev, "in-dev"}, {f.prod, "in-prod"}, {f.other, "in-billing"}} {
		v, err := f.svc.Get(ctx, f.admin, tc.loc, "DB_PASSWORD", 0)
		if err != nil || v.Value != tc.value {
			t.Fatalf("%s: %+v %v", tc.loc.Environment, v, err)
		}
		list, _, err := f.svc.List(ctx, f.admin, tc.loc, "", page)
		if err != nil || len(list) != 1 {
			t.Fatalf("%s list: %+v %v", tc.loc.Environment, list, err)
		}
	}
	// A key written only in the other project is missing here, and deleting
	// it there leaves this one alone.
	if _, err := f.svc.Put(ctx, f.admin, f.other, "ONLY_BILLING", "x", nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Get(ctx, f.admin, f.dev, "ONLY_BILLING", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another project's key is readable: %v", err)
	}
	if err := f.svc.Delete(ctx, f.admin, f.dev, "ONLY_BILLING"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another project's key is deletable: %v", err)
	}
	if err := f.svc.Delete(ctx, f.admin, f.other, "DB_PASSWORD"); err != nil {
		t.Fatal(err)
	}
	if v, err := f.svc.Get(ctx, f.admin, f.dev, "DB_PASSWORD", 0); err != nil || v.Value != "in-dev" {
		t.Fatalf("delete reached across projects: %+v %v", v, err)
	}
}

func TestPutValidates(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Put(ctx, f.admin, f.dev, "bad key", "v", nil, false); !errors.Is(err, model.ErrKeyWhitespace) {
		t.Errorf("key: %v", err)
	}
	if _, err := f.svc.Put(ctx, f.admin, f.dev, "k", strings.Repeat("x", model.MaxValueSize+1), nil, false); !errors.Is(err, model.ErrValueTooLarge) {
		t.Errorf("size: %v", err)
	}
	if _, err := f.svc.Put(ctx, f.admin, f.dev, "k", "", nil, false); err != nil {
		t.Errorf("empty value should be allowed: %v", err)
	}
	if _, err := f.svc.Put(ctx, f.jellyfin, f.dev, "jellyfin/X", "v", nil, false); !errors.Is(err, ErrForbidden) {
		t.Errorf("identity write: %v", err)
	}
	if err := f.svc.Delete(ctx, f.jellyfin, f.dev, "k"); !errors.Is(err, ErrForbidden) {
		t.Errorf("identity delete: %v", err)
	}
}

func TestIdentityScope(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, k := range []string{"jellyfin/DB_PASSWORD", "jellyfin/API_KEY", "homeassistant/TOKEN", "shared/TZ", "shared/OTHER"} {
		if _, err := f.svc.Put(ctx, f.admin, f.dev, k, "v:"+k, nil, false); err != nil {
			t.Fatal(err)
		}
	}
	list, _, err := f.svc.List(ctx, f.jellyfin, f.dev, "", page)
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %+v %v", list, err)
	}
	if _, err := f.svc.Get(ctx, f.jellyfin, f.dev, "homeassistant/TOKEN", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("out of scope reads as: %v", err)
	}
	if _, _, err := f.svc.Versions(ctx, f.jellyfin, f.dev, "homeassistant/TOKEN"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("out of scope versions: %v", err)
	}
	if v, err := f.svc.Get(ctx, f.jellyfin, f.dev, "shared/TZ", 0); err != nil || v.Value != "v:shared/TZ" {
		t.Fatalf("in scope: %+v %v", v, err)
	}
	exp, next, err := f.svc.Export(ctx, f.jellyfin, f.dev, nil, page)
	if err != nil || next != "" || len(exp) != 3 || exp[0].Value != "v:jellyfin/API_KEY" {
		t.Fatalf("export: %+v %v", exp, err)
	}
	exp, _, err = f.svc.Export(ctx, f.admin, f.dev, []string{"shared/"}, page)
	if err != nil || len(exp) != 2 {
		t.Fatalf("export prefix: %+v %v", exp, err)
	}
	if list, _, _ := f.svc.List(ctx, auth.Caller{Principal: model.Principal{Type: model.PrincipalIdentity}}, f.dev, "", page); len(list) != 0 {
		t.Fatalf("identity without record sees %d", len(list))
	}
	// An identity's patterns are the same in every environment, and stop at
	// the environment it is reading.
	if list, _, _ := f.svc.List(ctx, f.jellyfin, f.prod, "", page); len(list) != 0 {
		t.Fatalf("identity sees %d rows in an empty environment", len(list))
	}
}

// A listing and an export page through the environment in key order.
func TestListAndExportPage(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, k := range []string{"A", "B", "C", "D", "E"} {
		if _, err := f.svc.Put(ctx, f.admin, f.dev, k, "v:"+k, nil, false); err != nil {
			t.Fatal(err)
		}
	}
	first, next, err := f.svc.List(ctx, f.admin, f.dev, "", httpx.Page{Limit: 2})
	if err != nil || len(first) != 2 || first[0].Key != "A" || first[1].Key != "B" || next == "" {
		t.Fatalf("first page: %+v %q %v", first, next, err)
	}
	second, next, err := f.svc.List(ctx, f.admin, f.dev, "", httpx.Page{Limit: 2, After: "B"})
	if err != nil || len(second) != 2 || second[0].Key != "C" || next == "" {
		t.Fatalf("second page: %+v %q %v", second, next, err)
	}
	last, next, err := f.svc.List(ctx, f.admin, f.dev, "", httpx.Page{Limit: 2, After: "D"})
	if err != nil || len(last) != 1 || last[0].Key != "E" || next != "" {
		t.Fatalf("last page: %+v %q %v", last, next, err)
	}
	exp, next, err := f.svc.Export(ctx, f.admin, f.dev, nil, httpx.Page{Limit: 3})
	if err != nil || len(exp) != 3 || exp[2].Value != "v:C" || next == "" {
		t.Fatalf("export page: %+v %q %v", exp, next, err)
	}
	exp, next, err = f.svc.Export(ctx, f.admin, f.dev, nil, httpx.Page{Limit: 3, After: "C"})
	if err != nil || len(exp) != 2 || next != "" {
		t.Fatalf("export last page: %+v %q %v", exp, next, err)
	}
}

func TestDeleteAndRecreate(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Put(ctx, f.admin, f.dev, "k", "one", nil, false); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Delete(ctx, f.admin, f.dev, "k"); err != nil {
		t.Fatal(err)
	}
	if n := len(f.audit.Events); n != 2 || f.audit.Events[1].Action != audit.SecretDeleted || f.audit.Events[1].Key != "k" ||
		f.audit.Events[1].Version != 0 || f.audit.Events[1].Environment != "dev" {
		t.Fatalf("audit events: %+v", f.audit.Events)
	}
	if err := f.svc.Delete(ctx, f.admin, f.dev, "k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := f.svc.Get(ctx, f.admin, f.dev, "k", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted readable: %v", err)
	}
	res, err := f.svc.Put(ctx, f.admin, f.dev, "k", "two", nil, false)
	if err != nil || !res.Created || res.Secret.CurrentVersion != 1 {
		t.Fatalf("recreate: %+v %v", res, err)
	}
	if v, _ := f.svc.Get(ctx, f.admin, f.dev, "k", 0); v.Value != "two" {
		t.Fatalf("recreated value %q", v.Value)
	}
}

// The key name is bound into the ciphertext; a blob moved to another key in
// the database must not open.
func TestValueBoundToKey(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Put(ctx, f.admin, f.dev, "a", "secret-a", nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Put(ctx, f.admin, f.dev, "b", "secret-b", nil, false); err != nil {
		t.Fatal(err)
	}
	a, _ := f.st.GetSecretValue(ctx, f.dev.EnvironmentID, store.UserScope, "a", 0)
	if _, _, _, err := f.st.PutSecret(ctx, f.dev.EnvironmentID, "b", nil, a.Version.Ciphertext, a.Version.KMSKeyVersion, f.admin.Principal); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Get(ctx, f.admin, f.dev, "b", 0); err == nil {
		t.Fatal("moved ciphertext opened under another key")
	}
}

// A warned key is written only when acknowledged; the refusal carries the
// warnings and records nothing.
func TestPutAcknowledgesWarnings(t *testing.T) {
	f := newFixture(t)
	f.svc.policy[model.CheckColon] = model.LevelWarn
	ctx := context.Background()

	res, err := f.svc.Put(ctx, f.admin, f.dev, "db:HOST", "h", nil, false)
	if !errors.Is(err, ErrAcknowledgementRequired) || len(res.Warnings) != 1 || !errors.Is(res.Warnings[0], model.ErrKeyColon) {
		t.Fatalf("unacknowledged: %+v %v", res, err)
	}
	if _, err := f.svc.Get(ctx, f.admin, f.dev, "db:HOST", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("refused write stored something: %v", err)
	}
	if len(f.audit.Events) != 0 {
		t.Fatalf("refused write was audited: %+v", f.audit.Events)
	}
	res, err = f.svc.Put(ctx, f.admin, f.dev, "db:HOST", "h", nil, true)
	if err != nil || !res.Created || len(res.Warnings) != 1 {
		t.Fatalf("acknowledged: %+v %v", res, err)
	}
	// A clean key needs no acknowledgement and reports none.
	res, err = f.svc.Put(ctx, f.admin, f.dev, "DB_HOST", "h", nil, false)
	if err != nil || len(res.Warnings) != 0 {
		t.Fatalf("clean key: %+v %v", res, err)
	}
}

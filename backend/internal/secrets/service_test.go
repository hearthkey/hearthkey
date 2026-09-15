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
	"github.com/hearthkey/hearthkey-backend/internal/kms"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
)

type fixture struct {
	svc      *Service
	st       *store.Store
	audit    *audit.Memory
	admin    auth.Caller
	jellyfin auth.Caller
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
	identity := model.Identity{ID: uuid.New(), Name: "jellyfin", AllowPatterns: model.AllowPatterns{"jellyfin/*", "shared/TZ"}}
	sink := &audit.Memory{}
	return &fixture{
		svc:      NewService(st, ring, sink, nil),
		st:       st,
		audit:    sink,
		admin:    auth.Caller{Principal: model.Principal{Type: model.PrincipalUser, ID: u.ID}, User: &u},
		jellyfin: auth.Caller{Principal: model.Principal{Type: model.PrincipalIdentity, ID: identity.ID}, Identity: &identity},
	}
}

func TestPutGetRoundTrip(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	comment := "db"

	res, err := f.svc.Put(ctx, f.admin, "jellyfin/DB_PASSWORD", "hunter2", &comment, false)
	if err != nil || !res.Created || !res.Changed || res.Secret.CurrentVersion != 1 {
		t.Fatalf("create: %+v %v", res, err)
	}
	if len(f.audit.Events) != 1 {
		t.Fatalf("audit events: %+v", f.audit.Events)
	}
	if e := f.audit.Events[0]; e.Action != audit.SecretCreated || e.Actor != f.admin.Principal || e.ActorName != "Ada Lovelace" || e.Key != "jellyfin/DB_PASSWORD" || e.Version != 1 || e.At.IsZero() {
		t.Fatalf("audit event: %+v", e)
	}

	v, err := f.svc.Get(ctx, f.admin, "jellyfin/DB_PASSWORD", 0)
	if err != nil || v.Value != "hunter2" || v.Version.Version != 1 || v.Secret.Comment != "db" || v.Version.CreatedBy != f.admin.Principal {
		t.Fatalf("get: %+v %v", v, err)
	}

	// Same value again: no new version.
	f.audit.Events = nil
	res, err = f.svc.Put(ctx, f.admin, "jellyfin/DB_PASSWORD", "hunter2", nil, false)
	if err != nil || res.Created || res.Changed || res.Secret.CurrentVersion != 1 {
		t.Fatalf("idempotent put: %+v %v", res, err)
	}
	if len(f.audit.Events) != 0 {
		t.Fatalf("no-op recorded: %+v", f.audit.Events)
	}
	// Same value, new comment: comment changes, still no version.
	other := "database password"
	res, err = f.svc.Put(ctx, f.admin, "jellyfin/DB_PASSWORD", "hunter2", &other, false)
	if err != nil || res.Changed != true || res.Secret.CurrentVersion != 1 || res.Secret.Comment != other {
		t.Fatalf("comment-only put: %+v %v", res, err)
	}
	if n := len(f.audit.Events); n != 1 || f.audit.Events[0].Action != audit.SecretCommentUpdated || f.audit.Events[0].Version != 1 {
		t.Fatalf("comment-only audit: %+v", f.audit.Events)
	}

	res, err = f.svc.Put(ctx, f.admin, "jellyfin/DB_PASSWORD", "hunter3", nil, false)
	if err != nil || res.Created || !res.Changed || res.Secret.CurrentVersion != 2 || res.Secret.Comment != other {
		t.Fatalf("update: %+v %v", res, err)
	}
	if v, _ := f.svc.Get(ctx, f.admin, "jellyfin/DB_PASSWORD", 1); v.Value != "hunter2" || v.Secret.CurrentVersion != 2 {
		t.Fatalf("history value: %+v", v)
	}
	if _, err := f.svc.Get(ctx, f.admin, "jellyfin/DB_PASSWORD", 9); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing version: %v", err)
	}
	if _, err := f.svc.Get(ctx, f.admin, "jellyfin/DB_PASSWORD", -1); !errors.Is(err, ErrInvalidVersion) {
		t.Fatalf("negative version: %v", err)
	}

	sec, versions, err := f.svc.Versions(ctx, f.admin, "jellyfin/DB_PASSWORD")
	if err != nil || sec.CurrentVersion != 2 || len(versions) != 2 || versions[0].Version != 2 || versions[0].CreatedByName != "Ada Lovelace" {
		t.Fatalf("versions: %+v %+v %v", sec, versions, err)
	}
}

func TestPutValidates(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Put(ctx, f.admin, "bad key", "v", nil, false); !errors.Is(err, model.ErrKeyWhitespace) {
		t.Errorf("key: %v", err)
	}
	if _, err := f.svc.Put(ctx, f.admin, "k", strings.Repeat("x", model.MaxValueSize+1), nil, false); !errors.Is(err, model.ErrValueTooLarge) {
		t.Errorf("size: %v", err)
	}
	if _, err := f.svc.Put(ctx, f.admin, "k", "", nil, false); err != nil {
		t.Errorf("empty value should be allowed: %v", err)
	}
	if _, err := f.svc.Put(ctx, f.jellyfin, "jellyfin/X", "v", nil, false); !errors.Is(err, ErrForbidden) {
		t.Errorf("identity write: %v", err)
	}
	if err := f.svc.Delete(ctx, f.jellyfin, "k"); !errors.Is(err, ErrForbidden) {
		t.Errorf("identity delete: %v", err)
	}
}

func TestIdentityScope(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, k := range []string{"jellyfin/DB_PASSWORD", "jellyfin/API_KEY", "homeassistant/TOKEN", "shared/TZ", "shared/OTHER"} {
		if _, err := f.svc.Put(ctx, f.admin, k, "v:"+k, nil, false); err != nil {
			t.Fatal(err)
		}
	}
	list, _, err := f.svc.List(ctx, f.jellyfin, "")
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %+v %v", list, err)
	}
	if _, err := f.svc.Get(ctx, f.jellyfin, "homeassistant/TOKEN", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("out of scope reads as: %v", err)
	}
	if _, _, err := f.svc.Versions(ctx, f.jellyfin, "homeassistant/TOKEN"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("out of scope versions: %v", err)
	}
	if v, err := f.svc.Get(ctx, f.jellyfin, "shared/TZ", 0); err != nil || v.Value != "v:shared/TZ" {
		t.Fatalf("in scope: %+v %v", v, err)
	}
	exp, truncated, err := f.svc.Export(ctx, f.jellyfin, nil)
	if err != nil || truncated || len(exp) != 3 || exp[0].Value != "v:jellyfin/API_KEY" {
		t.Fatalf("export: %+v %v", exp, err)
	}
	exp, _, err = f.svc.Export(ctx, f.admin, []string{"shared/"})
	if err != nil || len(exp) != 2 {
		t.Fatalf("export prefix: %+v %v", exp, err)
	}
	if list, _, _ := f.svc.List(ctx, auth.Caller{Principal: model.Principal{Type: model.PrincipalIdentity}}, ""); len(list) != 0 {
		t.Fatalf("identity without record sees %d", len(list))
	}
}

func TestDeleteAndRecreate(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Put(ctx, f.admin, "k", "one", nil, false); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Delete(ctx, f.admin, "k"); err != nil {
		t.Fatal(err)
	}
	if n := len(f.audit.Events); n != 2 || f.audit.Events[1].Action != audit.SecretDeleted || f.audit.Events[1].Key != "k" || f.audit.Events[1].Version != 0 {
		t.Fatalf("audit events: %+v", f.audit.Events)
	}
	if err := f.svc.Delete(ctx, f.admin, "k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := f.svc.Get(ctx, f.admin, "k", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted readable: %v", err)
	}
	res, err := f.svc.Put(ctx, f.admin, "k", "two", nil, false)
	if err != nil || !res.Created || res.Secret.CurrentVersion != 1 {
		t.Fatalf("recreate: %+v %v", res, err)
	}
	if v, _ := f.svc.Get(ctx, f.admin, "k", 0); v.Value != "two" {
		t.Fatalf("recreated value %q", v.Value)
	}
}

// The key name is bound into the ciphertext; a blob moved to another key in
// the database must not open.
func TestValueBoundToKey(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.svc.Put(ctx, f.admin, "a", "secret-a", nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Put(ctx, f.admin, "b", "secret-b", nil, false); err != nil {
		t.Fatal(err)
	}
	a, _ := f.st.GetSecretValue(ctx, store.UserScope, "a", 0)
	if _, _, _, err := f.st.PutSecret(ctx, "b", nil, a.Version.Ciphertext, a.Version.KMSKeyVersion, f.admin.Principal); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Get(ctx, f.admin, "b", 0); err == nil {
		t.Fatal("moved ciphertext opened under another key")
	}
}

// A warned key is written only when acknowledged; the refusal carries the
// warnings and records nothing.
func TestPutAcknowledgesWarnings(t *testing.T) {
	f := newFixture(t)
	f.svc.policy[model.CheckColon] = model.LevelWarn
	ctx := context.Background()

	res, err := f.svc.Put(ctx, f.admin, "db:HOST", "h", nil, false)
	if !errors.Is(err, ErrAcknowledgementRequired) || len(res.Warnings) != 1 || !errors.Is(res.Warnings[0], model.ErrKeyColon) {
		t.Fatalf("unacknowledged: %+v %v", res, err)
	}
	if _, err := f.svc.Get(ctx, f.admin, "db:HOST", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("refused write stored something: %v", err)
	}
	if len(f.audit.Events) != 0 {
		t.Fatalf("refused write was audited: %+v", f.audit.Events)
	}
	res, err = f.svc.Put(ctx, f.admin, "db:HOST", "h", nil, true)
	if err != nil || !res.Created || len(res.Warnings) != 1 {
		t.Fatalf("acknowledged: %+v %v", res, err)
	}
	// A clean key needs no acknowledgement and reports none.
	res, err = f.svc.Put(ctx, f.admin, "DB_HOST", "h", nil, false)
	if err != nil || len(res.Warnings) != 0 {
		t.Fatalf("clean key: %+v %v", res, err)
	}
}

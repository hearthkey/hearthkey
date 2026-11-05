package auth

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

func adminCaller(t *testing.T, svc *Service) Caller {
	t.Helper()
	ctx := context.Background()
	_, sess, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", "", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.Authenticate(ctx, sess.Token)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestIdentityLifecycle(t *testing.T) {
	t.Parallel()
	sink := &audit.Memory{}
	svc := newTestServiceOver(t, store.New(testdb.Open(t)), nil, sink, nil)
	ctx := context.Background()
	admin := adminCaller(t, svc)

	jf, secret, err := svc.CreateIdentity(ctx, admin, " jellyfin ", nil)
	if err != nil {
		t.Fatal(err)
	}
	if jf.Name != "jellyfin" || secret == "" || jf.ClientSecretHash == secret || jf.ClientID == uuid.Nil {
		t.Fatalf("created %+v secret %q", jf, secret)
	}
	if ok, _ := VerifyPassword(jf.ClientSecretHash, secret); !ok {
		t.Fatal("stored hash does not verify the returned secret")
	}
	if _, _, err := svc.CreateIdentity(ctx, admin, "jellyfin", nil); !errors.Is(err, ErrIdentityNameTaken) {
		t.Fatalf("duplicate: %v", err)
	}
	if _, _, err := svc.CreateIdentity(ctx, admin, "", nil); !errors.Is(err, model.ErrIdentityNameEmpty) {
		t.Fatalf("blank name: %v", err)
	}

	// Login with the secret, then with wrong and unknown credentials.
	ident, sess, err := svc.IdentityLogin(ctx, jf.ClientID.String(), secret, Origin{Addr: testAddr})
	if err != nil {
		t.Fatal(err)
	}
	if ident.ID != jf.ID || ident.LastLoginAt == nil || sess.Principal != (model.Principal{Type: model.PrincipalIdentity, ID: jf.ID}) {
		t.Fatalf("login %+v %+v", ident, sess)
	}
	if ttl := time.Until(sess.ExpiresAt); ttl < IdentityTokenTTL-time.Minute || ttl > IdentityTokenTTL {
		t.Fatalf("token ttl %s", ttl)
	}
	c, err := svc.Authenticate(ctx, sess.Token)
	if err != nil || c.Identity == nil || c.Identity.ID != jf.ID || c.IsUser() || c.Name() != "jellyfin" {
		t.Fatalf("caller %+v %v", c, err)
	}
	for _, tc := range []struct{ id, secret string }{
		{jf.ClientID.String(), "wrong"},
		{uuid.NewString(), secret},
		{"not-a-uuid", secret},
	} {
		if _, _, err := svc.IdentityLogin(ctx, tc.id, tc.secret, Origin{Addr: testAddr}); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("login %q: %v", tc.id, err)
		}
	}

	// An identity may not manage identities.
	if _, _, err := svc.CreateIdentity(ctx, c, "x", nil); !errors.Is(err, ErrForbidden) {
		t.Errorf("identity create: %v", err)
	}
	if err := svc.DeleteIdentity(ctx, c, jf.ID, store.OwnerFilter{}); !errors.Is(err, ErrForbidden) {
		t.Errorf("identity delete: %v", err)
	}

	// Patch: a token already issued sees the new name on its next request.
	name := "Jellyfin Server"
	upd, err := svc.UpdateIdentity(ctx, admin, jf.ID, store.OwnerFilter{}, &name)
	if err != nil || upd.Name != name || upd.ClientID != jf.ClientID {
		t.Fatalf("rename: %+v %v", upd, err)
	}
	if c, _ = svc.Authenticate(ctx, sess.Token); c.Identity.Name != name {
		t.Fatalf("token did not pick up the new name: %v", c.Identity.Name)
	}
	if _, err := svc.UpdateIdentity(ctx, admin, uuid.New(), store.OwnerFilter{}, &name); !errors.Is(err, ErrIdentityNotFound) {
		t.Fatalf("update missing: %v", err)
	}

	// Rotate: the old secret stops working, the token issued earlier survives.
	rot, secret2, err := svc.RotateIdentitySecret(ctx, admin, jf.ID, store.OwnerFilter{})
	if err != nil || secret2 == "" || secret2 == secret || rot.ClientID != jf.ClientID {
		t.Fatalf("rotate: %+v %q %v", rot, secret2, err)
	}
	if _, _, err := svc.IdentityLogin(ctx, jf.ClientID.String(), secret, Origin{Addr: testAddr}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old secret still works: %v", err)
	}
	if _, _, err := svc.IdentityLogin(ctx, jf.ClientID.String(), secret2, Origin{Addr: testAddr}); err != nil {
		t.Fatalf("new secret: %v", err)
	}
	if _, err := svc.Authenticate(ctx, sess.Token); err != nil {
		t.Fatalf("token revoked by rotation: %v", err)
	}

	// Delete revokes the token.
	if err := svc.DeleteIdentity(ctx, admin, jf.ID, store.OwnerFilter{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, sess.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("token survived delete: %v", err)
	}
	if err := svc.DeleteIdentity(ctx, admin, jf.ID, store.OwnerFilter{}); !errors.Is(err, ErrIdentityNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
	if list, _ := svc.ListIdentities(ctx, admin, "", store.OwnerFilter{}, httpx.Page{Limit: 10}); len(list.Rows) != 0 || list.Total != 0 {
		t.Fatalf("list after delete: %+v", list)
	}

	// Each change went through the audit sink, by the administrator, naming
	// the identity; an instance-level one names no organization.
	var actions []string
	for _, e := range sink.Events {
		if e.Target == nil || e.Target.Type != model.PrincipalIdentity {
			continue
		}
		if e.Target.ID != jf.ID || e.Actor != admin.Principal || e.OrganizationID != uuid.Nil || e.At.IsZero() {
			t.Fatalf("event %+v", e)
		}
		actions = append(actions, e.Action)
	}
	if want := []string{audit.IdentityCreated, audit.IdentityUpdated, audit.IdentitySecretRotated, audit.IdentityDeleted}; !slices.Equal(actions, want) {
		t.Fatalf("events %v, want %v", actions, want)
	}
}

func TestIdentityLoginBackoff(t *testing.T) {
	t.Parallel()
	svc, _ := newTestService(t)
	ctx := context.Background()
	admin := adminCaller(t, svc)
	jf, secret, err := svc.CreateIdentity(ctx, admin, "jellyfin", nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	svc.now = func() time.Time { return now }

	for range loginFailureLimit {
		if _, _, err := svc.IdentityLogin(ctx, jf.ClientID.String(), "wrong", Origin{Addr: testAddr}); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}
	var limited *RateLimitedError
	if _, _, err := svc.IdentityLogin(ctx, jf.ClientID.String(), "wrong", Origin{Addr: testAddr}); !errors.As(err, &limited) {
		t.Fatalf("sixth wrong attempt: %v", err)
	}
	// The user login limiter is a separate key space.
	if _, err := svc.Login(ctx, "admin@example.com", "password1", Origin{Addr: testAddr}); err != nil {
		t.Fatalf("user login affected: %v", err)
	}
	// The right secret is delayed, not refused.
	if _, _, err := svc.IdentityLogin(ctx, jf.ClientID.String(), secret, Origin{Addr: testAddr}); err != nil {
		t.Fatalf("right secret under backoff: %v", err)
	}
	if d := delays(svc); len(d) != 2 || d[1] != 2*backoffBase {
		t.Fatalf("delays %v", d)
	}
}

// An unknown client id, a client id that is not even a UUID, and a wrong
// secret for a real identity must all cost the same, or the difference
// reveals which identities exist. Every path verifies one Argon2id hash.
func TestIdentityLoginUnknownClientTakesAsLongAsWrongSecret(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	admin := adminCaller(t, svc)
	jf, _, err := svc.CreateIdentity(ctx, admin, "jellyfin", nil)
	if err != nil {
		t.Fatal(err)
	}
	// Bypass the rate limit: this test is about the hashing cost.
	svc.credLimiter.free = 1000

	timeLogin := func(clientID string) time.Duration {
		samples := make([]time.Duration, 9)
		for i := range samples {
			start := time.Now()
			_, _, _ = svc.IdentityLogin(ctx, clientID, "wrong-secret", Origin{Addr: testAddr})
			samples[i] = time.Since(start)
		}
		slices.Sort(samples)
		return samples[len(samples)/2]
	}
	wrong := timeLogin(jf.ClientID.String())
	for name, id := range map[string]string{"unknown uuid": uuid.NewString(), "not a uuid": "jellyfin"} {
		if got := timeLogin(id); got < wrong/4 {
			t.Errorf("%s %s is much faster than a wrong secret %s", name, got, wrong)
		}
	}
}

// Making a machine identity is the instance permission identity: create: an
// administrator holds it, a member is refused until granted it, and once
// granted manages the identities they made and no others, while the
// administrators manage every one, the ones nobody is recorded as making
// included.
func TestCreatingIdentitiesIsAGrant(t *testing.T) {
	t.Parallel()
	f := newTestUsers(t, "log")
	ctx := context.Background()
	danaRow := f.accept(t, "dana@example.com", memberPassword)
	dana := Caller{Principal: model.Principal{Type: model.PrincipalUser, ID: danaRow.ID}, User: &danaRow}
	ernaRow := f.accept(t, "erna@example.com", memberPassword)
	erna := Caller{Principal: model.Principal{Type: model.PrincipalUser, ID: ernaRow.ID}, User: &ernaRow}

	if _, _, err := f.auth.CreateIdentity(ctx, dana, "danas-bot", nil); !errors.Is(err, authz.ErrPermissionDenied) {
		t.Fatalf("a member with no grant: %v", err)
	}
	if ok, err := f.auth.CanCreateIdentities(ctx, dana.Principal); err != nil || ok {
		t.Fatalf("a member's answer: %v %v", ok, err)
	}
	if d, err := f.users.Get(ctx, danaRow.ID); err != nil || d.CanCreateIdentities {
		t.Fatalf("a member's details: %+v %v", d, err)
	}

	// The administrator's own, and one made before makers were recorded.
	adminBot, _, err := f.auth.CreateIdentity(ctx, f.admin, "admins-bot", nil)
	if err != nil || adminBot.CreatedBy == nil || adminBot.CreatedBy.ID != f.admin.User.ID {
		t.Fatalf("the administrator's: %+v %v", adminBot, err)
	}
	old, err := f.st.CreateIdentity(ctx, "old-bot", "$h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, who := range []Caller{dana, erna} {
		if _, err := f.users.GrantInstancePrivilege(ctx, f.admin, InstancePrivilegeInput{
			SubjectType: "user", SubjectID: who.User.ID.String(),
			Permissions: json.RawMessage(`[{"subject": "identity", "action": ["create"]}]`),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if ok, err := f.auth.CanCreateIdentities(ctx, dana.Principal); err != nil || !ok {
		t.Fatalf("after the grant: %v %v", ok, err)
	}
	if d, err := f.users.Get(ctx, danaRow.ID); err != nil || !d.CanCreateIdentities || d.CanCreateProjects {
		t.Fatalf("details after the grant: %+v %v", d, err)
	}
	mine, _, err := f.auth.CreateIdentity(ctx, dana, "danas-bot", nil)
	if err != nil || mine.CreatedByID == nil || *mine.CreatedByID != danaRow.ID {
		t.Fatalf("granted: %+v %v", mine, err)
	}
	ernas, _, err := f.auth.CreateIdentity(ctx, erna, "ernas-bot", nil)
	if err != nil {
		t.Fatal(err)
	}

	// Dana manages hers and nothing else; the others are not found.
	list, err := f.auth.ListIdentities(ctx, dana, "", store.OwnerFilter{}, httpx.Page{Limit: 10})
	if err != nil || len(list.Rows) != 1 || list.Rows[0].ID != mine.ID || list.Total != 1 {
		t.Fatalf("dana's listing: %+v %v", list, err)
	}
	if list.Rows[0].CreatedBy == nil || list.Rows[0].CreatedBy.ID != danaRow.ID {
		t.Fatalf("the maker is not named: %+v", list.Rows[0])
	}
	name := "taken-over"
	for _, other := range []uuid.UUID{adminBot.ID, old.ID, ernas.ID} {
		if _, err := f.auth.GetIdentity(ctx, dana, other, store.OwnerFilter{}); !errors.Is(err, ErrIdentityNotFound) {
			t.Errorf("get %s: %v", other, err)
		}
		if _, err := f.auth.UpdateIdentity(ctx, dana, other, store.OwnerFilter{}, &name); !errors.Is(err, ErrIdentityNotFound) {
			t.Errorf("rename %s: %v", other, err)
		}
		if _, _, err := f.auth.RotateIdentitySecret(ctx, dana, other, store.OwnerFilter{}); !errors.Is(err, ErrIdentityNotFound) {
			t.Errorf("rotate %s: %v", other, err)
		}
		if err := f.auth.DeleteIdentity(ctx, dana, other, store.OwnerFilter{}); !errors.Is(err, ErrIdentityNotFound) {
			t.Errorf("delete %s: %v", other, err)
		}
	}
	if _, err := f.auth.UpdateIdentity(ctx, dana, mine.ID, store.OwnerFilter{}, &name); err != nil {
		t.Fatalf("renaming her own: %v", err)
	}
	if _, _, err := f.auth.RotateIdentitySecret(ctx, dana, mine.ID, store.OwnerFilter{}); err != nil {
		t.Fatalf("rotating her own: %v", err)
	}

	// The administrator manages every one, the unrecorded one included.
	all, err := f.auth.ListIdentities(ctx, f.admin, "", store.OwnerFilter{}, httpx.Page{Limit: 10})
	if err != nil || all.Total != 4 {
		t.Fatalf("the administrator's listing: %+v %v", all, err)
	}
	if got, err := f.auth.GetIdentity(ctx, f.admin, old.ID, store.OwnerFilter{}); err != nil || got.CreatedBy != nil {
		t.Fatalf("the unrecorded one: %+v %v", got, err)
	}
	if err := f.auth.DeleteIdentity(ctx, f.admin, mine.ID, store.OwnerFilter{}); err != nil {
		t.Fatalf("the administrator deleting dana's: %v", err)
	}
	if err := f.auth.DeleteIdentity(ctx, erna, ernas.ID, store.OwnerFilter{}); err != nil {
		t.Fatalf("erna deleting hers: %v", err)
	}
}

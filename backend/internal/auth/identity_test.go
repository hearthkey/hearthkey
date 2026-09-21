package auth

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

func adminCaller(t *testing.T, svc *Service) Caller {
	t.Helper()
	ctx := context.Background()
	_, sess, err := svc.Setup(ctx, "admin@example.com", "password1", "Ada", "Lovelace", testOrigin)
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
	svc, _ := newTestService(t)
	ctx := context.Background()
	admin := adminCaller(t, svc)

	jf, secret, err := svc.CreateIdentity(ctx, admin, " jellyfin ", model.AllowPatterns{"jellyfin/*", "shared/TZ"})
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
	if _, _, err := svc.CreateIdentity(ctx, admin, "bad", model.AllowPatterns{"no spaces"}); !errors.Is(err, model.ErrPatternInvalid) {
		t.Fatalf("bad pattern: %v", err)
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
	if err := svc.DeleteIdentity(ctx, c, jf.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("identity delete: %v", err)
	}

	// Patch: existing tokens see new patterns on their next request.
	pats := model.AllowPatterns{"homeassistant/*"}
	upd, err := svc.UpdateIdentity(ctx, admin, jf.ID, nil, &pats)
	if err != nil || len(upd.AllowPatterns) != 1 || upd.Name != "jellyfin" {
		t.Fatalf("update: %+v %v", upd, err)
	}
	if c, _ = svc.Authenticate(ctx, sess.Token); c.Identity.AllowPatterns[0] != "homeassistant/*" {
		t.Fatalf("token did not pick up new patterns: %v", c.Identity.AllowPatterns)
	}
	name := "Jellyfin Server"
	if upd, err = svc.UpdateIdentity(ctx, admin, jf.ID, &name, nil); err != nil || upd.Name != name || len(upd.AllowPatterns) != 1 {
		t.Fatalf("rename: %+v %v", upd, err)
	}
	if _, err := svc.UpdateIdentity(ctx, admin, uuid.New(), &name, nil); !errors.Is(err, ErrIdentityNotFound) {
		t.Fatalf("update missing: %v", err)
	}

	// Rotate: the old secret stops working, the token issued earlier survives.
	rot, secret2, err := svc.RotateIdentitySecret(ctx, admin, jf.ID)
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
	if err := svc.DeleteIdentity(ctx, admin, jf.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, sess.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("token survived delete: %v", err)
	}
	if err := svc.DeleteIdentity(ctx, admin, jf.ID); !errors.Is(err, ErrIdentityNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
	if list, _ := svc.ListIdentities(ctx); len(list) != 0 {
		t.Fatalf("list after delete: %+v", list)
	}
}

func TestIdentityLoginBackoff(t *testing.T) {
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
	if _, _, err := svc.Login(ctx, "admin@example.com", "password1", Origin{Addr: testAddr}); err != nil {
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
	jf, _, err := svc.CreateIdentity(ctx, admin, "jellyfin", model.AllowPatterns{"jellyfin/*"})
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

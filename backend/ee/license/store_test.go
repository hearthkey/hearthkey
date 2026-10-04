package license

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/crypto"
	"github.com/hearthkey/hearthkey/backend/internal/kms"
	"github.com/hearthkey/hearthkey/backend/internal/license"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

// The same life against the real store and key ring: the key sealed under the
// data key and bound to this instance's id, the lease and the check-in in
// instance_settings, all read back by a restart, and all gone on removal.
func TestAgainstTheDatabase(t *testing.T) {
	pool := testdb.Open(t)
	st := store.New(pool)
	ctx := context.Background()
	root, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	ring, err := kms.Load(ctx, st, root, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t)
	open := func() *Client {
		c := New(Options{
			Settings: st, Sealer: ring, Counter: st, Audit: h.sink,
			ServiceURL: h.svc.URL, ServerVersion: "1.2.3",
			TrustedKeys: []ed25519.PublicKey{h.pub}, HTTPClient: h.svc.Client(),
			Now: func() time.Time { return h.now },
		})
		if err := c.Load(ctx); err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := open()
	if _, err := c.Install(ctx, admin, "hk_good"); err != nil {
		t.Fatal(err)
	}
	instance, err := st.InstanceID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if h.svc.last()["instanceId"] != instance.String() {
		t.Fatalf("checked in as %v, the instance is %s", h.svc.last()["instanceId"], instance)
	}
	raw, err := st.GetInstanceSetting(ctx, store.LicenseKeySetting)
	if err != nil || bytes.Contains(raw, []byte("hk_good")) {
		t.Fatalf("stored key %q %v", raw, err)
	}
	for _, key := range []string{store.LicenseLeaseSetting, store.LicenseLastCheckInSetting} {
		if _, err := st.GetInstanceSetting(ctx, key); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}

	again := open()
	if s, err := again.Status(ctx); err != nil || s.State != license.StateLicensed || !again.OrganizationsEnabled() {
		t.Fatalf("after a restart: %+v %v", s, err)
	}
	if _, err := again.Remove(ctx, admin); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{store.LicenseKeySetting, store.LicenseLeaseSetting, store.LicenseLastCheckInSetting} {
		if _, err := st.GetInstanceSetting(ctx, key); err == nil {
			t.Fatalf("%s survived removal", key)
		}
	}
}

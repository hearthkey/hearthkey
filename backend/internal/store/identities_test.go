package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
)

func TestIdentityCRUD(t *testing.T) {
	st := New(testdb.Open(t))
	ctx := context.Background()

	list, _, err := rowsOf(st.ListIdentities(ctx, "", PageQuery{Limit: 100}))
	if err != nil || len(list) != 0 {
		t.Fatalf("empty list: %v %v", list, err)
	}

	jf, err := st.CreateIdentity(ctx, "jellyfin", "$h1")
	if err != nil {
		t.Fatal(err)
	}
	if jf.Name != "jellyfin" || jf.ClientID == uuid.Nil || jf.ClientSecretHash != "$h1" || jf.LastLoginAt != nil {
		t.Fatalf("created %+v", jf)
	}
	if _, err := st.CreateIdentity(ctx, "jellyfin", "$h2"); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate name: %v", err)
	}
	ha, err := st.CreateIdentity(ctx, "homeassistant", "$h3")
	if err != nil {
		t.Fatal(err)
	}
	if ha.ClientID == jf.ClientID {
		t.Fatalf("second identity %+v", ha)
	}

	got, err := st.GetIdentityByClientID(ctx, jf.ClientID)
	if err != nil || got.ID != jf.ID {
		t.Fatalf("by client id: %+v %v", got, err)
	}
	if _, err := st.GetIdentityByClientID(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown client id: %v", err)
	}
	list, _, err = rowsOf(st.ListIdentities(ctx, "", PageQuery{Limit: 100}))
	if err != nil || len(list) != 2 || list[0].Name != "homeassistant" || list[1].Name != "jellyfin" {
		t.Fatalf("list: %+v %v", list, err)
	}

	// A rename leaves everything else alone; a nil name changes nothing.
	name := "jellyfin-2"
	upd, err := st.UpdateIdentity(ctx, jf.ID, &name)
	if err != nil || upd.Name != name || upd.ClientID != jf.ClientID {
		t.Fatalf("rename: %+v %v", upd, err)
	}
	if upd, err = st.UpdateIdentity(ctx, jf.ID, nil); err != nil || upd.Name != name {
		t.Fatalf("no field named: %+v %v", upd, err)
	}
	if _, err := st.UpdateIdentity(ctx, jf.ID, &ha.Name); !errors.Is(err, ErrConflict) {
		t.Fatalf("rename onto taken name: %v", err)
	}
	if _, err := st.UpdateIdentity(ctx, uuid.New(), &name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing: %v", err)
	}

	rot, err := st.UpdateIdentitySecret(ctx, jf.ID, "$h9")
	if err != nil || rot.ClientSecretHash != "$h9" || rot.ClientID != jf.ClientID {
		t.Fatalf("rotate: %+v %v", rot, err)
	}
	if _, err := st.UpdateIdentitySecret(ctx, uuid.New(), "$x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rotate missing: %v", err)
	}
	at := time.Now().Truncate(time.Millisecond)
	if err := st.TouchIdentityLogin(ctx, jf.ID, at); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.GetIdentity(ctx, jf.ID); got.LastLoginAt == nil || !got.LastLoginAt.Equal(at) {
		t.Fatalf("last login %v", got.LastLoginAt)
	}

	// Delete revokes the identity's live tokens and leaves other principals alone.
	p := model.Principal{Type: model.PrincipalIdentity, ID: jf.ID}
	live, _ := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: []byte("11111111111111111111111111111111"),
		Principal: p, Kind: model.TokenIdentity, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)})
	_, _ = st.InsertAccessToken(ctx, NewAccessToken{TokenHash: []byte("22222222222222222222222222222222"),
		Principal: model.Principal{Type: model.PrincipalIdentity, ID: ha.ID}, Kind: model.TokenIdentity,
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)})
	revoked, err := st.DeleteIdentity(ctx, jf.ID, time.Now())
	if err != nil || revoked != 1 {
		t.Fatalf("delete: revoked %d, %v", revoked, err)
	}
	if tok, _ := st.GetAccessTokenByHash(ctx, live.TokenHash); tok.RevokedAt == nil {
		t.Fatal("token survived its identity")
	}
	if _, err := st.GetIdentity(ctx, jf.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	if _, err := st.DeleteIdentity(ctx, jf.ID, time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
	if list, _, _ = rowsOf(st.ListIdentities(ctx, "", PageQuery{Limit: 100})); len(list) != 1 || list[0].ID != ha.ID {
		t.Fatalf("list after delete: %+v", list)
	}
}

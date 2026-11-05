package store

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

func TestCounts(t *testing.T) {
	t.Parallel()
	st := New(testdb.Open(t))
	ctx := context.Background()
	now := time.Now()

	if n, err := st.CountIdentities(ctx); err != nil || n != 0 {
		t.Fatalf("identities: %d %v", n, err)
	}
	live, err := st.CountLiveTokens(ctx, now)
	if err != nil || live[model.PrincipalUser] != 0 || live[model.PrincipalIdentity] != 0 || len(live) != 2 {
		t.Fatalf("empty: %v %v", live, err)
	}

	u, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	jf, err := st.CreateIdentity(ctx, "jellyfin", "$h", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	user := model.Principal{Type: model.PrincipalUser, ID: u.ID}
	ident := model.Principal{Type: model.PrincipalIdentity, ID: jf.ID}
	for i, tc := range []struct {
		p       model.Principal
		expires time.Time
		revoke  bool
	}{
		{user, now.Add(time.Hour), false},
		{user, now.Add(time.Hour), false},
		{user, now.Add(-time.Minute), false}, // expired
		{user, now.Add(time.Hour), true},     // revoked
		{ident, now.Add(time.Hour), false},
	} {
		kind := model.TokenBrowser
		if tc.p.Type == model.PrincipalIdentity {
			kind = model.TokenIdentity
		}
		tok, err := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hashOf(string(rune('a' + i))),
			Principal: tc.p, Kind: kind, CreatedAt: time.Now(), ExpiresAt: tc.expires})
		if err != nil {
			t.Fatal(err)
		}
		if tc.revoke {
			if err := st.RevokeAccessToken(ctx, tok.ID, now); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n, err := st.CountIdentities(ctx); err != nil || n != 1 {
		t.Fatalf("identities: %d %v", n, err)
	}
	live, err = st.CountLiveTokens(ctx, now)
	if err != nil || live[model.PrincipalUser] != 2 || live[model.PrincipalIdentity] != 1 {
		t.Fatalf("live: %v %v", live, err)
	}
	if _, _, err := st.DeleteIdentity(ctx, jf.ID, IdentityFilter{}, now); err != nil {
		t.Fatal(err)
	}
	live, _ = st.CountLiveTokens(ctx, now)
	if live[model.PrincipalIdentity] != 0 {
		t.Fatalf("after delete: %v", live)
	}
	_ = uuid.Nil
}

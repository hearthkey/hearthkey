package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/testdb"
)

func hashOf(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func TestAccessTokens(t *testing.T) {
	st := New(testdb.Open(t))
	ctx := context.Background()
	u, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	p := model.Principal{Type: model.PrincipalUser, ID: u.ID}
	expires := time.Now().Add(time.Hour).Truncate(time.Microsecond)

	tok, err := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hashOf("t1"), Principal: p, Kind: model.TokenBrowser, CreatedAt: time.Now(), ExpiresAt: expires})
	if err != nil {
		t.Fatal(err)
	}
	if tok.Principal != p || !tok.ExpiresAt.Equal(expires) || tok.LastUsedAt != nil || tok.RevokedAt != nil {
		t.Fatalf("token %+v", tok)
	}
	if _, err := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hashOf("t1"), Principal: p, Kind: model.TokenBrowser, CreatedAt: time.Now(), ExpiresAt: expires}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate hash: %v", err)
	}
	if _, err := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: []byte("short"), Principal: p, Kind: model.TokenBrowser, CreatedAt: time.Now(), ExpiresAt: expires}); err == nil {
		t.Fatal("31-byte hash accepted")
	}

	got, err := st.GetAccessTokenByHash(ctx, hashOf("t1"))
	if err != nil || got.ID != tok.ID {
		t.Fatalf("by hash: %+v %v", got, err)
	}
	if _, err := st.GetAccessTokenByHash(ctx, hashOf("nope")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}

	gotTok, gotUser, gotIdentity, err := st.GetCaller(ctx, hashOf("t1"))
	if err != nil || gotTok.ID != tok.ID || gotUser == nil || gotUser.ID != u.ID || gotIdentity != nil {
		t.Fatalf("caller: %+v %+v %+v %v", gotTok, gotUser, gotIdentity, err)
	}
	orphan, _ := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hashOf("orphan"),
		Principal: model.Principal{Type: model.PrincipalIdentity, ID: uuid.New()}, Kind: model.TokenIdentity, CreatedAt: time.Now(), ExpiresAt: expires})
	if _, _, _, err := st.GetCaller(ctx, orphan.TokenHash); !errors.Is(err, ErrNotFound) {
		t.Fatalf("orphan caller: %v", err)
	}

	used := time.Now().Truncate(time.Microsecond)
	if err := st.TouchAccessToken(ctx, tok.ID, used, used.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetAccessTokenByHash(ctx, hashOf("t1"))
	if got.LastUsedAt == nil || !got.LastUsedAt.Equal(used) || !got.ExpiresAt.Equal(used.Add(2*time.Hour)) {
		t.Fatalf("after touch: %+v", got)
	}

	t2, _ := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hashOf("t2"), Principal: p, Kind: model.TokenBrowser, CreatedAt: time.Now(), ExpiresAt: expires})
	t3, _ := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hashOf("t3"), Principal: p, Kind: model.TokenBrowser, CreatedAt: time.Now(), ExpiresAt: expires})
	n, err := st.RevokePrincipalTokens(ctx, p, tok.ID, time.Now())
	if err != nil || n != 2 {
		t.Fatalf("revoked %d %v", n, err)
	}
	for _, id := range []uuid.UUID{t2.ID, t3.ID} {
		got, _ := st.GetAccessTokenByHash(ctx, hashOf(map[uuid.UUID]string{t2.ID: "t2", t3.ID: "t3"}[id]))
		if got.RevokedAt == nil || got.Usable(time.Now()) {
			t.Fatalf("token %s not revoked", id)
		}
	}
	got, _ = st.GetAccessTokenByHash(ctx, hashOf("t1"))
	if got.RevokedAt != nil {
		t.Fatal("kept token was revoked")
	}
	if err := st.RevokeAccessToken(ctx, tok.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetAccessTokenByHash(ctx, hashOf("t1"))
	if got.RevokedAt == nil {
		t.Fatal("not revoked")
	}
	if err := st.RevokeAccessToken(ctx, tok.ID, time.Now()); err != nil {
		t.Fatalf("second revoke: %v", err)
	}
}

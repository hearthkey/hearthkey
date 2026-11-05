package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

func hashOf(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func TestAccessTokens(t *testing.T) {
	t.Parallel()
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

// The session list is one person's live tokens and nothing else, and
// revoking one is scoped to its owner, so a token id says nothing about
// whose it is.
func TestUserSessions(t *testing.T) {
	t.Parallel()
	st := New(testdb.Open(t))
	ctx := context.Background()
	admin, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Microsecond)
	p := model.Principal{Type: model.PrincipalUser, ID: admin.ID}
	live, err := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hashOf("live"), Principal: p,
		Kind: model.TokenCLI, Label: "erik@thinkpad", UserAgent: "hk/1.0", CreatedFrom: "10.0.0.23",
		CreatedAt: now, ExpiresAt: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	expired, _ := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hashOf("expired"), Principal: p,
		Kind: model.TokenBrowser, CreatedAt: now.Add(-2 * time.Hour), ExpiresAt: now.Add(-time.Hour)})
	revoked, _ := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hashOf("revoked"), Principal: p,
		Kind: model.TokenBrowser, CreatedAt: now, ExpiresAt: now.Add(time.Hour)})
	if err := st.RevokeAccessToken(ctx, revoked.ID, now); err != nil {
		t.Fatal(err)
	}
	// Somebody else's, and an identity's, are not this person's sessions.
	_, _ = st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hashOf("dana"), Kind: model.TokenBrowser,
		Principal: model.Principal{Type: model.PrincipalUser, ID: dana.ID}, CreatedAt: now, ExpiresAt: now.Add(time.Hour)})
	_, _ = st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hashOf("identity"), Kind: model.TokenIdentity,
		Principal: model.Principal{Type: model.PrincipalIdentity, ID: admin.ID}, CreatedAt: now, ExpiresAt: now.Add(time.Hour)})

	sessions, err := st.ListUserSessions(ctx, admin.ID, now)
	if err != nil || len(sessions) != 1 || sessions[0].ID != live.ID {
		t.Fatalf("sessions %+v %v", sessions, err)
	}
	if got := sessions[0]; got.Kind != model.TokenCLI || got.Label != "erik@thinkpad" ||
		got.UserAgent != "hk/1.0" || got.CreatedFrom != "10.0.0.23" {
		t.Fatalf("session %+v", got)
	}

	// Another person's token, an expired one, one already revoked and an id
	// that never existed are one answer.
	for _, id := range []uuid.UUID{expired.ID, revoked.ID, uuid.New()} {
		if err := st.RevokeUserAccessToken(ctx, admin.ID, id, now); !errors.Is(err, ErrNotFound) {
			t.Fatalf("revoke %s: %v", id, err)
		}
	}
	if err := st.RevokeUserAccessToken(ctx, dana.ID, live.ID, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else's revoke went through: %v", err)
	}
	if err := st.RevokeUserAccessToken(ctx, admin.ID, live.ID, now); err != nil {
		t.Fatal(err)
	}
	sessions, err = st.ListUserSessions(ctx, admin.ID, now)
	if err != nil || len(sessions) != 0 {
		t.Fatalf("%d sessions after revoking the only one (%v)", len(sessions), err)
	}
}

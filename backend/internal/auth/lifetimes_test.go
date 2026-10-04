package auth

import (
	"testing"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// A cap only shortens; a session is issued and extended within the shorter
// idle and absolute lifetimes, counted from its own creation (a CLI session's
// being its approver's); a machine token lives its shorter life from creation;
// and a token is judged by the limits in force now, not those it was issued
// under.
func TestLifetimes(t *testing.T) {
	hour, day := time.Hour, 24*time.Hour
	if got := shorter(SessionTTL, &day); got != SessionTTL {
		t.Fatalf("a longer cap lengthened: %s", got)
	}
	if got := shorter(SessionTTL, nil); got != SessionTTL {
		t.Fatalf("no cap: %s", got)
	}
	l := lifetimes{idle: 10 * time.Minute, max: 8 * hour, token: 5 * time.Minute}
	now := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)

	if got := l.issueExpiry(model.TokenBrowser, now, now, now.Add(SessionTTL)); !got.Equal(now.Add(10 * time.Minute)) {
		t.Fatalf("a browser session: %s", got)
	}
	approver := now.Add(-(8*hour - time.Minute))
	if got := l.issueExpiry(model.TokenCLI, approver, now, now.Add(SessionTTL)); !got.Equal(approver.Add(8 * hour)) {
		t.Fatalf("a CLI session past its approver's limit: %s", got)
	}
	if got := l.issueExpiry(model.TokenIdentity, now, now, now.Add(IdentityTokenTTL)); !got.Equal(now.Add(5 * time.Minute)) {
		t.Fatalf("a machine token: %s", got)
	}
	if got := instanceLifetimes().issueExpiry(model.TokenBrowser, now, now, now.Add(SessionTTL)); !got.Equal(now.Add(SessionTTL)) {
		t.Fatalf("the instance's own: %s", got)
	}

	person := model.Principal{Type: model.PrincipalUser}
	used := now.Add(-9 * time.Minute)
	for _, tc := range []struct {
		name string
		tok  model.AccessToken
		want bool
	}{
		{"used a moment ago", model.AccessToken{Principal: person, CreatedAt: now.Add(-hour), LastUsedAt: &used}, true},
		{"never used and older than idle", model.AccessToken{Principal: person, CreatedAt: now.Add(-11 * time.Minute)}, false},
		{"past the absolute limit", model.AccessToken{Principal: person, CreatedAt: now.Add(-9 * hour), LastUsedAt: &used}, false},
		{"a young machine token", model.AccessToken{Principal: model.Principal{Type: model.PrincipalIdentity}, CreatedAt: now.Add(-4 * time.Minute)}, true},
		{"an old machine token", model.AccessToken{Principal: model.Principal{Type: model.PrincipalIdentity}, CreatedAt: now.Add(-6 * time.Minute)}, false},
	} {
		if got := l.allows(tc.tok, now); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

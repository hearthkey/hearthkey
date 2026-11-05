package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

func TestUsers(t *testing.T) {
	t.Parallel()
	st := New(testdb.Open(t))
	ctx := context.Background()

	n, err := st.CountUsers(ctx)
	if err != nil || n != 0 {
		t.Fatalf("count %d %v", n, err)
	}
	u, err := st.CreateFirstUser(ctx, "admin@example.com", "$hash", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if u.ID == uuid.Nil || u.Email != "admin@example.com" || passwordHash(u) != "$hash" || u.FirstName != "Ada" || u.LastName != "Lovelace" || u.DisplayName != "" || u.CreatedAt.IsZero() {
		t.Fatalf("user %+v", u)
	}
	// Setup makes an instance administrator; a fresh database gets its
	// membership here rather than from the migration.
	if role, err := st.InstanceRole(ctx, u.ID, time.Now()); err != nil || role != "admin" {
		t.Fatalf("instance role %q %v", role, err)
	}
	if u.Status != model.UserActive || u.LastLoginAt != nil || u.InvitedBy != nil || u.DisabledAt != nil {
		t.Fatalf("lifecycle fields %+v", u)
	}
	if _, err := st.CreateFirstUser(ctx, "second@example.com", "$hash", "B", "C", "admin"); !errors.Is(err, ErrConflict) {
		t.Fatalf("second: %v", err)
	}
	if n, _ := st.CountUsers(ctx); n != 1 {
		t.Fatalf("count %d", n)
	}

	got, err := st.GetUserByEmail(ctx, "admin@example.com")
	if err != nil || got.ID != u.ID {
		t.Fatalf("by email: %+v %v", got, err)
	}
	if _, err := st.GetUserByEmail(ctx, "nobody@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing email: %v", err)
	}
	if _, err := st.GetUser(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing id: %v", err)
	}

	if err := st.UpdateUserPassword(ctx, u.ID, "$hash2", time.Now()); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetUser(ctx, u.ID)
	if passwordHash(got) != "$hash2" || !got.UpdatedAt.After(u.UpdatedAt) {
		t.Fatalf("after update: %+v", got)
	}
	if err := st.UpdateUserPassword(ctx, uuid.New(), "$x", time.Now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing: %v", err)
	}
}

// passwordHash reads the stored hash, or "" when the row has none.
func passwordHash(u model.User) string {
	if u.PasswordHash == nil {
		return ""
	}
	return *u.PasswordHash
}

// The lifecycle a person moves through: invited with no password, active
// once they accept, disabled and enabled again, and anonymised by a delete.
func TestUserLifecycle(t *testing.T) {
	t.Parallel()
	st := New(testdb.Open(t))
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)

	admin, err := st.CreateFirstUser(ctx, "admin@example.com", "$hash", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	dana, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if dana.Status != model.UserInvited || dana.PasswordHash != nil || dana.InvitedBy == nil || *dana.InvitedBy != admin.ID {
		t.Fatalf("invited %+v", dana)
	}
	if _, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", admin.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("second invitation to the same address: %v", err)
	}
	if role, _ := st.InstanceRole(ctx, dana.ID, time.Now()); role != "member" {
		t.Fatalf("invited role %q", role)
	}

	// Accepting sets the names, the first password and the status, once.
	active, err := st.ActivateUser(ctx, dana.ID, "Dana", "Okafor", "$dana", now)
	if err != nil {
		t.Fatal(err)
	}
	if active.Status != model.UserActive || passwordHash(active) != "$dana" || active.LastLoginAt == nil {
		t.Fatalf("activated %+v", active)
	}
	if _, err := st.ActivateUser(ctx, dana.ID, "Again", "Nope", "$x", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second activation: %v", err)
	}

	// Disabling revokes the tokens of that user and nobody else's.
	danaTok, err := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hash32(1),
		Principal: model.Principal{Type: model.PrincipalUser, ID: dana.ID}, Kind: model.TokenBrowser, CreatedAt: now, ExpiresAt: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	adminTok, err := st.InsertAccessToken(ctx, NewAccessToken{TokenHash: hash32(2),
		Principal: model.Principal{Type: model.PrincipalUser, ID: admin.ID}, Kind: model.TokenBrowser, CreatedAt: now, ExpiresAt: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DisableUser(ctx, dana.ID, now); err != nil {
		t.Fatal(err)
	}
	if tok, _ := st.GetAccessTokenByHash(ctx, hash32(1)); tok.RevokedAt == nil {
		t.Fatalf("token %s survived the disable", danaTok.ID)
	}
	if tok, _ := st.GetAccessTokenByHash(ctx, hash32(2)); tok.RevokedAt != nil {
		t.Fatalf("token %s of another user was revoked", adminTok.ID)
	}

	// Enabling restores an accepted account to active, and one that never
	// accepted to invited, because there is still no password.
	back, err := st.EnableUser(ctx, dana.ID)
	if err != nil || back.Status != model.UserActive || back.DisabledAt != nil {
		t.Fatalf("enable: %+v %v", back, err)
	}
	erik, err := st.CreateInvitedUser(ctx, "erik@example.com", "member", admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DisableUser(ctx, erik.ID, now); err != nil {
		t.Fatal(err)
	}
	if again, err := st.EnableUser(ctx, erik.ID); err != nil || again.Status != model.UserInvited {
		t.Fatalf("enable an invited user: %+v %v", again, err)
	}

	// Deleting anonymises in place: the row stays for the history that
	// points at it, everything identifying goes — a half-finished sign-in
	// with it, once, through the same helper every other revocation uses.
	if _, err := st.CreateAuthChallenge(ctx, NewAuthChallenge{
		UserID: &dana.ID, Purpose: model.ChallengeMFALogin, SecretHash: hash32(3), ExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.AnonymiseUser(ctx, dana.ID, "deleted-1@users.invalid", now); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetLiveAuthChallenge(ctx, hash32(3), model.ChallengeMFALogin, 5, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("challenge survived the delete: %v", err)
	}
	gone, err := st.GetUser(ctx, dana.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gone.Email != "deleted-1@users.invalid" || gone.FirstName != "" || gone.LastName != "" ||
		gone.PasswordHash != nil || gone.Status != model.UserDisabled {
		t.Fatalf("anonymised %+v", gone)
	}
	if role, _ := st.InstanceRole(ctx, dana.ID, time.Now()); role != "" {
		t.Fatalf("memberships survived the delete: %q", role)
	}
	if err := st.AnonymiseUser(ctx, uuid.New(), "deleted-2@users.invalid", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("anonymise missing: %v", err)
	}
}

// The listing filters and pages, and the directory search matches a name
// prefix or an exact address.
func TestListAndSearchUsers(t *testing.T) {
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
	if _, err := st.ActivateUser(ctx, dana.ID, "Dana", "Okafor", "$d", time.Now()); err != nil {
		t.Fatal(err)
	}
	erik, err := st.CreateInvitedUser(ctx, "erik@example.com", "member", admin.ID)
	if err != nil {
		t.Fatal(err)
	}

	all, _, err := rowsOf(st.ListUsers(ctx, UserFilter{}, PageQuery{Limit: 10}, time.Now()))
	if err != nil || len(all) != 3 {
		t.Fatalf("list: %d %v", len(all), err)
	}
	if all[0].Email != "admin@example.com" || all[0].InstanceRole != "admin" {
		t.Fatalf("first row %+v", all[0])
	}
	if all[2].Email != "erik@example.com" || all[2].InviteExpiresAt != nil {
		t.Fatalf("no invitation issued yet: %+v", all[2])
	}

	// The cursor key is the email, so a page resumes after it.
	page, _, err := rowsOf(st.ListUsers(ctx, UserFilter{}, PageQuery{After: UserCursorKey(all[0]), Limit: 10}, time.Now()))
	if err != nil || len(page) != 2 || page[0].Email != "dana@example.com" {
		t.Fatalf("second page: %+v %v", page, err)
	}

	for _, tc := range []struct {
		name   string
		filter UserFilter
		want   int
	}{
		{"status", UserFilter{Status: model.UserInvited}, 1},
		{"role", UserFilter{Role: "admin"}, 1},
		{"search by email", UserFilter{Search: "DANA@"}, 1},
		{"search by name", UserFilter{Search: "okaf"}, 1},
		{"search matches nothing", UserFilter{Search: "%"}, 0},
	} {
		got, _, err := rowsOf(st.ListUsers(ctx, tc.filter, PageQuery{Limit: 10}, time.Now()))
		if err != nil || len(got) != tc.want {
			t.Errorf("%s: %d rows, want %d (%v)", tc.name, len(got), tc.want, err)
		}
	}

	// An outstanding invitation shows its expiry; a used one does not.
	if _, err := st.IssueActionToken(ctx, NewActionToken{
		UserID: erik.ID, Purpose: model.PurposeInvite, TokenHash: hash32(9),
		ExpiresAt: time.Now().Add(time.Hour), CreatedBy: &admin.ID,
	}); err != nil {
		t.Fatal(err)
	}
	row, err := st.GetUserWithRole(ctx, erik.ID, time.Now())
	if err != nil || row.InviteExpiresAt == nil {
		t.Fatalf("invite expiry: %+v %v", row, err)
	}

	found, err := st.SearchUsers(ctx, "Dan", 10, time.Now(), DirectoryScope{Everyone: true})
	if err != nil || len(found) != 1 || found[0].ID != dana.ID {
		t.Fatalf("search by prefix: %+v %v", found, err)
	}
	if found, _ := st.SearchUsers(ctx, "ADMIN@example.com", 10, time.Now(), DirectoryScope{Everyone: true}); len(found) != 1 {
		t.Fatalf("search by exact address: %+v", found)
	}
	if found, _ := st.SearchUsers(ctx, "okafor@example.com", 10, time.Now(), DirectoryScope{Everyone: true}); len(found) != 0 {
		t.Fatalf("search must not match a partial address: %+v", found)
	}
}

// Action tokens are single use, and a new one for the same purpose voids the
// one it replaces.
func TestActionTokens(t *testing.T) {
	t.Parallel()
	st := New(testdb.Open(t))
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)

	admin, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	first, err := st.IssueActionToken(ctx, NewActionToken{
		UserID: admin.ID, Purpose: model.PurposePasswordReset, TokenHash: hash32(1),
		ExpiresAt: now.Add(time.Hour), CreatedBy: &admin.ID,
	})
	if err != nil || first.UsedAt != nil {
		t.Fatalf("issue: %+v %v", first, err)
	}
	// A second token for the same purpose replaces the first.
	if _, err := st.IssueActionToken(ctx, NewActionToken{
		UserID: admin.ID, Purpose: model.PurposePasswordReset, TokenHash: hash32(2), ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ConsumeActionToken(ctx, hash32(1), model.PurposePasswordReset, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("superseded token: %v", err)
	}
	// Another purpose for the same user is a row of its own.
	if _, err := st.IssueActionToken(ctx, NewActionToken{
		UserID: admin.ID, Purpose: model.PurposeInvite, TokenHash: hash32(3), ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := st.GetLiveActionToken(ctx, hash32(2), model.PurposePasswordReset, now); err != nil {
		t.Fatalf("live token: %v", err)
	}
	if _, err := st.GetLiveActionToken(ctx, hash32(2), model.PurposeInvite, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a token of one purpose must not answer for another: %v", err)
	}
	used, err := st.ConsumeActionToken(ctx, hash32(2), model.PurposePasswordReset, now)
	if err != nil || used.UsedAt == nil {
		t.Fatalf("consume: %+v %v", used, err)
	}
	if _, err := st.ConsumeActionToken(ctx, hash32(2), model.PurposePasswordReset, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second use: %v", err)
	}
	// An expired token resolves for nobody either.
	if _, err := st.IssueActionToken(ctx, NewActionToken{
		UserID: admin.ID, Purpose: model.PurposePasswordReset, TokenHash: hash32(4), ExpiresAt: now.Add(-time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ConsumeActionToken(ctx, hash32(4), model.PurposePasswordReset, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired token: %v", err)
	}
}

// The instance role is one membership with a NULL project, and the guard
// counts the active administrators who are left.
func TestInstanceRoles(t *testing.T) {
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
	if n, err := st.CountActiveUsersWithInstanceRole(ctx, "admin", uuid.Nil, time.Now()); err != nil || n != 1 {
		t.Fatalf("admins: %d %v", n, err)
	}
	if n, _ := st.CountActiveUsersWithInstanceRole(ctx, "admin", admin.ID, time.Now()); n != 0 {
		t.Fatalf("the last admin must not be counted past themselves: %d", n)
	}
	// An invited administrator is not an active one.
	if err := st.SetInstanceRole(ctx, dana.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	if n, _ := st.CountActiveUsersWithInstanceRole(ctx, "admin", admin.ID, time.Now()); n != 0 {
		t.Fatalf("an invited admin was counted: %d", n)
	}
	if _, err := st.ActivateUser(ctx, dana.ID, "Dana", "Okafor", "$d", time.Now()); err != nil {
		t.Fatal(err)
	}
	if n, _ := st.CountActiveUsersWithInstanceRole(ctx, "admin", admin.ID, time.Now()); n != 1 {
		t.Fatalf("a second admin: %d", n)
	}
	// Setting a role replaces the one the membership carried.
	if err := st.SetInstanceRole(ctx, dana.ID, "member"); err != nil {
		t.Fatal(err)
	}
	if role, _ := st.InstanceRole(ctx, dana.ID, time.Now()); role != "member" {
		t.Fatalf("role after change: %q", role)
	}
	if n, _ := st.CountActiveUsersWithInstanceRole(ctx, "admin", uuid.Nil, time.Now()); n != 1 {
		t.Fatalf("admins after the demotion: %d", n)
	}
}

// A temporary assignment is judged against the moment the caller passes in,
// not the database's clock, so that one request sees one moment wherever it
// asks. The window is written by hand here rather than through a grant.
func TestATemporaryInstanceRoleIsJudgedAgainstTheMomentPassedIn(t *testing.T) {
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
	if _, err := st.ActivateUser(ctx, dana.ID, "Dana", "Okafor", "$d", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.SetInstanceRole(ctx, dana.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	start, end := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	if _, err := st.pool.Exec(ctx,
		"UPDATE membership_roles mr SET is_temporary = true, temporary_mode = 'relative', temporary_range = '2h', "+
			"temporary_access_start_time = $2, temporary_access_end_time = $3 "+
			"FROM memberships m WHERE m.id = mr.membership_id AND m.user_id = $1 AND m.project_id IS NULL",
		dana.ID, start, end); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		at     time.Time
		want   string
		admins int
	}{
		{"inside the window", time.Now(), "admin", 1},
		{"before it", start.Add(-time.Minute), "", 0},
		{"after it", end.Add(time.Minute), "", 0},
	} {
		role, err := st.InstanceRole(ctx, dana.ID, tc.at)
		if err != nil || role != tc.want {
			t.Errorf("%s: role %q, want %q (%v)", tc.name, role, tc.want, err)
		}
		n, err := st.CountActiveUsersWithInstanceRole(ctx, "admin", admin.ID, tc.at)
		if err != nil || n != tc.admins {
			t.Errorf("%s: %d admins, want %d (%v)", tc.name, n, tc.admins, err)
		}
		row, err := st.GetUserWithRole(ctx, dana.ID, tc.at)
		if err != nil || row.InstanceRole != tc.want {
			t.Errorf("%s: user row role %q, want %q (%v)", tc.name, row.InstanceRole, tc.want, err)
		}
	}
}

// hash32 is a distinct 32-byte token hash for the tests.
func hash32(b byte) []byte {
	h := make([]byte, 32)
	h[0] = b
	return h
}

// Setup is a one-shot operation even under concurrent calls.
func TestCreateFirstUserRace(t *testing.T) {
	t.Parallel()
	st := New(testdb.Open(t))
	ctx := context.Background()
	var wg sync.WaitGroup
	var mu sync.Mutex
	created := 0
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := st.CreateFirstUser(ctx, fmt.Sprintf("user%d@example.com", i), "$h", "Ada", "Lovelace", "admin")
			if err == nil {
				mu.Lock()
				created++
				mu.Unlock()
			} else if !errors.Is(err, ErrConflict) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if created != 1 {
		t.Fatalf("created %d users", created)
	}
}

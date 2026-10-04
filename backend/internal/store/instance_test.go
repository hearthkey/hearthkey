package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

// The instance id is written once by the first migration and never changes;
// a setting nobody has written is absent rather than empty.
func TestInstanceIDAndSettings(t *testing.T) {
	st := New(testdb.Open(t))
	ctx := context.Background()

	id, err := st.InstanceID(ctx)
	if err != nil || id == uuid.Nil {
		t.Fatalf("instance id %v %v", id, err)
	}
	if again, err := st.InstanceID(ctx); err != nil || again != id {
		t.Fatalf("instance id moved: %v %v", again, err)
	}

	if _, err := st.GetInstanceSetting(ctx, "requireMfa"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unset setting: %v", err)
	}
	if err := st.SetInstanceSetting(ctx, "requireMfa", []byte(`"admins"`)); err != nil {
		t.Fatal(err)
	}
	raw, err := st.GetInstanceSetting(ctx, "requireMfa")
	if err != nil || string(raw) != `"admins"` {
		t.Fatalf("setting %q %v", raw, err)
	}
	// Writing again replaces rather than adds: the key is the primary key.
	if err := st.SetInstanceSetting(ctx, "requireMfa", []byte(`"everyone"`)); err != nil {
		t.Fatal(err)
	}
	raw, err = st.GetInstanceSetting(ctx, "requireMfa")
	if err != nil || string(raw) != `"everyone"` {
		t.Fatalf("setting %q %v", raw, err)
	}
	// The id is a setting like any other and was not disturbed by the writes.
	if again, err := st.InstanceID(ctx); err != nil || again != id {
		t.Fatalf("instance id after writes: %v %v", again, err)
	}

	// A setting of several rows goes at once, and a row that was never
	// written is no error.
	for _, key := range []string{LicenseKeySetting, LicenseLeaseSetting} {
		if err := st.SetInstanceSetting(ctx, key, []byte(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.DeleteInstanceSettings(ctx, LicenseKeySetting, LicenseLeaseSetting, LicenseLastCheckInSetting); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{LicenseKeySetting, LicenseLeaseSetting, LicenseLastCheckInSetting} {
		if _, err := st.GetInstanceSetting(ctx, key); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s after delete: %v", key, err)
		}
	}
	if raw, err := st.GetInstanceSetting(ctx, "requireMfa"); err != nil || string(raw) != `"everyone"` {
		t.Fatalf("a setting not named was deleted: %q %v", raw, err)
	}
}

// Who would be asked to set a second step up: active people with no confirmed
// authenticator and no passkey, optionally narrowed to one instance role.
func TestCountUsersWithoutMFA(t *testing.T) {
	st := New(testdb.Open(t))
	ctx := context.Background()
	now := time.Now()

	admin, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	withTOTP := activeUser(t, st, admin.ID, "totp@example.com", "member")
	withPasskey := activeUser(t, st, admin.ID, "passkey@example.com", "member")
	pending := activeUser(t, st, admin.ID, "pending@example.com", "member")
	activeUser(t, st, admin.ID, "bare@example.com", "admin")
	disabled := activeUser(t, st, admin.ID, "disabled@example.com", "member")
	if _, err := st.CreateInvitedUser(ctx, "invited@example.com", "member", admin.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DisableUser(ctx, disabled.ID, now); err != nil {
		t.Fatal(err)
	}

	if _, err := st.StartUserTOTP(ctx, NewUserTOTP{UserID: withTOTP.ID, SealedSecret: []byte("sealed"), KMSKeyVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if err := st.ConfirmUserTOTP(ctx, withTOTP.ID, 1, now); err != nil {
		t.Fatal(err)
	}
	// An unfinished set-up is not a factor, so this person is still counted.
	if _, err := st.StartUserTOTP(ctx, NewUserTOTP{UserID: pending.ID, SealedSecret: []byte("sealed"), KMSKeyVersion: 1}); err != nil {
		t.Fatal(err)
	}
	newPasskey(t, st, withPasskey.ID, "one")

	// admin, pending and bare: the disabled and the invited are not asked,
	// and the two with a factor do not need to be.
	if n, err := st.CountUsersWithoutMFA(ctx, "", now); err != nil || n != 3 {
		t.Fatalf("everyone: %d %v", n, err)
	}
	// Narrowed to the administrators: the one who set up and bare.
	if n, err := st.CountUsersWithoutMFA(ctx, "admin", now); err != nil || n != 2 {
		t.Fatalf("admins: %d %v", n, err)
	}
	if n, err := st.CountUsersWithoutMFA(ctx, "member", now); err != nil || n != 1 {
		t.Fatalf("members: %d %v", n, err)
	}
}

// How many memberships hold each built-in slug now: project memberships, the
// instance's own excluded, and an expired assignment does not count.
func TestCountBuiltInRoleAssignments(t *testing.T) {
	st, by := projectsFixture(t)
	ctx := context.Background()
	now := time.Now()

	p, _, err := st.CreateProject(ctx, NewProject{Name: "Homelab", Slug: "homelab", CreatedBy: by, Color: model.ColorBlue,
		Environments: []NewEnvironment{{Name: "Development", Slug: "dev"}}, CreatorRole: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	dana := activeUser(t, st, by, "dana@example.com", "member")
	sam := activeUser(t, st, by, "sam@example.com", "member")
	if _, err := st.CreateProjectMembership(ctx, p.ID, userSubject(dana.ID), []NewRole{{Role: "viewer"}}); err != nil {
		t.Fatal(err)
	}
	past := NewRole{Role: "viewer", Temporary: &model.TemporaryWindow{
		Mode: "relative", Range: "4h", Start: now.Add(-8 * time.Hour), End: now.Add(-4 * time.Hour),
	}}
	if _, err := st.CreateProjectMembership(ctx, p.ID, userSubject(sam.ID), []NewRole{past}); err != nil {
		t.Fatal(err)
	}

	counts, err := st.CountBuiltInRoleAssignments(ctx, []string{"admin", "member", "viewer", "no-access"}, now)
	if err != nil {
		t.Fatal(err)
	}
	// The creator's admin membership of the project, and Dana's viewer. Sam's
	// window has closed, and nobody holds member or no-access, so neither slug
	// is in the map at all.
	if fmt.Sprint(counts) != "map[admin:1 viewer:1]" {
		t.Fatalf("counts %v", counts)
	}
	if counts, err := st.CountBuiltInRoleAssignments(ctx, nil, now); err != nil || len(counts) != 0 {
		t.Fatalf("no slugs: %v %v", counts, err)
	}
}

// An administrator's reset takes every factor away and leaves nothing that
// was open before it: no session, and no half-finished sign-in.
func TestResetUserMFA(t *testing.T) {
	st := New(testdb.Open(t))
	ctx := context.Background()
	now := time.Now()

	admin, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.StartUserTOTP(ctx, NewUserTOTP{UserID: admin.ID, SealedSecret: []byte("sealed"), KMSKeyVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if err := st.ConfirmUserTOTP(ctx, admin.ID, 1, now); err != nil {
		t.Fatal(err)
	}
	newPasskey(t, st, admin.ID, "one")
	if err := st.ReplaceRecoveryCodes(ctx, admin.ID, [][]byte{make([]byte, 32)}); err != nil {
		t.Fatal(err)
	}
	session, err := st.InsertAccessToken(ctx, NewAccessToken{
		TokenHash: make([]byte, 32), Principal: model.Principal{Type: model.PrincipalUser, ID: admin.ID},
		Kind: model.TokenBrowser, AuthMethods: model.AuthMethods{model.AuthPassword},
		CreatedAt: now, ExpiresAt: now.Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	hash := make([]byte, 32)
	hash[0] = 1
	if _, err := st.CreateAuthChallenge(ctx, NewAuthChallenge{
		UserID: &admin.ID, Purpose: model.ChallengeMFALogin, SecretHash: hash, ExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	if err := st.ResetUserMFA(ctx, admin.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetUserTOTP(ctx, admin.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("authenticator: %v", err)
	}
	if n, err := st.CountPasskeys(ctx, admin.ID); err != nil || n != 0 {
		t.Fatalf("passkeys %d %v", n, err)
	}
	if n, err := st.CountRecoveryCodes(ctx, admin.ID); err != nil || n != 0 {
		t.Fatalf("recovery codes %d %v", n, err)
	}
	tok, err := st.GetAccessTokenByHash(ctx, session.TokenHash)
	if err != nil || tok.RevokedAt == nil {
		t.Fatalf("session %+v %v", tok, err)
	}
	if _, err := st.GetLiveAuthChallenge(ctx, hash, model.ChallengeMFALogin, 5, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("challenge: %v", err)
	}
}

// Revoking every session of a person takes their half-finished sign-ins with
// it: whatever the reason, nothing started before it may still finish.
func TestRevokeUserSessionsTakesTheChallenges(t *testing.T) {
	st := New(testdb.Open(t))
	ctx := context.Background()
	now := time.Now()

	admin, err := st.CreateFirstUser(ctx, "admin@example.com", "$h", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertAccessToken(ctx, NewAccessToken{
		TokenHash: make([]byte, 32), Principal: model.Principal{Type: model.PrincipalUser, ID: admin.ID},
		Kind: model.TokenBrowser, AuthMethods: model.AuthMethods{model.AuthPassword},
		CreatedAt: now, ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	hash := make([]byte, 32)
	hash[0] = 2
	if _, err := st.CreateAuthChallenge(ctx, NewAuthChallenge{
		UserID: &admin.ID, Purpose: model.ChallengeMFAEnroll, SecretHash: hash, ExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	revoked, err := st.RevokeUserSessions(ctx, admin.ID, now)
	if err != nil || revoked != 1 {
		t.Fatalf("revoked %d %v", revoked, err)
	}
	if _, err := st.GetLiveAuthChallenge(ctx, hash, model.ChallengeMFAEnroll, 5, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("challenge: %v", err)
	}
	// Disabling does the same, through the same helper.
	if _, err := st.CreateAuthChallenge(ctx, NewAuthChallenge{
		UserID: &admin.ID, Purpose: model.ChallengeMFAEnroll, SecretHash: hash, ExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DisableUser(ctx, admin.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetLiveAuthChallenge(ctx, hash, model.ChallengeMFAEnroll, 5, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("challenge after disable: %v", err)
	}
	// And so does signing out everywhere, which is the fifth path that
	// revokes every session of a person rather than every other one.
	if _, err := st.CreateAuthChallenge(ctx, NewAuthChallenge{
		UserID: &admin.ID, Purpose: model.ChallengeMFAEnroll, SecretHash: hash, ExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RevokeAllPrincipalTokens(ctx, model.Principal{Type: model.PrincipalUser, ID: admin.ID}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetLiveAuthChallenge(ctx, hash, model.ChallengeMFAEnroll, 5, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("challenge after signing out everywhere: %v", err)
	}
}

// activeUser invites somebody and accepts for them, so the row is active with
// the instance role asked for.
func activeUser(t *testing.T, st *Store, by uuid.UUID, email, role string) model.User {
	t.Helper()
	ctx := context.Background()
	invited, err := st.CreateInvitedUser(ctx, email, role, by)
	if err != nil {
		t.Fatal(err)
	}
	user, err := st.ActivateUser(ctx, invited.ID, "Dana", "Okafor", "$h", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return user
}

// newPasskey registers one credential, which is all these counts care about.
func newPasskey(t *testing.T, st *Store, userID uuid.UUID, id string) {
	t.Helper()
	if _, err := st.CreatePasskey(context.Background(), NewPasskey{
		UserID: userID, CredentialID: []byte(id), PublicKey: []byte("key"), Name: "ThinkPad",
	}); err != nil {
		t.Fatal(err)
	}
}

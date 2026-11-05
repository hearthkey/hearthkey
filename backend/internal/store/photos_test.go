package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

// photoOf is a stand-in for a stored photo: the bytes are opaque here, so
// the tests care only about the hash they produce.
func photoOf(userID uuid.UUID, body string) model.UserPhoto {
	sum := sha256.Sum256([]byte(body))
	return model.UserPhoto{UserID: userID, ContentType: "image/jpeg", Bytes: []byte(body), SHA256: sum[:]}
}

func TestUserPhotos(t *testing.T) {
	t.Parallel()
	st := New(testdb.Open(t))
	ctx := context.Background()

	user, err := st.CreateFirstUser(ctx, "admin@example.com", "$hash", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if user.PhotoVersion != nil {
		t.Fatalf("a new user has a photo version: %v", *user.PhotoVersion)
	}
	if _, err := st.GetUserPhoto(ctx, user.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no photo yet: %v", err)
	}
	if removed, err := st.DeleteUserPhoto(ctx, user.ID); err != nil || removed {
		t.Fatalf("delete with no photo: %v %v", removed, err)
	}

	first := photoOf(user.ID, "the first photo")
	if err := st.SetUserPhoto(ctx, first); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetUserPhoto(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != user.ID || got.ContentType != "image/jpeg" || !bytes.Equal(got.Bytes, first.Bytes) ||
		!bytes.Equal(got.SHA256, first.SHA256) || got.UpdatedAt.IsZero() {
		t.Fatalf("round trip %+v", got)
	}

	// The version in a photoUrl is computed in SQL beside the user row; it
	// must be exactly what the Go side would produce from the same hash.
	row, err := st.GetUserWithRole(ctx, user.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if row.PhotoVersion == nil || *row.PhotoVersion != first.Version() {
		t.Fatalf("photo version %v, want %q", row.PhotoVersion, first.Version())
	}
	if plain, err := st.GetUser(ctx, user.ID); err != nil || plain.PhotoVersion == nil || *plain.PhotoVersion != first.Version() {
		t.Fatalf("version on the plain user row: %+v %v", plain.PhotoVersion, err)
	}
	list, _, err := rowsOf(st.ListUsers(ctx, UserFilter{}, PageQuery{Limit: 10}, time.Now()))
	if err != nil || len(list) != 1 || list[0].PhotoVersion == nil || *list[0].PhotoVersion != first.Version() {
		t.Fatalf("version in a listing: %+v %v", list, err)
	}
	found, err := st.SearchUsers(ctx, "admin@example.com", 10, time.Now(), DirectoryScope{Everyone: true})
	if err != nil || len(found) != 1 || found[0].PhotoVersion == nil {
		t.Fatalf("version in the directory: %+v %v", found, err)
	}

	// A second photo replaces the first, and changes the version with it.
	// The trigger moves updated_at on, as it does for every other table.
	second := photoOf(user.ID, "a different photo")
	if err := st.SetUserPhoto(ctx, second); err != nil {
		t.Fatal(err)
	}
	replaced, err := st.GetUserPhoto(ctx, user.ID)
	if err != nil || !bytes.Equal(replaced.Bytes, second.Bytes) || !replaced.UpdatedAt.After(got.UpdatedAt) {
		t.Fatalf("replaced %+v %v", replaced, err)
	}
	row, err = st.GetUserWithRole(ctx, user.ID, time.Now())
	if err != nil || row.PhotoVersion == nil || *row.PhotoVersion != second.Version() {
		t.Fatalf("version after replacing: %+v %v", row.PhotoVersion, err)
	}
	if second.Version() == first.Version() {
		t.Fatal("the fixture photos share a version")
	}

	if removed, err := st.DeleteUserPhoto(ctx, user.ID); err != nil || !removed {
		t.Fatalf("delete: %v %v", removed, err)
	}
	if _, err := st.GetUserPhoto(ctx, user.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}

// Deleting a person anonymises their row in place, so nothing cascades: the
// photo has to be removed with the rest of what identifies them.
func TestAnonymiseRemovesPhoto(t *testing.T) {
	t.Parallel()
	st := New(testdb.Open(t))
	ctx := context.Background()
	now := time.Now()

	admin, err := st.CreateFirstUser(ctx, "admin@example.com", "$hash", "Ada", "Lovelace", "admin")
	if err != nil {
		t.Fatal(err)
	}
	gone, err := st.CreateInvitedUser(ctx, "dana@example.com", "member", admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{admin.ID, gone.ID} {
		if err := st.SetUserPhoto(ctx, photoOf(id, "photo of "+id.String())); err != nil {
			t.Fatal(err)
		}
	}

	if err := st.AnonymiseUser(ctx, gone.ID, "deleted-"+gone.ID.String()+"@users.invalid", now); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetUserPhoto(ctx, gone.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the photo survived the delete: %v", err)
	}
	row, err := st.GetUserWithRole(ctx, gone.ID, time.Now())
	if err != nil || row.PhotoVersion != nil {
		t.Fatalf("photo version after the delete: %+v %v", row.PhotoVersion, err)
	}
	// Nobody else's photo went with it.
	if _, err := st.GetUserPhoto(ctx, admin.ID); err != nil {
		t.Fatalf("the administrator's photo: %v", err)
	}
}

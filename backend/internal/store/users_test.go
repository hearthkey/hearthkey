package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/testdb"
)

func TestUsers(t *testing.T) {
	st := New(testdb.Open(t))
	ctx := context.Background()

	n, err := st.CountUsers(ctx)
	if err != nil || n != 0 {
		t.Fatalf("count %d %v", n, err)
	}
	u, err := st.CreateFirstUser(ctx, "admin@example.com", "$hash", "Ada", "Lovelace", "Ada Lovelace")
	if err != nil {
		t.Fatal(err)
	}
	if u.ID == uuid.Nil || u.Email != "admin@example.com" || u.PasswordHash != "$hash" || u.FirstName != "Ada" || u.LastName != "Lovelace" || u.DisplayName != "Ada Lovelace" || u.CreatedAt.IsZero() {
		t.Fatalf("user %+v", u)
	}
	if _, err := st.CreateFirstUser(ctx, "second@example.com", "$hash", "B", "C", "B C"); !errors.Is(err, ErrConflict) {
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

	if err := st.UpdateUserPassword(ctx, u.ID, "$hash2"); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetUser(ctx, u.ID)
	if got.PasswordHash != "$hash2" || !got.UpdatedAt.After(u.UpdatedAt) {
		t.Fatalf("after update: %+v", got)
	}
	if err := st.UpdateUserPassword(ctx, uuid.New(), "$x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing: %v", err)
	}
}

// Setup is a one-shot operation even under concurrent calls.
func TestCreateFirstUserRace(t *testing.T) {
	st := New(testdb.Open(t))
	ctx := context.Background()
	var wg sync.WaitGroup
	var mu sync.Mutex
	created := 0
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := st.CreateFirstUser(ctx, fmt.Sprintf("user%d@example.com", i), "$h", "Ada", "Lovelace", "Ada Lovelace")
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

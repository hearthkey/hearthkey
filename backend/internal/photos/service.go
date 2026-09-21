package photos

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// ErrNotFound answers a request for a photo nobody has. It says nothing
// about whether the person exists: an authenticated caller may ask about
// anyone, and the answer is the same either way.
var ErrNotFound = apierr.New("photo_not_found", "no such photo")

// Service is the profile photo: store it, serve it, remove it. Every change
// is recorded through the audit sink, which is why the handlers go through
// here rather than calling Encode and the store themselves.
type Service struct {
	st    *store.Store
	audit audit.Sink
	log   *slog.Logger
	now   func() time.Time
}

// NewService wires the service over the store and the audit sink.
func NewService(st *store.Store, sink audit.Sink, log *slog.Logger) *Service {
	return &Service{st: st, audit: sink, log: log, now: time.Now}
}

// Set re-encodes raw and stores it as the photo of userID, replacing
// whatever was there. The bytes that arrived are not kept.
func (s *Service) Set(ctx context.Context, c auth.Caller, userID uuid.UUID, raw []byte) (model.UserPhoto, error) {
	photo, err := Encode(raw)
	if err != nil {
		return model.UserPhoto{}, err
	}
	photo.UserID = userID
	if err := s.st.SetUserPhoto(ctx, photo); err != nil {
		return model.UserPhoto{}, fmt.Errorf("store photo: %w", err)
	}
	s.record(ctx, c, audit.AccountPhotoUpdated, userID)
	s.log.Info("photo updated", "user", userID, "by", c.Principal.ID, "bytes", len(photo.Bytes))
	return photo, nil
}

// Get returns a person's photo, or ErrNotFound when they have none.
func (s *Service) Get(ctx context.Context, userID uuid.UUID) (model.UserPhoto, error) {
	photo, err := s.st.GetUserPhoto(ctx, userID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.UserPhoto{}, ErrNotFound
	case err != nil:
		return model.UserPhoto{}, fmt.Errorf("get photo: %w", err)
	}
	return photo, nil
}

// Remove deletes a person's photo. Removing one nobody has succeeds and
// records nothing, so the route is safe to repeat.
func (s *Service) Remove(ctx context.Context, c auth.Caller, userID uuid.UUID) error {
	removed, err := s.st.DeleteUserPhoto(ctx, userID)
	if err != nil {
		return fmt.Errorf("delete photo: %w", err)
	}
	if !removed {
		return nil
	}
	s.record(ctx, c, audit.AccountPhotoRemoved, userID)
	s.log.Info("photo removed", "user", userID, "by", c.Principal.ID)
	return nil
}

// record reports one change about a person: who made it and, as the target,
// whose photo it was, by id. Never an address.
func (s *Service) record(ctx context.Context, c auth.Caller, action string, target uuid.UUID) {
	s.audit.Record(ctx, audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		Target: &model.Principal{Type: model.PrincipalUser, ID: target}, At: s.now(),
	})
}

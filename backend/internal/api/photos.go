package api

import (
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// PhotoResponse is returned by PUT /account/photo: the new versioned URL,
// which is what a client puts in an <img> at once.
type PhotoResponse struct {
	PhotoURL string `json:"photoUrl"`
}

// photoURL is where a photo is fetched from, or nil for someone who has
// none, in which case a client draws initials instead. The version is what
// makes the immutable cache safe.
func photoURL(id uuid.UUID, version *string) *string {
	if version == nil || *version == "" {
		return nil
	}
	url := "/api/v1/users/" + id.String() + "/photo?v=" + *version
	return &url
}

// NewPhotoResponse renders the address a photo just stored is served at.
func NewPhotoResponse(photo model.UserPhoto) PhotoResponse {
	version := photo.Version()
	return PhotoResponse{PhotoURL: *photoURL(photo.UserID, &version)}
}

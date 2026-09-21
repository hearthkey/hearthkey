package server

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/photos"
)

// photoUploadPath is the one API route whose body is not JSON.
const photoUploadPath = "/api/v1/account/photo"

// photoCacheControl is the one exception to no-store on the API. The URL
// carries the first eight hex characters of the photo's hash, so a changed
// photo is a changed URL and nothing stale can be served from a cache;
// private keeps it out of shared ones, since a photo is only for people who
// are signed in.
const photoCacheControl = "private, max-age=31536000, immutable"

// allowJSONBody is middleware.AllowContentType("application/json") for every
// API route but the photo upload, which takes image bytes (D05). The
// exemption is by exact method and path, so nothing else can slip a non-JSON
// body past the check; the upload does its own, on the bytes themselves,
// because a Content-Type header says only what a client claims to have sent.
func allowJSONBody(next http.Handler) http.Handler {
	checked := middleware.AllowContentType("application/json")(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && r.URL.Path == photoUploadPath {
			next.ServeHTTP(w, r)
			return
		}
		checked.ServeHTTP(w, r)
	})
}

// PhotoMetrics counts one profile photo upload by outcome (stored, or the
// name of the code that refused it). internal/metrics implements it; a
// server built without metrics counts nothing.
type PhotoMetrics interface {
	RecordPhotoUpload(outcome string)
}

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

// putAccountPhoto stores the caller's own photo. The body is the image and
// nothing else; it is capped before it is read, sniffed rather than trusted,
// and only the server's re-encoding of it is kept.
func (s *Server) putAccountPhoto(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, photos.MaxUploadBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			s.countPhotoUpload(photos.ErrTooLarge)
			httpx.Fail(w, http.StatusRequestEntityTooLarge, photos.ErrTooLarge)
			return
		}
		s.internalError(w, r, err)
		return
	}
	photo, err := s.photos.Set(r.Context(), c, c.Principal.ID, raw)
	s.countPhotoUpload(err)
	if s.photoError(w, r, err) {
		return
	}
	version := photo.Version()
	httpx.JSON(w, http.StatusOK, PhotoResponse{PhotoURL: *photoURL(photo.UserID, &version)})
}

// deleteAccountPhoto removes the caller's own photo.
func (s *Server) deleteAccountPhoto(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	if s.photoError(w, r, s.photos.Remove(r.Context(), c, c.Principal.ID)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteUserPhoto is an instance administrator removing someone's photo,
// which is the whole of moderation.
func (s *Server) deleteUserPhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	if _, err := s.users.Get(r.Context(), id); s.userError(w, r, err) {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if s.photoError(w, r, s.photos.Remove(r.Context(), c, id)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// getUserPhoto serves a photo to any authenticated caller. It is the one API
// response that may be cached, so it is also the one that sets its own
// cache headers over the ones noStore put there.
func (s *Server) getUserPhoto(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	photo, err := s.photos.Get(r.Context(), id)
	if s.photoError(w, r, err) {
		return
	}
	h := w.Header()
	h.Set("Content-Type", photo.ContentType)
	// The bytes are a JPEG this server encoded, but nosniff and an explicit
	// inline disposition keep a browser from making anything else of them.
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", "inline")
	h.Set("Cache-Control", photoCacheControl)
	h.Del("Pragma")
	h.Set("Content-Length", strconv.Itoa(len(photo.Bytes)))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(photo.Bytes); err != nil {
		s.log.Warn("photo write failed", "user", id, "err", err)
	}
}

// photoError writes the response for a photo failure and reports whether it
// did. A nil error writes nothing.
func (s *Server) photoError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, photos.ErrNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, photos.ErrTooLarge):
		httpx.Fail(w, http.StatusRequestEntityTooLarge, err)
	case errors.Is(err, photos.ErrTypeUnsupported), errors.Is(err, photos.ErrDimensionsTooLarge),
		errors.Is(err, photos.ErrUnreadable):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		s.internalError(w, r, err)
	}
	return true
}

// countPhotoUpload counts one upload attempt. The outcome is "stored" or the
// code that refused it, both fixed sets, so the label can never carry
// anything about a person.
func (s *Server) countPhotoUpload(err error) {
	if s.metrics == nil {
		return
	}
	outcome := "stored"
	var coded *apierr.Error
	switch {
	case err == nil:
	case errors.As(err, &coded):
		outcome = coded.Code
	default:
		outcome = "error"
	}
	s.metrics.RecordPhotoUpload(outcome)
}

package model

import (
	"encoding/hex"
	"time"

	"github.com/google/uuid"
)

// PhotoVersionBytes is how much of the hash the version string carries: four
// bytes, written as eight hex characters.
const PhotoVersionBytes = 4

// UserPhoto is the one image stored for a person, as the server re-encoded
// it: a 256 by 256 JPEG on a white ground. The bytes an uploader sent are
// never stored, so nothing here came from a client but the picture itself.
type UserPhoto struct {
	UserID      uuid.UUID
	ContentType string
	Bytes       []byte
	// SHA256 is the digest of Bytes, which Version turns into the query
	// string that makes a photo URL change when the photo does.
	SHA256    []byte
	UpdatedAt time.Time
}

// Version is the cache-busting string in a photoUrl.
func (p UserPhoto) Version() string { return PhotoVersion(p.SHA256) }

// PhotoVersion is the first PhotoVersionBytes of a photo's SHA-256 in hex,
// and the empty string for a hash that is too short to have one. The SQL that
// reads a user row computes the same string (store.photoVersionExpr); a store
// test checks that the two agree.
func PhotoVersion(sum []byte) string {
	if len(sum) < PhotoVersionBytes {
		return ""
	}
	return hex.EncodeToString(sum[:PhotoVersionBytes])
}

package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// tokenBytes is the entropy in a bearer token.
const tokenBytes = 32

// NewToken returns a fresh bearer token and the SHA-256 hash that is stored
// for it. The token is 32 random bytes in unpadded base64url; only the hash
// ever reaches the database.
func NewToken() (token string, hash []byte, err error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	return token, HashToken(token), nil
}

// HashToken is the lookup key for a bearer token as presented by a client.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
)

// SetupTokenPrefix marks the token apart from every other one Hearthkey hands
// out, the way the single-use link prefixes do.
const SetupTokenPrefix = "hks_"

// setupLabel separates this derivation from every other use of the root
// key. It is versioned so a future scheme can exist beside it.
const setupLabel = "hk:setup:v1"

// SetupToken derives the token POST /setup asks for from the root key. It is
// derived rather than generated and stored so that it needs no row, so that
// every replica of one deployment agrees on it, and so that whoever provisioned
// the root key can compute it without reading a log. The root key is not
// recoverable from it: it is an HMAC under a label used for nothing else.
//
// The token stays the same for the life of the root key, which costs nothing:
// setup closes for good the moment a user exists, whatever is presented.
func SetupToken(root *Key) string {
	mac := hmac.New(sha256.New, root[:])
	mac.Write([]byte(setupLabel))
	return SetupTokenPrefix + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

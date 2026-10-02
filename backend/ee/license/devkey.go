//go:build devlicense

package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"os"
)

// devKeys is the one extra key a development build trusts: the public half of
// the stand-in licence service's key pair (ee/cmd/hearthkey-dev-license), read
// from DevKeyEnv as standard base64. It exists only in a build made with the
// devlicense tag; a normal build trusts the compiled-in list alone and never
// reads the variable.
func devKeys() ([]ed25519.PublicKey, error) {
	raw := os.Getenv(DevKeyEnv)
	if raw == "" {
		return nil, nil
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%s is not %d bytes of standard base64", DevKeyEnv, ed25519.PublicKeySize)
	}
	return []ed25519.PublicKey{key}, nil
}

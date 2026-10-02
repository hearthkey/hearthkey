//go:build !devlicense

package license

import "crypto/ed25519"

// devKeys trusts nothing beyond the compiled-in list: without the devlicense
// build tag, DevKeyEnv is never read.
func devKeys() ([]ed25519.PublicKey, error) { return nil, nil }

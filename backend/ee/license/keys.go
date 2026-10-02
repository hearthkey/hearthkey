package license

import (
	"crypto/ed25519"
	"slices"
)

// trustedKeys are the Ed25519 public keys a lease may be signed with. A lease
// signed by any other key is refused. Rotating the signing key is shipping a
// release that trusts both the old key and the new one, then, once every
// supported release trusts the new one, a release that drops the old.
//
// The list is empty until the licence service has a signing key: until then
// no lease verifies, so no instance can be licensed, and every instance runs
// as community or, with a key entered, lapsed. Tests supply their own key
// through Options.TrustedKeys.
var trustedKeys = []ed25519.PublicKey{}

// TrustedKeys returns the compiled-in list.
func TrustedKeys() []ed25519.PublicKey { return slices.Clone(trustedKeys) }

// DevKeyEnv names the variable a development build reads one more trusted
// key from, so that a server can be licensed against the stand-in licence
// service. Only a build made with the devlicense tag reads it; every other
// build ignores it, so a production server trusts the compiled-in list alone.
const DevKeyEnv = "HEARTHKEY_DEV_LICENSE_PUBLIC_KEY"

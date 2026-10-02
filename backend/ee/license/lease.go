package license

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// SignedLease is a lease as the licence service sends it and as it is stored:
// the lease JSON exactly as it was signed, and an Ed25519 signature over those
// bytes, both in standard base64. The payload is kept as bytes rather than
// re-encoded so that what is verified is what was signed.
type SignedLease struct {
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
}

// Lease is what the licence service vouches for until ValidUntil.
type Lease struct {
	// LicenseID names the licence; it is what an audit event carries, never
	// the key.
	LicenseID string `json:"licenseId"`
	// InstanceID is the instance the key is bound to. A lease for any other
	// instance is refused.
	InstanceID uuid.UUID `json:"instanceId"`
	// Features is what the licence carries. Every feature check answers true
	// in the licensed and grace states for now; when licences are split, the
	// checks read this list and nothing at a call site changes.
	Features []string `json:"features"`
	// Limits is reserved: a later version may carry a seat count here, to be
	// enforced offline. It is kept and not read.
	Limits json.RawMessage `json:"limits,omitempty"`
	// SubscriptionEndsAt is when the paid subscription ends.
	SubscriptionEndsAt time.Time `json:"subscriptionEndsAt"`
	// ValidUntil is when this lease stops vouching, seven days after it was
	// issued; a check-in renews it.
	ValidUntil time.Time `json:"validUntil"`
	// IssuedAt is when the service signed it.
	IssuedAt time.Time `json:"issuedAt"`
}

// Why a lease is refused. None of them is shown to a client: a refused lease
// is a check-in that got no usable answer.
var (
	errLeaseMalformed = errors.New("lease is malformed")
	errUntrustedKey   = errors.New("lease is not signed by a trusted key")
	errOtherInstance  = errors.New("lease is for another instance")
)

// Verify checks a signed lease and returns what it says. The signature is
// checked against every trusted key before a byte of the payload is read as
// JSON, and the lease must name this instance and carry every field the
// states are computed from. A lease that has run out still verifies: how
// long ago it ran out is what decides between grace and lapsed.
func Verify(s SignedLease, trusted []ed25519.PublicKey, instance uuid.UUID) (Lease, error) {
	payload, err := base64.StdEncoding.DecodeString(s.Payload)
	if err != nil || len(payload) == 0 {
		return Lease{}, fmt.Errorf("%w: payload is not base64", errLeaseMalformed)
	}
	sig, err := base64.StdEncoding.DecodeString(s.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return Lease{}, fmt.Errorf("%w: signature is not %d bytes of base64", errLeaseMalformed, ed25519.SignatureSize)
	}
	signed := false
	for _, k := range trusted {
		if len(k) == ed25519.PublicKeySize && ed25519.Verify(k, payload, sig) {
			signed = true
			break
		}
	}
	if !signed {
		return Lease{}, errUntrustedKey
	}
	var l Lease
	dec := json.NewDecoder(bytes.NewReader(payload))
	if err := dec.Decode(&l); err != nil {
		return Lease{}, fmt.Errorf("%w: %v", errLeaseMalformed, err)
	}
	switch {
	case l.LicenseID == "", l.InstanceID == uuid.Nil,
		l.SubscriptionEndsAt.IsZero(), l.ValidUntil.IsZero(), l.IssuedAt.IsZero():
		return Lease{}, fmt.Errorf("%w: a required field is missing", errLeaseMalformed)
	case l.InstanceID != instance:
		return Lease{}, errOtherInstance
	}
	return l, nil
}

// Sign makes a signed lease. The server never signs anything; this is the
// format the licence service implements, and what tests sign their own
// leases with.
func Sign(l Lease, key ed25519.PrivateKey) (SignedLease, error) {
	payload, err := json.Marshal(l)
	if err != nil {
		return SignedLease{}, err
	}
	return SignedLease{
		Payload:   base64.StdEncoding.EncodeToString(payload),
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, payload)),
	}, nil
}

// Package webauthntest is a software authenticator: enough of a phone or a
// security key to run both WebAuthn ceremonies against the real library. Each
// credential is an ECDSA P-256 key pair; the responses are the ones a browser
// would hand back, with attestation "none" because that is what this server
// asks for.
//
// A real browser comes in the integration pass. What this stands in for is
// the part no test can fake honestly: the signature over the origin and the
// relying-party id, which is the whole of why a passkey cannot be phished.
// Everything a test wants to lie about is in Ceremony, so a credential made
// for another site, an assertion collected at another origin and a counter
// that went backwards are all produced by the same code path as an honest
// one.
//
// It is a package rather than a test file because the credential service and
// the routes over it are both worth driving through it, as internal/testdb
// and internal/model/globtest are shared for the same reason. Nothing outside
// a test imports it.
package webauthntest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
)

// Authenticator holds the credentials it has made.
type Authenticator struct {
	// origin is where an honest ceremony is collected, which is the page the
	// browser was really on.
	origin string
	// aaguid identifies the model. Sixteen bytes, as the specification says.
	aaguid []byte
	creds  map[string]*credential
}

// credential is one key pair and what the authenticator remembers beside it:
// the relying party it was made for, the user handle it stores for a
// discoverable sign-in, and its own counter.
type credential struct {
	key        *ecdsa.PrivateKey
	rpID       string
	userHandle []byte
	signCount  uint32
}

// Ceremony is what a test wants signed where it differs from what an honest
// browser would collect. The zero value is honest.
type Ceremony struct {
	// RelyingPartyID and Origin override what the credential was made for,
	// which is how a test produces the assertion a phishing site would get.
	RelyingPartyID string
	Origin         string
	// SignCount, when set, is reported instead of the counter's next value,
	// which is how a test produces the clone signal.
	SignCount *uint32
	// OmitUserHandle leaves the user handle out, as a credential that is not
	// discoverable does.
	OmitUserHandle bool
	// UserHandle overrides the handle, which is how a test offers one
	// person's credential under another's name.
	UserHandle []byte
}

// New returns an authenticator whose honest ceremonies are collected at
// origin.
func New(origin string) *Authenticator {
	return &Authenticator{
		origin: origin,
		aaguid: []byte{0x9c, 0x83, 0x5a, 0x11, 0x0e, 0x2c, 0x4b, 0x1e, 0xa1, 0x4c, 0x77, 0x03, 0x62, 0x55, 0x8f, 0x21},
		creds:  map[string]*credential{},
	}
}

// Register answers a creation ceremony and keeps the key pair. It returns the
// credential id and the JSON a browser would post back.
func (a *Authenticator) Register(t *testing.T, creation *protocol.CredentialCreation, c Ceremony) (credentialID, response []byte) {
	t.Helper()
	rpID := creation.Response.RelyingParty.ID
	if c.RelyingPartyID != "" {
		rpID = c.RelyingPartyID
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	credID := make([]byte, 32)
	if _, err := rand.Read(credID); err != nil {
		t.Fatal(err)
	}
	a.creds[string(credID)] = &credential{key: key, rpID: rpID, userHandle: userHandle(t, creation.Response.User.ID)}

	client := collectedClientData(t, "webauthn.create", creation.Response.Challenge.String(), c.originOr(a.origin))
	//nolint:gosec // a credential id is the 32 bytes generated just above
	attested := append(append([]byte{}, a.aaguid...), binary.BigEndian.AppendUint16(nil, uint16(len(credID)))...)
	attested = append(attested, credID...)
	attested = append(attested, coseKeyES256(t, &key.PublicKey)...)
	// A platform authenticator that verified the user, holding a credential
	// that syncs: user present, user verified, backup eligible, backed up,
	// and attested credential data present.
	flags := protocol.FlagUserPresent | protocol.FlagUserVerified |
		protocol.FlagBackupEligible | protocol.FlagBackupState | protocol.FlagAttestedCredentialData
	object, err := webauthncbor.Marshal(map[string]any{
		"fmt": "none", "attStmt": map[string]any{}, "authData": authenticatorData(rpID, flags, 0, attested),
	})
	if err != nil {
		t.Fatal(err)
	}
	return credID, mustJSON(t, map[string]any{
		"id": b64(credID), "rawId": b64(credID), "type": "public-key",
		"authenticatorAttachment": "platform",
		"clientExtensionResults":  map[string]any{},
		"response": map[string]any{
			"clientDataJSON":    b64(client),
			"attestationObject": b64(object),
			"transports":        []string{"internal", "hybrid"},
		},
	})
}

// Assert answers an assertion ceremony with the named credential, moving its
// counter on as a real authenticator does.
func (a *Authenticator) Assert(t *testing.T, assertion *protocol.CredentialAssertion, credentialID []byte, c Ceremony) []byte {
	t.Helper()
	cred, ok := a.creds[string(credentialID)]
	if !ok {
		t.Fatal("no such credential")
	}
	rpID := cred.rpID
	if c.RelyingPartyID != "" {
		rpID = c.RelyingPartyID
	}
	count := cred.signCount + 1
	if c.SignCount != nil {
		count = *c.SignCount
	} else {
		cred.signCount = count
	}
	client := collectedClientData(t, "webauthn.get", assertion.Response.Challenge.String(), c.originOr(a.origin))
	// No attested credential data on an assertion, and the backup flags
	// travel with the credential, so they are reported again.
	flags := protocol.FlagUserPresent | protocol.FlagUserVerified |
		protocol.FlagBackupEligible | protocol.FlagBackupState
	authData := authenticatorData(rpID, flags, count, nil)

	digest := sha256.Sum256(client)
	signed := sha256.Sum256(append(append([]byte{}, authData...), digest[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, cred.key, signed[:])
	if err != nil {
		t.Fatal(err)
	}
	response := map[string]any{
		"clientDataJSON":    b64(client),
		"authenticatorData": b64(authData),
		"signature":         b64(signature),
	}
	switch {
	case c.OmitUserHandle:
	case c.UserHandle != nil:
		response["userHandle"] = b64(c.UserHandle)
	default:
		response["userHandle"] = b64(cred.userHandle)
	}
	return mustJSON(t, map[string]any{
		"id": b64(credentialID), "rawId": b64(credentialID), "type": "public-key",
		"authenticatorAttachment": "platform",
		"clientExtensionResults":  map[string]any{},
		"response":                response,
	})
}

// userHandle is the opaque handle the authenticator stores for a
// discoverable sign-in. The options carry it as bytes in the same process and
// as base64url once they have been over the wire, so both are read.
func userHandle(t *testing.T, id any) []byte {
	t.Helper()
	switch v := id.(type) {
	case protocol.URLEncodedBase64:
		return v
	case []byte:
		return v
	case string:
		raw, err := base64.RawURLEncoding.DecodeString(v)
		if err != nil {
			t.Fatalf("user handle %q is not base64url: %v", v, err)
		}
		return raw
	}
	t.Fatalf("user handle is %T, want bytes or base64url", id)
	return nil
}

// originOr is the origin this ceremony is collected at.
func (c Ceremony) originOr(honest string) string {
	if c.Origin != "" {
		return c.Origin
	}
	return honest
}

// authenticatorData is the structure an authenticator signs: the hash of the
// relying-party id, the flags, the counter, and the attested credential data
// on a registration.
func authenticatorData(rpID string, flags protocol.AuthenticatorFlags, signCount uint32, attested []byte) []byte {
	hash := sha256.Sum256([]byte(rpID))
	out := make([]byte, 0, 37+len(attested))
	out = append(out, hash[:]...)
	out = append(out, byte(flags))
	out = binary.BigEndian.AppendUint32(out, signCount)
	return append(out, attested...)
}

// coseKeyES256 is a P-256 public key in the COSE form an authenticator
// reports: key type EC2, algorithm ES256, curve P-256 and the two
// coordinates, each 32 bytes. They are read out of the uncompressed point,
// which is 0x04 then x then y.
func coseKeyES256(t *testing.T, pub *ecdsa.PublicKey) []byte {
	t.Helper()
	point, err := pub.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if len(point) != 65 {
		t.Fatalf("uncompressed P-256 point is %d bytes", len(point))
	}
	raw, err := webauthncbor.Marshal(map[int]any{
		1: 2, 3: -7, -1: 1, -2: point[1:33], -3: point[33:],
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// collectedClientData is what the browser, not the authenticator, puts
// together: the ceremony, the challenge the server chose, and the origin the
// page was really on.
func collectedClientData(t *testing.T, ceremonyType, challenge, origin string) []byte {
	t.Helper()
	return mustJSON(t, map[string]any{
		"type": ceremonyType, "challenge": challenge, "origin": origin, "crossOrigin": false,
	})
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// b64 is the unpadded base64url every binary field of the WebAuthn JSON
// serialisation uses.
func b64(raw []byte) string { return base64.RawURLEncoding.EncodeToString(raw) }

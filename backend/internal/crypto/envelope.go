// Package crypto implements the Hearthkey encryption envelope.
//
// Every encrypted value is AES-256-GCM with a random 96-bit nonce, stored as a
// single blob laid out as nonce ‖ ciphertext ‖ tag. This is the same layout
// Infisical uses for its v3 secret format, which keeps the door open to reading
// an upstream database. That compatibility must be proven against fixtures
// exported from a real upstream instance before it is relied on; the tests in
// this package only cover the layout, not upstream byte-for-byte parity.
//
// Key hierarchy (planned): root key (env) → org/project KMS keys (stored wrapped)
// → data keys → values. Only the primitive lives here for now.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

const (
	// KeySize is the AES-256 key length in bytes.
	KeySize = 32
	// NonceSize is the GCM nonce length in bytes.
	NonceSize = 12
	// TagSize is the GCM authentication tag length in bytes.
	TagSize = 16
)

// ErrInvalidBlob is returned when a blob is too short to hold a nonce and tag.
var ErrInvalidBlob = errors.New("crypto: blob too short")

// ErrDecrypt is returned when authentication fails (wrong key or tampered data).
var ErrDecrypt = errors.New("crypto: decryption failed")

// Key is a 256-bit symmetric key.
type Key [KeySize]byte

// ParseKey decodes a standard base64 string into a Key.
func ParseKey(b64 string) (*Key, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("key is not valid base64: %w", err)
	}
	if len(raw) != KeySize {
		return nil, fmt.Errorf("key must be %d bytes, got %d", KeySize, len(raw))
	}
	var k Key
	copy(k[:], raw)
	return &k, nil
}

// NewKey returns a freshly generated random key.
func NewKey() (*Key, error) {
	var k Key
	if _, err := rand.Read(k[:]); err != nil {
		return nil, err
	}
	return &k, nil
}

// String returns the base64 encoding of the key. Handle with care.
func (k *Key) String() string { return base64.StdEncoding.EncodeToString(k[:]) }

func (k *Key) aead() (cipher.AEAD, error) {
	block, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Seal encrypts plaintext and returns nonce ‖ ciphertext ‖ tag.
func Seal(key *Key, plaintext []byte) ([]byte, error) {
	return SealAD(key, plaintext, nil)
}

// SealAD is Seal with associated data. The data is authenticated but not
// stored, so the caller must supply the same bytes to OpenAD. Secret values
// use the secret's key name here so a blob cannot be moved between keys.
func SealAD(key *Key, plaintext, associatedData []byte) ([]byte, error) {
	nonce := make([]byte, NonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return sealWithNonce(key, nonce, plaintext, associatedData)
}

// sealWithNonce exists so tests can produce deterministic output. Never reuse a
// nonce with the same key outside of tests.
func sealWithNonce(key *Key, nonce, plaintext, associatedData []byte) ([]byte, error) {
	aead, err := key.aead()
	if err != nil {
		return nil, err
	}
	out := make([]byte, NonceSize, NonceSize+len(plaintext)+TagSize)
	copy(out, nonce)
	return aead.Seal(out, nonce, plaintext, associatedData), nil
}

// Open decrypts a blob produced by Seal.
func Open(key *Key, blob []byte) ([]byte, error) {
	return OpenAD(key, blob, nil)
}

// OpenAD decrypts a blob produced by SealAD with the same associated data.
func OpenAD(key *Key, blob, associatedData []byte) ([]byte, error) {
	if len(blob) < NonceSize+TagSize {
		return nil, ErrInvalidBlob
	}
	aead, err := key.aead()
	if err != nil {
		return nil, err
	}
	plaintext, err := aead.Open(nil, blob[:NonceSize], blob[NonceSize:], associatedData)
	if err != nil {
		return nil, ErrDecrypt
	}
	return plaintext, nil
}

package crypto

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func mustKey(t *testing.T) *Key {
	t.Helper()
	k, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestRoundTrip(t *testing.T) {
	key := mustKey(t)
	for _, msg := range [][]byte{nil, []byte(""), []byte("hello"), bytes.Repeat([]byte("x"), 100_000)} {
		blob, err := Seal(key, msg)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := len(blob), NonceSize+len(msg)+TagSize; got != want {
			t.Fatalf("blob length %d, want %d", got, want)
		}
		out, err := Open(key, blob)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, msg) {
			t.Fatalf("round trip mismatch")
		}
	}
}

func TestLayoutIsNonceCiphertextTag(t *testing.T) {
	// Known-answer test: AES-256-GCM with an all-zero key and nonce.
	var key Key
	nonce := make([]byte, NonceSize)
	blob, err := sealWithNonce(&key, nonce, []byte("hearthkey"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(blob[:NonceSize], nonce) {
		t.Fatal("blob does not start with the nonce")
	}
	// Independently computed with Node's crypto.createCipheriv("aes-256-gcm", ...) and
	// Python's cryptography AESGCM(bytes(32)).encrypt(bytes(12), b"hearthkey", None).
	const want = "000000000000000000000000" + "a6c2214f3908000b7e" + "8a6bec4c37e5aa6e2d6f1d2781051fb3"
	if got := hex.EncodeToString(blob); got != want {
		t.Fatalf("known answer mismatch\n got %s\nwant %s", got, want)
	}
}

func TestTamperDetected(t *testing.T) {
	key := mustKey(t)
	blob, _ := Seal(key, []byte("secret"))
	for i := range blob {
		bad := bytes.Clone(blob)
		bad[i] ^= 0x01
		if _, err := Open(key, bad); !errors.Is(err, ErrDecrypt) {
			t.Fatalf("flipping byte %d: got %v, want ErrDecrypt", i, err)
		}
	}
}

func TestWrongKey(t *testing.T) {
	blob, _ := Seal(mustKey(t), []byte("secret"))
	if _, err := Open(mustKey(t), blob); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("got %v, want ErrDecrypt", err)
	}
}

func TestShortBlob(t *testing.T) {
	if _, err := Open(mustKey(t), make([]byte, NonceSize+TagSize-1)); !errors.Is(err, ErrInvalidBlob) {
		t.Fatalf("got %v, want ErrInvalidBlob", err)
	}
}

func TestParseKey(t *testing.T) {
	k := mustKey(t)
	back, err := ParseKey(k.String())
	if err != nil {
		t.Fatal(err)
	}
	if *back != *k {
		t.Fatal("parsed key differs")
	}
	if _, err := ParseKey("not base64!"); err == nil || !strings.Contains(err.Error(), "base64") {
		t.Fatalf("expected base64 error, got %v", err)
	}
	if _, err := ParseKey("c2hvcnQ="); err == nil || !strings.Contains(err.Error(), "32 bytes") {
		t.Fatalf("expected length error, got %v", err)
	}
}

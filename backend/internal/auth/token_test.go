package auth

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestNewToken(t *testing.T) {
	tok, hash, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if err != nil || len(raw) != tokenBytes {
		t.Fatalf("token %q: %d bytes, err %v", tok, len(raw), err)
	}
	if len(hash) != 32 || !bytes.Equal(hash, HashToken(tok)) {
		t.Fatal("hash does not match HashToken(token)")
	}
	tok2, _, _ := NewToken()
	if tok2 == tok {
		t.Fatal("two tokens are identical")
	}
}

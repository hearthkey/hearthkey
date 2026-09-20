package auth

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple", testArgon2Params)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=8192,t=1,p=1$") {
		t.Fatalf("unexpected encoding %q", hash)
	}
	for _, tc := range []struct {
		password string
		want     bool
	}{
		{"correct horse battery staple", true},
		{"correct horse battery staple ", false},
		{"Correct horse battery staple", false},
		{"", false},
	} {
		ok, err := VerifyPassword(hash, tc.password)
		if err != nil {
			t.Fatal(err)
		}
		if ok != tc.want {
			t.Errorf("verify %q = %v, want %v", tc.password, ok, tc.want)
		}
	}
}

func TestHashPasswordUsesFreshSalt(t *testing.T) {
	a, _ := HashPassword("same", testArgon2Params)
	b, _ := HashPassword("same", testArgon2Params)
	if a == b {
		t.Fatal("two hashes of one password are identical")
	}
}

// Parameters travel inside the hash so raising the defaults later leaves old
// rows verifiable.
func TestVerifyPasswordReadsParamsFromHash(t *testing.T) {
	hash, err := HashPassword("pw-for-params", Argon2Params{Memory: 4 * 1024, Time: 2, Threads: 2, SaltLen: 8, KeyLen: 16})
	if err != nil {
		t.Fatal(err)
	}
	p, salt, key, err := parseHash(hash)
	if err != nil {
		t.Fatal(err)
	}
	if p.Memory != 4*1024 || p.Time != 2 || p.Threads != 2 || len(salt) != 8 || len(key) != 16 {
		t.Fatalf("parsed %+v salt=%d key=%d", p, len(salt), len(key))
	}
	if ok, err := VerifyPassword(hash, "pw-for-params"); err != nil || !ok {
		t.Fatalf("verify: ok=%v err=%v", ok, err)
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, h := range []string{
		"",
		"plain",
		"$argon2i$v=19$m=8192,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=18$m=8192,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=0,t=1,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=8192,t=1,p=1$not*base64$aGFzaA",
		"$argon2id$v=19$m=8192,t=1,p=1$c2FsdA",
	} {
		if _, err := VerifyPassword(h, "x"); !errors.Is(err, ErrMalformedHash) {
			t.Errorf("%q: err = %v, want ErrMalformedHash", h, err)
		}
	}
}

func TestVerifyPasswordDetectsTampering(t *testing.T) {
	hash, _ := HashPassword("tamper", testArgon2Params)
	// Flip a bit of the stored key itself rather than a character of its
	// base64: the last character of an unpadded encoding carries bits that
	// decode to nothing, so changing that one character often leaves the
	// same bytes behind and the "tampered" hash still verifies.
	cut := strings.LastIndexByte(hash, '$')
	key, err := base64.RawStdEncoding.DecodeString(hash[cut+1:])
	if err != nil {
		t.Fatal(err)
	}
	key[0] ^= 0x01
	ok, err := VerifyPassword(hash[:cut+1]+base64.RawStdEncoding.EncodeToString(key), "tamper")
	if err != nil || ok {
		t.Fatalf("tampered hash verified: ok=%v err=%v", ok, err)
	}
}

func TestNormalizeEmail(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"Admin@Example.COM", "admin@example.com", true},
		{"  a@b  ", "a@b", true},
		{"", "", false},
		{"nope", "", false},
		{"@b", "", false},
		{"a@", "", false},
		{"a@b@c", "", false},
		{"a b@c", "", false},
		{strings.Repeat("a", 251) + "@b.c", "", false},
	} {
		got, err := NormalizeEmail(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want %q, ok=%v", tc.in, got, err, tc.want, tc.ok)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("short"); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("short: %v", err)
	}
	if err := ValidatePassword(strings.Repeat("x", 1025)); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("long: %v", err)
	}
	if err := ValidatePassword("ééééééé8"); err != nil {
		t.Errorf("8 runes: %v", err)
	}
}

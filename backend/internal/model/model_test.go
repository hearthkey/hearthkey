package model

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPrincipalTypeValid(t *testing.T) {
	if !PrincipalUser.Valid() || !PrincipalIdentity.Valid() {
		t.Error("known types must be valid")
	}
	if PrincipalType("").Valid() || PrincipalType("admin").Valid() {
		t.Error("unknown types must be invalid")
	}
}

func TestAccessTokenUsable(t *testing.T) {
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Minute)
	tok := AccessToken{ExpiresAt: now.Add(time.Hour)}
	if !tok.Usable(now) {
		t.Error("live token must be usable")
	}
	if (AccessToken{ExpiresAt: past}).Usable(now) {
		t.Error("expired token must not be usable")
	}
	if (AccessToken{ExpiresAt: now}).Usable(now) {
		t.Error("token expiring exactly now must not be usable")
	}
	revoked := tok
	revoked.RevokedAt = &past
	if revoked.Usable(now) {
		t.Error("revoked token must not be usable")
	}
}

// Sensitive fields must never reach a JSON response by accident.
func TestSensitiveFieldsAreNotMarshalled(t *testing.T) {
	secret := "SENSITIVE"
	cases := map[string]any{
		"user":        User{PasswordHash: &secret},
		"identity":    Identity{ClientSecretHash: "SENSITIVE"},
		"token":       AccessToken{TokenHash: []byte("SENSITIVE")},
		"kmsKey":      KMSKey{WrappedKey: []byte("SENSITIVE")},
		"version":     SecretVersion{Ciphertext: []byte("SENSITIVE")},
		"actionToken": UserActionToken{TokenHash: []byte("SENSITIVE"), NewEmail: &secret},
	}
	for name, v := range cases {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "SENSITIVE") || strings.Contains(string(b), "U0VOU0lUSVZF") {
			t.Errorf("%s: sensitive field leaked into JSON: %s", name, b)
		}
	}
}

func TestJSONFieldNamesAreCamelCase(t *testing.T) {
	b, err := json.Marshal(Identity{AllowPatterns: AllowPatterns{"a/*"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"clientId"`, `"allowPatterns"`, `"lastLoginAt"`, `"createdAt"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("identity JSON lacks %s: %s", want, b)
		}
	}
}

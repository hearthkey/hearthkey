package auth

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

func TestNewActionToken(t *testing.T) {
	for _, tc := range []struct {
		purpose model.UserActionPurpose
		prefix  string
	}{
		{model.PurposeInvite, "hki_"},
		{model.PurposePasswordReset, "hkr_"},
		{model.PurposeEmailChange, "hke_"},
	} {
		token, hash, err := NewActionToken(tc.purpose)
		if err != nil {
			t.Fatalf("%s: %v", tc.purpose, err)
		}
		if !strings.HasPrefix(token, tc.prefix) {
			t.Errorf("%s: token %q has the wrong prefix", tc.purpose, token)
		}
		raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(token, tc.prefix))
		if err != nil || len(raw) != actionTokenBytes {
			t.Errorf("%s: %d random bytes (%v)", tc.purpose, len(raw), err)
		}
		if len(hash) != 32 {
			t.Errorf("%s: hash is %d bytes", tc.purpose, len(hash))
		}
		// The stored value is the hash of the whole token, prefix included,
		// so a token cannot be replayed under another prefix.
		if string(hash) != string(HashToken(token)) {
			t.Errorf("%s: the stored hash is not the token's", tc.purpose)
		}
		got, ok := ActionTokenPurpose(token)
		if !ok || got != tc.purpose {
			t.Errorf("%s: read back as %q (%v)", tc.purpose, got, ok)
		}
	}

	// Two tokens are never the same.
	first, _, _ := NewActionToken(model.PurposeInvite)
	second, _, _ := NewActionToken(model.PurposeInvite)
	if first == second {
		t.Fatal("two invitations got the same token")
	}
	// A purpose this server does not issue has no prefix and no token.
	if _, _, err := NewActionToken("something_else"); err == nil {
		t.Fatal("an unknown purpose produced a token")
	}
}

func TestActionTokenPurposeRefusesAnythingElse(t *testing.T) {
	for _, token := range []string{"", "hk_", "hkx_abc", "abc", "HKI_abc", base64.RawURLEncoding.EncodeToString([]byte("session"))} {
		if purpose, ok := ActionTokenPurpose(token); ok {
			t.Errorf("%q was read as %q", token, purpose)
		}
	}
}

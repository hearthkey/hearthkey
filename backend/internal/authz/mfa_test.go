package authz

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// The one comparison a project's second-step requirement costs: it applies to
// a person who has not taken one, to nobody else, and never to a machine
// identity, whose credential is already a secret exchanged for a token.
func TestMfaRequired(t *testing.T) {
	at := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	session := func(kind model.PrincipalType, mfaAt *time.Time) model.AccessToken {
		return model.AccessToken{Principal: model.Principal{Type: kind, ID: uuid.New()}, MFAAt: mfaAt}
	}
	for _, tc := range []struct {
		name    string
		enforce bool
		session model.AccessToken
		want    bool
	}{
		{"off, password only", false, session(model.PrincipalUser, nil), false},
		{"on, password only", true, session(model.PrincipalUser, nil), true},
		{"on, second step taken", true, session(model.PrincipalUser, &at), false},
		{"on, identity", true, session(model.PrincipalIdentity, nil), false},
		{"off, identity", false, session(model.PrincipalIdentity, nil), false},
	} {
		if got := MfaRequired(tc.enforce, tc.session); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

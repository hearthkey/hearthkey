package organizations

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// A policy duration is at least five minutes and at most the instance's own;
// nil is the instance's.
func TestPolicyDuration(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	for _, tc := range []struct {
		seconds *int64
		want    time.Duration
		code    string
	}{
		{nil, 0, ""},
		{n(300), 5 * time.Minute, ""},
		{n(3600), time.Hour, ""},
		{n(299), 0, "setting_invalid"},
		{n(0), 0, "setting_invalid"},
		{n(-5), 0, "setting_invalid"},
		{n(3601), 0, "policy_exceeds_instance"},
	} {
		got, err := policyDuration("identityTokenTtl", tc.seconds, model.MaxIdentityTokenTTL)
		var coded *apierr.Error
		switch {
		case tc.code == "" && err != nil:
			t.Errorf("%v: %v", tc.seconds, err)
		case tc.code != "" && (!errors.As(err, &coded) || coded.Code != tc.code || coded.Params["setting"] != "identityTokenTtl"):
			t.Errorf("%v: %v, want %s", tc.seconds, err, tc.code)
		case tc.code == "" && tc.seconds == nil && got != nil:
			t.Errorf("nil: %v", got)
		case tc.code == "" && tc.seconds != nil && (got == nil || *got != tc.want):
			t.Errorf("%v: %v", *tc.seconds, got)
		}
		if tc.code == "policy_exceeds_instance" && coded != nil && coded.Params["max"] != int64(3600) {
			t.Errorf("max: %+v", coded.Params)
		}
	}
}

// Hidden roles are the hideable built-in project roles, once each in picker
// order; admin cannot be hidden and anything else is not a value.
func TestHiddenRoles(t *testing.T) {
	got, err := hiddenRoles([]string{"no-access", "viewer", "viewer"})
	if err != nil || !slices.Equal(got, []string{"viewer", "no-access"}) {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := hiddenRoles([]string{"admin"}); !errors.Is(err, authz.ErrRoleCannotBeHidden) {
		t.Fatalf("admin: %v", err)
	}
	if _, err := hiddenRoles([]string{"custom"}); err == nil {
		t.Fatal("custom was accepted")
	}
	if got, err := hiddenRoles([]string{}); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("none: %v %v", got, err)
	}
}

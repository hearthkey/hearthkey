package license

import (
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/license"
)

// GracePeriod is how long an instance keeps behaving as licensed after its
// lease or its subscription runs out, whichever is first, or after the
// licence service answers that the licence was revoked.
const GracePeriod = 30 * 24 * time.Hour

// standing is what a state is computed from: whether a key is held, the lease
// that verified for it, and when the service said the licence was revoked.
type standing struct {
	key       bool
	lease     *Lease
	revokedAt *time.Time
}

// stateAt computes the state at now, and when grace ends while in it. It is
// computed whenever it is asked, from what is stored, so an instance moves
// from licensed to grace to lapsed without anything having to run.
//
// A key with no lease that verifies is lapsed rather than community: a key
// was entered, nothing vouches for it, and lapsed is the state that refuses
// growth and nothing else. The other way to lapse — the key removed while
// licensed things exist — needs a count, which Client.Status adds.
func stateAt(s standing, now time.Time) (license.State, *time.Time) {
	switch {
	case !s.key:
		return license.StateCommunity, nil
	case s.lease == nil:
		return license.StateLapsed, nil
	}
	start := s.lease.ValidUntil
	if s.lease.SubscriptionEndsAt.Before(start) {
		start = s.lease.SubscriptionEndsAt
	}
	if s.revokedAt != nil && s.revokedAt.Before(start) {
		start = *s.revokedAt
	}
	end := start.Add(GracePeriod)
	switch {
	case now.Before(start):
		return license.StateLicensed, nil
	case now.Before(end):
		return license.StateGrace, &end
	default:
		return license.StateLapsed, nil
	}
}

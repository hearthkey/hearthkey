package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// How long a session or a machine token may live is the instance's, shortened
// for a principal an organization owns by that organization's policy: its
// sessions and CLI tokens are issued with the shorter idle and absolute
// lifetimes, its machine tokens with the shorter life. The policy is read
// again on every use, so shortening it lands on the next request rather than
// on the next sign-in, and a session past the shorter limit stops resolving
// at all. Whoever an organization does not own is judged by the instance's
// limits here; what an organization asks of them is asked at its door, by age
// alone, and nowhere else.

// lifetimes are the limits one principal's sessions and tokens live under.
type lifetimes struct {
	// idle is how long a session lives from its last use, max how far use
	// can extend it past its creation, and token the fixed life of a machine
	// token.
	idle, max, token time.Duration
}

// instanceLifetimes are the instance's own limits, which every other limit
// shortens.
func instanceLifetimes() lifetimes {
	return lifetimes{idle: SessionTTL, max: SessionMaxTTL, token: IdentityTokenTTL}
}

// lifetimesOf reads the limits of a principal: the instance's, shortened by
// the organization that owns them. It costs a query, so a caller that already
// knows the principal is instance-level does not ask.
func (s *Service) lifetimesOf(ctx context.Context, p model.Principal) (lifetimes, error) {
	l := instanceLifetimes()
	caps, err := s.st.OwnerLifetimes(ctx, p)
	if err != nil {
		return lifetimes{}, fmt.Errorf("owner lifetimes: %w", err)
	}
	l.idle = shorter(l.idle, caps.SessionIdleTimeout)
	l.max = shorter(l.max, caps.SessionMaxLifetime)
	l.token = shorter(l.token, caps.IdentityTokenTTL)
	return l, nil
}

// shorter is d, or the cap when there is one and it is shorter: a policy can
// only shorten what the instance allows.
func shorter(d time.Duration, limit *time.Duration) time.Duration {
	if limit != nil && *limit < d {
		return *limit
	}
	return d
}

// sessionExpiry is when a session created at createdAt and used at now runs
// out: idle after this use, and never past its absolute limit.
func (l lifetimes) sessionExpiry(createdAt, now time.Time) time.Time {
	expires := now.Add(l.idle)
	if latest := createdAt.Add(l.max); expires.After(latest) {
		return latest
	}
	return expires
}

// issueExpiry clamps the expiry a login path asked for to these limits: a
// machine token's life from its creation, a session's idle and absolute
// lifetimes.
func (l lifetimes) issueExpiry(kind model.TokenKind, createdAt, now, asked time.Time) time.Time {
	limit := l.sessionExpiry(createdAt, now)
	if kind == model.TokenIdentity {
		limit = createdAt.Add(l.token)
	}
	if asked.After(limit) {
		return limit
	}
	return asked
}

// allows reports whether a token still lives under these limits at now. The
// stored expiry was set under the limits in force when it was last used; this
// is what makes a limit shortened since then hold at once.
func (l lifetimes) allows(tok model.AccessToken, now time.Time) bool {
	age := now.Sub(tok.CreatedAt)
	if tok.Principal.Type == model.PrincipalIdentity {
		return age <= l.token
	}
	last := tok.CreatedAt
	if tok.LastUsedAt != nil {
		last = *tok.LastUsedAt
	}
	return age <= l.max && now.Sub(last) <= l.idle
}

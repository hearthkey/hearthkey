package auth

import (
	"sync"
	"time"
)

// failureLimiter counts failed logins per key (an email or a client id) in a
// sliding window. It lives in memory: a restart forgets the counts, which is
// acceptable for one server at homelab scale, and it is scoped to the
// credential rather than the client address so a guess from anywhere counts.
type failureLimiter struct {
	mu       sync.Mutex
	limit    int
	window   time.Duration
	failures map[string][]time.Time
	lastGC   time.Time
}

func newFailureLimiter(limit int, window time.Duration) *failureLimiter {
	return &failureLimiter{limit: limit, window: window, failures: make(map[string][]time.Time)}
}

// blocked reports whether key has reached the limit, and if so how long until
// the oldest counted failure leaves the window.
func (l *failureLimiter) blocked(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gc(now)
	recent := l.prune(key, now)
	if len(recent) < l.limit {
		return false, 0
	}
	return true, recent[0].Add(l.window).Sub(now)
}

// fail records one failed attempt for key.
func (l *failureLimiter) fail(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures[key] = append(l.prune(key, now), now)
}

// reset forgets key after a successful login.
func (l *failureLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}

// prune drops failures outside the window and returns what is left. Callers hold mu.
func (l *failureLimiter) prune(key string, now time.Time) []time.Time {
	all := l.failures[key]
	cutoff := now.Add(-l.window)
	i := 0
	for i < len(all) && !all[i].After(cutoff) {
		i++
	}
	recent := all[i:]
	if len(recent) == 0 {
		delete(l.failures, key)
		return nil
	}
	l.failures[key] = recent
	return recent
}

// gc walks every key once per window so keys that are never retried do not
// accumulate. Callers hold mu.
func (l *failureLimiter) gc(now time.Time) {
	if now.Sub(l.lastGC) < l.window {
		return
	}
	l.lastGC = now
	for key := range l.failures {
		l.prune(key, now)
	}
}

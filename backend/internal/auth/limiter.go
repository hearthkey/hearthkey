package auth

import (
	"context"
	"sync"
	"time"
)

// Failed credential checks are limited on two axes. Per client address, a
// sliding-window budget across every credential refuses further attempts
// before any work is done, so a guesser is turned away cheaply and only the
// address they are using is affected. Per credential, attempts are never
// refused up front: they are serialised and, once the credential has spent
// its free failures, delayed with exponential backoff before the password is
// checked. A correct password therefore always succeeds, at worst after one
// delay, while guessing one credential is slow however many connections or
// addresses the guesser spreads it over. Both live in memory: a restart
// forgets the counts, which is acceptable for one server.
const (
	// addressFailureLimit failures from one address within addressFailureWindow,
	// on any credential, block the address until the oldest failure ages out.
	addressFailureLimit  = 50
	addressFailureWindow = 15 * time.Minute

	// loginFailureLimit failures per credential within loginFailureWindow are
	// free. Every failure past that doubles the delay on the next attempt,
	// from backoffBase up to backoffMax.
	loginFailureLimit  = 5
	loginFailureWindow = 15 * time.Minute
	backoffBase        = time.Second
	backoffMax         = 30 * time.Second
	// backoffMaxWaiters bounds the goroutines queued on one credential. Beyond
	// it, arrivals are refused at once rather than piling up.
	backoffMaxWaiters = 4
)

// failureLimiter counts failures per key in a sliding window and hard-blocks
// a key that reaches the limit. It keys the address dimension.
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

// reset forgets key.
func (l *failureLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}

// prune drops failures outside the window and returns what is left. Callers hold mu.
func (l *failureLimiter) prune(key string, now time.Time) []time.Time {
	recent := pruneBefore(l.failures[key], now.Add(-l.window))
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

// pruneBefore returns the suffix of the ascending stamps that is after cutoff.
func pruneBefore(stamps []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(stamps) && !stamps[i].After(cutoff) {
		i++
	}
	return stamps[i:]
}

// backoffLimiter keys the credential dimension: one verification at a time
// per key, delayed once the key is past its free failures.
type backoffLimiter struct {
	mu         sync.Mutex
	free       int
	window     time.Duration
	base, max  time.Duration
	maxWaiters int
	keys       map[string]*backoffKey
	lastGC     time.Time
	// sleep waits out a delay; tests replace it.
	sleep func(ctx context.Context, d time.Duration) error
}

type backoffKey struct {
	failures []time.Time
	// slot has capacity one: whoever holds the token is verifying.
	slot chan struct{}
	// waiting counts goroutines queued for slot, not the holder.
	waiting int
}

func newBackoffLimiter(free int, window, maxDelay time.Duration, maxWaiters int) *backoffLimiter {
	return &backoffLimiter{
		free: free, window: window, base: backoffBase, max: maxDelay, maxWaiters: maxWaiters,
		keys:  make(map[string]*backoffKey),
		sleep: sleepContext,
	}
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// acquire waits for key's turn and then for its current delay, and returns
// the function that gives the turn back. It refuses with a RateLimitedError
// only when the queue for the key is full; the delay itself never refuses.
func (l *backoffLimiter) acquire(ctx context.Context, key string, now func() time.Time) (release func(), err error) {
	l.mu.Lock()
	l.gc(now())
	k := l.get(key)
	if k.waiting >= l.maxWaiters {
		d := l.delay(len(l.prune(k, now())))
		l.mu.Unlock()
		return nil, &RateLimitedError{RetryAfter: max(d, l.base)}
	}
	k.waiting++
	l.mu.Unlock()

	select {
	case k.slot <- struct{}{}:
	case <-ctx.Done():
		l.mu.Lock()
		k.waiting--
		l.mu.Unlock()
		return nil, ctx.Err()
	}
	l.mu.Lock()
	k.waiting--
	d := l.delay(len(l.prune(k, now())))
	l.mu.Unlock()
	if d > 0 {
		if err := l.sleep(ctx, d); err != nil {
			<-k.slot
			return nil, err
		}
	}
	return func() { <-k.slot }, nil
}

// fail records a failure for key. It reports whether the key was already
// past its free failures, in which case the caller answers with the delay
// the next attempt will pay rather than a plain credential error.
func (l *backoffLimiter) fail(key string, now time.Time) (over bool, next time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := l.get(key)
	before := len(l.prune(k, now))
	k.failures = append(k.failures, now)
	return before >= l.free, l.delay(before + 1)
}

// reset forgets key's failures after a success. The slot stays, because
// other attempts on the key may be queued on it.
func (l *backoffLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if k, ok := l.keys[key]; ok {
		k.failures = nil
	}
}

// delay is what an attempt pays after count failures in the window.
func (l *backoffLimiter) delay(count int) time.Duration {
	over := count - l.free
	if over < 0 {
		return 0
	}
	if over >= 16 { // past any sensible cap; avoid shifting into overflow
		return l.max
	}
	return min(l.base<<over, l.max)
}

// get returns key's record, creating it. Callers hold mu.
func (l *backoffLimiter) get(key string) *backoffKey {
	k, ok := l.keys[key]
	if !ok {
		k = &backoffKey{slot: make(chan struct{}, 1)}
		l.keys[key] = k
	}
	return k
}

// prune drops k's failures outside the window and returns what is left. Callers hold mu.
func (l *backoffLimiter) prune(k *backoffKey, now time.Time) []time.Time {
	k.failures = pruneBefore(k.failures, now.Add(-l.window))
	return k.failures
}

// gc drops idle keys once per window: no failures left, nobody verifying
// and nobody waiting. Callers hold mu.
func (l *backoffLimiter) gc(now time.Time) {
	if now.Sub(l.lastGC) < l.window {
		return
	}
	l.lastGC = now
	for key, k := range l.keys {
		if len(l.prune(k, now)) == 0 && k.waiting == 0 && len(k.slot) == 0 {
			delete(l.keys, key)
		}
	}
}

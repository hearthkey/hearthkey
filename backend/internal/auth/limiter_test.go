package auth

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestFailureLimiter(t *testing.T) {
	l := newFailureLimiter(3, time.Minute)
	now := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)

	for i := range 3 {
		if blocked, _ := l.blocked("a@b", now); blocked {
			t.Fatalf("blocked after %d failures", i)
		}
		l.fail("a@b", now.Add(time.Duration(i)*time.Second))
	}
	blocked, wait := l.blocked("a@b", now.Add(3*time.Second))
	if !blocked || wait != 57*time.Second {
		t.Fatalf("blocked=%v wait=%s", blocked, wait)
	}
	if blocked, _ := l.blocked("other@b", now); blocked {
		t.Fatal("keys are not independent")
	}
	// The oldest failure leaves the window and one attempt is allowed again.
	if blocked, _ := l.blocked("a@b", now.Add(61*time.Second)); blocked {
		t.Fatal("still blocked after the window")
	}
	// Failures at +0s and +1s have left the window; the one at +2s still counts.
	l.fail("a@b", now.Add(61*time.Second))
	if blocked, _ := l.blocked("a@b", now.Add(61*time.Second)); blocked {
		t.Fatal("blocked with two failures in the window")
	}
	l.fail("a@b", now.Add(61*time.Second))
	if blocked, _ := l.blocked("a@b", now.Add(61*time.Second)); !blocked {
		t.Fatal("expected the sliding window to reach the limit again")
	}
	l.reset("a@b")
	if blocked, _ := l.blocked("a@b", now.Add(61*time.Second)); blocked {
		t.Fatal("blocked after reset")
	}
}

func TestFailureLimiterGC(t *testing.T) {
	l := newFailureLimiter(5, 30*time.Second)
	now := time.Now()
	l.fail("stale", now)
	l.blocked("fresh", now.Add(time.Minute))
	if _, ok := l.failures["stale"]; ok {
		t.Fatal("stale key survived gc")
	}
}

func TestBackoffLimiterSchedule(t *testing.T) {
	l := newBackoffLimiter(2, time.Minute, 5*time.Second, 4)
	for count, want := range []time.Duration{0, 0, time.Second, 2 * time.Second, 4 * time.Second, 5 * time.Second, 5 * time.Second} {
		if got := l.delay(count); got != want {
			t.Errorf("delay(%d) = %s, want %s", count, got, want)
		}
	}
	if got := l.delay(1000); got != 5*time.Second {
		t.Errorf("delay(1000) = %s", got)
	}

	now := time.Date(2026, 9, 9, 12, 0, 0, 0, time.UTC)
	var slept []time.Duration
	l.sleep = func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }
	clock := func() time.Time { return now }
	ctx := context.Background()

	attempt := func() (over bool, next time.Duration) {
		release, err := l.acquire(ctx, "k", clock)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		return l.fail("k", now)
	}
	if over, next := attempt(); over || next != 0 {
		t.Fatalf("first failure over=%v next=%s", over, next)
	}
	if over, next := attempt(); over || next != time.Second {
		t.Fatalf("second failure over=%v next=%s", over, next)
	}
	if over, next := attempt(); !over || next != 2*time.Second {
		t.Fatalf("third failure over=%v next=%s", over, next)
	}
	if len(slept) != 1 || slept[0] != time.Second {
		t.Fatalf("slept %v", slept)
	}
	// Failures leave the window; reset clears them at once.
	now = now.Add(61 * time.Second)
	if over, _ := attempt(); over {
		t.Fatal("failure counted past the window")
	}
	l.fail("k", now)
	l.reset("k")
	if _, next := l.fail("k", now); next != 0 {
		t.Fatalf("counted after reset: next %s", next)
	}
}

// One verification at a time per key: the second caller waits for the first
// to release, and more than maxWaiters queued are refused outright.
func TestBackoffLimiterSerialises(t *testing.T) {
	l := newBackoffLimiter(5, time.Minute, time.Second, 1)
	ctx := context.Background()
	release, err := l.acquire(ctx, "k", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	var second atomic.Bool
	got := make(chan error, 1)
	go func() {
		r, err := l.acquire(ctx, "k", time.Now)
		if err == nil {
			second.Store(true)
			r()
		}
		got <- err
	}()
	// Wait until the second caller is queued, then a third is one too many.
	deadline := time.Now().Add(2 * time.Second)
	for {
		l.mu.Lock()
		waiting := l.keys["k"].waiting
		l.mu.Unlock()
		if waiting == 1 || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	var limited *RateLimitedError
	if _, err := l.acquire(ctx, "k", time.Now); !errors.As(err, &limited) || limited.RetryAfter != time.Second {
		t.Fatalf("third caller: %v", err)
	}
	if second.Load() {
		t.Fatal("second caller ran while the first held the slot")
	}
	// Other keys are not queued behind this one.
	if r, err := l.acquire(ctx, "other", time.Now); err != nil {
		t.Fatal(err)
	} else {
		r()
	}
	release()
	if err := <-got; err != nil || !second.Load() {
		t.Fatalf("second caller after release: %v", err)
	}
	// A caller that gives up while queued is not counted as waiting.
	release, _ = l.acquire(ctx, "k", time.Now)
	cctx, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
	defer cancel()
	if _, err := l.acquire(cctx, "k", time.Now); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancelled waiter: %v", err)
	}
	release()
	l.mu.Lock()
	waiting := l.keys["k"].waiting
	l.mu.Unlock()
	if waiting != 0 {
		t.Fatalf("waiting = %d after cancel", waiting)
	}
}

func TestBackoffLimiterGC(t *testing.T) {
	l := newBackoffLimiter(5, 30*time.Second, time.Second, 4)
	now := time.Now()
	l.fail("stale", now)
	held, _ := l.acquire(context.Background(), "busy", func() time.Time { return now })
	l.gc(now.Add(time.Minute))
	if _, ok := l.keys["stale"]; ok {
		t.Fatal("stale key survived gc")
	}
	if _, ok := l.keys["busy"]; !ok {
		t.Fatal("a held key was collected")
	}
	held()
}

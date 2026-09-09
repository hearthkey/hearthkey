package auth

import (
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

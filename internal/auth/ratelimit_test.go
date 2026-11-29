package auth

import (
	"fmt"
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	t.Parallel()
	c := &clock{t: time.Unix(1000, 0)}
	l := newRateLimiter(2, time.Minute, c.Now)

	for i := range 2 {
		if wait := l.allow("a"); wait != 0 {
			t.Fatalf("attempt %d wait = %v, want 0", i+1, wait)
		}
	}
	if wait := l.allow("a"); wait != time.Minute {
		t.Fatalf("third attempt wait = %v, want 1m", wait)
	}
	if l.allow("b") != 0 {
		t.Fatal("keys are independent")
	}
	c.Advance(30 * time.Second)
	if wait := l.allow("a"); wait != 30*time.Second {
		t.Fatalf("wait = %v, want 30s", wait)
	}
	c.Advance(30 * time.Second)
	if l.allow("a") != 0 {
		t.Fatal("new window must reset the count")
	}
}

func TestRateLimiter_SweepsExpiredKeys(t *testing.T) {
	t.Parallel()
	c := &clock{t: time.Unix(1000, 0)}
	l := newRateLimiter(1, time.Minute, c.Now)
	for i := range maxLimiterKeys {
		l.allow(fmt.Sprint(i))
	}
	c.Advance(time.Minute)
	l.allow("new")
	if len(l.windows) != 1 {
		t.Fatalf("windows = %d after sweep, want 1", len(l.windows))
	}
}

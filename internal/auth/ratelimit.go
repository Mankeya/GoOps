package auth

import (
	"sync"
	"time"
)

// maxLimiterKeys bounds memory: past it, expired windows are swept.
const maxLimiterKeys = 10_000

type window struct {
	start time.Time
	count int
}

// rateLimiter is an in-memory fixed-window limiter per key (ADR 0007:
// shared limits across instances need Redis and a new ADR).
type rateLimiter struct {
	mu      sync.Mutex
	limit   int
	period  time.Duration
	now     func() time.Time
	windows map[string]window
}

func newRateLimiter(limit int, period time.Duration, now func() time.Time) *rateLimiter {
	return &rateLimiter{limit: limit, period: period, now: now, windows: make(map[string]window)}
}

// allow counts one attempt for key and reports how long to wait when the
// limit is exceeded (0 when allowed).
func (l *rateLimiter) allow(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	w, ok := l.windows[key]
	if !ok || now.Sub(w.start) >= l.period {
		if len(l.windows) >= maxLimiterKeys {
			l.sweep(now)
		}
		w = window{start: now}
	}
	w.count++
	l.windows[key] = w
	if w.count > l.limit {
		return w.start.Add(l.period).Sub(now)
	}
	return 0
}

func (l *rateLimiter) sweep(now time.Time) {
	for k, w := range l.windows {
		if now.Sub(w.start) >= l.period {
			delete(l.windows, k)
		}
	}
}

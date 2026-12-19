package auth

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type rateEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// KeyRateLimiter provides an in-memory per-key (typically client IP) token-bucket rate limiter
// with lazy eviction to keep memory bounded on low-RAM VPS hosts.
type KeyRateLimiter struct {
	mu        sync.Mutex
	entries   map[string]*rateEntry
	r         rate.Limit
	burst     int
	ttl       time.Duration
	lastSweep time.Time
}

// NewKeyRateLimiter creates a limiter allowing r events/sec with burst capacity.
func NewKeyRateLimiter(r rate.Limit, burst int, idleTTL time.Duration) *KeyRateLimiter {
	if idleTTL <= 0 {
		idleTTL = 10 * time.Minute
	}
	return &KeyRateLimiter{
		entries:   make(map[string]*rateEntry),
		r:         r,
		burst:     burst,
		ttl:       idleTTL,
		lastSweep: time.Now(),
	}
}

// Allow consumes one token for key, returning false when rate limited.
func (l *KeyRateLimiter) Allow(key string) bool {
	return l.AllowAt(key, time.Now())
}

// AllowAt is the deterministic clock variant used for unit tests.
func (l *KeyRateLimiter) AllowAt(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastSweep) >= l.ttl {
		for k, e := range l.entries {
			if now.Sub(e.lastSeen) >= l.ttl {
				delete(l.entries, k)
			}
		}
		l.lastSweep = now
	}

	e, ok := l.entries[key]
	if !ok {
		e = &rateEntry{limiter: rate.NewLimiter(l.r, l.burst)}
		l.entries[key] = e
	}
	e.lastSeen = now
	return e.limiter.AllowN(now, 1)
}

package auth

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limiter is a set of token buckets, one per key (an address, an email, a team).
type Limiter struct {
	mu      sync.Mutex
	every   rate.Limit
	burst   int
	entries map[string]*entry
}

type entry struct {
	limiter *rate.Limiter
	seen    time.Time
}

// NewLimiter allows burst requests at once, then one per interval.
func NewLimiter(interval time.Duration, burst int) *Limiter {
	return &Limiter{every: rate.Every(interval), burst: burst, entries: map[string]*entry{}}
}

// Allow reports whether the key may make a request now.
func (limiter *Limiter) Allow(key string) bool {
	limiter.mu.Lock()
	defer limiter.mu.Unlock()

	now := time.Now()
	item, found := limiter.entries[key]
	if !found {
		item = &entry{limiter: rate.NewLimiter(limiter.every, limiter.burst)}
		limiter.entries[key] = item
		// Forget keys that have been quiet, so the map cannot grow without end.
		if len(limiter.entries) > 10000 {
			for other, value := range limiter.entries {
				if now.Sub(value.seen) > 10*time.Minute {
					delete(limiter.entries, other)
				}
			}
		}
	}
	item.seen = now

	return item.limiter.Allow()
}

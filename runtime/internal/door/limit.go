package door

import (
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

// DefaultBuckets is how many buckets a limiter holds at most, so a flood of distinct callers cannot grow it.
const DefaultBuckets = 100_000

// sweepBatch is how many held buckets one call looks at to drop the full ones, so no call scans them all.
const sweepBatch = 8

func spanOf(per string) time.Duration {
	switch per {
	case "sec":
		return time.Second
	case "min":
		return time.Minute
	case "hour":
		return time.Hour
	default:
		return 24 * time.Hour
	}
}

// shape is a route's bucket: one token every interval, and room for burst tokens.
type shape struct {
	interval time.Duration
	burst    int
}

func shapeOf(limit *entries.RateLimit) shape {
	burst := limit.Burst
	if burst < limit.Count {
		burst = limit.Count
	}
	return shape{interval: spanOf(limit.Per) / time.Duration(limit.Count), burst: burst}
}

// Limiter is a token bucket per caller per route, kept as the time the bucket is full again: a call spends one token
// by moving that time one interval on, and is refused while it would sit more than burst minus one intervals ahead.
// A full bucket is the same as none, so it is dropped, and the limiter never holds more than its cap.
type Limiter struct {
	mu   sync.Mutex
	full map[string]time.Time
	cap  int
}

// NewLimiter returns a limiter holding no bucket, capped at DefaultBuckets.
func NewLimiter() *Limiter {
	return NewLimiterOf(DefaultBuckets)
}

// NewLimiterOf returns a limiter that holds at most size buckets.
func NewLimiterOf(size int) *Limiter {
	return &Limiter{full: map[string]time.Time{}, cap: max(1, size)}
}

// Allow spends one token of a caller's bucket on a route and says how long to wait when none is left. A route with no
// limit always passes.
func (l *Limiter) Allow(key string, route entries.Route, now time.Time) (bool, time.Duration) {
	return l.take(key, route, now, true)
}

// Check says whether a caller's bucket on a route holds a token now, and how long to wait when not, spending none.
func (l *Limiter) Check(key string, route entries.Route, now time.Time) (bool, time.Duration) {
	return l.take(key, route, now, false)
}

func (l *Limiter) take(key string, route entries.Route, now time.Time, spend bool) (bool, time.Duration) {
	if route.RateLimit == nil || route.RateLimit.Count <= 0 {
		return true, 0
	}
	bucket := shapeOf(route.RateLimit)
	id := key + "\x00" + route.Kind + "\x00" + route.Address
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	fullAt, held := l.full[id]
	if !held || fullAt.Before(now) {
		fullAt = now
	}
	ahead := fullAt.Sub(now)
	room := time.Duration(bucket.burst-1) * bucket.interval
	if ahead > room {
		return false, ahead - room
	}
	if spend {
		l.hold(id, fullAt.Add(bucket.interval))
	}
	return true, 0
}

// hold keeps a bucket, making room first by dropping one held bucket when the limiter is at its cap.
func (l *Limiter) hold(id string, fullAt time.Time) {
	if _, held := l.full[id]; !held && len(l.full) >= l.cap {
		for other := range l.full {
			delete(l.full, other)
			break
		}
	}
	l.full[id] = fullAt
}

// sweep drops up to sweepBatch buckets that are full again by now.
func (l *Limiter) sweep(now time.Time) {
	looked := 0
	for id, fullAt := range l.full {
		if looked == sweepBatch {
			return
		}
		looked++
		if !fullAt.After(now) {
			delete(l.full, id)
		}
	}
}

// Open counts the buckets held now.
func (l *Limiter) Open() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.full)
}

package door

import (
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// perMinute is the span of a rate limit refilled each minute.
const perMinute = "min"

func spanOf(per string) time.Duration {
	switch per {
	case "sec":
		return time.Second
	case perMinute:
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

// Buckets is where a limiter keeps its buckets: the store, which takes a token in one atomic step.
type Buckets interface {
	TakeToken(take store.Take) (store.Taken, error)
}

// Limiter is a token bucket per caller per route. It holds the shape of each route's bucket and asks its store for
// the bucket, so two guards on one durable store share it and a restart does not refill it.
type Limiter struct {
	buckets Buckets
}

// NewLimiter returns a limiter over buckets held in this process, capped at memory.DefaultBuckets.
func NewLimiter() *Limiter {
	return NewLimiterOf(memory.DefaultBuckets)
}

// NewLimiterOf returns a limiter over buckets held in this process, at most size of them.
func NewLimiterOf(size int) *Limiter {
	held := memory.New()
	held.LimitBuckets(size)
	return &Limiter{buckets: held}
}

// NewStoredLimiter returns a limiter over the buckets of a store.
func NewStoredLimiter(buckets Buckets) *Limiter {
	return &Limiter{buckets: buckets}
}

// Allow spends one token of a caller's bucket on a route and says how long to wait when none is left. A route with no
// limit always passes, and a store that does not answer passes nothing.
func (l *Limiter) Allow(key string, route entries.Route, now time.Time) (bool, time.Duration) {
	ok, wait, _ := l.take(key, route, now, true)
	return ok, wait
}

// Check says whether a caller's bucket on a route holds a token now, and how long to wait when not, spending none.
func (l *Limiter) Check(key string, route entries.Route, now time.Time) (bool, time.Duration) {
	ok, wait, _ := l.take(key, route, now, false)
	return ok, wait
}

func (l *Limiter) take(key string, route entries.Route, now time.Time, spend bool) (bool, time.Duration, error) {
	if route.RateLimit == nil || route.RateLimit.Count <= 0 {
		return true, 0, nil
	}
	bucket := shapeOf(route.RateLimit)
	taken, err := l.buckets.TakeToken(store.Take{
		ID: key + "\x00" + route.Kind + "\x00" + route.Address, Interval: bucket.interval, Burst: bucket.burst,
		Now: now, Spend: spend,
	})
	if err != nil {
		return false, 0, fmt.Errorf("%w: taking a rate limit token: %w", ErrStoreDown, err)
	}
	return taken.OK, taken.Wait, nil
}

// Open counts the buckets held now, by a store that counts them.
func (l *Limiter) Open() int {
	if counted, ok := l.buckets.(interface{ Buckets() int }); ok {
		return counted.Buckets()
	}
	return 0
}

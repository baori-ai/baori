package door

import (
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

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

type window struct {
	ends  time.Time
	count int
}

// Limiter is a fixed window per key per route. A rolled window is dropped, so memory stays bounded by the live keys and
// routes.
type Limiter struct {
	mu      sync.Mutex
	windows map[string]window
}

// NewLimiter returns a limiter with no window open.
func NewLimiter() *Limiter {
	return &Limiter{windows: map[string]window{}}
}

// Allow counts one call of a key on a route and says how long to wait when it is over the limit. A route with no limit
// always passes.
func (l *Limiter) Allow(key string, route entries.Route, now time.Time) (bool, time.Duration) {
	if route.RateLimit == nil {
		return true, 0
	}
	span := spanOf(route.RateLimit.Per)
	id := key + "\x00" + route.Kind + "\x00" + route.Address
	l.mu.Lock()
	defer l.mu.Unlock()
	for other, open := range l.windows {
		if !now.Before(open.ends) {
			delete(l.windows, other)
		}
	}
	current, open := l.windows[id]
	if !open {
		current = window{ends: now.Truncate(span).Add(span)}
	}
	if current.count >= route.RateLimit.Count {
		return false, current.ends.Sub(now)
	}
	current.count++
	l.windows[id] = current
	return true, 0
}

// Open counts the windows held now.
func (l *Limiter) Open() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.windows)
}

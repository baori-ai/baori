// Package ratelimit tells a loop that a far side its own calls reached answered 429, so the next page runs on fewer
// lanes. The mark travels on the context of the call and lives in this process only: two servers share none.
package ratelimit

import (
	"context"
	"net/http"
	"sync/atomic"
)

type key struct{}

// Seen is whether calls made under one context met a rate limit.
type Seen struct {
	met   atomic.Bool
	outer *Seen
}

// Watch gives a context whose calls are watched. A rate limit met under it counts for every watch it sits in, so a
// loop inside a loop slows both.
func Watch(ctx context.Context) (context.Context, *Seen) {
	outer, _ := ctx.Value(key{}).(*Seen)
	seen := &Seen{outer: outer}
	return context.WithValue(ctx, key{}, seen), seen
}

// Take says whether a rate limit was met since the last Take.
func (s *Seen) Take() bool {
	return s.met.Swap(false)
}

// Answered notes the status a far side answered a call made under the context. Only 429 is a rate limit, and a call
// nobody watches is not counted.
func Answered(ctx context.Context, status int) {
	if status != http.StatusTooManyRequests {
		return
	}
	seen, _ := ctx.Value(key{}).(*Seen)
	for ; seen != nil; seen = seen.outer {
		seen.met.Store(true)
	}
}

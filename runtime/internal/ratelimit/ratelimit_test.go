package ratelimit_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/ratelimit"
)

func TestOnlyA429IsCountedAndOnlyOnceForEveryWatchItIsMadeUnder(t *testing.T) {
	ratelimit.Answered(context.Background(), http.StatusTooManyRequests)
	outerCtx, outer := ratelimit.Watch(context.Background())
	innerCtx, inner := ratelimit.Watch(outerCtx)
	ratelimit.Answered(innerCtx, http.StatusServiceUnavailable)
	if outer.Take() || inner.Take() {
		t.Error("a 503 was counted as a rate limit")
	}
	ratelimit.Answered(innerCtx, http.StatusTooManyRequests)
	if !inner.Take() || !outer.Take() || inner.Take() || outer.Take() {
		t.Error("a 429 in the inner watch must be told once to each watch")
	}
	ratelimit.Answered(outerCtx, http.StatusTooManyRequests)
	if inner.Take() || !outer.Take() {
		t.Error("a 429 of the outer watch must stay with it")
	}
}

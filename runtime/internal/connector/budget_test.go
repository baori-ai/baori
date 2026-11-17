package connector_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector"
)

func limitedOnce() *recorder {
	calls := 0
	return &recorder{replies: func(request *http.Request, _ int) reply {
		if answer, ok := tokenReply(request); ok {
			return answer
		}
		calls++
		if calls == 1 {
			return reply{status: http.StatusTooManyRequests, headers: map[string]string{retryHeader: "7"}}
		}
		return reply{status: http.StatusOK, headers: map[string]string{contentType: jsonType}, body: `{}`}
	}}
}

func TestTD01M7ASCM0GAC49ARateLimitWaitsItsRetryAfterAndCountsTowardTheBudget(t *testing.T) {
	calls := executor(limitedOnce())
	var waits []time.Duration
	calls.Sleep = func(_ context.Context, wait time.Duration) error {
		waits = append(waits, wait)
		return nil
	}
	ctx, budget := connector.WithBudget(context.Background(), 2)
	if _, err := calls.Call(ctx, listGrant, map[string]any{}); err != nil {
		t.Fatalf("want the retry after the wait answered, got %v", err)
	}
	if !slices.Equal(waits, []time.Duration{7 * time.Second}) || budget.Left() != 0 {
		t.Fatalf("want one wait of the Retry-After and both attempts counted, got %v and %d left", waits,
			budget.Left())
	}
	if tally := calls.Tally(); tally.Calls != 2 || tally.Retries != 1 {
		t.Fatalf("want two attempts and one retry, got %+v", tally)
	}
}

func TestTD01M7ASCM0GAC49ARateLimitThatSpendsTheBudgetEndsTheCallUnwaited(t *testing.T) {
	doer := limitedOnce()
	calls := executor(doer)
	waited := false
	calls.Sleep = func(context.Context, time.Duration) error {
		waited = true
		return nil
	}
	ctx, _ := connector.WithBudget(context.Background(), 1)
	if _, err := calls.Call(ctx, listGrant, map[string]any{}); !errors.Is(err, connector.ErrBound) || waited {
		t.Fatalf("want the spent budget told apart and no wait, got %v, waited %v", err, waited)
	}
	if _, err := calls.Call(ctx, listGrant, map[string]any{}); !errors.Is(err, connector.ErrBound) {
		t.Fatalf("want a call on a spent budget refused, got %v", err)
	}
	if len(doer.sent) != 1 {
		t.Fatalf("want one request sent, got %d", len(doer.sent))
	}
	if !connector.Spend(context.Background()) {
		t.Fatal("want a context with no budget to always have an attempt")
	}
}

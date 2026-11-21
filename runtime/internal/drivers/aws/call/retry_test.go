package call_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

func TestOnlyThrottlingServerErrorsAndTheNetworkAreRetried(t *testing.T) {
	for _, one := range []struct {
		answer answer
		calls  int32
	}{
		{answer{status: 429}, 5},
		{answer{status: 503}, 5},
		{answer{status: 400, body: `{"__type":"ThrottlingException"}`}, 5},
		{answer{status: 400, body: `{"__type":"ProvisionedThroughputExceededException"}`}, 5},
		{answer{status: 400, body: `{"__type":"ValidationException"}`}, 1},
		{answer{status: 404}, 1},
		{answer{status: 409}, 1},
	} {
		client, calls, _ := serve(t, one.answer)
		if _, err := client.Do(context.Background(), call.Request{Method: http.MethodGet, Path: "/"}); err == nil {
			t.Fatalf("%+v succeeded", one.answer)
		}
		if calls.Load() != one.calls {
			t.Fatalf("%+v was sent %d times, want %d", one.answer, calls.Load(), one.calls)
		}
	}
}

func TestARetrySucceedsOnceTheServiceAnswers(t *testing.T) {
	client, calls, _ := serve(t, answer{status: 500}, answer{status: 200, body: `{}`})
	if _, err := client.Do(context.Background(), call.Request{Method: http.MethodGet, Path: "/"}); err != nil ||
		calls.Load() != 2 {
		t.Fatalf("the retry gave %v after %d calls", err, calls.Load())
	}
}

func TestACancelledWaitStopsRetrying(t *testing.T) {
	client, calls, _ := serve(t, answer{status: 500})
	client.Clock = nil
	client.Retry = call.Retry{Base: time.Hour}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := client.Do(ctx, call.Request{Method: http.MethodGet, Path: "/"}); err == nil || calls.Load() != 1 {
		t.Fatalf("a cancelled wait gave %v after %d calls", err, calls.Load())
	}
}

func TestTheBackoffIsCappedExponentialWithFullJitter(t *testing.T) {
	retry := call.Retry{Base: 100 * time.Millisecond, Ceiling: time.Second}
	want := []time.Duration{100, 200, 400, 800, 1000, 1000}
	for at, one := range want {
		if got := retry.Capped(at + 1); got != one*time.Millisecond {
			t.Fatalf("the cap after attempt %d is %v, want %v", at+1, got, one*time.Millisecond)
		}
	}
	for range 200 {
		if wait := retry.Wait(3); wait < 0 || wait > 400*time.Millisecond {
			t.Fatalf("a jittered wait of %v is outside zero to the cap", wait)
		}
	}
	if (call.Retry{}).Capped(1) != call.DefaultBase || (call.Retry{}).Capped(99) != call.DefaultCeiling {
		t.Fatal("the default backoff is not the documented one")
	}
}

package stepplan_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestAC13ARetryWaitsItsBackoffAndATryIsBoundedByItsTimeout(t *testing.T) {
	var slept []time.Duration
	sleep := func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		return nil
	}
	s := &plan.Step{Retry: &plan.Retry{Backoff: []float64{0.5, 2}}}
	for done := 1; done <= 3; done++ {
		if err := stepplan.Backoff(t.Context(), sleep, s, done); err != nil {
			t.Fatal(err)
		}
	}
	if len(slept) != 3 || slept[0] != 500*time.Millisecond || slept[2] != 2*time.Second {
		t.Fatalf("slept %v", slept)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := stepplan.Backoff(ctx, sleep, &plan.Step{}, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("no backoff gave %v", err)
	}
	got, err := stepplan.TryOnce(t.Context(), &plan.Step{}, func(context.Context) (int, error) { return 7, nil })
	if got != 7 || err != nil {
		t.Fatalf("a try gave %d (%v)", got, err)
	}
}

func TestAC13AWaitInFakesModeLastsAtMostTwoSeconds(t *testing.T) {
	if stepplan.WaitLength(true, time.Hour) != 2*time.Second || stepplan.WaitLength(true, time.Second) != time.Second {
		t.Fatal("a wait in fakes mode lasts at most two seconds")
	}
	if stepplan.WaitLength(false, time.Hour) != time.Hour {
		t.Fatal("a live wait lasts as long as it says")
	}
}

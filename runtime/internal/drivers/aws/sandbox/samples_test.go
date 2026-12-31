package sandbox_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	probe "github.com/baori-ai/baori/runtime/internal/drivers/aws/sandbox"
)

func upTo(n int) []time.Duration {
	samples := make([]time.Duration, 0, n)
	for i := range n {
		samples = append(samples, time.Duration(n-i)*time.Millisecond)
	}
	return samples
}

// @obligation AC-149
func TestAC149TheP95OfFixedSamplesIsTheKnownOne(t *testing.T) {
	for _, one := range []struct {
		samples  []time.Duration
		p50, p95 time.Duration
	}{
		{nil, 0, 0},
		{upTo(1), time.Millisecond, time.Millisecond},
		{upTo(20), 10 * time.Millisecond, 19 * time.Millisecond},
		{upTo(21), 11 * time.Millisecond, 20 * time.Millisecond},
		{upTo(100), 50 * time.Millisecond, 95 * time.Millisecond},
	} {
		before := slices.Clone(one.samples)
		if got := probe.Percentile(one.samples, 50); got != one.p50 {
			t.Errorf("the p50 of %d samples is %v, not %v", len(one.samples), got, one.p50)
		}
		if got := probe.Percentile(one.samples, 95); got != one.p95 {
			t.Errorf("the p95 of %d samples is %v, not %v", len(one.samples), got, one.p95)
		}
		if !slices.Equal(before, one.samples) {
			t.Error("the samples were put in another order")
		}
	}
	if got := probe.Percentile(upTo(4), 0); got != time.Millisecond {
		t.Errorf("the lowest rank is %v", got)
	}
	if got := probe.Spread(upTo(20)); got != "20 samples, p50 10ms, p95 19ms, largest 20ms" {
		t.Errorf("the log reads %q", got)
	}
}

// @obligation AC-149
func TestAC149TheLatenessOfAScheduleCountsTheFirstStartOfEachDueTime(t *testing.T) {
	first := time.Date(2026, 11, 24, 11, 0, 0, 0, time.UTC)
	at := first.Add
	got := probe.Lateness(first, 2*time.Minute, []time.Time{
		at(2*time.Minute + 9*time.Second), at(-time.Second), at(5 * time.Second), at(65 * time.Second),
		at(8*time.Minute + time.Second),
	})
	if !slices.Equal(got, []time.Duration{5 * time.Second, 9 * time.Second, time.Second}) {
		t.Fatalf("the schedule was late by %v", got)
	}
}

// @obligation AC-149
func TestAC149TheLargestSizeAServiceTakesIsFoundToWithinTheStep(t *testing.T) {
	const high, step = 4096, 16
	for _, one := range []struct{ limit, accepted, refused int }{
		{1000, 992, 1008}, {9000, high, 0}, {0, 0, 1},
	} {
		accepted, refused, err := probe.Largest(1, high, step, func(size int) (bool, error) {
			return size <= one.limit, nil
		})
		if err != nil || accepted != one.accepted || refused != one.refused {
			t.Errorf("a limit of %d was read as between %d and %d, %v", one.limit, accepted, refused, err)
		}
	}
	down := errors.New("no answer")
	for _, failing := range []int{1, high, 2048} {
		_, _, err := probe.Largest(1, high, step, func(size int) (bool, error) {
			if size == failing {
				return false, down
			}
			return size < 3000, nil
		})
		if !errors.Is(err, down) {
			t.Errorf("a call that failed at %d gave %v", failing, err)
		}
	}
}

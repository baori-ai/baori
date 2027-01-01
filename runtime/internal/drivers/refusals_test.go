package drivers_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

func TestARefusalForWaitingRunsSaysHowManyAndSinceWhen(t *testing.T) {
	since := "2026-12-01T09:00:00Z"
	waiting := error(&drivers.RunsWaitingError{Runs: 3, Oldest: since})
	want := drivers.ErrPinned.Error() + ": 3 not finished, the oldest started at " + since
	if waiting.Error() != want || !errors.Is(waiting, drivers.ErrPinned) {
		t.Errorf("the refusal reads %q, want %q", waiting, want)
	}
	full := error(&drivers.PinLimitError{Releases: 6, Allowed: 5, Runs: 9, Oldest: since})
	want = "6 older releases would have runs that are not finished and 5 may, 9 runs in all, the oldest since " + since
	if full.Error() != want {
		t.Errorf("the refusal reads %q, want %q", full, want)
	}
}

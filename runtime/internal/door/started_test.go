package door_test

import (
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func plannedRuns(ids ...string) []door.Planned {
	runs := make([]door.Planned, 0, len(ids))
	for _, id := range ids {
		runs = append(runs, door.Planned{Type: contactCreation, ID: id, Repeat: door.RepeatKey{
			Scope: "webhook:crm\x00crm\x00follow-up", Key: id, Digest: door.Digest([]byte(id)), Now: moment(),
		}})
	}
	return runs
}

func startCounting(started *atomic.Int64) func(door.Planned) (string, error) {
	return func(door.Planned) (string, error) {
		return fmt.Sprintf("run_%d", started.Add(1)), nil
	}
}

func TestAC45AC46ThreeEventsStartThreeRunsAndAReplayAnswersTheSameIDsMarkedReplayed(t *testing.T) {
	repeats := door.NewRepeats(memory.New())
	var started atomic.Int64
	first := repeats.StartAll(plannedRuns("1", "2", "3"), startCounting(&started))
	if len(first.RunIDs) != 3 || first.Replayed || first.Status() != http.StatusAccepted {
		t.Fatalf("got %+v, want three new runs", first)
	}
	again := repeats.StartAll(plannedRuns("1", "2", "3"), startCounting(&started))
	if fmt.Sprint(again.RunIDs) != fmt.Sprint(first.RunIDs) || !again.Replayed || started.Load() != 3 {
		t.Errorf("the replay gave %+v with %d runs started", again, started.Load())
	}
	if none := repeats.StartAll(nil, startCounting(&started)); none.Status() != http.StatusOK || none.Replayed {
		t.Errorf("no run gave %+v, want 200 and not replayed", none)
	}
}

func TestAC48ANewEventInAReplayStartsOneRunAndTwoDeliveriesAtOnceStartThreeInTotal(t *testing.T) {
	repeats := door.NewRepeats(memory.New())
	var started atomic.Int64
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() { repeats.StartAll(plannedRuns("1", "2", "3"), startCounting(&started)) })
	}
	group.Wait()
	if started.Load() != 3 {
		t.Fatalf("two deliveries at once started %d runs, want 3", started.Load())
	}
	grown := repeats.StartAll(plannedRuns("1", "2", "3", "4"), startCounting(&started))
	if started.Load() != 4 || len(grown.RunIDs) != 4 || grown.Replayed {
		t.Errorf("a replay with one new event gave %+v with %d runs", grown, started.Load())
	}
}

func TestAC49ARunThatCannotStartAsksForAResendThatStartsOnlyTheMissingRun(t *testing.T) {
	repeats := door.NewRepeats(memory.New())
	var started atomic.Int64
	failing := func(run door.Planned) (string, error) {
		if run.ID == "2" {
			return "", errDown
		}
		return startCounting(&started)(run)
	}
	first := repeats.StartAll(plannedRuns("1", "2", "3"), failing)
	if !first.Retry || first.Status() != http.StatusServiceUnavailable || started.Load() != 2 {
		t.Fatalf("got %+v with %d runs, want 503 and the other two started", first, started.Load())
	}
	resent := repeats.StartAll(plannedRuns("1", "2", "3"), startCounting(&started))
	if started.Load() != 3 || len(resent.RunIDs) != 3 || resent.Retry {
		t.Errorf("the resend gave %+v with %d runs, want only the missing one started", resent, started.Load())
	}
}

func TestAnEventTheAgentRefusesOrWhoseIDWasUsedForAnotherIsSkippedNotRetried(t *testing.T) {
	repeats := door.NewRepeats(memory.New())
	refusing := func(door.Planned) (string, error) {
		return "", fmt.Errorf("%w: event: missing field", door.ErrEventRefused)
	}
	refused := repeats.StartAll(plannedRuns("1"), refusing)
	var started atomic.Int64
	repeats.StartAll(plannedRuns("2"), startCounting(&started))
	other := plannedRuns("2")
	other[0].Repeat.Digest = door.Digest([]byte("another"))
	reused := repeats.StartAll(other, startCounting(&started))
	if refused.Retry || len(refused.Skipped) != 1 || refused.Skipped[0].Why != door.SkippedRefused {
		t.Errorf("a refused event gave %+v", refused)
	}
	if reused.Retry || len(reused.Skipped) != 1 || reused.Skipped[0].Why != door.SkippedOtherBody {
		t.Errorf("a reused id gave %+v", reused)
	}
	if !errors.Is(fmt.Errorf("wrapped: %w", door.ErrEventRefused), door.ErrEventRefused) {
		t.Error("the refusal does not unwrap")
	}
}

func TestARunWhoseRepeatRecordIsNotKeptIsStillAnsweredAndNamed(t *testing.T) {
	repeats := door.NewRepeats(unsaved{memory.New()})
	var started atomic.Int64
	got := repeats.StartAll(plannedRuns("1"), startCounting(&started))
	if len(got.RunIDs) != 1 || len(got.Unkept) != 1 || got.Retry {
		t.Errorf("got %+v, want the run answered and named as unkept", got)
	}
}

type unsaved struct {
	*memory.Store
}

func (unsaved) SettleRepeat(store.Repeat, time.Time) (bool, error) {
	return false, errDown
}

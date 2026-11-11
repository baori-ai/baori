package door_test

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func repeatKey(key, body string) door.RepeatKey {
	return door.RepeatKey{Scope: "key:desk\x00http /refunds", Key: key, Digest: door.Digest([]byte(body)), Now: moment()}
}

func counting(started *atomic.Int64) func() (string, error) {
	return func() (string, error) {
		return fmt.Sprintf("run_%d", started.Add(1)), nil
	}
}

func TestAC7FiftyParallelCallsWithOneKeyStartOneRun(t *testing.T) {
	repeats := door.NewRepeats(memory.New())
	var started atomic.Int64
	var group sync.WaitGroup
	ids := make([]string, 50)
	for i := range 50 {
		group.Go(func() {
			answer, err := repeats.Once(repeatKey("k-1", `{"a":1}`), counting(&started))
			if err != nil {
				t.Error(err)
			}
			ids[i] = answer.RunID
		})
	}
	group.Wait()
	if started.Load() != 1 {
		t.Fatalf("started %d runs, want 1", started.Load())
	}
	for _, id := range ids {
		if id != "run_1" {
			t.Fatalf("got run ids %v, want run_1 for every call", ids)
		}
	}
}

func TestAC7AKeyAfterItsWindowStartsANewRun(t *testing.T) {
	repeats := door.NewRepeats(memory.New())
	var started atomic.Int64
	first, _ := repeats.Once(repeatKey("k-1", "{}"), counting(&started))
	inside := repeatKey("k-1", "{}")
	inside.Now = moment().Add(door.RepeatWindow - time.Second)
	again, _ := repeats.Once(inside, counting(&started))
	if again.RunID != first.RunID || !again.Replayed {
		t.Fatalf("within the window: got %+v, want %s replayed", again, first.RunID)
	}
	after := repeatKey("k-1", "{}")
	after.Now = moment().Add(door.RepeatWindow)
	fresh, _ := repeats.Once(after, counting(&started))
	if fresh.RunID == first.RunID || fresh.Replayed {
		t.Errorf("after the window: got %+v, want a new run", fresh)
	}
	own := repeatKey("k-2", "{}")
	own.Window = time.Hour
	if _, err := repeats.Once(own, counting(&started)); err != nil {
		t.Fatalf("the first call with its own window: %v", err)
	}
	own.Now = moment().Add(time.Hour)
	if late, _ := repeats.Once(own, counting(&started)); late.Replayed {
		t.Error("a route's own window of an hour still replayed after it")
	}
}

const slowRun = "run_slow"

func TestAC8ASecondCallWaitsForTheFirstRunIDAndAnotherKeyDoesNotWait(t *testing.T) {
	repeats := door.NewRepeats(memory.New())
	entered, release := make(chan struct{}), make(chan struct{})
	var group sync.WaitGroup
	var first, second door.Answer
	group.Go(func() {
		first, _ = repeats.Once(repeatKey("slow", "{}"), func() (string, error) {
			close(entered)
			<-release
			return slowRun, nil
		})
	})
	<-entered
	group.Go(func() { second, _ = repeats.Once(repeatKey("slow", "{}"), counting(new(atomic.Int64))) })
	other, err := repeats.Once(repeatKey("other", "{}"), func() (string, error) { return "run_other", nil })
	if err != nil || other.RunID != "run_other" {
		t.Fatalf("another key waited or failed: %+v %v", other, err)
	}
	close(release)
	group.Wait()
	if first.RunID != slowRun || second.RunID != slowRun || !second.Replayed {
		t.Errorf("got %+v and %+v, want both run_slow and the second replayed", first, second)
	}
}

func TestAC12OneKeyWithADifferentBodyIsRefused(t *testing.T) {
	repeats := door.NewRepeats(memory.New())
	var started atomic.Int64
	if _, err := repeats.Once(repeatKey("k-1", `{"amount":1}`), counting(&started)); err != nil {
		t.Fatalf("the first call: %v", err)
	}
	_, err := repeats.Once(repeatKey("k-1", `{"amount":2}`), counting(&started))
	if !errors.Is(err, door.ErrOtherBody) || started.Load() != 1 {
		t.Errorf("got %v after %d runs, want ErrOtherBody and one run", err, started.Load())
	}
}

func TestINV6OneKeyFromAnotherCallerOrRouteIsItsOwn(t *testing.T) {
	repeats := door.NewRepeats(memory.New())
	var started atomic.Int64
	mine, _ := repeats.Once(repeatKey("k-1", "{}"), counting(&started))
	theirs := repeatKey("k-1", "{}")
	theirs.Scope = "key:other\x00http /refunds"
	got, _ := repeats.Once(theirs, counting(&started))
	if got.RunID == mine.RunID || got.Replayed {
		t.Errorf("another caller was answered %s, the run of the first", got.RunID)
	}
}

func TestFR38AStartThatFailsSavesNothingSoARetryStartsFresh(t *testing.T) {
	repeats := door.NewRepeats(memory.New())
	broken := errors.New("the worker is away")
	if _, err := repeats.Once(repeatKey("k-1", "{}"), func() (string, error) { return "", broken }); err == nil {
		t.Fatal("a failed start was not reported")
	}
	var started atomic.Int64
	retry, err := repeats.Once(repeatKey("k-1", "{}"), counting(&started))
	if err != nil || retry.Replayed || started.Load() != 1 {
		t.Errorf("the retry got %+v %v, want a fresh run", retry, err)
	}
}

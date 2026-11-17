package door_test

import (
	"errors"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// crashed leaves a pending claim of a key as a guard that died inside its start leaves it: the start never returns.
func crashed(repeats *door.Repeats, key door.RepeatKey) {
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		_, _ = repeats.Once(key, func() (string, error) {
			runtime.Goexit()
			return "", nil
		})
	}()
	<-gone
}

func at(key door.RepeatKey, later time.Duration) door.RepeatKey {
	key.Now = key.Now.Add(later)
	return key
}

func TestTD01M7CQJ7W62AC17CrashedPendingClaimTakenOverAfterLease(t *testing.T) {
	held := memory.New()
	key := repeatKey("k-crash", `{"a":1}`)
	crashed(door.NewRepeats(held), key)
	other := door.NewRepeats(held)
	var started atomic.Int64
	if _, err := other.Once(at(key, door.PendingLease-time.Second), counting(&started)); !errors.Is(err, door.ErrPending) {
		t.Fatalf("a claim within the lease gave %v, want it pending", err)
	}
	answer, err := other.Once(at(key, door.PendingLease), counting(&started))
	if err != nil || answer.RunID != firstRun || answer.Replayed {
		t.Fatalf("a claim past the lease gave %+v and %v, want it to take the key over and start its run", answer, err)
	}
	again, err := other.Once(at(key, door.RepeatWindow-time.Minute), counting(&started))
	if err != nil || again.RunID != firstRun || !again.Replayed || started.Load() != 1 {
		t.Fatalf("the run of the taken-over key is not kept for its window: %+v and %v", again, err)
	}
}

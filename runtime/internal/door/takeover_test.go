package door_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

const lateRun = "run_slow"

func embeddedStore(t *testing.T) *embedded.Store {
	t.Helper()
	opened, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "storage", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	return opened
}

func TestTD01M7CQJ7W62AC17AStartSlowerThanTheLeaseNeverOverwritesTheClaimThatTookItOver(t *testing.T) {
	shared := embeddedStore(t)
	first, second := door.NewRepeats(shared), door.NewRepeats(shared)
	key := repeatKey("k-slow", `{"a":1}`)
	var started atomic.Int64
	answer, err := first.Once(key, func() (string, error) {
		taken, err := second.Once(at(key, door.PendingLease+time.Second), counting(&started))
		if err != nil || taken.Replayed || taken.RunID != firstRun {
			t.Errorf("the claim past the lease gave %+v and %v, want it taken over", taken, err)
		}
		return lateRun, nil
	})
	if answer.RunID != lateRun || !errors.Is(err, door.ErrTakenOver) {
		t.Fatalf("the slow start gave %+v and %v, want its run named as not kept", answer, err)
	}
	again, err := first.Once(at(key, door.PendingLease+2*time.Second), counting(&started))
	if err != nil || again.RunID != firstRun || !again.Replayed || started.Load() != 1 {
		t.Fatalf("the key does not keep the run of the guard that took it over: %+v and %v", again, err)
	}
}

func TestTD01M7CQJ7W62AC12AFailedStartSlowerThanTheLeaseNeverLetsGoTheClaimThatTookItOver(t *testing.T) {
	shared := embeddedStore(t)
	first, second, third := door.NewRepeats(shared), door.NewRepeats(shared), door.NewRepeats(shared)
	key := repeatKey("k-fail", `{"a":1}`)
	refused := errors.New("the engine did not start the run")
	_, err := first.Once(key, func() (string, error) {
		crashed(second, at(key, door.PendingLease+time.Second))
		return "", refused
	})
	if !errors.Is(err, refused) {
		t.Fatalf("the failed start gave %v", err)
	}
	var started atomic.Int64
	if _, err := third.Once(at(key, door.PendingLease+2*time.Second), counting(&started)); !errors.Is(err,
		door.ErrPending) || started.Load() != 0 {
		t.Fatalf("a third call started a run while the claim that took the key over was pending: %v", err)
	}
}

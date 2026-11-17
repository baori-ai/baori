package entrywait_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func asking(prefer ...string) *http.Request {
	r, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "/w", http.NoBody)
	for _, value := range prefer {
		r.Header.Add("Prefer", value)
	}
	return r
}

func TestTD01M75WA7RBAc36TheCapIsThirtySecondsByDefaultAndSixtyAtMost(t *testing.T) {
	if got := entrywait.New(entrywait.Options{}).Cap(); got != 30*time.Second {
		t.Errorf("the default cap is %v", got)
	}
	if got := entrywait.New(entrywait.Options{Cap: 90 * time.Second}).Cap(); got != time.Minute {
		t.Errorf("a cap of 90 seconds became %v, want the ceiling of 60", got)
	}
}

func TestTD01M75WA7RBAc36APreferWaitIsReadAndClampedNeverRefused(t *testing.T) {
	w := entrywait.New(entrywait.Options{Cap: 20 * time.Second})
	cases := []struct {
		prefer []string
		want   time.Duration
		asked  bool
	}{
		{[]string{"wait=5"}, 5 * time.Second, true},
		{[]string{"respond-async, Wait = \"7\""}, 7 * time.Second, true},
		{[]string{"return=minimal", "wait=600"}, 20 * time.Second, true},
		{[]string{"wait=soon"}, 0, false},
		{[]string{"wait=0"}, 0, false},
		{[]string{"respond-async"}, 0, false},
		{nil, 0, false},
	}
	for _, c := range cases {
		if got, asked := w.Asked(asking(c.prefer...)); got != c.want || asked != c.asked {
			t.Errorf("%q gave %v %v, want %v %v", c.prefer, got, asked, c.want, c.asked)
		}
	}
}

func TestTD01M75WA7RBAc37TheWaitEndsOnTheFinishSignalWithNoPolling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		hub := events.NewHub()
		var loads atomic.Int32
		status := atomic.Value{}
		status.Store(store.RunRunning)
		w := entrywait.New(entrywait.Options{
			Clock: scheduler.SystemClock{}, Hub: hub, Limit: 1,
			Load: func(runID string) (store.Run, error) {
				loads.Add(1)
				return store.Run{ID: runID, Status: status.Load().(string), Result: map[string]any{"a": 1}}, nil
			},
		})
		done := make(chan store.Run)
		go func() {
			run, _ := w.Wait(context.Background(), "r1", 30*time.Second)
			done <- run
		}()
		synctest.Wait()
		if _, waited := w.Wait(context.Background(), "r2", time.Second); waited {
			t.Error("a second caller waited past the limit of one")
		}
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if got := loads.Load(); got != 1 {
			t.Fatalf("the run was read %d times in ten quiet seconds, want once", got)
		}
		status.Store(store.RunCompleted)
		hub.Notify("r1")
		run := <-done
		if loads.Load() != 2 || entrywait.Answer(run)["output"] == nil {
			t.Errorf("got %+v after %d reads, want the finished run after one more", run, loads.Load())
		}
	})
}

func TestTD01M75WA7RBAc36AWaitPastItsTimeOrACallerGoneGivesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := entrywait.New(entrywait.Options{
			Clock: scheduler.SystemClock{}, Hub: events.NewHub(),
			Load: func(string) (store.Run, error) { return store.Run{Status: store.RunWaiting}, nil },
		})
		if _, waited := w.Wait(context.Background(), "r1", 5*time.Second); waited {
			t.Error("a wait past its time gave a run")
		}
		gone, leave := context.WithCancel(context.Background())
		leave()
		if _, waited := w.Wait(gone, "r1", 5*time.Second); waited {
			t.Error("a caller that went away was given a run")
		}
		failed := entrywait.Answer(store.Run{ID: "r1", Status: store.RunFailed, Result: map[string]any{"a": 1}})
		if failed["output"] != nil || failed["status"] != store.RunFailed {
			t.Errorf("a failed run answered %v, want its status and no output", failed)
		}
	})
}

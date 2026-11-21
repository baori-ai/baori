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
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func asking(prefer ...string) *http.Request {
	r, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "/w", http.NoBody)
	for _, value := range prefer {
		r.Header.Add("Prefer", value)
	}
	return r
}

// @obligation AC-70
func TestTD01M75WA7RBAc36TheCapIsTwentyFiveSecondsByDefaultAndSixtyAtMost(t *testing.T) {
	if got := entrywait.New(entrywait.Options{}).Cap(); got != 25*time.Second {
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

// countingDesk counts the writes a desk takes.
type countingDesk struct {
	frontdesk.Desk
	puts atomic.Int32
}

func (d *countingDesk) Put(ctx context.Context, put frontdesk.Put) (frontdesk.Outcome, error) {
	d.puts.Add(1)
	return d.Desk.Put(ctx, put)
}

// AC-10: polls while the card is fresh read no run, the card is written once per status change, and the finished
// status is confirmed once against the run database.
func TestAC10PollsWhileTheCardIsFreshReadNoRunAndTheEndIsConfirmedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk := &countingDesk{Desk: frontdesk.NewInside(time.Now)}
		cards := &frontdesk.Cards{Desk: desk, Tenant: "t1", Now: time.Now}
		runs := cards.Wrap(memory.New())
		run := store.Run{ID: "r1", Status: store.RunRunning}
		if err := runs.CreateRun(run); err != nil {
			t.Fatal(err)
		}
		hub := events.NewHub()
		var loads atomic.Int32
		w := entrywait.New(entrywait.Options{
			Clock: scheduler.SystemClock{}, Hub: hub, Status: cards.Status,
			Load: func(runID string) (store.Run, error) {
				loads.Add(1)
				held, _, err := runs.LoadRun(runID)
				return held, err
			},
		})
		done := make(chan store.Run)
		go func() {
			finished, _ := w.Wait(context.Background(), "r1", 30*time.Second)
			done <- finished
		}()
		for range 5 {
			if err := runs.UpdateRun(run); err != nil {
				t.Fatal(err)
			}
			hub.Notify("r1")
			synctest.Wait()
		}
		if loads.Load() != 0 || desk.puts.Load() != 1 {
			t.Fatalf("five polls made %d run reads and %d card writes, want none and one", loads.Load(), desk.puts.Load())
		}
		run.Status = store.RunCompleted
		_ = runs.UpdateRun(run)
		hub.Notify("r1")
		if got := <-done; got.Status != store.RunCompleted || loads.Load() != 1 || desk.puts.Load() != 2 {
			t.Fatalf("the wait ended %+v after %d reads and %d card writes", got, loads.Load(), desk.puts.Load())
		}
	})
}

// @obligation AC-82
func TestAnAnswerNeverLeavesAnEmptyWait(t *testing.T) {
	accepted := entrywait.Accepted("run 1")
	links, ok := accepted["follow"].(entrywait.Links)
	if accepted["runId"] != "run 1" || !ok || links.Status != "/api/runs/run%201" ||
		links.Events != "/api/runs/run%201/events" {
		t.Fatalf("the accepted answer is %v", accepted)
	}
	going := entrywait.Answer(store.Run{ID: "r2", Status: store.RunRunning})
	if going["follow"] != entrywait.Follow("r2") {
		t.Fatalf("a run still going was answered with no follow links: %v", going)
	}
	if done := entrywait.Answer(store.Run{ID: "r3", Status: store.RunCompleted}); done["follow"] != nil {
		t.Fatalf("a finished run carried follow links: %v", done)
	}
}

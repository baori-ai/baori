package callback_test

import (
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
)

func apply(t *testing.T, s *controls.Service, action string) {
	t.Helper()
	req := controls.Request{Action: action, Who: "ops", Reason: "a bad deploy", Revision: -1}
	if _, err := s.Apply(req); err != nil {
		t.Fatalf("applying %s: %v", action, err)
	}
}

// AC-60: Stop on a parked callback step with a pending reminder and an answer held under Pause deletes the
// reminder, drops the held answer, refuses a later answer as stopped and cancels the response by its id.
func TestAC60StopDropsTheReminderAndTheHeldAnswerRefusesALaterOneAndCancelsTheResponse(t *testing.T) {
	t.Run("AC-60: stop drops the reminder, refuses a later answer and cancels the response", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			kept, f := storetest.Open(t), newFixture()
			service, err := controls.New(kept, scheduler.SystemClock{})
			if err != nil {
				t.Fatal(err)
			}
			g := newGuard(t, kept, f, frontdesk.NewInside(time.Now), engine.Options{Controls: service})
			service.Effect(g.engine.Effects())
			g.hook.Verdict = g.engine.Effects().TicketVerdict
			runID := g.start(planOf(t, callbackHead, quietStep+`}`))
			apply(t, service, store.ControlPause)
			f.finish(responseOne, "parcel")
			expect(t, "the answer under Pause", g.deliver("evt_1", responseOne, time.Now(), hookSecret), http.StatusOK)
			apply(t, service, store.ControlStop)
			g.engine.Wait()
			_, _, cancelled := f.counts()
			if len(cancelled) != 1 || cancelled[0] != responseOne {
				t.Errorf("cancelled %v, want resp_1", cancelled)
			}
			expect(t, "a later answer", g.deliver("evt_2", responseOne, time.Now(), hookSecret), http.StatusGone)
			_, fetchedBefore, _ := f.counts()
			time.Sleep(checkbackEvery())
			expect(t, "the reminder after Stop", g.engine.Remind(keyOf(runID)), error(nil))
			if err := g.engine.ResumeLapsed(); err != nil {
				t.Fatal(err)
			}
			g.engine.Wait()
			_, fetchedAfter, _ := f.counts()
			expect(t, "fetches by the deleted reminder", fetchedAfter, fetchedBefore)
			run, res := loaded(t, kept, runID)
			expect(t, "the run", run.Status, store.RunStopped)
			if res.Status == events.StatusDone {
				t.Errorf("the held answer was applied: %+v", res)
			}
		})
	})
}

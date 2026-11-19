package callback_test

import (
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/checkback"
	"github.com/baori-ai/baori/runtime/internal/engine/modelmode"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const callbackHead = `"modelCallback":"30m",`

// AC-59 and AC-54: a parked callback step keeps its response id in the run database, and a fresh guard resumes it
// from the provider's webhook with the priced cost settled.
func TestAC59AC54ACallbackStepParksWithItsResponseIDAndResumesInAFreshGuardWithItsCostSettled(t *testing.T) {
	t.Run("AC-59, AC-54: a parked callback step resumes in a fresh guard, its cost settled", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			kept, f := storetest.Open(t), newFixture()
			desk := frontdesk.NewInside(time.Now)
			first := newGuard(t, kept, f, desk, engine.Options{})
			runID := first.start(planOf(t, callbackHead, quietStep+`}`))
			first.engine.Close()
			run, res := loaded(t, kept, runID)
			expect(t, "status after the park", run.Status, store.RunWaiting)
			expect(t, "the step", res.Status, events.StatusWaiting)
			expect(t, "the response id on the parked step", responseOf(res), responseOne)
			if _, ok := checkback.At(res); !ok {
				t.Errorf("the parked step has no check-back: %+v", res)
			}
			fresh := newGuard(t, kept, f, desk, engine.Options{})
			f.finish(responseOne, "parcel")
			expect(t, "the webhook", fresh.deliver("evt_1", responseOne, time.Now(), hookSecret), http.StatusOK)
			run, res = loaded(t, kept, runID)
			expect(t, "status after the answer", run.Status, store.RunCompleted)
			output, _ := res.Output.(map[string]any)
			expect(t, "the output", output["type"], any("parcel"))
			if res.Cost == nil || res.Cost.Money == nil || res.Cost.Money.Amount <= 0 || res.Cost.TokensIn != 100 {
				t.Errorf("the step's cost was not settled at its price: %+v", res.Cost)
			}
		})
	})
}

// AC-54: with the webhook lost and the check-back finding nothing, the deadline fails a step that declares nothing
// and retries a step that declares tries left.
func TestAC54ALostWebhookFailsOrRetriesTheStepOnceDeadlinesModelCallbackPassed(t *testing.T) {
	t.Run("AC-54: a lost webhook fails or retries the step once deadlines model callback passed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			kept, f := storetest.Open(t), newFixture()
			g := newGuard(t, kept, f, frontdesk.NewInside(time.Now), engine.Options{})
			failing := g.start(planOf(t, callbackHead, quietStep+`}`))
			retried := g.start(planOf(t, callbackHead, quietStep+`,"retry":{"tries":2}}`))
			time.Sleep(30*time.Minute + slowtool.Grace + time.Second)
			if err := g.engine.ExpireDue(); err != nil {
				t.Fatal(err)
			}
			g.engine.Wait()
			run, res := loaded(t, kept, failing)
			expect(t, "the run that declares nothing", run.Status, store.RunFailed)
			expect(t, "its step expired", res.Expired, true)
			run, res = loaded(t, kept, retried)
			expect(t, "the run that retries", run.Status, store.RunWaiting)
			expect(t, "its second attempt", res.Attempt, 2)
			started, fetched, _ := f.counts()
			expect(t, "background calls started", started, 3)
			if fetched == 0 {
				t.Error("the check-back never fetched the response")
			}
		})
	})
}

// AC-56: with no webhook, the check-back reminder fetches the response by its id and resumes or fails the step.
func TestAC56ACheckBackFetchesTheResponseByItsIDAndResumesOrFailsTheStep(t *testing.T) {
	t.Run("AC-56: a check back fetches the response by its id and resumes or fails the step", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			kept, f := storetest.Open(t), newFixture()
			g := newGuard(t, kept, f, frontdesk.NewInside(time.Now), engine.Options{})
			resumed := g.start(planOf(t, callbackHead, quietStep+`}`))
			failed := g.start(planOf(t, callbackHead, quietStep+`}`))
			time.Sleep(checkbackEvery())
			expect(t, "a reminder before the answer", g.engine.Remind(keyOf(resumed)), error(nil))
			_, res := loaded(t, kept, resumed)
			expect(t, "still waiting", res.Status, events.StatusWaiting)
			f.finish(responseOne, "parcel")
			f.fail("resp_2")
			time.Sleep(checkbackEvery())
			expect(t, "the reminder of the finished one", g.engine.Remind(keyOf(resumed)), error(nil))
			expect(t, "the reminder of the failed one", g.engine.Remind(keyOf(failed)), error(nil))
			g.engine.Wait()
			run, _ := loaded(t, kept, resumed)
			expect(t, "the finished one", run.Status, store.RunCompleted)
			run, res = loaded(t, kept, failed)
			expect(t, "the failed one", run.Status, store.RunFailed)
			expect(t, "its step", res.Status, events.StatusFailed)
		})
	})
}

// AC-55: when the webhook and the check-back both report the same finished response, the step resumes once and the
// check-back that lost leaves no reminder.
func TestAC55AWebhookAndACheckBackOfTheSameResponseResumeTheStepOnce(t *testing.T) {
	t.Run("AC-55: a webhook and a check back of the same response resume the step once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			kept, f := storetest.Open(t), newFixture()
			g := newGuard(t, kept, f, frontdesk.NewInside(time.Now), engine.Options{})
			runID := g.start(planOf(t, callbackHead, quietStep+`}`))
			f.finish(responseOne, "parcel")
			expect(t, "the webhook", g.deliver("evt_1", responseOne, time.Now(), hookSecret), http.StatusOK)
			time.Sleep(checkbackEvery())
			expect(t, "the check-back that lost", g.engine.Remind(keyOf(runID)), error(nil))
			if err := g.engine.ExpireDue(); err != nil {
				t.Fatal(err)
			}
			g.engine.Wait()
			run, res := loaded(t, kept, runID)
			expect(t, "the run", run.Status, store.RunCompleted)
			if _, ok := checkback.At(res); ok {
				t.Errorf("the step keeps a reminder: %+v", res)
			}
			answers, err := kept.TicketAnswers(runID)
			expect(t, "reading the answers", err, error(nil))
			expect(t, "answers kept", len(answers), 1)
			found, err := kept.Events(runID, 0)
			expect(t, "reading the events", err, error(nil))
			finished := 0
			for _, event := range found {
				if event.Type == events.TypeStepFinished && event.Status == events.StatusDone {
					finished++
				}
			}
			expect(t, "the step finished done", finished, 1)
		})
	})
}

func checkbackEvery() time.Duration {
	return 5*time.Minute + slowtool.Grace
}

func keyOf(runID string) wakes.StepKey {
	return wakes.StepKey{Run: runID, Path: stepPath, Attempt: 1}
}

// AC-51: a callback-capable step in a run with a caller waiting runs live, and the run records why.
func TestAC51ACallbackCapableStepWithACallerWaitingRunsLiveAtRunTimeAndTheRunRecordsWhy(t *testing.T) {
	t.Run("AC-51: a callback capable step with a caller waiting runs live and the run records why", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			kept, f := storetest.Open(t), newFixture()
			g := newGuard(t, kept, f, frontdesk.NewInside(time.Now), engine.Options{})
			runID, err := g.engine.Start(engine.StartRequest{
				Plan: planOf(t, callbackHead, quietStep+`}`), Input: map[string]any{}, Waiting: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			g.engine.Wait()
			run, _ := loaded(t, kept, runID)
			expect(t, "the run", run.Status, store.RunCompleted)
			started, _, _ := f.counts()
			expect(t, "background calls", started, 0)
			found, _ := kept.Events(runID, 0)
			why := ""
			for _, event := range found {
				if event.Name == events.NameModelMode {
					why, _ = event.Value["reason"].(string)
				}
			}
			expect(t, "why it ran live", why, modelmode.ReasonCaller)
			later := g.start(planOf(t, callbackHead, quietStep+`}`))
			run, _ = loaded(t, kept, later)
			expect(t, "a run with no caller waiting", run.Status, store.RunWaiting)
		})
	})
}

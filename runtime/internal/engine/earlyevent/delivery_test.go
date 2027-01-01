package earlyevent_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const orderOne = "order-1"

func fitsAll(any) error { return nil }

func heldOne(t *testing.T) *memory.Store {
	t.Helper()
	s := memory.New()
	if _, err := earlyevent.Hold(s, paid("stripe", orderOne, 0)); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAHeldEventGivenAgainNamesItsRunSenderAndHeldRow(t *testing.T) {
	answers, _ := heldOne(t).TicketAnswers(runOne)
	again := earlyevent.Again(answers[0])
	if again.Event != paidEvent || again.Source != "stripe" || again.RunID != runOne || again.Payload != orderOne ||
		again.Took == nil || again.Took.Path != earlyevent.Path(paidEvent) {
		t.Fatalf("given again as %+v", again)
	}
}

func TestAParkingStepTakesAHeldEventAsItsDoneResult(t *testing.T) {
	s := heldOne(t)
	res, found, err := earlyevent.Taken(s, runOne, paidEvent, "stripe", fitsAll)
	if err != nil || !found || res.Status != events.StatusDone || res.Output != orderOne || res.Took == nil {
		t.Fatalf("took %+v, %v, %v", res, found, err)
	}
	if _, found, err := earlyevent.Taken(s, runOne, "refunded", "", fitsAll); err != nil || found {
		t.Fatalf("an event never held was taken: %v, %v", found, err)
	}
	if _, _, err := earlyevent.Taken(broken{memory.New()}, runOne, paidEvent, "", fitsAll); !errors.Is(err, errBroken) {
		t.Fatalf("an unreadable store gave %v", err)
	}
}

func TestAnEventJustHeldIsGivenToTheStepThatParkedAsItWasHeld(t *testing.T) {
	s := heldOne(t)
	var gave any
	give := func(_ *store.Took, payload any) error {
		gave = payload
		return nil
	}
	if err := earlyevent.GiveHeld(s, paid("stripe", nil, 0), give); err != nil || gave != orderOne {
		t.Fatalf("gave %v, %v", gave, err)
	}
	gave = nil
	if err := earlyevent.GiveHeld(s, earlyevent.Early{RunID: runOne, Event: "refunded"}, give); err != nil || gave != nil {
		t.Fatalf("an event never held gave %v, %v", gave, err)
	}
	if err := earlyevent.GiveHeld(broken{memory.New()}, paid("", nil, 0), give); !errors.Is(err, errBroken) {
		t.Fatalf("an unreadable store gave %v", err)
	}
}

func TestADeliveredHeldEventIsNeverTakenAgain(t *testing.T) {
	answers := []store.TicketAnswer{{Path: earlyevent.Path(paidEvent), Delivered: true, At: time.Now()}}
	if _, found := earlyevent.Take(answers, paidEvent, "", fitsAll); found {
		t.Fatal("a delivered event was taken again")
	}
}

func TestAwaitingGivesTheStepsWaitingForTheEventInPathOrder(t *testing.T) {
	saved := map[string]store.StepResult{
		"b":    {Status: events.StatusWaiting, Awaiting: paidEvent},
		"a":    {Status: events.StatusWaiting, Awaiting: paidEvent},
		"c":    {Status: events.StatusWaiting, Awaiting: "refunded"},
		"done": {Status: events.StatusDone, Awaiting: paidEvent},
	}
	if got := earlyevent.Awaiting(saved, paidEvent); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("awaiting %v", got)
	}
}

// runsOf lists one run under each status, or fails.
type runsOf struct{ err error }

func (r runsOf) Runs(status string) ([]store.Run, error) { return []store.Run{{ID: status}}, r.err }

func TestAnEventIsOfferedToEveryLiveRunOrOnlyToTheOneItNames(t *testing.T) {
	refused := errors.New("the payload is refused")
	for name, one := range map[string]struct {
		runs    runsOf
		runID   string
		give    error
		reached bool
		want    []string
	}{
		"to all":          {reached: true, want: []string{store.RunRunning, store.RunWaiting}},
		"to one":          {runID: store.RunWaiting, reached: true, want: []string{store.RunWaiting}},
		"to nobody":       {runID: "ended"},
		"refused":         {give: refused, reached: true, want: []string{store.RunRunning}},
		"no list of runs": {runs: runsOf{err: refused}},
	} {
		t.Run(name, func(t *testing.T) {
			var given []string
			reached, err := earlyevent.Offer(one.runs, earlyevent.Delivery{RunID: one.runID}, func(id string) error {
				given = append(given, id)
				return one.give
			})
			failed := one.give != nil || one.runs.err != nil
			if reached != one.reached || !slices.Equal(given, one.want) || (err != nil) != failed {
				t.Errorf("got %v, %v, %v", reached, given, err)
			}
		})
	}
}

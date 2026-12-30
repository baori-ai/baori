package finishing_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/finishing"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const theLoop = "checked"

func finish() *store.Finish {
	return &store.Finish{Step: "checked/c.judge", By: "sara"}
}

func ending(status string) store.StepResult {
	return store.StepResult{Status: status}
}

type seen = finishing.Seen

// @obligation AC-61
func TestAC61OnlyTheParkedStepAndWhatHoldsItGoOnAndEverythingElseWaitsThenStops(t *testing.T) {
	running, done := ending(store.StepRunning), ending(events.StatusDone)
	cases := map[string]struct {
		finish *store.Finish
		parked store.StepResult
		step   seen
		want   finishing.Word
	}{
		"a run nobody lets finish":  {nil, running, seen{Path: "after"}, finishing.Goes},
		"the parked step":           {finish(), running, seen{Path: "checked/c.judge"}, finishing.Goes},
		"its item":                  {finish(), running, seen{Path: "checked/c"}, finishing.Goes},
		"its loop":                  {finish(), running, seen{Path: theLoop}, finishing.Goes},
		"a name that starts alike":  {finish(), running, seen{Path: "check"}, finishing.Waits},
		"a step that ended":         {finish(), running, seen{Path: "a", Result: done, Known: true}, finishing.Goes},
		"a step beside it":          {finish(), running, seen{Path: "checked/d.judge"}, finishing.Waits},
		"a step under way beside":   {finish(), running, seen{Path: "b", Result: running, Known: true}, finishing.Waits},
		"a later step once it ends": {finish(), done, seen{Path: "after"}, finishing.Stops},
	}
	for name, tc := range cases {
		if got := finishing.Say(tc.finish, tc.parked, tc.step); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// @obligation AC-61
func TestAC61ALoopDrivesTheParkedItemAloneUntilTheStepEnds(t *testing.T) {
	cases := map[string]struct {
		finish *store.Finish
		status string
		loop   string
		want   bool
	}{
		"while it runs":         {finish(), store.StepRunning, theLoop, true},
		"while it waits":        {finish(), events.StatusWaiting, theLoop, true},
		"once it ended":         {finish(), events.StatusFailed, theLoop, false},
		"another loop":          {finish(), store.StepRunning, "listed", false},
		"with no finish at all": {nil, store.StepRunning, theLoop, false},
	}
	for name, tc := range cases {
		if got := finishing.Pending(tc.finish, ending(tc.status), tc.loop); got != tc.want {
			t.Errorf("%s: pending %v, want %v", name, got, tc.want)
		}
	}
}

// @obligation AC-61
func TestAC61AStoppedRunSaysWhoLetTheStepFinishAndWhyItDidNot(t *testing.T) {
	done := finishing.Sentence(finish(), ending(events.StatusDone))
	if want := "sara let step checked/c.judge finish at the budget, so the run stopped after it"; done != want {
		t.Errorf("got %q, want %q", done, want)
	}
	failed := finishing.Sentence(finish(), store.StepResult{Status: events.StatusFailed, Error: "no answer came"})
	if !strings.Contains(failed, "it did not finish") || !strings.HasSuffix(failed, "no answer came") {
		t.Errorf("got %q, want why it did not finish", failed)
	}
	if finishing.Held(nil, ending(events.StatusDone)) || finishing.Held(finish(), ending(events.StatusWaiting)) ||
		!finishing.Held(finish(), ending(events.StatusDone)) {
		t.Error("only a pause of a finishing run whose step does not wait for its model is held back")
	}
}

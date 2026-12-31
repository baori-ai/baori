package engine_test

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const parkSetting = `"park":{"most":{"money":{"amount":10,"currency":"EUR"}},"wait":"1h"}`

// parkedRun spends the two euro run budget on its first AI step, so the second parks.
func parkedRun(b *bench) (string, *scripted) {
	b.t.Helper()
	caller := &scripted{answers: map[string][]models.Answer{haiku: {
		answered(map[string]any{answerKey: "a"}, 2000), answered(map[string]any{answerKey: "b"}, 10),
	}}}
	b.useModels(caller)
	text := `{"plan":1,"agent":"demo","version":"1.0.0","connections":["anthropic:read"],` +
		`"budget":{"run":{"money":{"amount":2,"currency":"EUR"}},` + parkSetting + `},` +
		`"steps":[` + aiSingle + `,` + aiSecond + `]}`
	runID := b.runToRest(decodePlan(b.t, text), map[string]any{})
	run, _, _ := b.store.LoadRun(runID)
	if run.Status != store.RunWaiting || run.Reason != store.ReasonBudget {
		b.t.Fatalf("the run is %s for %q, want waiting for budget", run.Status, run.Reason)
	}
	return runID, caller
}

// Proves AC-18.
func TestAC18AnAgentWithNoParkSettingFailsAtItsBudget(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "a"}, 2000)}}}
		runID := runLive(b, caller, livePlan("2", aiSingle, aiSecond))
		if b.status(runID) != store.RunFailed || len(customOf(b.events(runID), events.NameRunParked)) != 0 {
			t.Fatalf("the run ended %s", b.status(runID))
		}
	})
}

// Proves AC-21.
func TestAC21AParkedRunEmitsRunParkedWithTheBudgetTheSpendAndTheLimit(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, _ := parkedRun(b)
		parked := customOf(b.events(runID), events.NameRunParked)
		if len(parked) != 1 || parked[0]["reason"] != store.ReasonBudget || parked[0]["envelope"] != "run" ||
			parked[0]["runTotal"].(*events.Cost).Money.Amount != 2 {
			t.Fatalf("run.parked %v", parked)
		}
	})
}

// Proves AC-19.
func TestAC19ARaiseResumesTheParkedStepAndRepeatsNoFinishedCall(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, caller := parkedRun(b)
		if err := b.engine.AnswerBudget(runID, engine.BudgetAnswer{Raise: 5, By: personName}); err != nil {
			t.Fatal(err)
		}
		b.engine.Wait()
		if b.status(runID) != store.RunCompleted || len(caller.calls) != 2 {
			t.Fatalf("run %s after %d calls", b.status(runID), len(caller.calls))
		}
		b.expectValidStream(runID)
	})
}

// Proves AC-20.
func TestAC20AStopEndsTheParkedRunStoppedNamingWhoActed(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, _ := parkedRun(b)
		if err := b.engine.AnswerBudget(runID, engine.BudgetAnswer{Stop: true, By: personName}); err != nil {
			t.Fatal(err)
		}
		stopped := customOf(b.events(runID), events.NameBudgetStopped)
		if b.status(runID) != store.RunStopped || len(stopped) != 1 || stopped[0]["by"] != personName {
			t.Fatalf("run %s, budget.stopped %v", b.status(runID), stopped)
		}
		b.expectValidStream(runID)
	})
}

// Proves AC-21.
func TestAC21AParkedRunNobodyAnswersStopsOnItsOwnAfterTheWait(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, _ := parkedRun(b)
		if err := b.engine.ExpireDue(); err != nil || b.status(runID) != store.RunWaiting {
			t.Fatalf("the run stopped before its wait: %v", err)
		}
		time.Sleep(time.Hour)
		if err := b.engine.ExpireDue(); err != nil {
			t.Fatal(err)
		}
		stopped := customOf(b.events(runID), events.NameBudgetStopped)
		if b.status(runID) != store.RunStopped || len(stopped) != 1 ||
			!strings.Contains(stopped[0]["reason"].(string), "the budget stopped the run") {
			t.Fatalf("run %s, budget.stopped %v", b.status(runID), stopped)
		}
	})
}

// Proves AC-22.
func TestAC22TheFirstRaiseLandsAndASecondIsToldTheRunMovedOn(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, _ := parkedRun(b)
		if err := b.engine.AnswerBudget(runID, engine.BudgetAnswer{Raise: 5, By: personName}); err != nil {
			t.Fatal(err)
		}
		b.engine.Wait()
		err := b.engine.AnswerBudget(runID, engine.BudgetAnswer{Raise: 6, By: "omar"})
		if !errors.Is(err, engine.ErrMovedOn) || len(customOf(b.events(runID), events.NameBudgetRaised)) != 1 {
			t.Fatalf("the second raise got %v", err)
		}
	})
}

// Proves AC-23.
func TestAC23ARaiseNotAboveTheSpendOrAboveTheMostIsRefusedAndAnAcceptedOneIsRecorded(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, _ := parkedRun(b)
		for _, raise := range []float64{2, 1.5, 11} {
			err := b.engine.AnswerBudget(runID, engine.BudgetAnswer{Raise: raise, By: personName})
			if !errors.Is(err, engine.ErrRaise) || !strings.Contains(err.Error(), "above the 2 spent so far") {
				t.Fatalf("a raise to %v got %v", raise, err)
			}
		}
		if err := b.engine.AnswerBudget(runID, engine.BudgetAnswer{Raise: 10, By: personName}); err != nil {
			t.Fatal(err)
		}
		b.engine.Wait()
		raised := customOf(b.events(runID), events.NameBudgetRaised)
		if len(raised) != 1 || raised[0]["by"] != personName || raised[0]["old"] != 2.0 || raised[0]["new"] != 10.0 {
			t.Fatalf("budget.raised %v", raised)
		}
	})
}

// TestAC19ARaiseAtATokenBudgetChangesTheTokensLimit parks a run at its token budget although its envelope also has
// money, so the raise must change the tokens limit the run reached, not the money one.
// Proves AC-19.
func TestAC19ARaiseAtATokenBudgetChangesTheTokensLimit(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{haiku: {
			answered(map[string]any{answerKey: "a"}, 2000), answered(map[string]any{answerKey: "b"}, 10),
		}}}
		b.useModels(caller)
		text := `{"plan":1,"agent":"demo","version":"1.0.0","connections":["anthropic:read"],` +
			`"budget":{"run":{"money":{"amount":100,"currency":"EUR"},"tokens":3000},` +
			`"park":{"most":{"money":{"amount":200,"currency":"EUR"},"tokens":20000},"wait":"1h"}},` +
			`"steps":[` + aiSingle + `,` + aiSecond + `]}`
		runID := b.runToRest(decodePlan(b.t, text), map[string]any{})
		parked := customOf(b.events(runID), events.NameRunParked)
		if len(parked) != 1 || parked[0]["field"] != "tokens" {
			t.Fatalf("run.parked %v, want one at the tokens field", parked)
		}
		if err := b.engine.AnswerBudget(runID, engine.BudgetAnswer{Raise: 10000, By: personName}); err != nil {
			t.Fatal(err)
		}
		b.engine.Wait()
		raised := customOf(b.events(runID), events.NameBudgetRaised)
		if len(raised) != 1 || raised[0]["field"] != "tokens" {
			t.Fatalf("budget.raised %v, want the tokens field", raised)
		}
		if b.status(runID) != store.RunCompleted || len(caller.calls) != 2 {
			t.Fatalf("run %s after %d calls, want completed after 2", b.status(runID), len(caller.calls))
		}
		b.expectValidStream(runID)
	})
}

// TestAC19AResumedStepCountsItsEarlierAttemptOnceAndTakesNoSecondStep parks the only step of a one-step budget on its
// retry, after an attempt that cost two euro. The raise resumes it without spending a second step, and the run total
// counts the first attempt once.
// Proves AC-19.
func TestAC19AResumedStepCountsItsEarlierAttemptOnceAndTakesNoSecondStep(t *testing.T) {
	inBubble(t, func(b *bench) {
		caller := &scripted{answers: map[string][]models.Answer{haiku: {
			answered(map[string]any{"other": "x"}, 2000), answered(map[string]any{answerKey: "a"}, 10),
		}}}
		b.useModels(caller)
		text := `{"plan":1,"agent":"demo","version":"1.0.0","connections":["anthropic:read"],` +
			`"budget":{"run":{"money":{"amount":3,"currency":"EUR"},"steps":1},` + parkSetting + `},` +
			`"steps":[` + aiSingle + `]}`
		runID := b.runToRest(decodePlan(b.t, text), map[string]any{})
		if run, _, _ := b.store.LoadRun(runID); run.Reason != store.ReasonBudget {
			t.Fatalf("the run is %s for %q, want parked at its budget", run.Status, run.Reason)
		}
		if err := b.engine.AnswerBudget(runID, engine.BudgetAnswer{Raise: 10, By: personName}); err != nil {
			t.Fatal(err)
		}
		b.engine.Wait()
		if b.status(runID) != store.RunCompleted || len(caller.calls) != 2 {
			t.Fatalf("run %s after %d calls, want completed after 2", b.status(runID), len(caller.calls))
		}
		for _, event := range b.events(runID) {
			if event.Type == events.TypeRunFinished && (event.Cost == nil || event.Cost.Money.Amount != 2.01 ||
				event.Cost.TokensIn != 2010) {
				t.Errorf("the run total is %+v, want 2.01 euro and 2010 tokens in", event.Cost)
			}
		}
		b.expectValidStream(runID)
	})
}

// @obligation AC-67
func TestAC67EveryPlaceThatParksARunCarriesAClosedCodeBesideItsSentence(t *testing.T) {
	here := os.DirFS(".")
	files, err := fs.Glob(here, "*.go")
	if err != nil {
		t.Fatal(err)
	}
	places := 0
	for _, file := range files {
		if source, _ := fs.ReadFile(here, file); !strings.HasSuffix(file, "_test.go") {
			places += strings.Count(string(source), "events.NameRunParked")
		}
	}
	expect(t, "places in the source that say run.parked", places, len(parkPlaces())-1)
	closed := []any{events.ParkBudget, events.ParkUnknownWrite, events.ParkVersionUnavailable}
	for name, place := range parkPlaces() {
		inBubble(t, func(b *bench) {
			parked := b.expectParkedFor(place.park(b), place.code)
			if !slices.Contains(closed, parked["reason"]) || parked["sentence"] == parked["reason"] {
				t.Errorf("%s: parked for %v, %v", name, parked["reason"], parked["sentence"])
			}
		})
	}
}

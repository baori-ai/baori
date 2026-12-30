package engine_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	spentTwo   = 2000
	aiInside   = `{"id":"judge","kind":"ai","step":"classify","model":"single",` + aiOutput + `}`
	noteInside = `{"id":"note","kind":"code"}`
	judgedLoop = `{"id":"checked","kind":"each","reads":["gather.lines"],"itemKey":"sku","steps":[` + aiInside
)

func finishAnswer() engine.BudgetAnswer {
	return engine.BudgetAnswer{Finish: true, By: personName}
}

// parkable is a plan with a two euro run budget that a person may take up to most.
func parkable(most string, steps ...string) string {
	return `{"plan":1,"agent":"demo","version":"1.0.0","connections":["anthropic:read"],` +
		`"budget":{"run":{"money":{"amount":2,"currency":"EUR"}},` +
		`"park":{"most":{"money":{"amount":` + most + `,"currency":"EUR"}},"wait":"1h"}},` +
		`"steps":[` + strings.Join(steps, ",") + `]}`
}

// parkedOn runs a plan until it parks at its budget, its model giving one answer for each token count.
func (b *bench) parkedOn(text string, tokens ...int) (string, *scripted) {
	b.t.Helper()
	caller := &scripted{answers: map[string][]models.Answer{haiku: {}}}
	for _, in := range tokens {
		caller.answers[haiku] = append(caller.answers[haiku], answered(map[string]any{answerKey: "a"}, in))
	}
	b.useModels(caller)
	runID := b.runToRest(decodePlan(b.t, text), map[string]any{})
	b.expectParked(runID)
	return runID, caller
}

func (b *bench) expectParked(runID string) {
	b.t.Helper()
	if run, _, _ := b.store.LoadRun(runID); run.Status != store.RunWaiting || run.Reason != store.ReasonBudget {
		b.t.Fatalf("the run is %s for %q, want waiting for budget", run.Status, run.Reason)
	}
}

func (b *bench) letFinish(runID string) {
	b.t.Helper()
	if err := b.engine.AnswerBudget(runID, finishAnswer()); err != nil {
		b.t.Fatal(err)
	}
	b.engine.Wait()
}

// expectFinished checks a run that stopped after the step a person let finish: its status, reason and events, the
// parked step done, no second park, and a stream the contract takes.
func (b *bench) expectFinished(runID, step string) {
	b.t.Helper()
	run, _, _ := b.store.LoadRun(runID)
	expect(b.t, "status", run.Status, store.RunStopped)
	expect(b.t, "reason", run.Reason, store.ReasonFinished)
	expect(b.t, "the step", b.stepResult(runID, step).Status, events.StatusDone)
	found := b.events(runID)
	allowed, stopped := customOf(found, events.NameBudgetFinishAllowed), customOf(found, events.NameBudgetStopped)
	if len(allowed) != 1 || allowed[0]["by"] != personName || allowed[0]["field"] != "money" {
		b.t.Errorf("budget.finish_allowed %v", allowed)
	}
	if len(stopped) != 1 || stopped[0]["by"] != personName ||
		!strings.Contains(stopped[0]["reason"].(string), personName+" let step "+step+" finish") {
		b.t.Errorf("budget.stopped %v", stopped)
	}
	expect(b.t, "parks", len(customOf(found, events.NameRunParked)), 1)
	last := found[len(found)-1]
	if last.Outcome != events.OutcomeStopped || last.StoppedBy == nil || last.StoppedBy.Path != step {
		b.t.Errorf("the run ended with %+v", last)
	}
	b.expectValidStream(runID)
}

// @obligation AC-61
func TestAC61AFinishRunsOnlyTheParkedStepAndStopsTheRunNamingWhoAnswered(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, caller := b.parkedOn(parkable("10", aiSingle, aiSecond, afterCode), spentTwo, 10)
		b.letFinish(runID)
		b.expectFinished(runID, "again")
		expect(t, "model calls", len(caller.calls), 2)
		expect(t, "the step after it", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 0)
		for _, event := range b.events(runID) {
			if event.Type == events.TypeRunFinished && event.Cost.Money.Amount > 10 {
				t.Errorf("the run spent %v, above the most", event.Cost.Money)
			}
		}
		if err := b.engine.AnswerBudget(runID, finishAnswer()); !errors.Is(err, engine.ErrMovedOn) {
			t.Errorf("a second finish gave %v", err)
		}
	})
}

// @obligation AC-61
func TestAC61InALoopOnlyTheParkedItemsStepRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gathering("a", "b", "c", "d", "e", "f")
		runID, caller := b.parkedInOrder(parkable("10", gatherStep, judgedLoop+","+noteInside+`]}`, afterCode), 700, 700, 10)
		b.letFinish(runID)
		b.expectFinished(runID, "checked/c.judge")
		expect(t, "model calls", len(caller.calls), 3)
		expect(t, "notes written", len(b.stub.CallsTo(workertest.EndpointExecute, "checked.note")), 2)
		expect(t, "the step after the loop", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 0)
	})
}

// @obligation AC-61
func TestAC61InALoopOfOneStepTheItemsAfterTheParkedOneNeverStart(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gathering("a", "b", "c", "d", "e", "f")
		runID, caller := b.parkedInOrder(parkable("10", gatherStep, judgedLoop+`]}`), 700, 700, 10)
		b.letFinish(runID)
		b.expectFinished(runID, "checked/c.judge")
		expect(t, "model calls", len(caller.calls), 3)
	})
}

// @obligation AC-61
func TestAC61WhenSeveralItemsParkedAtOnceOneFinishes(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gathering("a", "b", "c", "d", "e", "f")
		runID, caller := b.parkedOn(parkable("10", aiSingle, gatherStep, judgedLoop+`]}`), spentTwo, 10)
		b.letFinish(runID)
		run, _, _ := b.store.LoadRun(runID)
		if run.Status != store.RunStopped || run.Reason != store.ReasonFinished || len(caller.calls) != 2 {
			t.Fatalf("the run is %s for %q after %d calls", run.Status, run.Reason, len(caller.calls))
		}
		b.expectValidStream(runID)
	})
}

// @obligation AC-61
func TestAC61AFinishAtTheMonthBudgetSpendsNoMoreThanTheMostOfTheMonth(t *testing.T) {
	inBubble(t, func(b *bench) {
		for most, fits := range map[string]bool{"10": true, "2.5": false} {
			caller := &scripted{answers: map[string][]models.Answer{haiku: {
				answered(map[string]any{answerKey: "a"}, spentTwo), answered(map[string]any{answerKey: "b"}, 10),
			}}}
			b.useSpend(caller, spend.NewMemory())
			text := strings.Replace(parkable(most, aiSingle, aiSecond, afterCode), `"run":`, `"month":`, 1)
			runID := b.runToRest(decodePlan(t, text), map[string]any{})
			b.expectParked(runID)
			err := b.engine.AnswerBudget(runID, finishAnswer())
			b.engine.Wait()
			if !fits {
				if !errors.Is(err, engine.ErrFinish) || !strings.Contains(err.Error(), "the agent's month has 0.5 EUR left") {
					t.Errorf("a finish past the most of the month gave %v", err)
				}
				continue
			}
			b.expectFinished(runID, "again")
		}
	})
}

// parkedInOrder is parkedOn with one lane and a checkpoint book, so the third item is the one that parks.
func (b *bench) parkedInOrder(text string, tokens ...int) (string, *scripted) {
	b.t.Helper()
	caller := &scripted{answers: map[string][]models.Answer{haiku: {}}}
	for _, in := range tokens {
		caller.answers[haiku] = append(caller.answers[haiku], answered(map[string]any{answerKey: "a"}, in))
	}
	b.engine.Close()
	b.engine = engine.New(engine.Options{
		Approvers: approverstest.Shop(), Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids,
		Logger: discardLogger(), Checkpoints: checkpoints.NewInside(), Lanes: slice.Lanes{InOrder: true}, PageSize: 2,
		Models: &engine.Models{Table: liveTable(), Callers: map[string]models.Caller{anthropic: caller}},
	})
	runID := b.runToRest(decodePlan(b.t, text), map[string]any{})
	b.expectParked(runID)
	return runID, caller
}

// @obligation AC-61
func TestAC61InAParallelGroupOnlyTheParkedBranchGoesOnAndItsSiblingIsNotCutOff(t *testing.T) {
	inBubble(t, func(b *bench) {
		waiting := `{"id":"reply","kind":"waitFor","event":"customer.replied"}`
		branch := `{"id":"left","kind":"sequence","steps":[` + aiSecond + `,` + afterCode + `]}`
		both := `{"id":"both","kind":"parallel","steps":[` + branch + `,` + waiting + `]}`
		runID, caller := b.parkedOn(parkable("10", aiSingle, both), spentTwo, 10)
		b.letFinish(runID)
		b.expectFinished(runID, "both.left.again")
		expect(t, "model calls", len(caller.calls), 2)
		expect(t, "the step after it", len(b.stub.CallsTo(workertest.EndpointExecute, "both.left.after")), 0)
	})
}

// @obligation AC-61
func TestAC61AFinishedStepThatNeedsMoreThanTheMostStopsTheRunAndParksItNoSecondTime(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, caller := b.parkedOn(parkable("3.5", aiSingle, aiSecond, afterCode), spentTwo)
		caller.answers[haiku] = []models.Answer{answered(map[string]any{"wrong": "x"}, 999)}
		b.letFinish(runID)
		run, _, _ := b.store.LoadRun(runID)
		parks := len(customOf(b.events(runID), events.NameRunParked))
		if run.Status != store.RunStopped || run.Reason != store.ReasonFinished || parks != 1 || len(caller.calls) != 2 {
			t.Fatalf("the run is %s for %q after %d parks and %d calls", run.Status, run.Reason, parks, len(caller.calls))
		}
		b.expectValidStream(runID)
	})
}

// @obligation AC-62
func TestAC62AFinishOfTheLastStepCompletesTheRun(t *testing.T) {
	cases := map[string]struct {
		text   string
		tokens []int
	}{
		"a last step":             {parkable("10", aiSingle, aiSecond), []int{spentTwo, 10}},
		"the last item of a loop": {parkable("10", gatherStep, judgedLoop+`]}`), []int{700, 700, 10}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				b.gathering("a", "b", "c")
				runID, caller := b.parkedInOrder(tc.text, tc.tokens...)
				b.letFinish(runID)
				expect(t, "status", b.status(runID), store.RunCompleted)
				expect(t, "model calls", len(caller.calls), len(tc.tokens))
				expect(t, "budget.stopped", len(customOf(b.events(runID), events.NameBudgetStopped)), 0)
				b.expectValidStream(runID)
			})
		})
	}
}

// @obligation AC-63
func TestAC63AFinishWhoseWorstCaseIsAboveTheMostIsRefusedAndTheRunStaysParked(t *testing.T) {
	cases := map[string]string{"2.001": "could cost up to", "2": "nothing is left for step again"}
	for most, want := range cases {
		t.Run(most, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID, caller := b.parkedOn(parkable(most, aiSingle, aiSecond), spentTwo)
				err := b.engine.AnswerBudget(runID, finishAnswer())
				if !errors.Is(err, engine.ErrFinish) || !strings.Contains(err.Error(), want) {
					t.Fatalf("the finish gave %v, want %q", err, want)
				}
				b.engine.Wait()
				b.expectParked(runID)
				expect(t, "model calls", len(caller.calls), 1)
				expect(t, "budget.finish_allowed", len(customOf(b.events(runID), events.NameBudgetFinishAllowed)), 0)
			})
		})
	}
}

// dying is a model whose first call of the finished step never comes back while its guard lives.
type dying struct {
	scripted
	once sync.Once
	sent chan struct{}
}

func (d *dying) Call(ctx context.Context, req models.Request) models.Answer {
	if len(d.answers[haiku]) > 0 {
		return d.scripted.Call(ctx, req)
	}
	d.once.Do(func() { close(d.sent) })
	<-ctx.Done()
	return models.Answer{Outcome: models.OutcomeTransient, Reason: "the guard died"}
}

// @obligation AC-64
func TestAC64ARunWhoseGuardDiesWhileTheFinishedStepRunsStillEndsAfterThatStep(t *testing.T) {
	inBubble(t, func(b *bench) {
		first := &dying{sent: make(chan struct{})}
		first.answers = map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "a"}, spentTwo)}}
		b.useModels(first)
		runID := b.runToRest(decodePlan(t, parkable("10", aiSingle, aiSecond, afterCode)), map[string]any{})
		if err := b.engine.AnswerBudget(runID, finishAnswer()); err != nil {
			t.Fatal(err)
		}
		<-first.sent
		again := &scripted{answers: map[string][]models.Answer{haiku: {answered(map[string]any{answerKey: "b"}, 10)}}}
		b.useModels(again)
		expect(t, "the run a dead guard left", b.status(runID), store.RunRunning)
		if err := b.engine.ResumeLapsed(); err != nil {
			t.Fatal(err)
		}
		b.engine.Wait()
		b.expectFinished(runID, "again")
		expect(t, "the step after it", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 0)
	})
}

// @obligation AC-64
func TestAC64APromiseSavedJustBeforeTheGuardDiedIsKeptThoughTheStepStillReadsParked(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, _ := b.parkedOn(parkable("10", aiSingle, aiSecond, afterCode), spentTwo, 10)
		run, _, _ := b.store.LoadRun(runID)
		run.Finish, run.Status, run.Reason = &store.Finish{Step: "again", By: personName}, store.RunRunning, ""
		if err := b.store.UpdateRun(run); err != nil {
			t.Fatal(err)
		}
		if err := b.engine.ResumeLapsed(); err != nil {
			t.Fatal(err)
		}
		b.engine.Wait()
		run, _, _ = b.store.LoadRun(runID)
		if run.Status != store.RunStopped || run.Reason != store.ReasonFinished ||
			b.stepResult(runID, "again").Status != events.StatusDone {
			t.Fatalf("the run is %s for %q", run.Status, run.Reason)
		}
	})
}

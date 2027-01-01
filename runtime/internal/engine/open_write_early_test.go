package engine_test

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	sparePath = "refund.spare"
	// sparedWrite is a refund with a second way to pay, asked for only when its condition holds.
	sparedWrite = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write",` +
		`"condition":{"label":"large"},` + spareRefund + `}`
)

// refusing scripts the refund's worker as it answers after the crash.
func refusing(b *bench, condition func(wire.ConditionRequest) (wire.ConditionResponse, error),
	mapping func(wire.MapRequest) (wire.MapResponse, error),
) {
	b.stub.On(refundPath, workertest.Script{Condition: condition, Map: mapping, Execute: refunded(false, nil)})
}

func holdsAs(result bool) func(wire.ConditionRequest) (wire.ConditionResponse, error) {
	return func(wire.ConditionRequest) (wire.ConditionResponse, error) {
		return wire.ConditionResponse{Result: result}, nil
	}
}

func mapsOrder(wire.MapRequest) (wire.MapResponse, error) {
	return wire.MapResponse{Input: map[string]any{orderKey: "1042"}}, nil
}

func mapsNothing(wire.MapRequest) (wire.MapResponse, error) {
	return wire.MapResponse{}, errors.New(brokenMessage)
}

// earlyEnds are the ways a write ends before it is reached when its run comes back.
func earlyEnds() map[string]func(*bench) {
	return map[string]func(*bench){
		"its input cannot be mapped":    func(b *bench) { refusing(b, holdsAs(true), mapsNothing) },
		"its condition says no by then": func(b *bench) { refusing(b, holdsAs(false), mapsOrder) },
	}
}

// A write that went out is neither failed nor skipped because its run cannot get back to it: nobody knows what became
// of it, so a person is asked and its second way to pay does not run.
//
// @obligation AC-31
func TestAC31ASentWriteThatCannotBeReachedAgainParksItsRunAndPaysNoSecondWay(t *testing.T) {
	for name, ends := range earlyEnds() {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				refusing(b, holdsAs(true), mapsOrder)
				runID := b.lostAt(sparedWrite, afterStep)
				ends(b)
				b.comesBack(nil).Close()
				expectSentOnceAndParked(b, runID, refundPath)
				expect(t, "sends of the second way", b.sends(sparePath), 0)
			})
		})
	}
}

// A write whose answer is on record keeps it when its run cannot get back to it either.
//
// @obligation AC-31
func TestAC31ADoneWriteThatCannotBeReachedAgainGivesItsKeptAnswer(t *testing.T) {
	for name, ends := range earlyEnds() {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				refusing(b, holdsAs(true), mapsOrder)
				runID := b.diesOnceDone(nil, nil, sparedWrite, afterStep)
				ends(b)
				b.comesBack(nil).Close()
				expect(t, "sends", b.sends(refundPath), 1)
				expect(t, "sends of the second way", b.sends(sparePath), 0)
				expect(t, "status", b.status(runID), store.RunCompleted)
				expect(t, "the write", b.stepResult(runID, refundPath).Status, events.StatusDone)
			})
		})
	}
}

// unlisted is a store that cannot read one operation.
type unlisted struct{ store.Store }

func (unlisted) Operation(string) (store.Operation, error) { return store.Operation{}, errBroken }

// While nobody can tell whether the write was done, its second way to pay does not run.
//
// @obligation AC-31
func TestAC31AWriteWhoseRecordCannotBeReadPaysNoSecondWay(t *testing.T) {
	inBubble(t, func(b *bench) {
		refusing(b, holdsAs(true), mapsOrder)
		runID := b.diesOnceDone(nil, nil, sparedWrite, afterStep)
		refusing(b, holdsAs(true), mapsNothing)
		after := b.process(unlisted{b.store}, nil)
		defer after.Close()
		b.sweepOnce(after)
		expect(t, "sends of the second way", b.sends(sparePath), 0)
		expect(t, "code", lastEvent(t, b.events(runID)).Code, "store_failed")
	})
}

// parkedAnswer starts a slow job, which says nothing yet.
func parkedAnswer(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	return wire.ExecuteResponse{Parked: req.Ticket != nil}, nil
}

// A slow write whose job started waits on its ticket again, also when its run cannot get back to it.
//
// @obligation AC-31
func TestAC31ASlowWriteThatCannotBeReachedAgainWaitsOnItsTicket(t *testing.T) {
	inBubble(t, func(b *bench) {
		parks := func(m func(wire.MapRequest) (wire.MapResponse, error)) {
			b.stub.On(refundPath, workertest.Script{Map: m, Execute: parkedAnswer})
		}
		parks(mapsOrder)
		slow := `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","slow":true,"deadline":"1h",` +
			spareRefund + `}`
		runID := b.diesOnceDone(nil, nil, slow, afterStep)
		parks(mapsNothing)
		b.comesBack(nil).Close()
		expect(t, "sends", b.sends(refundPath), 1)
		expect(t, "sends of the second way", b.sends(sparePath), 0)
		expect(t, "the write", b.stepResult(runID, refundPath).Status, events.StatusWaiting)
	})
}

// downStore is a store that takes no answer of a write while it is down, neither on its operation nor on its step.
type downStore struct {
	store.Store
	down atomic.Bool
}

func (s *downStore) UpdateOperation(id string, outcome store.Outcome) error {
	if outcome.Status == store.OpDone && s.down.Load() {
		return errBroken
	}
	return s.Store.UpdateOperation(id, outcome)
}

func (s *downStore) SaveStep(runID, path string, res store.StepResult) error {
	if res.Status == events.StatusDone && s.down.Load() {
		return errBroken
	}
	return s.Store.SaveStep(runID, path, res)
}

// A run whose store fails while its write has no answer is not ended: its next drive asks a person.
//
// @obligation AC-31
func TestAC31ARunWhoseStoreFailsWithAnOpenWriteIsLeftRunning(t *testing.T) {
	inBubble(t, func(b *bench) {
		executeScript(b, "1042", refunded(false, nil))
		over := &downStore{Store: b.store}
		over.down.Store(true)
		e := b.process(over, nil)
		defer e.Close()
		runID, err := e.Start(engine.StartRequest{Plan: planOf(t, plainWrite, afterStep)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expect(t, "status", b.status(runID), store.RunRunning)
		over.down.Store(false)
		b.sweepOnce(e)
		expectSentOnceAndParked(b, runID, refundPath)
	})
}

// openBeside leaves a write of a run parked at its budget sent with no answer.
func (b *bench) openBeside() string {
	b.t.Helper()
	runID, _ := b.parkedOn(parkable("10", aiSingle, aiSecond, plainWrite), spentTwo)
	op := store.Operation{
		ID: "op_1", RunID: runID, Path: refundPath, Attempt: 1, Tool: "issue-refund", Status: store.OpSent,
	}
	if err := b.store.CreateOperation(op); err != nil {
		b.t.Fatal(err)
	}
	return runID
}

// A person who stops a run at its budget does not leave a sent write behind: the run waits for the word on the write
// and then ends as stopped. The park is told after the stop, which is how the view knows that the stop waits.
//
// @obligation AC-31 AC-20
func TestAC31ARunStoppedAtItsBudgetFirstAsksForItsOpenWrite(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.openBeside()
		stop := engine.BudgetAnswer{Stop: true, By: personName}
		if err := b.engine.AnswerBudget(runID, stop); err != nil {
			t.Fatal(err)
		}
		expect(t, "status", b.status(runID), store.RunParked)
		told := b.events(runID)
		named := func(name string) func(events.Event) bool {
			return func(event events.Event) bool { return event.Name == name }
		}
		asked := slices.IndexFunc(told, named(events.NameBudgetStopped))
		if asked < 0 || !slices.ContainsFunc(told[asked:], named(events.NameRunParked)) {
			t.Errorf("the park on the open write is not told after the stop: %v", told)
		}
		b.settledAsDone(runID)
		expect(t, "status", b.status(runID), store.RunStopped)
		expect(t, "sends", b.sends(refundPath), 0)
	})
}

// @obligation AC-31 AC-20
func TestAC31AStopWaitsWhileTheOpenWritesCannotBeRead(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := b.openBeside()
		b.useModels(&scripted{answers: map[string][]models.Answer{}})
		blinded := b.engineOver(&brokenStore{Store: b.store, unknown: errBroken})
		defer blinded.Close()
		err := blinded.AnswerBudget(runID, engine.BudgetAnswer{Stop: true, By: personName})
		if !errors.Is(err, errBroken) {
			t.Fatalf("the stop gave %v", err)
		}
		b.expectParked(runID)
	})
}

// A guard that dies as it takes a person's word leaves a run that can still be settled.
//
// @obligation AC-31
func TestAC31ASettlementTheGuardDiedInCanBeGivenAgain(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := parkARun(b)
		dying := b.engineOver(&brokenStore{Store: b.store, update: errBroken})
		word := engine.Settlement{OperationID: parkedOperation(b), Happened: true, By: personName}
		if _, err := dying.Settle(runID, word); !errors.Is(err, errBroken) {
			t.Fatalf("a settlement that could not be written gave %v", err)
		}
		dying.Close()
		expect(t, "status", b.status(runID), store.RunParked)
		b.settledAsDone(runID)
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "sends", b.sends(refundPath), 1)
	})
}

// A guard that dies as it takes a raise leaves a run that goes on by itself, or one that can still be raised.
//
// @obligation AC-31 AC-19
func TestAC31ARaiseTheGuardDiedInIsNotLost(t *testing.T) {
	for name, s := range map[string]brokenStore{
		"before it was saved":           {update: errBroken},
		"before the step was set again": {save: errBroken},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID, caller := parkedRun(b)
				s.Store = b.store
				raise := engine.BudgetAnswer{Raise: 5, By: personName}
				dying := b.engineOver(&s)
				if err := dying.AnswerBudget(runID, raise); !errors.Is(err, errBroken) {
					t.Fatalf("a raise that could not be written gave %v", err)
				}
				dying.Close()
				if b.status(runID) == store.RunWaiting {
					if err := b.engine.AnswerBudget(runID, raise); err != nil {
						t.Fatal(err)
					}
				}
				b.sweepOnce(b.engine)
				expect(t, "status", b.status(runID), store.RunCompleted)
				expect(t, "model calls", len(caller.calls), 2)
			})
		})
	}
}

// A start that was refused, as its first event could not be recorded, leaves no run that a later sweep starts.
//
// @obligation AC-31
func TestAC31ARefusedStartLeavesNoRunToStartLater(t *testing.T) {
	inBubble(t, func(b *bench) {
		executeScript(b, "1042", refunded(false, nil))
		e := b.engineOver(&brokenStore{Store: b.store, append: errBroken})
		if _, err := e.Start(engine.StartRequest{Plan: planOf(t, plainWrite)}); !errors.Is(err, errBroken) {
			t.Fatalf("got %v, want the store's error", err)
		}
		e.Close()
		b.comesBack(nil).Close()
		expect(t, "sends", b.sends(refundPath), 0)
	})
}

// monthAway is a spend record that cannot be read.
type monthAway struct{ store.Spend }

func (monthAway) Month(string, string) (store.MonthTotal, error) {
	return store.MonthTotal{}, errBroken
}

// A month limit that stops a run before it gets back to its sent write does not end the run around it.
//
// @obligation AC-31 AC-13
func TestAC31AMonthLimitDoesNotEndARunWithAnOpenWrite(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On(refundPath, outputs(map[string]any{"id": refundMade}))
		dying := b.process(&lostAnswer{dyingStore{Store: b.store}}, nil)
		plan := decodePlan(t, monthPlan(`{"money":{"amount":3,"currency":"EUR"}}`, plainWrite, afterStep))
		runID, err := dying.Start(engine.StartRequest{Plan: plan, Input: map[string]any{}})
		if err != nil {
			t.Fatal(err)
		}
		dying.Wait()
		dying.Close()
		expectOpen(b, runID, store.OpSent)
		b.useSpend(&scripted{}, monthAway{spend.NewMemory()})
		b.sweepOnce(b.engine)
		expectSentOnceAndParked(b, runID, refundPath)
	})
}

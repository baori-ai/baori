package engine_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	asksWrite = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","reconcile":true,"timeout":"30s",` +
		`"orUse":{"id":"manualRefund","kind":"tool","tool":"manual-refund","access":"write"}}`
	asksAfterRetry = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","reconcile":true,` +
		`"idempotency":{"supported":true,"retention":"24h","scope":"account"}}`
	byReconcile = "reconcile"
)

type foundOut = func(context.Context, wire.ReconcileRequest) (wire.ReconcileResponse, error)

// askedWorker is the bench's worker whose tool looks an operation up as the test says.
type askedWorker struct {
	*workertest.Stub
	found foundOut
	asked []wire.ReconcileRequest
}

func (w *askedWorker) Reconcile(ctx context.Context, req wire.ReconcileRequest) (wire.ReconcileResponse, error) {
	w.asked = append(w.asked, req)
	return w.found(ctx, req)
}

func says(outcome string) foundOut {
	return func(context.Context, wire.ReconcileRequest) (wire.ReconcileResponse, error) {
		return wire.ReconcileResponse{Outcome: outcome, Output: map[string]any{"id": refundMade}}, nil
	}
}

func (b *bench) asking(s store.Store, found foundOut) (*askedWorker, *engine.Engine) {
	w := &askedWorker{Stub: b.stub, found: found}
	return w, engine.New(engine.Options{
		Approvers: approverstest.Shop(), Store: s, Worker: w, Hub: b.hub, IDs: b.ids, Logger: discardLogger(),
	})
}

// lostWrite runs a write that is sent and gets no answer, on a worker that is then asked what happened.
func (b *bench) lostWrite(found foundOut, steps ...string) (string, *askedWorker) {
	b.t.Helper()
	executeScript(b, "1042", noAnswer)
	w, e := b.asking(b.store, found)
	defer e.Close()
	runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, steps...)})
	if err != nil {
		b.t.Fatal(err)
	}
	e.Wait()
	return runID, w
}

func expectReconciled(b *bench, runID string) {
	b.t.Helper()
	settled := named(b.events(runID), events.NameWriteReconciled)
	if len(settled) != 1 || settled[0].Value["resolvedBy"] != byReconcile || settled[0].Value["outcome"] != store.OpDone {
		b.t.Fatalf("got %+v, want write.reconciled by reconcile, done", settled)
	}
	expect(b.t, "status", b.status(runID), store.RunCompleted)
	expect(b.t, "output", asText(b.t, b.stepResult(runID, refundPath).Output), madeOutput)
	b.expectValidStream(runID)
}

// @obligation AC-38
func TestALostAnswerTheToolFindsDoneCompletesTheRunWithOneSend(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, w := b.lostWrite(says(store.OpDone), asksWrite, afterStep)
		expectReconciled(b, runID)
		expect(b.t, "sends", b.sends(refundPath), 1)
		expect(b.t, "times asked", len(w.asked), 1)
		sent := b.stub.CallsTo(workertest.EndpointExecute, refundPath)[0].OperationID
		want := wire.ReconcileRequest{Agent: demoAgent, Path: refundPath, OperationID: sent}
		expect(b.t, "asked about", w.asked[0], want)
	})
}

// @obligation AC-38
func TestTheToolIsAskedOnlyAfterTheSameIdRetry(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, w := b.lostWrite(says(store.OpDone), asksAfterRetry, afterStep)
		expectReconciled(b, runID)
		expect(b.t, "sends under one id", b.sends(refundPath), 2)
		expect(b.t, "times asked", len(w.asked), 1)
	})
}

// @obligation AC-39
func TestALostAnswerTheToolCannotSettleParksTheRunAndOpensNoFallback(t *testing.T) {
	cases := []struct {
		name  string
		found foundOut
	}{
		{"unknown", says(store.OpUnknown)},
		{"failed", says(store.OpFailed)},
		{"an unrecognised word", says("yes")},
		{"nothing", says("")},
		{"it throws", func(context.Context, wire.ReconcileRequest) (wire.ReconcileResponse, error) {
			return wire.ReconcileResponse{Outcome: store.OpDone}, errors.New("reconcile threw")
		}},
		{"it passes the timeout", func(ctx context.Context, _ wire.ReconcileRequest) (wire.ReconcileResponse, error) {
			select {
			case <-ctx.Done():
				return wire.ReconcileResponse{}, ctx.Err()
			case <-time.After(time.Hour):
				return wire.ReconcileResponse{Outcome: store.OpDone}, nil
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID, w := b.lostWrite(tc.found, asksWrite, afterStep)
				expectParked(b, runID)
				expect(b.t, "times asked", len(w.asked), 1)
				expect(b.t, "sends", b.sends(refundPath), 1)
				expect(b.t, "fallback writes", b.sends(manualPath), 0)
			})
		})
	}
}

// @obligation AC-40
func TestAStepThatDeclaresNoReconcileIsNotAsked(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID, w := b.lostWrite(says(store.OpDone), refundNoIdempotency, afterStep)
		expectParked(b, runID)
		expect(b.t, "times asked", len(w.asked), 0)
	})
}

// @obligation AC-41
func TestACrashRightAfterReconcileReplaysTheAnswerAndAsksNoMore(t *testing.T) {
	inBubble(t, func(b *bench) {
		executeScript(b, "1042", noAnswer)
		first, dying := b.asking(&dyingStore{Store: b.store}, says(store.OpDone))
		defer dying.Close()
		runID, err := dying.Start(engine.StartRequest{Plan: planOf(b.t, asksWrite, afterStep)})
		if err != nil {
			b.t.Fatal(err)
		}
		dying.Wait()
		expect(b.t, "status after the crash", b.status(runID), store.RunRunning)
		second, after := b.asking(b.store, says(store.OpUnknown))
		defer after.Close()
		if err := after.ResumeLapsed(); err != nil {
			b.t.Fatal(err)
		}
		after.Wait()
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "output", asText(b.t, b.stepResult(runID, refundPath).Output), madeOutput)
		expect(b.t, "times asked", len(first.asked)+len(second.asked), 1)
		expect(b.t, "sends", b.sends(refundPath), 1)
	})
}

func TestADoneWriteWithNoKeptAnswerAsksItsToolBeforeAPerson(t *testing.T) {
	inBubble(t, func(b *bench) {
		executeScript(b, "1042", refunded(false, nil))
		runID, _ := b.doneUnanswered(asksWrite, afterStep)
		w, after := b.asking(b.store, says(store.OpDone))
		defer after.Close()
		if err := after.ResumeLapsed(); err != nil {
			b.t.Fatal(err)
		}
		after.Wait()
		expectReconciled(b, runID)
		expect(b.t, "times asked", len(w.asked), 1)
		expect(b.t, "sends", b.sends(refundPath), 1)
	})
}

func TestAWriteSentBeforeACrashAsksItsToolWhenTheRunComesBack(t *testing.T) {
	inBubble(t, func(b *bench) {
		step := strings.Replace(asksWrite, `"timeout":"30s",`, "", 1)
		dying := &dyingStore{Store: b.store}
		executeScript(b, "1042", func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			dying.dead.Store(true)
			return wire.ExecuteResponse{}, wire.ErrNoAnswer
		})
		_, e := b.asking(dying, says(store.OpUnknown))
		defer e.Close()
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, step, afterStep)})
		if err != nil {
			b.t.Fatal(err)
		}
		e.Wait()
		_, after := b.asking(b.store, says(store.OpDone))
		defer after.Close()
		if err := after.ResumeLapsed(); err != nil {
			b.t.Fatal(err)
		}
		after.Wait()
		expectReconciled(b, runID)
		expect(b.t, "sends", b.sends(refundPath), 1)
	})
}

// @obligation AC-40
func TestALiveConnectorWriteParksWithoutAskingTheWorker(t *testing.T) {
	inBubble(t, func(b *bench) {
		onConnectorEngine(b, engine.ModeLive, &calling{err: errors.New("connection tracker: the server gave no answer")})
		b.stub.On(createPath, titled("Printer on fire"))
		plain := connectorStep(createIssue, trackerName, plan.AccessWrite)
		step := strings.Replace(plain, `"access"`, `"reconcile":true,"access"`, 1)
		runID := b.runToRest(decodePlan(b.t, grantedPlan(trackerGrants, step)), map[string]any{})
		expect(b.t, "status", b.status(runID), store.RunParked)
		expect(b.t, "times asked", len(b.stub.CallsTo(workertest.EndpointReconcile, createPath)), 0)
	})
}

package engine_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const childWritePath = "g.child.refund"

func expectNoWriteRecord(b *bench, runID, path string) {
	b.t.Helper()
	expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, path)), 0)
	expect(b.t, "write.sent", len(named(b.events(runID), events.NameWriteSent)), 0)
	operations, err := b.store.Unresolved(runID)
	if err != nil {
		b.t.Fatalf("reading operations: %v", err)
	}
	expect(b.t, "operations", len(operations), 0)
}

// answerOnceTheRestHaveSettled makes the gate answer true only once the sibling's goroutine has ended.

func answerOnceTheRestHaveSettled(wire.ConditionRequest) (wire.ConditionResponse, error) {
	synctest.Wait()
	return wire.ConditionResponse{Result: true}, nil
}

func TestAWriteBehindAGateDoesNotStartAfterASiblingFailed(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("g.child.check", workertest.Script{Condition: answerOnceTheRestHaveSettled})
		b.stub.On(failingPath, alwaysFails())
		child := `{"id":"child","kind":"sequence","steps":[` + plainGate + `,` + loneWrite + `]}`
		group := `{"id":"g","kind":"parallel","steps":[` + child + `,` + failingRead + `]}`
		runID := b.runToRest(planOf(t, group), nil)
		expect(t, "gate outcome", b.stepResult(runID, "g.child.check").Status, events.StatusDone)
		write := b.stepResult(runID, childWritePath)
		expect(t, "write outcome", write.Status, events.StatusFailed)
		if !strings.Contains(write.Error, "boom") {
			t.Errorf("got %q, want the sibling named", write.Error)
		}
		expectNoWriteRecord(b, runID, childWritePath)
		expect(t, "run status", b.status(runID), store.RunFailed)
	})
}

func TestAWriteInAFallbackOrANestedGroupDoesNotStartAfterASiblingFailed(t *testing.T) {
	cases := []struct {
		name string
		step string
		path string
	}{
		{
			"a fallback", `{"id":"child","kind":"code","orUse":` + loneWrite + `}`, childWritePath,
		},
		{
			"a nested parallel", `{"id":"child","kind":"parallel","steps":[` + loneWrite + `]}`, childWritePath,
		},
		{
			"a sub-agent", `{"id":"child","kind":"agent","agent":"child","plan":{"plan":1,"agent":"child",` +
				`"version":"1.0.0","steps":[` + loneWrite + `]}}`, childWritePath,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On(failingPath, alwaysFails())
				b.stub.On("g.child", alwaysFails())
				b.stub.On(childWritePath, workertest.Script{
					Map: func(wire.MapRequest) (wire.MapResponse, error) {
						synctest.Wait()
						return wire.MapResponse{Input: map[string]any{amountKey: 1.0}}, nil
					},
				})
				group := `{"id":"g","kind":"parallel","steps":[` + tc.step + `,` + failingRead + `]}`
				runID := b.runToRest(planOf(t, group), nil)
				expectNoWriteRecord(b, runID, tc.path)
			})
		})
	}
}

// holdWriteInFlight tells when the write's request has reached the worker, and holds its answer until the release.
func holdWriteInFlight(b *bench, path string, release chan struct{}) chan struct{} {
	inFlight := make(chan struct{})
	b.stub.On(path, workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			close(inFlight)
			<-release
			return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
		},
	})
	b.stub.On(failingPath, workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			<-inFlight
			return wire.ExecuteResponse{}, &wire.CallError{Message: brokenMessage}
		},
	})
	return inFlight
}

// Over the real client the group's cancel aborts the request, so nobody knows whether the write happened: it went out
// once, and the write and the run park for a person to settle.
func TestAWriteInFlightWhenASiblingFailsParksTheRun(t *testing.T) {
	b, _ := overHTTP(t)
	release := make(chan struct{})
	defer close(release)
	holdWriteInFlight(b, groupRefundPath, release)
	group := `{"id":"g","kind":"parallel","steps":[` + loneWrite + `,` + failingRead + `]}`
	runID := b.runToRest(planOf(t, group), nil)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, groupRefundPath)), 1)
	expect(t, "write outcome", b.stepResult(runID, groupRefundPath).Status, events.StatusParked)
	expect(t, "run status", b.status(runID), store.RunParked)
	unresolved, err := b.store.Unresolved(runID)
	if err != nil || len(unresolved) != 1 {
		t.Errorf("got %v, %v, want the write left for a person", unresolved, err)
	}
}

// A child holding a gate is not cancelled, so a write already in flight there gets its answer.
func TestAWriteInFlightBehindAGateCompletesWhenASiblingFails(t *testing.T) {
	b, _ := overHTTP(t)
	release := make(chan struct{})
	holdWriteInFlight(b, childWritePath, release)
	child := `{"id":"child","kind":"sequence","steps":[` + plainGate + `,` + loneWrite + `]}`
	group := `{"id":"g","kind":"parallel","steps":[` + child + `,` + failingRead + `]}`
	runID := b.start(planOf(t, group), nil)
	awaitFinished(b, runID, failingPath)
	close(release)
	b.engine.Wait()
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, childWritePath)), 1)
	expect(t, "write outcome", b.stepResult(runID, childWritePath).Status, events.StatusDone)
	expect(t, "run status", b.status(runID), store.RunFailed)
}

// The write parks, a sibling fails, and a third child is still waiting for a person. The answer drives the group again,
// and its write must see that the sibling ended the group. A replay touches no seam a test could hold, so the fence is
// also read as the group would be entered: without its saved results it would rest on which goroutine ran first. An
// approval ahead of the group binds the parked write, as one with none is refused beside the waiting approval.
func TestAResumedGroupKnowsASiblingEndedItBeforeAWriteStarts(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		sent := make(chan struct{})
		parkedStep := strings.Replace(refundNoIdempotency, `"refund"`, `"parks"`, 1)
		b.stub.On("g.parks", workertest.Script{
			Map: mapFailsNever,
			Execute: func(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				close(sent)
				return noAnswer(ctx, req)
			},
		})
		b.stub.On(failingPath, workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				<-sent
				return wire.ExecuteResponse{}, &wire.CallError{Message: brokenMessage}
			},
		})
		child := `{"id":"child","kind":"sequence","steps":[` + plainAsk + `,` + loneWrite + `]}`
		group := `{"id":"g","kind":"parallel","steps":[` + parkedStep + `,` + failingRead + `,` + child + `]}`
		clearsThePark := `{"id":"clears","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"parks"}`
		b.stub.On("clears", workertest.Script{Map: mapFailsNever})
		runID := b.runToRest(planOf(t, clearsThePark, group), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "status", b.status(runID), store.RunParked)
		raised, err := b.engine.FenceOnEntry(runID, "g")
		if err != nil {
			t.Fatalf("reading the fence: %v", err)
		}
		expect(t, "the sibling the fence names on entry", raised, "boom")
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "sends of the later write", len(b.stub.CallsTo(workertest.EndpointExecute, childWritePath)), 0)
		expect(t, "the later write", b.stepResult(runID, childWritePath).Status, events.StatusFailed)
		expect(t, "status while the write is still unsettled", b.status(runID), store.RunParked)
		settled := engine.Settlement{OperationID: parkedOperation(b), Happened: true, By: personName}
		if _, err := b.engine.Settle(runID, settled); err != nil {
			t.Fatalf("settle: %v", err)
		}
		b.engine.Wait()
		expect(t, "run status", b.status(runID), store.RunFailed)
	})
}

func mapFailsNever(wire.MapRequest) (wire.MapResponse, error) {
	return wire.MapResponse{Input: map[string]any{amountKey: 1.0}}, nil
}

// neverAnswers is a worker whose condition at one path holds until the context ends, the way a real call does.
type neverAnswers struct {
	*workertest.Stub
	path string
}

func (w neverAnswers) Condition(ctx context.Context, req wire.ConditionRequest) (wire.ConditionResponse, error) {
	if req.Path != w.path {
		return w.Stub.Condition(ctx, req)
	}
	<-ctx.Done()
	return wire.ConditionResponse{}, ctx.Err()
}

func TestAGateThatNeverAnswersStopsOnTheRunsOwnCancelAfterASiblingFailed(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := engineOn(b, neverAnswers{Stub: b.stub, path: heldGatePath})
		b.stub.On(failingPath, alwaysFails())
		group := `{"id":"g","kind":"parallel","optional":true,"steps":[` + plainGate + `,` + failingRead + `]}`
		runID, err := e.Start(engine.StartRequest{Plan: planOf(t, group, loneWrite)})
		if err != nil {
			t.Fatalf("starting: %v", err)
		}
		synctest.Wait()
		expect(t, "the gate is still out", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		e.Close()
		expect(t, "gate outcome", b.stepResult(runID, heldGatePath).Status, events.StatusFailed)
		expect(t, "run status", b.status(runID), store.RunFailed)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

// On the fake clock the gate ends at its own deadline to the second: the sibling's failure did not cut it off sooner.
func TestAGateThatNeverAnswersStopsOnItsDeadlineAfterASiblingFailed(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := engineOn(b, neverAnswers{Stub: b.stub, path: heldGatePath})
		defer e.Close()
		b.stub.On(failingPath, alwaysFails())
		gate := checkedGate + `,"timeout":"5s"}`
		group := `{"id":"g","kind":"parallel","optional":true,"steps":[` + gate + `,` + failingRead + `]}`
		started := time.Now()
		runID, err := e.Start(engine.StartRequest{Plan: planOf(t, group, loneWrite)})
		if err != nil {
			t.Fatalf("starting: %v", err)
		}
		e.Wait()
		expect(t, "time the gate was given", time.Since(started), 5*time.Second)
		expect(t, "gate outcome", b.stepResult(runID, heldGatePath).Status, events.StatusFailed)
		expect(t, "run status", b.status(runID), store.RunFailed)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	})
}

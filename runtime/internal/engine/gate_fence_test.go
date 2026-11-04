package engine_test

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"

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

func TestAWriteAlreadyInFlightWhenASiblingFailsStillGoesOut(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		inFlight := make(chan struct{})
		b.stub.On(groupRefundPath, workertest.Script{
			Execute: func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				close(inFlight)
				<-ctx.Done()
				return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
			},
		})
		b.stub.On(failingPath, workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				<-inFlight
				return wire.ExecuteResponse{}, &wire.CallError{Message: brokenMessage}
			},
		})
		group := `{"id":"g","kind":"parallel","steps":[` + loneWrite + `,` + failingRead + `]}`
		runID := b.runToRest(planOf(t, group), nil)
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, groupRefundPath)), 1)
		expect(t, "write outcome", b.stepResult(runID, groupRefundPath).Status, events.StatusDone)
		expect(t, "run status", b.status(runID), store.RunFailed)
	})
}

// The write parks, a sibling fails, and a third child is still waiting for a person. When the answer comes on a later

// drive of the group, its write must still see that the sibling ended the group.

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
		runID := b.runToRest(planOf(t, group), nil)
		expect(t, "status", b.status(runID), store.RunParked)
		settled := engine.Settlement{OperationID: parkedOperation(b), Happened: true, By: personName}
		if _, err := b.engine.Settle(runID, settled); err != nil {
			t.Fatalf("settle: %v", err)
		}
		b.engine.Wait()
		if approvals, _ := b.store.PendingApprovals(); len(approvals) == 1 {
			b.answer(approvals[0].ID, approveWith(nil))
		}
		expect(t, "sends of the later write", len(b.stub.CallsTo(workertest.EndpointExecute, childWritePath)), 0)
		expect(t, "run status", b.status(runID), store.RunFailed)
	})
}

func mapFailsNever(wire.MapRequest) (wire.MapResponse, error) {
	return wire.MapResponse{Input: map[string]any{amountKey: 1.0}}, nil
}

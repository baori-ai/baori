package engine_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	waitForParcel  = `{"id":"parcel","kind":"waitFor","event":"parcel.arrived"}`
	slowLookup     = `{"id":"slow","kind":"tool","tool":"t","access":"read"}`
	unrelatedEvent = "parcel.lost"
	lateAsk        = `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true}}`
)

// heldOpen makes the step at path wait, as a latched fake, until the release it gives is called.
func heldOpen(b *bench, path string) func() {
	release := make(chan struct{})
	b.stub.On(path, workertest.Script{
		Execute: func(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			select {
			case <-release:
			case <-ctx.Done():
			}
			return wire.ExecuteResponse{Output: map[string]any{}}, nil
		},
	})
	return func() { close(release) }
}

// within fails the test unless do returns inside a second of the bubble's clock.
func within(t *testing.T, what string, do func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		do()
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("%s waited behind the run being driven", what)
	}
}

func TestTD01M6HPC6M2YEAC39AnEventIsNotBlockedByARunBeingDriven(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		release := heldOpen(b, "slow")
		waiting := b.runToRest(planOf(t, waitForParcel), nil)
		held := b.start(planOf(t, slowLookup), nil)
		synctest.Wait()
		var delivered engine.Delivered
		var err error
		within(t, "a delivery", func() {
			delivered, err = b.engine.Deliver(engine.Delivery{Event: "parcel.arrived", Payload: map[string]any{}})
		})
		if err != nil || delivered.Taken != 1 {
			t.Fatalf("delivered %+v with %v, want the waiting run to take it", delivered, err)
		}
		within(t, "an unrelated delivery", func() {
			delivered, err = b.engine.Deliver(engine.Delivery{Event: unrelatedEvent})
		})
		if err != nil || delivered.Taken != 0 || delivered.Queued != 0 {
			t.Fatalf("delivered %+v with %v, want none", delivered, err)
		}
		expect(t, "held run", b.status(held), store.RunRunning)
		release()
		b.engine.Wait()
		expect(t, "waiting run", b.status(waiting), store.RunCompleted)
		expect(t, "held run", b.status(held), store.RunCompleted)
	})
}

func TestTD01M6HPC6M2YEAC39AnAnswerOnARunWithALongSiblingIsNotBlocked(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		release := heldOpen(b, "g.slow")
		b.stub.On("g.large", workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{amountKey: 1.0}}, nil
		}})
		runID := b.start(planOf(t, parallelGroup(lateAsk, slowLookup)), nil)
		synctest.Wait()
		approval := pendingApproval(b)
		var got store.Approval
		var err error
		within(t, "an answer", func() {
			got, err = b.engine.Answer(approval.ID, store.Answer{
				By: approverName, Decision: store.ApprovalApproved, Via: emailField, Revision: 1,
			})
		})
		if err != nil || got.Status != store.ApprovalApproved {
			t.Fatalf("the answer gave %v and %v", got.Status, err)
		}
		expect(t, "held run", b.status(runID), store.RunRunning)
		release()
		b.engine.Wait()
		if len(named(b.events(runID), events.NameApprovalAnswered)) != 1 {
			t.Error("the answer was not recorded once the drive let the run go")
		}
		expect(t, "run", b.status(runID), store.RunCompleted)
	})
}

package engine_test

import (
	"math"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// mapsThen answers the first mappings with the amount that went out, and every later one with another input.
func mapsThen(same int, later any) func(wire.MapRequest) (wire.MapResponse, error) {
	maps := 0
	return func(wire.MapRequest) (wire.MapResponse, error) {
		maps++
		if maps > same {
			return wire.MapResponse{Input: later}, nil
		}
		return wire.MapResponse{Input: refundOf(140.0)}, nil
	}
}

// expectRefusedThenParked holds what the person needs: the refusal said, then the run parked on the operation that went
// out, under the digest that went out, with nothing else sent.
func expectRefusedThenParked(b *bench, runID, refusal string) {
	t := b.t
	t.Helper()
	expectParked(b, runID)
	found := b.events(runID)
	refused := eventIndex(found, func(e events.Event) bool { return e.Name == refusal })
	parked := eventIndex(found, func(e events.Event) bool { return e.Name == events.NameRunParked })
	if refused < 0 || refused > parked {
		t.Fatalf("the refusal is at %d and run.parked at %d, want the refusal first", refused, parked)
	}
	sent := named(found, events.NameWriteSent)[0].Value["digest"]
	expect(t, "digest", named(found, events.NameRunParked)[0].Value["digest"], sent)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
}

// @obligation AC-42
func TestARetryWithAChangedInputAfterAnUnknownWriteParksTheRun(t *testing.T) {
	cases := []struct {
		name    string
		failure error
	}{
		{"a null answer", &workertest.RawAnswer{Status: http.StatusOK, Body: nullBody}},
		{"the connection dropped", wire.ErrNoAnswer},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On(refundPath, workertest.Script{Map: mapsThen(1, refundOf(99999.0)), Execute: alwaysFailsWith(tc.failure)})
			runID := b.runToRest(planOf(t, idempotent, afterStep), nil)
			expectRefusedThenParked(b, runID, events.NameGuardBlocked)
			parked, err := b.engine.Parked()
			if err != nil || len(parked) != 1 || parked[0].RunID != runID || parked[0].Step != refundPath {
				t.Errorf("got %+v, %v, want this write listed", parked, err)
			}
		})
	}
}

// @obligation AC-42
func TestARetryOfAnApprovedWriteWithAnotherInputParksTheRun(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On(refundPath, workertest.Script{Map: mapsThen(2, refundOf(99999.0)), Execute: noAnswer})
	runID := b.runToRest(planOf(t, plainBind, idempotent, afterStep), nil)
	b.answer(pendingApproval(b).ID, approveWith(nil))
	expectRefusedThenParked(b, runID, events.NameApprovalRefused)
}

// @obligation AC-42
func TestARetryWhoseInputCannotBeDigestedParksTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On(refundPath, workertest.Script{Map: mapsThen(1, math.Inf(1)), Execute: noAnswer})
		runID := b.runToRest(planOf(b.t, idempotent, afterStep), nil)
		expectRefusedThenParked(b, runID, events.NameGuardBlocked)
	})
}

// claimRefusedOnRetry lets the first claim through and breaks the next, once the retry's record moved the operation.
type claimRefusedOnRetry struct {
	store.Store
	claims int
}

func (s *claimRefusedOnRetry) ClaimUnique(tool string, key []string, opID string) (bool, error) {
	s.claims++
	if s.claims > 1 {
		return false, errBroken
	}
	return s.Store.ClaimUnique(tool, key, opID)
}

// @obligation AC-42
func TestARetryRefusedAfterItsRecordLeavesTheOperationUnknownAndListed(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.engineOver(&claimRefusedOnRetry{Store: b.store})
		defer e.Close()
		b.stub.On("order", outputs(map[string]any{"id": "1042"}))
		executeScript(b, "1042", noAnswer)
		write := `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","unique":["order.id"],` +
			`"idempotency":{"supported":true,"retention":"24h","scope":"account"}}`
		runID, err := e.Start(engine.StartRequest{Plan: planOf(t, parkingStep, write, afterStep)})
		if err != nil {
			t.Fatalf("start: %v", err)
		}
		e.Wait()
		expectRefusedThenParked(b, runID, events.NameGuardBlocked)
		parked, err := e.Parked()
		if err != nil || len(parked) != 1 {
			t.Errorf("got %+v, %v, want the write listed", parked, err)
		}
	})
}

// @obligation AC-42
func TestAParkedRefusedRetryIsSettledLikeAnyUnknownWrite(t *testing.T) {
	cases := []struct {
		name     string
		happened bool
		status   string
		step     string
		after    int
	}{
		{"it happened", true, store.RunCompleted, events.StatusDone, 1},
		{"it did not happen", false, store.RunFailed, events.StatusFailed, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On(refundPath, workertest.Script{Map: mapsThen(1, refundOf(99999.0)), Execute: noAnswer})
				runID := b.runToRest(planOf(t, idempotent, afterStep), nil)
				settled := engine.Settlement{OperationID: parkedOperation(b), Happened: tc.happened, By: personName}
				if _, err := b.engine.Settle(runID, settled); err != nil {
					t.Fatalf("settle: %v", err)
				}
				b.engine.Wait()
				expect(t, "status", b.status(runID), tc.status)
				expect(t, "step", b.stepResult(runID, refundPath).Status, tc.step)
				expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
				expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
				expect(t, "next step", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), tc.after)
				unresolved, _ := b.store.Unresolved(runID)
				expect(t, "unresolved", len(unresolved), 0)
				b.expectValidStream(runID)
			})
		})
	}
}

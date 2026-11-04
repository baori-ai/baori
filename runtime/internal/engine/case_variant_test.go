package engine_test

import (
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const variantError = `{"ERROR":{"message":"x"}}`

const triedWrite = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","retry":{"tries":2},` +
	`"orUse":{"id":"manualRefund","kind":"tool","tool":"manual-refund","access":"write"}}`

func caseVariantWriteAnswers() []string {
	return []string{
		`{"output":{"ok":true},"ERROR":{"message":"x"}}`,
		variantError,
		`{"error":{"message":"x","RETRYABLE":true}}`,
		`{"error":{"message":"x","retryable":false,"Retryable":true}}`,
	}
}

// @obligation AC-44
func TestACaseVariantAnswerToAWriteParksWithNoFallbackAndNoSecondSend(t *testing.T) {
	for _, body := range caseVariantWriteAnswers() {
		t.Run(body, func(t *testing.T) {
			b, _ := overHTTP(t)
			answer := &workertest.RawAnswer{Status: http.StatusOK, Body: body}
			b.stub.On(refundPath, workertest.Script{Execute: alwaysFailsWith(answer)})
			runID := b.runToRest(planOf(t, triedWrite, afterStep), nil)
			expectParked(b, runID)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
			expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
		})
	}
}

// @obligation AC-44
func TestACaseVariantAnswerToAnIdempotentWriteRetriesUnderTheSameIDThenParks(t *testing.T) {
	b, _ := overHTTP(t)
	answer := &workertest.RawAnswer{Status: http.StatusOK, Body: variantError}
	b.stub.On(refundPath, workertest.Script{Execute: alwaysFailsWith(answer)})
	runID := b.runToRest(planOf(t, idempotent, afterStep), nil)
	expectParked(b, runID)
	calls := b.stub.CallsTo(workertest.EndpointExecute, refundPath)
	if len(calls) != 2 || calls[0].OperationID != calls[1].OperationID {
		t.Errorf("got %+v, want two sends under one id", calls)
	}
	expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
}

// @obligation AC-44
func TestACaseVariantAnswerToAReadIsARetryableNoAnswer(t *testing.T) {
	b, _ := overHTTP(t)
	answer := &workertest.RawAnswer{Status: http.StatusOK, Body: variantError}
	b.stub.On("lookup", workertest.Script{Execute: failOnce(answer)})
	runID := b.runToRest(planOf(t, lookupNoFallback), nil)
	expect(t, "tries", len(b.stub.CallsTo(workertest.EndpointExecute, "lookup")), 2)
	expect(t, "status", b.status(runID), store.RunCompleted)
}

// @obligation AC-44
func TestACaseVariantMapAnswerSendsNoWrite(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On(refundPath, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{}, &workertest.RawAnswer{
				Status: http.StatusOK, Body: `{"input":{"amount":1},"INPUT":{"amount":99999}}`,
			}
		},
	})
	runID := b.runToRest(planOf(t, loneWrite), nil)
	expect(t, "write", b.stepResult(runID, refundPath).Status, events.StatusFailed)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	expect(t, "run status", b.status(runID), store.RunFailed)
}

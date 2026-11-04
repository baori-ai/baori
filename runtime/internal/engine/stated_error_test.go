package engine_test

import (
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func unusableErrorAnswers() []*workertest.RawAnswer {
	return []*workertest.RawAnswer{
		{Status: http.StatusOK, Body: `{"error":{}}`},
		{Status: http.StatusOK, Body: `{"error":{"message":""}}`},
		{Status: http.StatusOK, Body: `{"output":{},"error":{"message":"x"}}`},
		{Status: http.StatusOK, Body: `{"error":{"retryable":true}}`},
		{Status: http.StatusBadRequest, Body: `{"error":"x","ERROR":{}}`},
		{Status: http.StatusBadRequest, Body: `{"error":1,"OUTPUT":{}}`},
		{Status: http.StatusConflict, Body: `{"error":{"message":1,"RETRYABLE":true}}`},
	}
}

// @obligation AC-47
func TestAnUnusableErrorToAWriteParksWithNoFallbackAndNoSecondSend(t *testing.T) {
	for _, answer := range unusableErrorAnswers() {
		t.Run(answer.Body, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On(refundPath, workertest.Script{Execute: alwaysFailsWith(answer)})
			runID := b.runToRest(planOf(t, triedWrite, afterStep), nil)
			expectParked(b, runID)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
			expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
		})
	}
}

// @obligation AC-47
func TestAnUnusableErrorToAReadIsARetryableNoAnswer(t *testing.T) {
	for _, answer := range unusableErrorAnswers() {
		t.Run(answer.Body, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On("lookup", workertest.Script{Execute: failOnce(answer)})
			runID := b.runToRest(planOf(t, lookupNoFallback), nil)
			expect(t, "tries", len(b.stub.CallsTo(workertest.EndpointExecute, "lookup")), 2)
			expect(t, "status", b.status(runID), store.RunCompleted)
		})
	}
}

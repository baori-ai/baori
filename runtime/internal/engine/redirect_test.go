package engine_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// @obligation AC-45
func TestAFalseIn3xxSkipsNoApproval(t *testing.T) {
	b, _ := overHTTP(t)
	b.stub.On(askPath, workertest.Script{Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
		return wire.ConditionResponse{}, &workertest.RawAnswer{Status: http.StatusMultipleChoices, Body: `{"result":false}`}
	}})
	scriptBoundWrite(b)
	runID := b.runToRest(planOf(t, failingAsk+`}`, loneWrite), nil)
	expect(t, "approval", b.stepResult(runID, askPath).Status, events.StatusFailed)
	expect(t, "approval.skipped events", len(named(b.events(runID), events.NameApprovalSkipped)), 0)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
	expect(t, "run status", b.status(runID), store.RunFailed)
}

// @obligation AC-45
func TestAnOutputIn3xxLeavesAWriteUnknown(t *testing.T) {
	b, _ := overHTTP(t)
	answer := &workertest.RawAnswer{Status: http.StatusMultipleChoices, Body: `{"output":{}}`}
	b.stub.On(refundPath, workertest.Script{Execute: alwaysFailsWith(answer)})
	runID := b.runToRest(planOf(t, triedWrite, afterStep), nil)
	expectParked(b, runID)
	expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 1)
	expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
}

// @obligation AC-45
func TestA307PostsTheWriteToNoOtherAddress(t *testing.T) {
	b := &bench{t: t, stub: workertest.New(), store: memory.New(), hub: events.NewHub(), ids: &countingIDs{}}
	reached := &atomic.Int64{}
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	t.Cleanup(elsewhere.Close)
	worked := b.stub.Handler()
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == workertest.EndpointExecute {
			w.Header().Set("Location", elsewhere.URL)
			w.WriteHeader(http.StatusTemporaryRedirect)
			return
		}
		worked.ServeHTTP(w, r)
	}))
	t.Cleanup(front.Close)
	b.engine = engineOn(b, worker.New(front.URL))
	t.Cleanup(b.engine.Close)
	runID := b.runToRest(planOf(t, triedWrite, afterStep), nil)
	expect(t, "requests at the other address", reached.Load(), int64(0))
	expect(t, "status", b.status(runID), store.RunParked)
	expect(t, "step", b.stepResult(runID, refundPath).Status, events.StatusParked)
}

package server_test

import (
	"context"
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const twoWritesPlan = `{"plan":1,"agent":"two","version":"1.0.0","steps":[{"id":"g","kind":"parallel","steps":[` +
	`{"id":"a","kind":"tool","tool":"write-a","access":"write"},` +
	`{"id":"b","kind":"tool","tool":"write-b","access":"write"}]}]}`

// @obligation AC-29
func TestTheSameSettlementPostedTwiceGetsAConflictAndTheOtherWriteStaysUnknown(t *testing.T) {
	s := newSite(t)
	unknown := workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, wire.ErrNoAnswer
		},
	}
	s.stub.On("g.a", unknown)
	s.stub.On("g.b", unknown)
	s.files["two.json"] = &fstest.MapFile{Data: []byte(twoWritesPlan)}
	s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
	answer := s.expectStatus(http.MethodPost, "/api/runs", `{"agent":"two","input":{}}`, http.StatusAccepted)
	runID := field(t, answer, "runId")
	s.engine.Wait()
	first := s.parkedOperation(runID)
	body := `{"operationId":"` + first + `","happened":true,"by":"sara"}`
	s.expectStatus(http.MethodPost, "/api/parked/"+runID, body, http.StatusOK)
	s.engine.Wait()
	s.expectStatus(http.MethodPost, "/api/parked/"+runID, body, http.StatusConflict)
	expect(t, "status", s.status(runID), store.RunParked)
	left, _ := s.store.Unresolved(runID)
	if len(left) != 1 || left[0].ID == first || left[0].Status != store.OpUnknown {
		t.Errorf("got %+v, want the other write still unknown", left)
	}
}

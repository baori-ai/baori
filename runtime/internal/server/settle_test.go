package server_test

import (
	"context"
	"net/http"
	"strings"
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

const driftingWritePlan = `{"plan":1,"agent":"drift","version":"1.0.0","steps":[` +
	`{"id":"w","kind":"tool","tool":"write-w","access":"write",` +
	`"idempotency":{"supported":true,"retention":"24h","scope":"account"}}]}`

// @obligation AC-42
func TestARefusedRetryOfAnUnknownWriteIsListedAndSettledOverTheAPI(t *testing.T) {
	s := newSite(t)
	maps := 0
	s.stub.On("w", workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			maps++
			return wire.MapResponse{Input: map[string]any{amountKey: maps}}, nil
		},
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, wire.ErrNoAnswer
		},
	})
	s.files["drift.json"] = &fstest.MapFile{Data: []byte(driftingWritePlan)}
	s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
	answer := s.expectStatus(http.MethodPost, "/api/runs", `{"agent":"drift","input":{}}`, http.StatusAccepted)
	runID := field(t, answer, "runId")
	s.engine.Wait()
	expect(t, "status", s.status(runID), store.RunParked)
	operation := s.parkedOperation(runID)
	listed := s.expectStatus(http.MethodGet, "/api/parked", "", http.StatusOK)
	if !strings.Contains(listed, operation) {
		t.Errorf("GET /api/parked: got %s, want %s listed", listed, operation)
	}
	expect(t, "sends", len(s.stub.CallsTo(workertest.EndpointExecute, "w")), 1)
	body := `{"operationId":"` + operation + `","happened":true,"by":"sara"}`
	s.expectStatus(http.MethodPost, "/api/parked/"+runID, body, http.StatusOK)
	s.engine.Wait()
	expect(t, "status", s.status(runID), store.RunCompleted)
	left := s.expectStatus(http.MethodGet, "/api/parked", "", http.StatusOK)
	if strings.Contains(left, operation) {
		t.Errorf("GET /api/parked: got %s, want it gone", left)
	}
}

const oneWritePlan = `{"plan":1,"agent":"one","version":"1.0.0","steps":[` +
	`{"id":"w","kind":"tool","tool":"write-w","access":"write",` +
	`"idempotency":{"supported":true,"retention":"24h","scope":"account"}},` +
	`{"id":"after","kind":"code","step":"after"}]}`

func parkOne(t *testing.T) (*site, string, string) {
	t.Helper()
	s := newSite(t)
	s.stub.On("w", workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, wire.ErrNoAnswer
		},
	})
	s.files["one.json"] = &fstest.MapFile{Data: []byte(oneWritePlan)}
	s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
	answer := s.expectStatus(http.MethodPost, "/api/runs", `{"agent":"one","input":{}}`, http.StatusAccepted)
	runID := field(t, answer, "runId")
	s.engine.Wait()
	expect(t, "parked", s.status(runID), store.RunParked)
	return s, runID, s.parkedOperation(runID)
}

func settleFromThePage(t *testing.T, s *site, runID, body string) int {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.url+"/api/parked/"+runID, strings.NewReader(body))
	r.Header.Set("Authorization", devBearer)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	response, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	return response.StatusCode
}

func TestAPageSayingItHappenedLetsTheRunGoOnAndTheWriteIsNeverSentAgain(t *testing.T) {
	s, runID, operation := parkOne(t)
	sends := len(s.stub.CallsTo(workertest.EndpointExecute, "w"))
	body := `{"operationId":"` + operation + `","happened":true,"by":"local developer"}`
	expect(t, "accepted", settleFromThePage(t, s, runID, body), http.StatusOK)
	s.engine.Wait()
	expect(t, "the run went on", s.status(runID), store.RunCompleted)
	expect(t, "no second send", len(s.stub.CallsTo(workertest.EndpointExecute, "w")), sends)
	expect(t, "a repeat is refused", settleFromThePage(t, s, runID, body), http.StatusConflict)
}

func TestAPageSayingItDidNotHappenFailsTheRunAndNothingIsSentAgain(t *testing.T) {
	s, runID, operation := parkOne(t)
	sends := len(s.stub.CallsTo(workertest.EndpointExecute, "w"))
	body := `{"operationId":"` + operation + `","happened":false,"by":"local developer"}`
	expect(t, "accepted", settleFromThePage(t, s, runID, body), http.StatusOK)
	s.engine.Wait()
	expect(t, "the run failed", s.status(runID), store.RunFailed)
	expect(t, "no second send", len(s.stub.CallsTo(workertest.EndpointExecute, "w")), sends)
}

// Proves AC-22.
func TestAC22ABudgetAnswerNeedsRaiseOrStopAndARunNotParkedAtItsBudgetIsToldItMovedOn(t *testing.T) {
	s := newSite(t)
	s.stub.On("g.a", workertest.Script{})
	s.stub.On("g.b", workertest.Script{})
	s.files["two.json"] = &fstest.MapFile{Data: []byte(twoWritesPlan)}
	s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
	answer := s.expectStatus(http.MethodPost, "/api/runs", `{"agent":"two","input":{}}`, http.StatusAccepted)
	runID := field(t, answer, "runId")
	s.engine.Wait()
	path := "/api/runs/" + runID + "/budget"
	for _, body := range []string{`{"by":"sara"}`, `{"raise":5,"stop":true,"by":"sara"}`, `{"stop":true}`} {
		s.expectStatus(http.MethodPost, path, body, http.StatusBadRequest)
	}
	moved := s.expectStatus(http.MethodPost, path, `{"raise":5,"by":"sara"}`, http.StatusConflict)
	if !strings.Contains(moved, "already moved on") {
		t.Fatalf("the answer said %q", moved)
	}
}

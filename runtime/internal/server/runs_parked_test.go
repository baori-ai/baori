package server_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// @obligation AC-17
func TestAParkedRunIsListedAndSettledOnceOverTheAPI(t *testing.T) {
	cases := []struct {
		name     string
		happened string
		status   string
	}{
		{"it happened", trueText, store.RunCompleted},
		{"it did not", "false", store.RunFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSite(t)
			runID := parkRefund(s)
			sends := len(s.stub.CallsTo(workertest.EndpointExecute, agentName))
			before := s.expectStatus(http.MethodGet, "/api/parked", "", http.StatusOK)
			expect(t, "listed before", strings.Contains(before, runID), true)
			body := `{"operationId":"` + s.parkedOperation(runID) + `","happened":` + tc.happened + settledRefund
			s.expectStatus(http.MethodPost, "/api/parked/"+runID, body, http.StatusOK)
			s.engine.Wait()
			expect(t, "status", s.status(runID), tc.status)
			expect(t, "no second send", len(s.stub.CallsTo(workertest.EndpointExecute, agentName)), sends)
			after := s.expectStatus(http.MethodGet, "/api/parked", "", http.StatusOK)
			expect(t, "listed after", strings.Contains(after, runID), false)
			s.expectStatus(http.MethodPost, "/api/parked/"+runID, body, http.StatusConflict)
		})
	}
}

func (s *site) parkedOperation(runID string) string {
	s.t.Helper()
	ops, err := s.store.Unresolved(runID)
	if err != nil || len(ops) == 0 {
		s.t.Fatalf("got %v, %v, want an unknown write", ops, err)
	}
	return ops[0].ID
}

func parkRefund(s *site) string {
	s.t.Helper()
	s.stub.On(agentName, workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{"orderId": "1042", amountKey: 140}}, nil
		},
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, wire.ErrNoAnswer
		},
	})
	runID := s.startRefund()
	s.engine.Wait()
	s.expectStatus(http.MethodPost, approvePath+s.pendingID(), approveBody, http.StatusOK)
	s.engine.Wait()
	expect(s.t, "status", s.status(runID), store.RunParked)
	return runID
}

func TestSettlingNeedsAnAnswerAndAName(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"no operation", `{"happened":true,"by":"sara"}`},
		{"no answer", `{"operationId":"op","by":"sara"}`},
		{"no name", `{"operationId":"op","happened":true}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newSite(t)
			s.expectStatus(http.MethodPost, "/api/parked/any", tc.body, http.StatusBadRequest)
		})
	}
}

func TestSettlingAnUnknownRunIsNotFound(t *testing.T) {
	s := newSite(t)
	body := `{"operationId":"op","happened":true,"by":"s"}`
	s.expectStatus(http.MethodPost, "/api/parked/nobody", body, http.StatusNotFound)
}

const twoApproversPlan = `{"plan":1,"agent":"two","version":"1.0.0","steps":[` +
	`{"id":"ask","kind":"approval","approvers":["lead","finance"],"count":2,"via":{"email":true},` +
	`"canChange":["amount"],"binds":"pay"},` +
	`{"id":"pay","kind":"tool","tool":"pay","access":"write","approval":"ask"}]}`

	// startTwoApprovers runs a write that needs two people and maps it from what they settled on.

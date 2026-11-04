package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	approvalsPath = "/api/approvals"
	customerPath  = "lookups.customer"
)

// listedApproval is what a person's page reads from GET /api/approvals.
type listedApproval struct {
	ID          string         `json:"id"`
	Path        string         `json:"path"`
	Revision    int            `json:"revision"`
	Shows       map[string]any `json:"shows"`
	Digest      string         `json:"digest"`
	FailedSteps []struct {
		Path  string `json:"path"`
		Error string `json:"error"`
	} `json:"failedSteps"`
}

func (s *site) listed() []listedApproval {
	s.t.Helper()
	var answer struct {
		Approvals []listedApproval `json:"approvals"`
	}
	body := s.expectStatus(http.MethodGet, approvalsPath, "", http.StatusOK)
	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		s.t.Fatalf("reading %s: %v", body, err)
	}
	return answer.Approvals
}

// scriptSmallRefund makes the refund 40 EUR: both approval conditions answer false.
func scriptSmallRefund(s *site) {
	s.t.Helper()
	isFalse := func(wire.ConditionRequest) (wire.ConditionResponse, error) { return wire.ConditionResponse{}, nil }
	s.stub.On(orderPath, workertest.Script{Execute: outputOf(map[string]any{"id": "1042", "total": 40})})
	s.stub.On("largeRefund", workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{amountKey: 40}}, nil
		},
		Condition: isFalse,
	})
	s.stub.On("fourEyes", workertest.Script{
		Map: func(wire.MapRequest) (wire.MapResponse, error) {
			return wire.MapResponse{Input: map[string]any{amountKey: 40}}, nil
		},
		Condition: isFalse,
	})
}

func failTheCustomerLookup(s *site) {
	s.t.Helper()
	s.stub.On(customerPath, workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, &wire.CallError{Message: "the customer service is down"}
		},
	})
}

// @obligation AC-50
func TestTheApprovalsListNamesTheFailedStepOfARefundAtForty(t *testing.T) {
	s := newSite(t)
	scriptSmallRefund(s)
	failTheCustomerLookup(s)
	s.startRefund()
	s.engine.Wait()

	listed := s.listed()
	if len(listed) != 1 {
		t.Fatalf("got %d approvals, want 1", len(listed))
	}
	first := listed[0]
	expect(t, "the approval", first.Path, "largeRefund")
	if len(first.FailedSteps) != 1 {
		t.Fatalf("got failed steps %+v, want the customer lookup", first.FailedSteps)
	}
	expect(t, "the failed step", first.FailedSteps[0].Path, customerPath)
	expect(t, "says why", strings.Contains(first.FailedSteps[0].Error, "down"), true)
	expect(t, "the first revision", first.Revision, 1)
	if _, inShows := first.Shows["failedSteps"]; inShows {
		t.Error("the failed steps are in what the person approves")
	}

	s.expectStatus(http.MethodPost, approvePath+first.ID, answeredAt("ann", first.Revision, ""), http.StatusOK)
	s.engine.Wait()
	second := s.listed()
	if len(second) != 1 || second[0].Path != "fourEyes" {
		t.Fatalf("got %+v, want the second approval asked as well", second)
	}
	expect(t, "the failed step on the second approval", second[0].FailedSteps[0].Path, customerPath)
}

// @obligation AC-50
func TestARefundAtFortyWithAHealthyLookupSkipsBothApprovals(t *testing.T) {
	s := newSite(t)
	scriptSmallRefund(s)
	s.startRefund()
	s.engine.Wait()
	expect(t, "approvals listed", len(s.listed()), 0)
	expect(t, "sends", len(s.stub.CallsTo(workertest.EndpointExecute, agentName)), 1)
}

// @obligation AC-50
func TestATrueBesideAFailedStepListsNoFailedSteps(t *testing.T) {
	s := newSite(t)
	failTheCustomerLookup(s)
	s.startRefund()
	s.engine.Wait()
	body := s.expectStatus(http.MethodGet, approvalsPath, "", http.StatusOK)
	expect(t, "lists failed steps", strings.Contains(body, "failedSteps"), false)
}

package server_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// @obligation AC-15
func TestAC15ThePendingListCarriesAgentRiskAndDueAt(t *testing.T) {
	s, clock := lateSite(t)
	s.startRefund()
	s.engine.Wait()
	answer := s.expectStatus(http.MethodGet, "/api/approvals", "", http.StatusOK)
	var got struct {
		Approvals []map[string]any `json:"approvals"`
	}
	if err := json.Unmarshal([]byte(answer), &got); err != nil || len(got.Approvals) != 1 {
		t.Fatalf("got %s, %v, want one approval", answer, err)
	}
	one := got.Approvals[0]
	deadline := clock.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	if one["agent"] != agentName || one["risk"] != "medium" || one["due_at"] != deadline || one["status"] != "pending" {
		t.Errorf("got %v, want agent refund, risk medium, due_at %s, status pending", one, deadline)
	}
	for _, name := range []string{"id", "runId", "approvers", "count", "revision", "expiresAt"} {
		if _, kept := one[name]; !kept {
			t.Errorf("the existing field %s is gone from %v", name, one)
		}
	}
}

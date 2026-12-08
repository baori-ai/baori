package observe

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/asks"
)

const approvalsAnswer = `{"approvals":[
 {"id":"a1","agent":"refund","risk":"high",
  "approvers":["support-lead","Sara Lee","sara@acme.example","support-lead","finance"],
  "due_at":"2026-12-08T10:00:00Z","status":"pending"},
 {"id":"a2","agent":"","risk":"high","approvers":["finance"],"status":"pending"},
 {"id":"a3","agent":"refund","risk":"","approvers":["finance"],"status":"pending"},
 {"id":"a4","agent":"triage","risk":"low","approvers":["sara@acme.example"],"status":"pending"}]}`

func approvalsGuard(t *testing.T, status int, body string) *GuardAPI {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/approvals" {
			t.Errorf("read %s, want /api/approvals", r.URL.Path)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return &GuardAPI{Base: server.URL}
}

// @obligation AC-16
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC16TheApprovalListCarriesRoleCodesAlone(t *testing.T) {
	details := ApprovalLister(approvalsGuard(t, http.StatusOK, approvalsAnswer))(context.Background())
	if len(details) != 2 {
		t.Fatalf("got %d details, want the two the guard could read: %+v", len(details), details)
	}
	first := details[0]
	due := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC).Unix()
	if first.Agent != "refund" || first.Risk != "high" || first.Status != "pending" || first.DueAt != due {
		t.Fatalf("first detail = %+v", first)
	}
	if strings.Join(first.AskedRoles, ",") != "support-lead,finance" {
		t.Fatalf("asked roles = %v, want the two role codes once each", first.AskedRoles)
	}
	if details[1].AskedRoles == nil || len(details[1].AskedRoles) != 0 || details[1].DueAt != 0 {
		t.Fatalf("an approval asking only a person has no roles and no due time: %+v", details[1])
	}
	body, err := json.Marshal(details)
	if err != nil || strings.Contains(string(body), "Sara") || strings.Contains(string(body), "@") {
		t.Fatalf("a person's name or email is in the report: %s (%v)", body, err)
	}
	observed := egret.ObservedState{Approvals: details}
	if _, err := json.Marshal(observed); err != nil {
		t.Fatal(err)
	}
}

// @obligation AC-16
func TestAC16ApprovalDetailsAreBoundedAndAnUnansweredGuardGivesNone(t *testing.T) {
	var rows []string
	for range asks.MaxApprovalDetails + 5 {
		rows = append(rows, `{"agent":"refund","risk":"low","approvers":["a"],"status":"pending"}`)
	}
	many := approvalsGuard(t, http.StatusOK, `{"approvals":[`+strings.Join(rows, ",")+`]}`)
	if got := many.ApprovalDetails(context.Background()); len(got) != asks.MaxApprovalDetails {
		t.Fatalf("got %d details, want at most %d", len(got), asks.MaxApprovalDetails)
	}
	for _, guard := range []*GuardAPI{
		approvalsGuard(t, http.StatusInternalServerError, ""), approvalsGuard(t, http.StatusOK, "not json"),
	} {
		if got := guard.ApprovalDetails(context.Background()); got != nil {
			t.Fatalf("a guard that did not answer gave %+v", got)
		}
	}
}

// @obligation AC-16
func TestAC16TheObserverFillsApprovalsFromTheLister(t *testing.T) {
	observer := &Observer{
		Guard: fixedGuard{}, Refusals: NewRefusals(clock{}, &strings.Builder{}, sequence()),
		Approvals: ApprovalLister(approvalsGuard(t, http.StatusOK, approvalsAnswer)),
	}
	observed := observer.Observe(context.Background(), egret.ObservedState{}, time.Time{})
	if len(observed.Approvals) != 2 {
		t.Fatalf("observed approvals = %+v", observed.Approvals)
	}
}

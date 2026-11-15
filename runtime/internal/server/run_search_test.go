package server_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func (s *site) endedRun(id, code string, created time.Time, more ...store.Event) {
	s.t.Helper()
	s.seedRun(id, created)
	end := store.Event{Type: events.TypeRunFinished, Outcome: events.OutcomeCompleted}
	if code != "" {
		end = store.Event{Type: events.TypeRunError, Code: code}
	}
	for _, event := range append(more, end) {
		if _, err := s.store.AppendEvent(id, event); err != nil {
			s.t.Fatal(err)
		}
	}
}

func TestAC28AFailedRunIsFoundByItsErrorCodeWithItsCost(t *testing.T) {
	s := newSite(t)
	at := time.UnixMilli(1793714400000)
	attempt := store.Event{Type: events.TypeCustom, Name: events.NameModelAttempt, Value: map[string]any{
		"cost": &events.Cost{Money: &plan.Money{Amount: 0.25, Currency: euroCode}, TokensIn: 4},
	}}
	s.endedRun("run_ok", "", at)
	s.endedRun("run_bad", "budget-exceeded", at.Add(time.Second), attempt)
	answer := s.expectStatus(http.MethodGet, "/api/runs?code=budget-exceeded", "", http.StatusOK)
	var page store.RunPage
	if err := json.Unmarshal([]byte(answer), &page); err != nil || len(page.Runs) != 1 || page.Runs[0].ID != "run_bad" ||
		page.Runs[0].Cost.Amount != 0.25 {
		t.Fatalf("search %s (%v)", answer, err)
	}
	codes := s.expectStatus(http.MethodGet, "/api/runs/codes", "", http.StatusOK)
	expect(t, "the codes", codes, `{"codes":[{"code":"budget-exceeded","runs":1}]}`+"\n")
	list := s.expectStatus(http.MethodGet, "/api/runs", "", http.StatusOK)
	if !strings.Contains(list, `"errorCode":"budget-exceeded"`) || !strings.Contains(list, `"called":false`) {
		t.Fatalf("the run list must carry the error code and cost: %s", list)
	}
}

func TestAC33AnInvalidFilterOrAForgedCursorIsRefused(t *testing.T) {
	s := newSite(t)
	for _, query := range []string{
		"agent=Refund%27%20DROP", "code=x'%20OR%201=1", "status=lost", "from=yesterday", "to=2026-13-01", "cursor=forged",
	} {
		s.expectStatus(http.MethodGet, "/api/runs?"+query, "", http.StatusBadRequest)
	}
	s.expectStatus(http.MethodGet, "/api/runs?from=2026-11-01T00:00:00Z&agent=refund", "", http.StatusOK)
}

func TestAC34TheRunDetailCarriesItsCostAndEvals(t *testing.T) {
	s := newSite(t)
	s.endedRun("run_1", "", time.UnixMilli(1793714400000), store.Event{
		Type: events.TypeCustom, Name: events.NameEvalScored,
		Value: map[string]any{"name": "reply-tone", "score": 0.9, "threshold": 0.8},
	})
	answer := s.expectStatus(http.MethodGet, "/api/runs/run_1", "", http.StatusOK)
	if !strings.Contains(answer, `"evals":[{"name":"reply-tone","score":0.9,"threshold":0.8}]`) ||
		!strings.Contains(answer, `"cost":{"amount":0`) {
		t.Fatalf("detail %s", answer)
	}
}

func TestFR36SearchAndCodesServeOnlyTheRunsACallerMaySee(t *testing.T) {
	s, _, _ := routedSite(t)
	s.endedRun("run_refund", "budget-exceeded", time.UnixMilli(1793714400000))
	scoped := s.fetch(http.MethodGet, "/api/runs?code=budget-exceeded", s.keys.refundOnly, "")
	other := s.fetch(http.MethodGet, "/api/runs?code=budget-exceeded", s.keys.other, "")
	codes := s.fetch(http.MethodGet, "/api/runs/codes", s.keys.other, "")
	if !strings.Contains(scoped.body, "run_refund") || strings.Contains(other.body, "run_refund") ||
		strings.Contains(codes.body, "budget-exceeded") {
		t.Fatalf("scoped %s, other %s, codes %s", scoped.body, other.body, codes.body)
	}
	full := s.fetch(http.MethodGet, "/api/runs/codes", s.keys.ops, "")
	if !strings.Contains(full.body, "budget-exceeded") {
		t.Fatalf("an operator sees every code, got %s", full.body)
	}
}

const euroCode = "EUR"

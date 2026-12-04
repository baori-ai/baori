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

func TestAC28AFailedRunIsFoundByItsErrorCodeWithItsCostAndTheCodeItsDescription(t *testing.T) {
	s := newSite(t)
	at := time.UnixMilli(1793714400000)
	attempt := store.Event{Type: events.TypeCustom, Name: events.NameModelAttempt, Value: map[string]any{
		"cost": &events.Cost{Money: &plan.Money{Amount: 0.25, Currency: euroCode}, TokensIn: 4},
	}}
	s.endedRun("run_ok", "", at)
	s.endedRun("run_bad", "output_invalid", at.Add(time.Second), attempt)
	answer := s.expectStatus(http.MethodGet, "/api/runs?code=output_invalid", "", http.StatusOK)
	var page store.RunPage
	if err := json.Unmarshal([]byte(answer), &page); err != nil || len(page.Runs) != 1 || page.Runs[0].ID != "run_bad" ||
		page.Runs[0].Cost.Amount != 0.25 {
		t.Fatalf("search %s (%v)", answer, err)
	}
	codes := s.expectStatus(http.MethodGet, "/api/runs/codes", "", http.StatusOK)
	described := `{"code":"output_invalid","runs":1,"description":"` + store.Describe("output_invalid") + `"}`
	expect(t, "the codes", codes, `{"codes":[`+described+`]}`+"\n")
	list := s.expectStatus(http.MethodGet, "/api/runs", "", http.StatusOK)
	if !strings.Contains(list, `"errorCode":"output_invalid"`) || !strings.Contains(list, `"called":false`) {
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
	s.endedRun("run_refund", "output_invalid", time.UnixMilli(1793714400000))
	scoped := s.fetch(http.MethodGet, "/api/runs?code=output_invalid", s.keys.refundOnly, "")
	other := s.fetch(http.MethodGet, "/api/runs?code=output_invalid", s.keys.other, "")
	codes := s.fetch(http.MethodGet, "/api/runs/codes", s.keys.other, "")
	if !strings.Contains(scoped.body, "run_refund") || strings.Contains(other.body, "run_refund") ||
		strings.Contains(codes.body, "output_invalid") {
		t.Fatalf("scoped %s, other %s, codes %s", scoped.body, other.body, codes.body)
	}
	full := s.fetch(http.MethodGet, "/api/runs/codes", s.keys.ops, "")
	if !strings.Contains(full.body, "output_invalid") {
		t.Fatalf("an operator sees every code, got %s", full.body)
	}
}

const euroCode = "EUR"

func TestAC1901BothRunListShapesCarryStateAndNeverStatus(t *testing.T) {
	s := newSite(t)
	s.endedRun("run_bad", "output_invalid", time.UnixMilli(1793714400000))
	keysOf := func(answer string) []string {
		var page struct {
			Runs []map[string]json.RawMessage `json:"runs"`
		}
		if err := json.Unmarshal([]byte(answer), &page); err != nil || len(page.Runs) != 1 {
			t.Fatalf("answer %s (%v)", answer, err)
		}
		row := page.Runs[0]
		if _, ok := row["status"]; ok {
			t.Fatalf("a row must not carry status: %s", answer)
		}
		if string(row["state"]) == "" || string(row["state"]) == `""` {
			t.Fatalf("a row must carry its state: %s", answer)
		}
		return []string{string(row["id"]), string(row["agent"]), string(row["state"]), string(row["errorCode"])}
	}
	plain := keysOf(s.expectStatus(http.MethodGet, "/api/runs", "", http.StatusOK))
	found := keysOf(s.expectStatus(http.MethodGet, "/api/runs?status=completed", "", http.StatusOK))
	for i := range plain {
		if plain[i] != found[i] {
			t.Fatalf("the two shapes differ: %v and %v", plain, found)
		}
	}
}

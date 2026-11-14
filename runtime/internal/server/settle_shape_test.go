package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
)

const settledRefund = `,"by":"sara","output":{"ok":true,"amount":140,"reference":"re_1"}}`

func TestAC34ASettlementWhoseOutputFailsTheSchemaIsAnswered400WithTheEngineSentence(t *testing.T) {
	s := newSite(t)
	runID := parkRefund(s)
	listed := s.expectStatus(http.MethodGet, "/api/parked", "", http.StatusOK)
	if !strings.Contains(listed, `"needs":["amount","ok","reference"]`) {
		t.Errorf("the parked listing must carry the needs, got %s", listed)
	}
	body := `{"operationId":"` + s.parkedOperation(runID) + `","happened":true,"by":"sara",` +
		`"output":{"ok":true,"amount":"lots","reference":"re_1"}}`
	answer := s.expectStatus(http.MethodPost, "/api/parked/"+runID, body, http.StatusBadRequest)
	if !strings.Contains(answer, "the settlement does not give the write's output") ||
		!strings.Contains(answer, "amount") || strings.Contains(answer, "lots") {
		t.Errorf("the answer must carry the engine's sentence without the value, got %s", answer)
	}
	expect(t, "status", s.status(runID), store.RunParked)
}

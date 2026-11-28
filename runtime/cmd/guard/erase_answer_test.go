package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/memoryerase"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// askErase sends an erase to the subject route the guard serves, as an operator, and gives the status and body.
func askErase(t *testing.T, g rotated) (int, []byte) {
	t.Helper()
	mux := http.NewServeMux()
	operator := func(*http.Request) (string, bool) { return "key:ops", true }
	mux.Handle("POST /api/subjects/{action}", subjects.Handler(g.service, operator))
	answer := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"kind":"` + erasedKind + `","id":"` + erasedID + `"}`)
	mux.ServeHTTP(answer, httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		"/api/subjects/erase", body))
	return answer.Code, answer.Body.Bytes()
}

// TestAC28TheEraseAnswerCarriesTheOlderKeysNote finds the sentence about records under older memory keys in the
// erase answer the person reads, on the service and on the route the guard serves.
func TestAC28TheEraseAnswerCarriesTheOlderKeysNote(t *testing.T) {
	erased, err := erase(t, rotatedGuard(t, "a salt of our own"))
	if err != nil || !slices.Contains(erased.Notes, memoryerase.OlderKeysSentence) {
		t.Fatalf("the erase answer gave notes %q (%v), want the older keys sentence", erased.Notes, err)
	}
	status, body := askErase(t, rotatedGuard(t, "a salt of our own"))
	var answer subjects.Erased
	read := json.Unmarshal(body, &answer)
	if status != http.StatusOK || read != nil || !slices.Contains(answer.Notes, memoryerase.OlderKeysSentence) {
		t.Fatalf("the erase route answered %d %s, want 200 with the older keys sentence in notes", status, body)
	}
}

// TestAC27TheEraseRouteAnswersConflictWithoutSalt finds an erase with BAORI_ERASE_SALT unset answered 409 with the
// sentence naming the setting, so the person reads a fix and not a server failure.
func TestAC27TheEraseRouteAnswersConflictWithoutSalt(t *testing.T) {
	status, body := askErase(t, rotatedGuard(t, ""))
	if status != http.StatusConflict || !strings.Contains(string(body), "BAORI_ERASE_SALT is not set") {
		t.Fatalf("the erase route answered %d %s, want 409 naming BAORI_ERASE_SALT", status, body)
	}
}

package jsonanswer_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/jsonanswer"
)

func TestAnAnswerIsTheValueOrTheSentenceWithItsStatus(t *testing.T) {
	ok := httptest.NewRecorder()
	jsonanswer.Answer(ok, map[string]int{"n": 1}, nil, nil)
	if ok.Code != http.StatusOK || strings.TrimSpace(ok.Body.String()) != `{"n":1}` {
		t.Fatalf("a value gave %d %s", ok.Code, ok.Body)
	}
	failed := httptest.NewRecorder()
	jsonanswer.Answer(failed, nil, errors.New("the set is unknown"), func(error) int { return http.StatusNotFound })
	if failed.Code != http.StatusNotFound || !strings.Contains(failed.Body.String(), `"error":"the set is unknown"`) ||
		failed.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("an error gave %d %s", failed.Code, failed.Body)
	}
}

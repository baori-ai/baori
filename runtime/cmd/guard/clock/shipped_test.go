//go:build !testclock

package clock_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/clock"
)

func TestAShippedGuardReadsTheSystemClockAndAddsNoRoute(t *testing.T) {
	before := time.Now()
	if got := clock.Guard().Now(); got.Before(before.Add(-time.Second)) {
		t.Errorf("got %v, want about %v", got, before)
	}
	rest := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/clock", nil)
	clock.WithTestRoutes(clock.Guard(), rest).ServeHTTP(w, r)
	if w.Code != http.StatusTeapot {
		t.Errorf("got %d, want the API's own answer", w.Code)
	}
}

//go:build testclock

package clock

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

func TestAGuardBuiltForTestsMovesItsClockFromThisMachineWithTheDevKey(t *testing.T) {
	clock := scheduler.NewManualClock(time.Date(2026, 11, 7, 5, 59, 0, 0, time.UTC))
	rest := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	handler := WithTestRoutes(clock, rest)
	send := func(remote, key, body string) int {
		return sendTo(t, handler, "127.0.0.1:4317", remote, key, body)
	}
	if got := sendTo(t, handler, "evil.example", "127.0.0.1:1", keys.DevKey, `{}`); got != http.StatusNotFound {
		t.Errorf("a Host that is not loopback: got %d", got)
	}
	if got := send("127.0.0.1:1", keys.DevKey, `{"now":"2026-11-07T06:00:00Z"}`); got != http.StatusOK {
		t.Fatalf("got %d", got)
	}
	if clock.Now().Sub(time.Date(2026, 11, 7, 6, 0, 0, 0, time.UTC)) > time.Minute {
		t.Errorf("got %v", clock.Now())
	}
	if got := send("203.0.113.9:1", keys.DevKey, `{}`); got != http.StatusNotFound {
		t.Errorf("from elsewhere: got %d", got)
	}
	if got := send("127.0.0.1:1", keys.DevKey, `{`); got != http.StatusBadRequest {
		t.Errorf("bad body: got %d", got)
	}
}

func sendTo(t *testing.T, handler http.Handler, host, remote, key, body string) int {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/clock", strings.NewReader(body))
	r.Host = host
	r.RemoteAddr = remote
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w.Code
}

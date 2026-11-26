package fixit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// fixedClock is a clock a test moves by hand; it never sleeps.
type fixedClock struct{ now time.Time }

func (c *fixedClock) Now() time.Time { return c.now }
func (c *fixedClock) Sleep(_ context.Context, d time.Duration) error {
	c.now = c.now.Add(d)
	return nil
}

func get(handler http.Handler, environment, remote string) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodGet, "/_baori/v1/environments/"+environment+"/fix-it", nil,
	)
	request.RemoteAddr = remote
	recorder := httptest.NewRecorder()
	mux := http.NewServeMux()
	mux.Handle(chain.FixItPattern, handler)
	mux.ServeHTTP(recorder, request)
	return recorder
}

// @obligation UE-22
// @obligation AC-32
// TestUE22TheRouteAnswersTheCountAlone proves GET fix-it answers the failed-try count and nothing else, with no
// caching, and a count of 0 for an environment with none.
func TestUE22TheRouteAnswersTheCountAlone(t *testing.T) {
	counter := &seams.FakeTryCounter{}
	for range 3 {
		if _, err := counter.Failed(t.Context(), "staging"); err != nil {
			t.Fatal(err)
		}
	}
	handler := Handler(counter, chain.NewLimiter(&fixedClock{now: time.Unix(1_800_000_000, 0)}))
	rec := get(handler, "staging", "192.0.2.1:1111")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"failed_tries":3}` {
		t.Fatalf("got %d %q, want the count alone", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got headers %v, want JSON that is not stored", rec.Header())
	}
	var fields map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil || len(fields) != 1 {
		t.Fatalf("got %v %v, want one field", fields, err)
	}
	if rec := get(handler, "unknown", "192.0.2.2:1"); strings.TrimSpace(rec.Body.String()) != `{"failed_tries":0}` {
		t.Fatalf("got %q, want 0 for an environment with no tries", rec.Body.String())
	}
}

// @obligation UE-22
// @obligation AC-32
// TestUE22ThePerCallerLimiterRefusesExtraCalls proves the route sits behind the per-caller limiter: the seventh call
// of one caller in a minute is refused with 429 too-many-uploads, another caller is not, and the caller is served
// again once the minute has passed on the injected clock.
func TestUE22ThePerCallerLimiterRefusesExtraCalls(t *testing.T) {
	clock := &fixedClock{now: time.Unix(1_800_000_000, 0)}
	handler := Handler(&seams.FakeTryCounter{}, chain.NewLimiter(clock))
	for call := 1; call <= chain.UploadsPerMinute; call++ {
		if rec := get(handler, "staging", "192.0.2.1:1111"); rec.Code != http.StatusOK {
			t.Fatalf("call %d: got %d, want 200", call, rec.Code)
		}
	}
	rec := get(handler, "staging", "192.0.2.1:2222")
	var refusal struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil ||
		rec.Code != http.StatusTooManyRequests || refusal.Code != chain.CodeTooManyUploads {
		t.Fatalf("got %d %q, want 429 too-many-uploads", rec.Code, rec.Body.String())
	}
	if rec := get(handler, "staging", "192.0.2.9:1"); rec.Code != http.StatusOK {
		t.Fatalf("got %d, want another caller served", rec.Code)
	}
	clock.now = clock.now.Add(time.Minute)
	if rec := get(handler, "staging", "192.0.2.1:3333"); rec.Code != http.StatusOK {
		t.Fatalf("got %d, want the caller served a minute later", rec.Code)
	}
}

type failing struct{ seams.TryCounter }

func (failing) Count(context.Context, string) (int, error) { return 0, errors.New("cannot read") }

// @obligation UE-22
// @obligation AC-32
// TestUE22AnUnknownNameIsNotFoundAndAFailingCounterIsAnError proves a name that is not an environment is not found
// and a counter that cannot read answers a sentence, not a number.
func TestUE22AnUnknownNameIsNotFoundAndAFailingCounterIsAnError(t *testing.T) {
	handler := Handler(failing{}, chain.NewLimiter(&fixedClock{now: time.Unix(1_800_000_000, 0)}))
	if rec := get(handler, "Bad_Name", "192.0.2.1:1"); rec.Code != http.StatusNotFound ||
		!strings.Contains(rec.Body.String(), "Baori by Eliyce") {
		t.Fatalf("got %d, want the not-found page with the footer", rec.Code)
	}
	if rec := get(handler, "staging", "192.0.2.1:1"); rec.Code != http.StatusInternalServerError ||
		strings.Contains(rec.Body.String(), "failed_tries") {
		t.Fatalf("got %d %q, want an error with no count", rec.Code, rec.Body.String())
	}
}

// @obligation UE-22
// TestUE22RegisterMountsTheRoute proves Register serves the route on a mux.
func TestUE22RegisterMountsTheRoute(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, &seams.FakeTryCounter{}, chain.NewLimiter(&fixedClock{now: time.Unix(1_800_000_000, 0)}))
	request := httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/_baori/v1/environments/staging/fix-it", nil,
	)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", recorder.Code)
	}
}

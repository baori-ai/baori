package fixit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The answers of an environment with no tries that waits on no one, and with three.
const (
	noTries    = `{"failed_tries":0,"waiting_on_person":false}`
	threeTries = `{"failed_tries":3,"waiting_on_person":false}`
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
// TestUE22TheRouteAnswersTheCountAlone proves GET fix-it answers the failed-try count and the waiting flag (A-18) and
// nothing else, with no caching, and a count of 0 for an environment with none. A counter that keeps no waits never
// waits.
func TestUE22TheRouteAnswersTheCountAlone(t *testing.T) {
	counter := &seams.FakeTryCounter{}
	for range 3 {
		if _, err := counter.Failed(t.Context(), "staging"); err != nil {
			t.Fatal(err)
		}
	}
	handler := Handler(counter, chain.NewLimiter(&fixedClock{now: time.Unix(1_800_000_000, 0)}))
	rec := get(handler, "staging", "192.0.2.1:1111")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != threeTries {
		t.Fatalf("got %d %q, want the count alone", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got headers %v, want JSON that is not stored", rec.Header())
	}
	var fields map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil || len(fields) != 2 {
		t.Fatalf("got %v %v, want two fields", fields, err)
	}
	if rec := get(handler, "unknown", "192.0.2.2:1"); strings.TrimSpace(rec.Body.String()) != noTries {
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

// @obligation AC-704
// TestAC704AFixWaitingOnAPersonAnswersTheFlagBesideTheCount proves the route answers waiting_on_person true beside the
// unchanged count once the trust policy refused a try of the environment, false for another environment, and false
// again once it went live.
func TestAC704AFixWaitingOnAPersonAnswersTheFlagBesideTheCount(t *testing.T) {
	counter, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	refused := seams.Outcome{Stage: seams.StageFailed, Code: "action-off-list"}
	if _, err := counter.Failed(ctx, "staging"); err != nil {
		t.Fatal(err)
	}
	if err := counter.Record(ctx, "staging", false, refused); err != nil {
		t.Fatal(err)
	}
	handler := Handler(counter, chain.NewLimiter(&fixedClock{now: time.Unix(1_800_000_000, 0)}))
	answers := map[string]string{"staging": `{"failed_tries":1,"waiting_on_person":true}`, "preview": noTries}
	for environment, want := range answers {
		if rec := get(handler, environment, "192.0.2.1:1"); strings.TrimSpace(rec.Body.String()) != want {
			t.Fatalf("AC-704 %s: got %d %q, want %s", environment, rec.Code, rec.Body.String(), want)
		}
	}
	if err := counter.Live(ctx, "staging"); err != nil {
		t.Fatal(err)
	}
	if rec := get(handler, "staging", "192.0.2.1:1"); strings.TrimSpace(rec.Body.String()) != noTries {
		t.Fatalf("AC-704 after live: got %q, want %s", rec.Body.String(), noTries)
	}
}

// @obligation AC-704
// TestAC704AnUnreadableWaitIsAnErrorNotAnAnswer proves a waits file that does not read is a 500, never a made-up
// answer, that a name that is not one cannot be marked, and which refusals wait on a person.
func TestAC704AnUnreadableWaitIsAnErrorNotAnAnswer(t *testing.T) {
	dir := t.TempDir()
	counter, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, folderName, waitingName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := Handler(counter, chain.NewLimiter(&fixedClock{now: time.Unix(1_800_000_000, 0)}))
	if rec := get(handler, "staging", "192.0.2.1:1"); rec.Code != http.StatusInternalServerError ||
		strings.Contains(rec.Body.String(), "waiting_on_person") {
		t.Fatalf("AC-704 unreadable waits: got %d %q, want a 500", rec.Code, rec.Body.String())
	}
	if err := counter.WaitOnPerson(t.Context(), "Not A Name"); !errors.Is(err, ErrEnvironment) {
		t.Fatalf("AC-704: got %v, want ErrEnvironment for a name that is not one", err)
	}
	if !NeedsPerson("release-outside-policy") || !NeedsPerson("action-off-list") || NeedsPerson("build-failed") {
		t.Fatal("AC-704: NeedsPerson names the wrong refusals")
	}
}

// @obligation AC-704
// TestAC704ANewlySignedPolicyEndsTheWaitOnAPerson proves a person who signs a new trust policy naming the environment
// ends its wait, so the fix loop is never stuck on a wait only a release could clear (A-18), and the count stays.
func TestAC704ANewlySignedPolicyEndsTheWaitOnAPerson(t *testing.T) {
	counter, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err := counter.Failed(ctx, stagingName); err != nil {
		t.Fatal(err)
	}
	for _, environment := range []string{stagingName, "preview"} {
		if err := counter.WaitOnPerson(ctx, environment); err != nil {
			t.Fatal(err)
		}
	}
	if err := counter.PolicySigned(ctx, []string{stagingName, "Not A Name"}); err != nil {
		t.Fatal(err)
	}
	staging, _ := counter.WaitingOnPerson(ctx, stagingName)
	preview, _ := counter.WaitingOnPerson(ctx, "preview")
	count, _ := counter.Count(ctx, stagingName)
	if staging || !preview || count != 1 {
		t.Fatalf("AC-704 after a signed policy: staging waits %v, preview waits %v, count %d", staging, preview, count)
	}
}

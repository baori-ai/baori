package delivery_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

// schedules is EventBridge Scheduler in a test: it keeps the body of every schedule it is asked to create.
type schedules struct {
	mu    sync.Mutex
	names []string
	made  []map[string]any
}

func (s *schedules) serve(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	made := map[string]any{}
	_ = json.Unmarshal(data, &made)
	s.mu.Lock()
	s.names, s.made = append(s.names, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]), append(s.made, made)
	s.mu.Unlock()
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{}`))
}

// @obligation AC-21
func TestAC21AnAlways500ReceiverGetsWakesAt1m5m30m2hAnd12hEachDeletingItselfAndNoSeventh(t *testing.T) {
	book := &schedules{}
	fake := httptest.NewServer(http.HandlerFunc(book.serve))
	t.Cleanup(fake.Close)
	clock := newClock()
	client, err := eventbridge.New(eventbridge.Settings{
		Region: "eu-west-1", Endpoint: fake.URL, Group: "baori-wakes-test", Clock: clock,
		TargetARN: "arn:aws:lambda:eu-west-1:123456789012:function:guard-wake",
		RoleARN:   "arn:aws:iam::123456789012:role/baori-wakes",
		Env: func(key string) string {
			return map[string]string{eventbridge.KeyAccess: "AKIDTEST", eventbridge.KeySecret: "test-only"}[key]
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	b := newBenchOn(t, status(http.StatusInternalServerError), client, &wakestest.Recorder{}, clock)
	runID := "run-always-500-00000000000000"
	b.ended(runID, store.RunCompleted)
	var failedAt []time.Time
	for attempt := 1; attempt <= delivery.MaxAttempts; attempt++ {
		clock.move(time.Hour * 13)
		failedAt = append(failedAt, clock.Now())
		b.fire(wakeName(runID, attempt))
	}
	if len(book.made) != delivery.MaxAttempts {
		t.Fatalf("armed %d schedules %v, want the first and five retries, no seventh", len(book.made), book.names)
	}
	checkLadder(t, book, runID, failedAt)
	got := b.delivery(runID)
	if got.State != store.DeliveryFailed || got.Attempts != delivery.MaxAttempts || b.recv.hits() != delivery.MaxAttempts {
		t.Errorf("got %+v after %d sends, want failed after six", got, b.recv.hits())
	}
}

// checkLadder checks each schedule deletes itself and each retry is armed its ladder wait after the failure before it.
func checkLadder(t *testing.T, book *schedules, runID string, failedAt []time.Time) {
	t.Helper()
	for i, made := range book.made {
		if made["ActionAfterCompletion"] != "DELETE" || book.names[i] != wakeName(runID, i+1) {
			t.Errorf("schedule %d is %s %v, want %s deleting itself", i+1, book.names[i], made["ActionAfterCompletion"],
				wakeName(runID, i+1))
		}
		if i == 0 {
			continue
		}
		want := "at(" + failedAt[i-1].Add(delivery.Ladder()[i-1]).UTC().Format("2006-01-02T15:04:05") + ")"
		if made["ScheduleExpression"] != want {
			t.Errorf("retry %d is armed %v, want %s", i, made["ScheduleExpression"], want)
		}
	}
}

// @obligation AC-23
func TestAC23SixFailedAttemptsLeaveAPlainSentenceAndNoSecretIPOrReceiverBodyAnywhere(t *testing.T) {
	const receiverText = "receiver-private-diagnostics-text"
	b := newBench(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(receiverText))
	})
	runID := "run-six-failures-0000000000000"
	b.ended(runID, store.RunFailed)
	for attempt := 1; attempt <= delivery.MaxAttempts; attempt++ {
		b.fire(wakeName(runID, attempt))
	}
	got := b.delivery(runID)
	if got.State != store.DeliveryFailed || !strings.Contains(got.LastFailure, `"orders"`) ||
		!strings.Contains(got.LastFailure, "status 502") {
		t.Fatalf("got %+v, want failed naming orders and status 502", got)
	}
	run, _, _ := b.store.LoadRun(runID)
	record, _ := json.Marshal(run)
	for _, leak := range []string{testSecret, "127.0.0.1", receiverText, b.recv.url("")} {
		if strings.Contains(string(record), leak) || strings.Contains(b.logs.String(), leak) {
			t.Errorf("the run record or the log holds %q", leak)
		}
	}
	if run.Status != store.RunFailed || run.Result == nil {
		t.Errorf("the run's own status or output changed: %s %v", run.Status, run.Result)
	}
}

// @obligation AC-24
func TestAC24ARemovedDeclarationStopsAndAChangedURLIsSentToTheCurrentDeclaration(t *testing.T) {
	b := newBench(t, status200())
	removed := "run-removed-declaration-00000"
	b.ended(removed, store.RunCompleted)
	b.declare("")
	b.fire(wakeName(removed, 1))
	if got := b.delivery(removed); got.State != store.DeliveryFailed || !strings.Contains(got.LastFailure, "no longer") ||
		b.recv.hits() != 0 {
		t.Errorf("a removed declaration left %+v after %d sends, want failed and none", got, b.recv.hits())
	}
	moved := newReceiver(t, status200())
	b.declare(b.recv.url("/in"))
	changed := "run-changed-url-0000000000000"
	b.ended(changed, store.RunCompleted)
	b.declare(moved.url("/moved"))
	b.fire(wakeName(changed, 1))
	if got := b.delivery(changed); got.State != store.DeliverySent || moved.hits() != 1 || b.recv.hits() != 0 {
		t.Errorf("a changed url left %+v, the new receiver got %d and the old %d, want sent to the new one",
			got, moved.hits(), b.recv.hits())
	}
}

// @obligation AC-24
func TestAC24ASecretNameUnderBAORIIsRefusedAtSendTimeEvenWhenTheEnvironmentHoldsIt(t *testing.T) {
	b := newBench(t, status200())
	b.wired = delivery.New(delivery.Options{
		Store: b.store, Scheduler: b.recorder, Table: b.read, Fence: b.recv.fence(&dials{}), Now: b.clock.Now,
		Sleep:   b.clock.Sleep,
		Secrets: func(string) (string, bool) { return testSecret, true },
	})
	runID := "run-reserved-secret-000000000"
	b.ended(runID, store.RunCompleted)
	reserved, err := entries.Parse([]byte(`{"entries":1,"routes":[],"deliveries":{"orders":{"url":"` +
		b.recv.url("/in") + `","secret":"BAORI_GUARD_KEY"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	b.table = reserved
	b.mu.Unlock()
	b.fire(wakeName(runID, 1))
	want := delivery.Sentence("orders", delivery.Outcome{Class: delivery.ClassSecret})
	if got := b.delivery(runID); got.State != store.DeliveryFailed || got.LastFailure != want || b.recv.hits() != 0 {
		t.Errorf("a BAORI_ secret name left %+v after %d sends, want failed with %q and none", got, b.recv.hits(), want)
	}
}

// @obligation AC-17
func TestAC17AnOutputOverTheCapIsLeftOutAndTheBodyPointsToTheRun(t *testing.T) {
	ended := time.Date(2026, 11, 28, 9, 30, 0, 0, time.UTC)
	big := store.Run{
		ID: "run-big", Agent: "refund", Status: store.RunCompleted,
		Result: strings.Repeat("x", delivery.OutputCap+1),
	}
	data, err := delivery.BodyOf(big, ended)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(data, &body)
	if body["version"] != float64(1) || body["runId"] != "run-big" || body["status"] != store.RunCompleted ||
		body["endedAt"] != "2026-11-28T09:30:00Z" || body["outputUrl"] != "/api/runs/run-big" {
		t.Errorf("the body is %v, want version 1, run id, status, endedAt and the run address", body)
	}
	if _, has := body["output"]; has || len(data) > 1024 {
		t.Errorf("an output over the cap was sent (%d bytes)", len(data))
	}
	carriesSmallOutput(t, ended)
}

// carriesSmallOutput checks an output under the cap is carried whole with no pointer.
func carriesSmallOutput(t *testing.T, ended time.Time) {
	t.Helper()
	small, _ := delivery.BodyOf(store.Run{ID: "run-small", Status: store.RunFailed, Result: "done"}, ended)
	if !strings.Contains(string(small), `"output":"done"`) || strings.Contains(string(small), "outputUrl") {
		t.Errorf("a small output reads %s, want it carried whole", small)
	}
}

// @obligation SV-30
// @obligation AC-18
func TestAC18PreviousUntilOneSecondAheadSignsTwiceAndEqualToNowOrPastSignsOnce(t *testing.T) {
	rows := []struct {
		name       string
		ahead      time.Duration
		signatures int
	}{
		{"one second ahead", time.Second, 2},
		{"equal to now", 0, 1},
		{"past", -time.Second, 1},
	}
	for _, row := range rows {
		b, _ := newRotationBench(t, newClock().Now().Add(row.ahead))
		runID := "run-rotation-window-0000000000"
		b.ended(runID, store.RunCompleted)
		b.fire(wakeName(runID, 1))
		got := len(strings.Split(signatureSent(b.recv, 0), ","))
		if got != row.signatures || !b.verifiesWith(testSecret, 0) {
			t.Errorf("%s: sent %d signatures, want %d, each verified by the current secret", row.name, got, row.signatures)
		}
		if old := b.verifiesWith(previousValue, 0); old != (row.signatures == 2) {
			t.Errorf("%s: a receiver holding only the old secret verified %v, want %v", row.name, old, row.signatures == 2)
		}
	}
}

// @obligation SV-30
// @obligation AC-17
func TestAC17AnUnsetPreviousSecretLeavesTheSingleSignatureInsideTheWindow(t *testing.T) {
	b, e := newRotationBench(t, newClock().Now().Add(time.Hour))
	e.mu.Lock()
	delete(e.values, previousName)
	e.mu.Unlock()
	runID := "run-previous-unset-00000000000"
	b.ended(runID, store.RunCompleted)
	b.fire(wakeName(runID, 1))
	if strings.Contains(signatureSent(b.recv, 0), ",") || b.verifiesWith(previousValue, 0) {
		t.Errorf("sent %q, want the single current signature", signatureSent(b.recv, 0))
	}
}

// @obligation SV-31
// @obligation AC-19
func TestAC19BothSecretsAreReadByNameAtSendTimeAndAppearNowhere(t *testing.T) {
	b, e := newRotationBench(t, newClock().Now().Add(time.Hour))
	first := "run-rotation-read-first-000000"
	b.ended(first, store.RunCompleted)
	b.fire(wakeName(first, 1))
	e.set(secretName, "fake-orders-secret-replaced")
	e.set(previousName, "fake-previous-secret-replaced")
	second := "run-rotation-read-second-00000"
	b.ended(second, store.RunCompleted)
	b.fire(wakeName(second, 1))
	if !b.verifiesWith("fake-orders-secret-replaced", 1) || !b.verifiesWith("fake-previous-secret-replaced", 1) ||
		b.verifiesWith(testSecret, 1) {
		t.Error("the second attempt was not signed with the values the environment held when it was sent")
	}
	e.mu.Lock()
	asked := slices.Clone(e.asked)
	e.mu.Unlock()
	if !slices.Equal(asked, []string{secretName, previousName, secretName, previousName}) {
		t.Errorf("read %v, want both names read once per send", asked)
	}
	secretsAppearNowhere(t, b, []string{first, second},
		[]string{testSecret, previousValue, "fake-orders-secret-replaced", "fake-previous-secret-replaced"})
}

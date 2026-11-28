package delivery_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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

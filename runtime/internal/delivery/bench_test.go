package delivery_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

const secretName = "ORDERS_HOOK_SECRET" //nolint:gosec // the name of a secret, not its value

// bench is deliveries over a memory store, a recording scheduler, a hand-moved clock and one TLS receiver, with the
// entries swapped by hand and every log line kept.
type bench struct {
	t        *testing.T
	store    store.Store
	wired    delivery.Wired
	recorder *wakestest.Recorder
	clock    *fixedClock
	recv     *receiver
	logs     *bytes.Buffer
	mu       sync.Mutex
	table    *entries.Table
}

func newBench(t *testing.T, answer http.HandlerFunc) *bench {
	t.Helper()
	recorder := &wakestest.Recorder{}
	return newBenchOn(t, answer, recorder, recorder, newClock())
}

func newBenchOn(
	t *testing.T, answer http.HandlerFunc, scheduler wakes.Scheduler, recorder *wakestest.Recorder, clock *fixedClock,
) *bench {
	t.Helper()
	b := &bench{
		t: t, store: memory.New(), recorder: recorder, clock: clock, recv: newReceiver(t, answer),
		logs: &bytes.Buffer{},
	}
	b.declare(b.recv.url("/in"))
	b.wired = delivery.New(delivery.Options{
		Store: b.store, Scheduler: scheduler, Table: b.read, Secrets: secrets, Fence: b.recv.fence(&dials{}),
		Now: b.clock.Now, Sleep: b.clock.Sleep, Logger: slog.New(slog.NewTextHandler(b.logs, nil)),
	})
	return b
}

func secrets(name string) (string, bool) {
	if name == secretName {
		return testSecret, true
	}
	return "", false
}

// declare swaps the entries for ones declaring orders at the url given, or none when it is empty.
func (b *bench) declare(target string) {
	b.t.Helper()
	text := `{"entries":1,"routes":[]}`
	if target != "" {
		text = `{"entries":1,"routes":[],"deliveries":{"orders":{"url":"` + target + `","secret":"` + secretName + `"}}}`
	}
	table, err := entries.Parse([]byte(text))
	if err != nil {
		b.t.Fatal(err)
	}
	b.mu.Lock()
	b.table = table
	b.mu.Unlock()
}

func (b *bench) read() (*entries.Table, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.table, nil
}

// ended makes a running run that asked for orders and ends it through the outbox with the status given.
func (b *bench) ended(runID, status string) store.Run {
	b.t.Helper()
	run := store.Run{
		ID: runID, Agent: "refund", Status: store.RunRunning, Created: b.clock.Now(),
		Delivery: store.NewDelivery(runID, "orders"),
	}
	if err := b.store.CreateRun(run); err != nil {
		b.t.Fatal(err)
	}
	run.Status, run.Result = status, map[string]any{"text": "refunded"}
	if err := b.wired.Store.UpdateRun(run); err != nil {
		b.t.Fatal(err)
	}
	return run
}

// fire runs the wake with the name given.
func (b *bench) fire(name string) {
	b.t.Helper()
	if err := b.wired.Keyed[wakes.DeliverPrefix](context.Background(), name); err != nil {
		b.t.Fatalf("the wake %s failed: %v", name, err)
	}
}

// delivery reads the delivery the store holds for a run.
func (b *bench) delivery(runID string) store.Delivery {
	b.t.Helper()
	run, _, err := b.store.LoadRun(runID)
	if err != nil || run.Delivery == nil {
		b.t.Fatalf("reading run %s: %v, delivery %v", runID, err, run.Delivery)
	}
	return *run.Delivery
}

// wakeName is the name of a run's deliver wake for an attempt.
func wakeName(runID string, attempt int) string {
	return wakes.DeliveryWake(runID, attempt, time.Time{}).Name
}

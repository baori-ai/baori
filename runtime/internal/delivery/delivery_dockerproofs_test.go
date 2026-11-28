//go:build dockerproofs

package delivery_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

// postgresAt makes a fresh schema on the compose Postgres and gives its address; the schema is dropped at the end.
func postgresAt(t *testing.T) string {
	t.Helper()
	address := conformance.PostgresURL(t)
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	name := "baori_delivery_" + hex.EncodeToString(random)
	admin, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("opening the server: %v", err)
	}
	if _, err := admin.ExecContext(context.Background(), `CREATE SCHEMA `+name); err != nil {
		t.Fatalf("creating a schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(), `DROP SCHEMA `+name+` CASCADE`)
		_ = admin.Close()
	})
	parsed, _ := url.Parse(address)
	query := parsed.Query()
	query.Set("search_path", name)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// guardOn is one guard process's deliveries over the Postgres store at the address: opened, used, then closed as a
// guard that stops.
func guardOn(t *testing.T, address string, b *bench, scheduler wakes.Scheduler) (*postgres.Store, delivery.Wired) {
	t.Helper()
	opened, err := postgres.Open(context.Background(), "store", address, postgres.DefaultPool())
	if err != nil {
		t.Fatalf("opening the Postgres store: %v", err)
	}
	return opened, delivery.New(delivery.Options{
		Store: opened, Scheduler: scheduler, Table: b.read, Secrets: secrets, Fence: b.recv.fence(&dials{}),
		Now: b.clock.Now, Logger: slog.New(slog.DiscardHandler),
	})
}

// @obligation AC-26
// TestAC26AGuardRestartedBetweenRunEndAndFirstSendStillDeliversWithOneDeliveryID ends a run through the outbox on
// Postgres, stops that guard before any send, and has a fresh guard on the same store run the armed wakes against a
// TLS receiver that fails once, then answers 200.
func TestAC26AGuardRestartedBetweenRunEndAndFirstSendStillDeliversWithOneDeliveryID(t *testing.T) {
	var answered atomic.Int64
	b := newBench(t, func(w http.ResponseWriter, _ *http.Request) {
		if answered.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	address := postgresAt(t)
	armed := &wakestest.Recorder{}
	first, wired := guardOn(t, address, b, armed)
	runID := "run-restarted-guard-000000000"
	run := store.Run{
		ID: runID, Agent: "refund", Status: store.RunRunning, Created: b.clock.Now(),
		Delivery: store.NewDelivery(runID, "orders"),
	}
	if err := first.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	run.Status, run.Result = store.RunCompleted, map[string]any{"refunded": true, "amount": 140}
	if err := wired.Store.UpdateRun(run); err != nil {
		t.Fatal(err)
	}
	_ = first.Close()
	second, restarted := guardOn(t, address, b, armed)
	t.Cleanup(func() { _ = second.Close() })
	for fired := 0; fired < len(armed.Calls()); fired++ {
		b.clock.move(12 * time.Hour)
		if err := restarted.Keyed[wakes.DeliverPrefix](context.Background(), armed.Calls()[fired].Wake.Name); err != nil {
			t.Fatal(err)
		}
	}
	if b.recv.hits() < 1 {
		t.Fatal("the receiver got nothing after the restart")
	}
	for i, got := range b.recv.got {
		if got.Header.Get(signing.DeliveryIDHeader) != store.DeliveryID(runID, "orders") {
			t.Errorf("attempt %d carried %q, want the one stable delivery id", i+1, got.Header.Get(signing.DeliveryIDHeader))
		}
	}
	var body map[string]any
	_ = json.Unmarshal(b.recv.bodies[len(b.recv.bodies)-1], &body)
	if !strings.Contains(string(b.recv.bodies[len(b.recv.bodies)-1]), `"refunded":true`) || body["runId"] != runID {
		t.Errorf("the receiver got %s, want the run output", b.recv.bodies[len(b.recv.bodies)-1])
	}
	stored, _, err := second.LoadRun(runID)
	if err != nil || stored.Delivery == nil || stored.Delivery.State != store.DeliverySent {
		t.Errorf("Postgres holds %+v, %v, want the delivery sent", stored.Delivery, err)
	}
}

package delivery_test

import (
	"context"
	"crypto/x509"
	"errors"
	"math"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

// errBroken is the failure a broken store, scheduler or entries reader answers with.
var errBroken = errors.New("broken in the test")

// brokenStore is a store whose run reads or run writes fail once broken.
type brokenStore struct {
	store.Store
	loads, updates bool
}

func (s *brokenStore) LoadRun(runID string) (store.Run, []store.StepResult, error) {
	if s.loads {
		return store.Run{}, nil, errBroken
	}
	return s.Store.LoadRun(runID)
}

func (s *brokenStore) UpdateRun(run store.Run) error {
	if s.updates {
		return errBroken
	}
	return s.Store.UpdateRun(run)
}

// rewire puts the bench's deliveries together again over the store, entries and secrets given.
func (b *bench) rewire(over store.Store, table func() (*entries.Table, error), read func(string) (string, bool)) {
	b.wired = delivery.New(delivery.Options{
		Store: over, Scheduler: b.recorder, Table: table, Secrets: read, Fence: b.recv.fence(&dials{}),
		Now: b.clock.Now,
	})
}

// handle runs a deliver wake and gives its error.
func (b *bench) handle(name string) error {
	return b.wired.Handler.Handle(context.Background(), name)
}

func TestAWakeThatIsNotADeliveryOrWhoseRunIsLeasedElsewhereSendsNothing(t *testing.T) {
	b := newBench(t, status200())
	runID := "run-leased-elsewhere-00000000"
	b.ended(runID, store.RunCompleted)
	if err := b.handle("deliver-not-a-wake"); err != nil || b.recv.hits() != 0 {
		t.Errorf("a malformed wake name gave %v after %d sends, want nothing", err, b.recv.hits())
	}
	until := b.clock.Now().Add(time.Hour)
	lease := store.Lease{Scope: delivery.LeaseScope, Key: runID, Holder: "other-guard", Until: until}
	if _, took, err := b.store.TakeLease(lease, b.clock.Now()); err != nil || !took {
		t.Fatalf("taking the lease as another guard gave %v, %v", took, err)
	}
	if err := b.handle(wakeName(runID, 1)); err != nil || b.recv.hits() != 0 || b.delivery(runID).Attempts != 1 {
		t.Errorf("a run leased by another guard gave %v after %d sends, want nothing sent", err, b.recv.hits())
	}
}

func TestAStoreOrEntriesFailureLeavesTheDeliveryPendingForTheSchedulerToRetry(t *testing.T) {
	b := newBench(t, status200())
	runID := "run-broken-reads-000000000000"
	b.ended(runID, store.RunCompleted)
	broken := &brokenStore{Store: b.store, loads: true}
	b.rewire(broken, b.read, secrets)
	if err := b.handle(wakeName(runID, 1)); !errors.Is(err, errBroken) || !strings.Contains(err.Error(), runID) {
		t.Errorf("a failed run read gave %v, want it named with the run", err)
	}
	b.rewire(b.store, func() (*entries.Table, error) { return nil, errBroken }, secrets)
	if err := b.handle(wakeName(runID, 1)); !errors.Is(err, errBroken) {
		t.Errorf("a failed entries read gave %v", err)
	}
	broken.loads, broken.updates = false, true
	b.rewire(broken, b.read, secrets)
	if err := b.handle(wakeName(runID, 1)); !errors.Is(err, errBroken) || b.recv.hits() != 1 {
		t.Errorf("a failed write gave %v after %d sends, want the error after one send", err, b.recv.hits())
	}
	if got := b.delivery(runID); got.State != store.DeliveryPending || got.Attempts != 1 {
		t.Errorf("the failures left %+v, want the delivery pending on attempt 1", got)
	}
}

func TestAnUnsetSecretFailsTheDeliveryWithoutSendingAndNamesNoValue(t *testing.T) {
	b := newBench(t, status200())
	runID := "run-unset-secret-000000000000"
	b.ended(runID, store.RunCompleted)
	b.rewire(b.store, b.read, func(string) (string, bool) { return "", false })
	b.fire(wakeName(runID, 1))
	want := delivery.Sentence("orders", delivery.Outcome{Class: delivery.ClassSecret})
	if got := b.delivery(runID); got.State != store.DeliveryFailed || got.LastFailure != want || b.recv.hits() != 0 {
		t.Errorf("an unset secret left %+v after %d sends, want failed with %q and none", got, b.recv.hits(), want)
	}
}

func TestAnOutputThatCannotBeEncodedIsRefusedAndTheDeliveryStaysPending(t *testing.T) {
	if _, err := delivery.BodyOf(store.Run{ID: "run-nan", Result: math.NaN()}, time.Now()); err == nil ||
		!strings.Contains(err.Error(), "run-nan") {
		t.Errorf("an output of NaN gave %v, want a refusal naming the run", err)
	}
	b := newBench(t, status200())
	runID := "run-unencodable-output-000000"
	b.ended(runID, store.RunCompleted)
	run, _, err := b.store.LoadRun(runID)
	if err != nil {
		t.Fatal(err)
	}
	run.Result = math.Inf(1)
	if err := b.store.UpdateRun(run); err != nil {
		t.Fatal(err)
	}
	if err := b.handle(wakeName(runID, 1)); err == nil || b.recv.hits() != 0 {
		t.Errorf("an unencodable output gave %v after %d sends, want an error and none", err, b.recv.hits())
	}
}

func TestARetryTheSchedulerCannotArmLeavesTheAttemptUncounted(t *testing.T) {
	b := newBench(t, status(http.StatusServiceUnavailable))
	runID := "run-unarmed-retry-00000000000"
	b.ended(runID, store.RunCompleted)
	b.recorder.FailWith(func(wakestest.Call) error { return errBroken })
	if err := b.handle(wakeName(runID, 1)); !errors.Is(err, errBroken) || !strings.Contains(err.Error(), "attempt 2") {
		t.Errorf("an unarmed retry gave %v, want the error naming attempt 2", err)
	}
	if got := b.delivery(runID); got.Attempts != 1 || got.State != store.DeliveryPending {
		t.Errorf("an unarmed retry left %+v, want attempt 1 still pending", got)
	}
}

func TestTheBodyCarriesTheTimeOfTheRunsLastEventAsItsEnd(t *testing.T) {
	b := newBench(t, status200())
	runID := "run-with-events-0000000000000"
	b.ended(runID, store.RunCompleted)
	last := time.Date(2026, 11, 28, 9, 45, 0, 0, time.UTC)
	for _, at := range []time.Time{last.Add(-time.Minute), last} {
		event := events.Event{Type: events.TypeCustom, Timestamp: events.Stamp{Time: at}}
		if _, err := b.store.AppendEvent(runID, event); err != nil {
			t.Fatal(err)
		}
	}
	b.fire(wakeName(runID, 1))
	if b.recv.hits() != 1 || !strings.Contains(string(b.recv.bodies[0]), `"endedAt":"2026-11-28T09:45:00Z"`) {
		t.Errorf("the body after %d sends is %q, want endedAt at the last event", b.recv.hits(), b.recv.bodies)
	}
}

func TestDeliveriesPutTogetherWithNoClockOrSleepStillSend(t *testing.T) {
	b := newBench(t, status200())
	b.wired = delivery.New(delivery.Options{
		Store: b.store, Scheduler: b.recorder, Table: b.read, Secrets: secrets, Fence: b.recv.fence(&dials{}),
	})
	runID := "run-default-clock-00000000000"
	b.ended(runID, store.RunCompleted)
	b.fire(wakeName(runID, 1))
	if got := b.delivery(runID); got.State != store.DeliverySent || b.recv.hits() != 1 {
		t.Errorf("deliveries with the default clock left %+v after %d sends, want sent once", got, b.recv.hits())
	}
}

func TestAnUntrustedCertificateOrAClosedReceiverRetries(t *testing.T) {
	recv := newReceiver(t, status200())
	untrusted := delivery.Sender{Now: time.Now, Fence: connections.OpenLoopbackForTests(connections.Fence{
		Resolver: resolver{address: netip.MustParseAddr("127.0.0.1")}, Dial: (&dials{}).dial, Roots: x509.NewCertPool(),
	})}
	got := untrusted.Send(context.Background(), attemptTo(recv.url("/in")))
	if !got.Retry || got.Class != delivery.ClassTLS {
		t.Errorf("an untrusted certificate gave %+v, want a TLS retry", got)
	}
	closed := newReceiver(t, status200())
	sender := delivery.Sender{Now: time.Now, Fence: closed.fence(&dials{})}
	target := closed.url("/in")
	closed.server.Close()
	if got := sender.Send(context.Background(), attemptTo(target)); !got.Retry || got.Class != delivery.ClassNetwork {
		t.Errorf("a closed receiver gave %+v, want a network retry", got)
	}
}

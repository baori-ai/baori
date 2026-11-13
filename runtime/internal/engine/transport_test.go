package engine_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	lookupWithFallback = `{"id":"lookup","kind":"tool","tool":"lookup-order","access":"read","retry":{"tries":2},` +
		`"orUse":{"id":"backup","kind":"code"}}`
	lookupNoFallback = `{"id":"lookup","kind":"tool","tool":"lookup-order","access":"read","retry":{"tries":2}}`
)

const garbledBody = "oops"

type instantClock struct{}

func (instantClock) Now() time.Time { return time.UnixMilli(1793714400000) }

func (instantClock) Sleep(context.Context, time.Duration) error { return nil }

// overHTTP is a bench whose engine talks to the stub through the real client, with waits that take no time.
func overHTTP(t *testing.T) (*bench, string) {
	t.Helper()
	b := &bench{t: t, stub: workertest.New(), store: memory.New(), hub: events.NewHub(), ids: &countingIDs{}}
	server := httptest.NewServer(b.stub.Handler())
	t.Cleanup(server.Close)
	b.engine = engineOn(b, worker.New(server.URL))
	t.Cleanup(b.engine.Close)
	return b, server.URL
}

func engineOn(b *bench, w engine.Worker) *engine.Engine {
	return engine.New(engine.Options{
		Approvers: approverstest.Shop(),
		Store:     b.store, Worker: w, Hub: b.hub, IDs: b.ids, Clock: instantClock{}, Logger: slog.New(slog.DiscardHandler),
	})
}

// @obligation AC-22
func TestAReadRetriesAnyBadAnswerFromTheWorker(t *testing.T) {
	cases := []struct {
		name    string
		failure error
	}{
		{"a 500", &workertest.RawAnswer{Status: http.StatusInternalServerError, Body: garbledBody}},
		{"an answer that is not JSON", &workertest.RawAnswer{Status: http.StatusOK, Body: "<html>"}},
		{"a dropped connection", wire.ErrNoAnswer},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			b.stub.On("lookup", workertest.Script{Execute: failOnce(tc.failure)})
			runID := b.runToRest(planOf(t, lookupNoFallback), nil)
			expect(t, "tries", len(b.stub.CallsTo(workertest.EndpointExecute, "lookup")), 2)
			expect(t, "status", b.status(runID), store.RunCompleted)
			b.expectValidStream(runID)
		})
	}
}

func failOnce(failure error) executeFunc {
	return func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		if req.Attempt == 1 {
			return wire.ExecuteResponse{}, failure
		}
		return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
	}
}

func alwaysFailsWith(failure error) executeFunc {
	return func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		return wire.ExecuteResponse{}, failure
	}
}

// @obligation AC-22
func TestAReadThatKeepsFailingUsesItsFallbackOrFails(t *testing.T) {
	bad := &workertest.RawAnswer{Status: http.StatusInternalServerError, Body: garbledBody}
	t.Run("uses the fallback", func(t *testing.T) {
		b, _ := overHTTP(t)
		b.stub.On("lookup", workertest.Script{Execute: alwaysFailsWith(bad)})
		runID := b.runToRest(planOf(t, lookupWithFallback), nil)
		expect(t, "fallback calls", len(b.stub.CallsTo(workertest.EndpointExecute, "lookup.backup")), 1)
		expect(t, "status", b.status(runID), store.RunCompleted)
		b.expectValidStream(runID)
	})
	t.Run("fails with none", func(t *testing.T) {
		b, _ := overHTTP(t)
		b.stub.On("lookup", workertest.Script{Execute: alwaysFailsWith(bad)})
		runID := b.runToRest(planOf(t, lookupNoFallback), nil)
		expect(t, "outcome", lastEvent(t, b.events(runID)).Outcome, events.OutcomeFailed)
	})
}

// @obligation AC-22
func TestAWorkerUnreachableForTheWholeRunEndsItWithARunError(t *testing.T) {
	b := &bench{t: t, stub: workertest.New(), store: memory.New(), hub: events.NewHub(), ids: &countingIDs{}}
	gone := httptest.NewServer(http.NotFoundHandler())
	address := gone.URL
	gone.Close()
	b.engine = engineOn(b, worker.New(address))
	defer b.engine.Close()
	runID := b.runToRest(planOf(t, lookupWithFallback, codeA), nil)
	found := b.events(runID)
	last := lastEvent(t, found)
	expect(t, "type", last.Type, events.TypeRunError)
	expect(t, "code", last.Code, "worker_unreachable")
	if !strings.Contains(last.Message, address) {
		t.Errorf("got %q, want it to name %s", last.Message, address)
	}
	expect(t, "status", b.status(runID), store.RunFailed)
	b.expectValidStream(runID)
}

func TestAWriteOverHTTPWithADroppedConnectionIsUnknownNotFailed(t *testing.T) {
	b, _ := overHTTP(t)
	executeScript(b, "1042", noAnswer)
	runID := b.runToRest(planOf(t, parkingWriteNoKey), nil)
	expect(t, "status", b.status(runID), store.RunParked)
	expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
}

func TestAWriteWithABadAnswerIsUnknownNotFailed(t *testing.T) {
	cases := []struct {
		name    string
		failure error
	}{
		{"a 500", &workertest.RawAnswer{Status: http.StatusInternalServerError, Body: garbledBody}},
		{"an answer that is not JSON", &workertest.RawAnswer{Status: http.StatusOK, Body: "<html>"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := overHTTP(t)
			executeScript(b, "1042", alwaysFailsWith(tc.failure))
			runID := b.runToRest(planOf(t, parkingWriteNoKey), nil)
			expect(t, "status", b.status(runID), store.RunParked)
			expect(t, "fallback sends", len(b.stub.CallsTo(workertest.EndpointExecute, manualPath)), 0)
		})
	}
}

const parkingWriteNoKey = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write",` +
	`"orUse":{"id":"manualRefund","kind":"tool","tool":"manual-refund","access":"write"}}`

func TestStartReportsAStoreThatCannotRecordTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		broken := &brokenStore{Store: b.store, createRun: errors.New("disk full")}
		e := engine.New(engine.Options{Store: broken, Worker: b.stub, Hub: b.hub})
		defer e.Close()
		if _, err := e.Start(engine.StartRequest{Plan: planOf(t, codeA)}); err == nil {
			t.Errorf("got no error, want the store's")
		}
	})
}

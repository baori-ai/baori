package main

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const checkedPlan = `{"plan":1,"agent":"slow","version":"1.0.0","steps":[{"id":"verify","kind":"tool",` +
	`"tool":"verify","access":"read","slow":true,"deadline":"1h","checkBack":"5m","output":{"type":"object",` +
	`"required":["verified"],"properties":{"verified":{"type":"boolean"}}}}]}`

// checkedGuard is a wake guard whose slow tool parks and whose check answers once ready is set.
func checkedGuard(t *testing.T, ready *atomic.Bool, checks *atomic.Int64) *wakeGuard {
	t.Helper()
	g := newWakeGuard(t, map[string]string{"slow": checkedPlan}, routesOf(slowRoute))
	stub := workertest.New()
	stub.On("verify", workertest.Script{
		Execute: func(context.Context, workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
			return workerwire.ExecuteResponse{Parked: true}, nil
		},
		Check: func(workerwire.CheckRequest) (workerwire.CheckResponse, error) {
			checks.Add(1)
			if !ready.Load() {
				return workerwire.CheckResponse{}, nil
			}
			return workerwire.CheckResponse{Ready: true, Output: map[string]any{"verified": true}}, nil
		},
	})
	worker := httptest.NewServer(stub.Handler())
	t.Cleanup(worker.Close)
	g.options.Worker = worker.URL
	return g
}

// checkBacks gives the check-back wakes armed so far.
func (g *wakeGuard) checkBacks() []wakes.Wake {
	found := []wakes.Wake{}
	for _, call := range g.recorder.Of(wakestest.VerbOnce) {
		if strings.HasPrefix(call.Wake.Name, "checkback-") {
			found = append(found, call.Wake)
		}
	}
	return found
}

// statusOf reads a run's status from the store as the guard left it.
func (g *wakeGuard) statusOf(runID string) string {
	var run store.Run
	g.kept(func(held store.Store) { run, _, _ = held.LoadRun(runID) })
	return run.Status
}

// fireFirstCheckBack fires the one check-back wake the parked step armed, as guard wake does.
func (g *wakeGuard) fireFirstCheckBack() []wakes.Wake {
	g.t.Helper()
	first := g.checkBacks()
	if len(first) != 1 || first[0].Step == nil {
		g.t.Fatalf("the parked step armed %+v", first)
	}
	if outcome, err := g.wake(first[0], first[0].At); outcome != wakes.OutcomeSwept || err != nil {
		g.t.Fatalf("the first reminder gave %s %v", outcome, err)
	}
	return first
}

func TestAC29WithNoProcessBetweenWakesAReminderArmsTheNextAndTheNextResumesTheRun(t *testing.T) {
	var ready atomic.Bool
	var checks atomic.Int64
	g := checkedGuard(t, &ready, &checks)
	runID := g.startRun("slow")
	first := g.fireFirstCheckBack()
	armed := g.checkBacks()
	if checks.Load() != 1 || len(armed) != 2 || armed[1].At.Sub(first[0].At) < 5*time.Minute {
		t.Fatalf("after the first reminder: %d checks, wakes %+v", checks.Load(), armed)
	}
	ready.Store(true)
	if _, err := g.wake(armed[1], armed[1].At); err != nil {
		t.Fatal(err)
	}
	if status := g.statusOf(runID); status != store.RunCompleted || checks.Load() != 2 || len(g.checkBacks()) != 2 {
		t.Errorf("the run is %s after %d checks, wakes %+v", status, checks.Load(), g.checkBacks())
	}
}

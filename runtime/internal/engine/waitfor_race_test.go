package engine_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/engine/waitdue"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// standing is a clock a test sets by hand; a sleep ends at once.
type standing struct {
	mu sync.Mutex
	at time.Time
}

func (c *standing) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *standing) set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = at
}

func (*standing) Sleep(context.Context, time.Duration) error { return nil }

// claimBarrier is a run database that holds the first two waitFor claims until both have come, so a deadline and an
// arrival reach the one conditional write together, having both read the step still waiting. It then lets the claim
// whose operation id starts with leads write first, and the other once that write answered, so each row of the race
// is taken on every run; with no leader both write at once.
type claimBarrier struct {
	store.Store
	leads   string
	arrived sync.WaitGroup
	led     chan struct{}
	claims  atomic.Int32
}

func newClaimBarrier(s store.Store, leads string) *claimBarrier {
	b := &claimBarrier{Store: s, leads: leads, led: make(chan struct{})}
	b.arrived.Add(2)
	return b
}

func (b *claimBarrier) ClaimUnique(tool string, key []string, opID string) (bool, error) {
	if tool != stepplan.WaitClaimTool || b.claims.Add(1) > 2 {
		return b.Store.ClaimUnique(tool, key, opID)
	}
	b.arrived.Done()
	b.arrived.Wait()
	if b.leads == "" {
		return b.Store.ClaimUnique(tool, key, opID)
	}
	if !strings.HasPrefix(opID, b.leads) {
		<-b.led
		return b.Store.ClaimUnique(tool, key, opID)
	}
	defer close(b.led)
	return b.Store.ClaimUnique(tool, key, opID)
}

// raceEngine is one guard process over the shared run database, arming its wakes outside, with no lease, so only the
// conditional write keeps the two apart.
func raceEngine(s store.Store, clock *standing, stub *workertest.Stub, armed *wakestest.Recorder) *engine.Engine {
	return engine.New(engine.Options{
		Store: s, Worker: stub, Hub: events.NewHub(), Clock: clock, Wakes: armed,
		Logger: slog.New(slog.DiscardHandler), IDs: &countingIDs{},
	})
}

type raced struct {
	deadline  error
	delivered engine.Delivered
	arrival   error
}

func raceOnce(t *testing.T, leads string) (store.Store, string, raced) {
	t.Helper()
	shared := newClaimBarrier(storetest.Open(t), leads)
	clock := &standing{at: time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)}
	stub, armed := workertest.New(), &wakestest.Recorder{}
	first, second := raceEngine(shared, clock, stub, armed), raceEngine(shared, clock, stub, armed)
	t.Cleanup(first.Close)
	t.Cleanup(second.Close)
	runID, err := first.Start(engine.StartRequest{Plan: planOf(t, waitFor, afterStep)})
	if err != nil {
		t.Fatalf("starting: %v", err)
	}
	first.Wait()
	wake := deadlineWakes(armed)[0]
	clock.set(wake.At.Add(time.Second))
	got := raced{}
	var both sync.WaitGroup
	both.Add(2)
	go func() {
		defer both.Done()
		got.deadline = first.WaitDue(context.Background(), wake.Name)
	}()
	go func() {
		defer both.Done()
		got.delivered, got.arrival = second.Deliver(engine.Delivery{Event: eventNam, RunID: runID})
	}()
	both.Wait()
	first.Wait()
	second.Wait()
	return shared.Store, runID, got
}

func (got raced) settledOnce(t *testing.T, s store.Store, runID string) (store.Run, store.StepResult, bool) {
	t.Helper()
	if got.deadline != nil {
		t.Fatalf("the deadline wake failed: %v", got.deadline)
	}
	run, steps, _ := s.LoadRun(runID)
	stream, _ := s.Events(runID, 0)
	ended := 0
	for _, event := range stream {
		if event.Name == events.NameWaitEnded {
			ended++
		}
	}
	expect(t, "wait.ended events", ended, 1)
	reply := store.StepResult{}
	for _, res := range steps {
		if res.Path == replyPath {
			reply = res
		}
	}
	byDeadline, _ := s.ClaimUnique(stepplan.WaitClaimTool, []string{runID, replyPath, "1"},
		stepplan.WaitDeadlineHolder)
	return run, reply, byDeadline
}

// @obligation SV-64
// @obligation AC-39
func TestAC39ADeadlineThatWinsTheRaceEndsTheStepOnceAndTheArrivalIsRefusedAsExpired(t *testing.T) {
	s, runID, got := raceOnce(t, stepplan.WaitDeadlineHolder)
	run, reply, byDeadline := got.settledOnce(t, s, runID)
	expect(t, "the claim records the deadline settled it", byDeadline, true)
	expect(t, "the arrival is refused as expired", errors.Is(got.arrival, waitdue.ErrExpired), true)
	expect(t, "the step expired", reply.Expired, true)
	expect(t, "run status", run.Status, store.RunStopped)
}

// @obligation SV-64
// @obligation AC-39
func TestAC39AnArrivalThatWinsTheRaceEndsTheStepOnceAndTheDeadlineChangesNothing(t *testing.T) {
	s, runID, got := raceOnce(t, stepplan.WaitArrivalPrefix)
	run, reply, byDeadline := got.settledOnce(t, s, runID)
	expect(t, "the claim records an arrival settled it", byDeadline, false)
	if got.arrival != nil || got.delivered.Taken != 1 {
		t.Fatalf("got %+v, %v, want the arrival taken once", got.delivered, got.arrival)
	}
	expect(t, "the step took the event", reply.Status, events.StatusDone)
	expect(t, "run status", run.Status, store.RunCompleted)
}

// raceRounds is how many times the free race runs in one go test, as go test -race -count=50 would.
const raceRounds = 50

// @obligation SV-64
// @obligation AC-39
func TestAC39ADeadlineAndAnArrivalWritingAtOnceEndTheStepExactlyOnceEveryTime(t *testing.T) {
	for round := range raceRounds {
		t.Run(fmt.Sprintf("round %d", round), func(t *testing.T) {
			s, runID, got := raceOnce(t, "")
			run, reply, byDeadline := got.settledOnce(t, s, runID)
			if byDeadline {
				expect(t, "the arrival is refused as expired", errors.Is(got.arrival, waitdue.ErrExpired), true)
				expect(t, "run status", run.Status, store.RunStopped)
				return
			}
			expect(t, "the arrival is taken", got.arrival == nil && got.delivered.Taken == 1, true)
			expect(t, "the step took the event", reply.Status, events.StatusDone)
		})
	}
}

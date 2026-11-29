package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	lateAgentPlan = `{"plan":1,"agent":"waiting","version":"1.0.0","steps":[{"id":"reply","kind":"waitFor",` +
		`"event":"customer-replied","within":"2d","otherwise":{"action":"stop"}}]}`
	lateTarget = `{"name":"customer-replied","runId":%q}`
	loopRemote = "127.0.0.1:5000"
)

// movedBy is a clock a test moves on by hand; a sleep ends at once.
type movedBy struct {
	mu sync.Mutex
	at time.Time
}

func (c *movedBy) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *movedBy) Sleep(context.Context, time.Duration) error { return nil }

func (c *movedBy) pass(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

type lateBench struct {
	s     *site
	e     *engine.Engine
	clock *movedBy
}

// newLateBench is a guard with keys whose engine arms its wakes outside and keeps a clock the test moves.
func newLateBench(t *testing.T) *lateBench {
	t.Helper()
	b := &lateBench{clock: &movedBy{at: instantClock{}.Now()}}
	keyPath, made := keysFile(t, t.TempDir())
	b.s = newSiteWith(t, func(options *server.Options) {
		b.e = engine.New(engine.Options{
			Store: options.Store, Worker: workertest.New(), Hub: options.Hub, Clock: b.clock,
			Logger: slog.New(slog.DiscardHandler), Wakes: &wakestest.Recorder{},
		})
		options.Engine = b.e
		options.Door = &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter()}
	})
	b.s.keys = made
	t.Cleanup(b.e.Close)
	return b
}

func (b *lateBench) parked() string {
	b.s.t.Helper()
	p, err := plan.Decode(strings.NewReader(lateAgentPlan))
	if err != nil {
		b.s.t.Fatal(err)
	}
	runID, err := b.e.Start(engine.StartRequest{Plan: p})
	if err != nil {
		b.s.t.Fatal(err)
	}
	b.e.Wait()
	return runID
}

func (b *lateBench) expired() string {
	b.s.t.Helper()
	runID := b.parked()
	b.clock.pass(49 * time.Hour)
	wake, _ := wakes.ForWaitDeadline(wakes.StepKey{Run: runID, Path: "reply", Attempt: 1}, b.clock.Now())
	if err := b.e.WaitDue(context.Background(), wake.Name); err != nil {
		b.s.t.Fatal(err)
	}
	b.e.Wait()
	return runID
}

func (b *lateBench) send(key, body string) (int, string) {
	w := httptest.NewRecorder()
	b.s.server.Handler().ServeHTTP(w, eventRequest(b.s.t, key, loopRemote, body, nil))
	b.e.Wait()
	return w.Code, w.Body.String()
}

// unchanged holds that a refused event left the run as it was, held nothing, and answered the status alone.
func (b *lateBench) unchanged(runID, answer string, before int, status string) {
	t := b.s.t
	t.Helper()
	stream, _ := b.s.store.Events(runID, 0)
	expect(t, "events after the refusal", len(stream), before)
	expect(t, "run status", b.s.status(runID), status)
	held, _ := b.s.store.TicketAnswers(runID)
	expect(t, "events held early", len(held), 0)
	var reply map[string]any
	if err := json.Unmarshal([]byte(answer), &reply); err != nil || len(reply) != 1 || strings.Contains(answer, runID) {
		t.Errorf("got %s, want a sentence alone with no run data", answer)
	}
}

func eventsOf(s *site, runID string) int {
	stream, _ := s.store.Events(runID, 0)
	return len(stream)
}

// @obligation SV-63
// @obligation AC-38
func TestAC38ATargetedEventAfterTheDeadlineIsRefusedGoneAndChangesNothing(t *testing.T) {
	b := newLateBench(t)
	runID := b.expired()
	before := eventsOf(b.s, runID)
	status, answer := b.send(b.s.keys.ops, fmt.Sprintf(lateTarget, runID))
	expect(t, "status", status, http.StatusGone)
	b.unchanged(runID, answer, before, store.RunStopped)
}

// @obligation SV-63
// @obligation AC-38
func TestAC38ATargetedEventAfterAnotherSettledTheStepIsRefusedConflictAndChangesNothing(t *testing.T) {
	b := newLateBench(t)
	runID := b.parked()
	body := fmt.Sprintf(lateTarget, runID)
	status, answer := b.send(b.s.keys.ops, body)
	if status != http.StatusOK || !strings.Contains(answer, `"delivered":1`) {
		t.Fatalf("the first event gave %d %s, want it taken", status, answer)
	}
	before := eventsOf(b.s, runID)
	status, answer = b.send(b.s.keys.ops, body)
	expect(t, "status", status, http.StatusConflict)
	b.unchanged(runID, answer, before, store.RunCompleted)
}

// @obligation SV-63
// @obligation AC-38
func TestAC38ALateEventFromACallerWhoMayNotReachTheRunIsRefusedAsToday(t *testing.T) {
	b := newLateBench(t)
	runID := b.expired()
	status, _ := b.send(b.s.keys.other, fmt.Sprintf(lateTarget, runID))
	expect(t, "status", status, http.StatusForbidden)
}

// @obligation SV-63
// @obligation AC-38
func TestAC38AnUntargetedEventAfterTheDeadlineIsTakenByNone(t *testing.T) {
	b := newLateBench(t)
	b.expired()
	status, answer := b.send(b.s.keys.ops, `{"name":"customer-replied"}`)
	expect(t, "status", status, http.StatusOK)
	expect(t, "taken by none", strings.Contains(answer, `"delivered":0`), true)
}

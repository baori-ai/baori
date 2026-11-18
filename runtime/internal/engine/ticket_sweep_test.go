package engine_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// verifyStep is the path of the slow step slowStep gives.
const verifyStep = "verify"

// expireNow runs one sweep of an engine and waits for what it resumed.
func expireNow(t *testing.T, e *engine.Engine) {
	t.Helper()
	if err := e.ExpireDue(); err != nil {
		t.Fatalf("sweeping: %v", err)
	}
	e.Wait()
}

// pastGrace moves the fake clock a second past a ticket deadline and the grace the sweep leaves after it.
func pastGrace(deadline time.Time) {
	pass(time.Until(deadline) + slowtool.Grace + time.Second)
}

// parkedSlow starts a run of one slow step whose body parks, and gives the run and the ticket its call carried.
func parkedSlow(b *bench, e *engine.Engine, steps ...string) (string, *wire.Ticket) {
	b.t.Helper()
	ticket := parks(b)
	if len(steps) == 0 {
		steps = []string{slowStep("read")}
	}
	runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, steps...)})
	if err != nil {
		b.t.Fatal(err)
	}
	e.Wait()
	return runID, ticket
}

func (b *bench) run(runID string) store.Run {
	b.t.Helper()
	run, _, err := b.store.LoadRun(runID)
	if err != nil {
		b.t.Fatalf("loading the run: %v", err)
	}
	return run
}

func TestAC12AWaitingRunWhoseTicketDeadlineHasNotPassedIsLeftAlone(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.slowEngine()
		defer e.Close()
		runID, ticket := parkedSlow(b, e)
		expect(t, "deadline", b.run(runID).Deadline.Equal(ticket.Deadline), true)
		pass(time.Until(ticket.Deadline) - time.Second)
		expireNow(t, e)
		expect(t, "status", b.status(runID), store.RunWaiting)
		expect(t, "step", b.stepResult(runID, verifyStep).Status, events.StatusWaiting)
	})
}

func TestAC10ASlowStepParkedArmsAWakeAtItsTicketDeadlineThatExpiresIt(t *testing.T) {
	inWakeBubble(t, func(w *wakeRig) {
		w.engine.Close()
		w.engine = engine.New(engine.Options{
			Store: w.store, Worker: w.stub, Hub: w.hub, IDs: w.ids, Wakes: w.recorder, Tickets: doorMinter{},
			Logger: slog.New(slog.DiscardHandler),
		})
		runID, ticket := parkedSlow(w.bench, w.engine)
		armed := w.armed("deadline-")
		expect(t, "wake time", armed.At.Equal(ticket.Deadline.Add(slowtool.Grace)), true)
		expect(t, "wake kind", armed.Kind, wakes.KindSweep)
		w.fire(armed)
		expect(t, "expired", w.stepResult(runID, verifyStep).Expired, true)
	})
}

func TestAC13AnAnswerKeptBeforeTheSweepWinsOverThePassedDeadline(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.slowEngine()
		defer e.Close()
		runID, ticket := parkedSlow(b, e)
		pastGrace(ticket.Deadline)
		kept := store.TicketAnswer{
			RunID: runID, Path: verifyStep, Attempt: 1, Payload: map[string]any{verifiedField: true},
			At: ticket.Deadline.Add(-time.Second),
		}
		if _, _, err := b.store.SaveTicketAnswer(kept); err != nil {
			t.Fatal(err)
		}
		expireNow(t, e)
		expect(t, "step before the answer is given", b.stepResult(runID, verifyStep).Status, events.StatusWaiting)
		if err := e.ResumeLapsed(); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		step := b.stepResult(runID, verifyStep)
		expect(t, "step", step.Status, events.StatusDone)
		expect(t, "expired", step.Expired, false)
		expect(t, "status", b.status(runID), store.RunCompleted)
	})
}

func TestAC13AnAnswerAcceptedJustBeforeTheDeadlineIsDeliveredWhenTheSweepRunsInsideTheGrace(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.slowEngine()
		defer e.Close()
		runID, ticket := parkedSlow(b, e)
		pass(time.Until(ticket.Deadline) - time.Second)
		accepted := refOf(t, ticket, time.Now())
		pass(2 * time.Second)
		_, token, _ := strings.Cut(ticket.URL, "/tickets/")
		if _, err := tickets.Open(ticketKey(), token, time.Now()); err == nil {
			t.Fatal("the ticket opened after its deadline")
		}
		expireNow(t, e)
		expect(t, "step inside the grace", b.stepResult(runID, verifyStep).Status, events.StatusWaiting)
		if _, err := e.AnswerTicket(accepted, map[string]any{verifiedField: true}); err != nil {
			t.Fatalf("the answer accepted before the deadline was lost: %v", err)
		}
		e.Wait()
		pastGrace(ticket.Deadline)
		expireNow(t, e)
		step := b.stepResult(runID, verifyStep)
		expect(t, "step", step.Status, events.StatusDone)
		expect(t, "expired", step.Expired, false)
		expect(t, "status", b.status(runID), store.RunCompleted)
	})
}

func TestAC19TheFailureOfAnExpiredStepNamesTheCodeStepAttemptAndDeadlineButNoToken(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.slowEngine()
		defer e.Close()
		runID, ticket := parkedSlow(b, e)
		pastGrace(ticket.Deadline)
		expireNow(t, e)
		var failure *events.Event
		for _, seen := range typed(b.events(runID), events.TypeStepFinished) {
			if seen.Step != nil && seen.Step.Path == verifyStep {
				failure = &seen
			}
		}
		deadline := ticket.Deadline.UTC().Format(time.RFC3339)
		if failure == nil || failure.Status != events.StatusFailed || failure.Step.Attempt != 1 ||
			!strings.HasPrefix(failure.Error, "ticket_expired: no answer within 2h") ||
			!strings.Contains(failure.Error, deadline) {
			t.Fatalf("the failure event is %+v", failure)
		}
		noToken(b, runID, ticket)
	})
}

// noToken holds that no event of the run carries its ticket's token or address, and that the stream is valid.
func noToken(b *bench, runID string, ticket *wire.Ticket) {
	b.t.Helper()
	stream, _ := json.Marshal(b.events(runID))
	_, token, _ := strings.Cut(ticket.URL, "/tickets/")
	if strings.Contains(string(stream), token) || strings.Contains(string(stream), "/tickets/") {
		b.t.Error("an event holds the ticket token")
	}
	b.expectValidStream(runID)
}

// forgetDeadline stores a waiting run as a guard before B4 left it: no deadline written.
func forgetDeadline(b *bench, runID string) {
	b.t.Helper()
	run := b.run(runID)
	run.Deadline = time.Time{}
	if err := b.store.UpdateRun(run); err != nil {
		b.t.Fatal(err)
	}
}

func TestAC18ARunParkedBeforeB4IsExpiredAtTheFirstSweepWhenItsDeadlinePassed(t *testing.T) {
	inBubble(t, func(b *bench) {
		old := b.slowEngine()
		runID, ticket := parkedSlow(b, old)
		old.Close()
		forgetDeadline(b, runID)
		pastGrace(ticket.Deadline)
		fresh := b.slowEngine()
		defer fresh.Close()
		expireNow(t, fresh)
		expect(t, "expired", b.stepResult(runID, verifyStep).Expired, true)
		if b.status(runID) == store.RunWaiting {
			t.Error("the run parked before B4 still waits")
		}
	})
}

func TestAC18ARunParkedBeforeB4WhoseDeadlineHasNotPassedKeepsWaitingAndGetsItsDeadline(t *testing.T) {
	inBubble(t, func(b *bench) {
		old := b.slowEngine()
		runID, ticket := parkedSlow(b, old)
		old.Close()
		forgetDeadline(b, runID)
		fresh := b.slowEngine()
		defer fresh.Close()
		expireNow(t, fresh)
		expect(t, "status", b.status(runID), store.RunWaiting)
		expect(t, "deadline written", b.run(runID).Deadline.Equal(ticket.Deadline), true)
	})
}

func TestAC20AGuardWakeWithServeStoppedExpiresTheStepFromAFreshEngine(t *testing.T) {
	inBubble(t, func(b *bench) {
		serve := b.slowEngine()
		runID, ticket := parkedSlow(b, serve)
		serve.Close()
		pastGrace(ticket.Deadline)
		wake := b.slowEngine()
		defer wake.Close()
		handler := wakes.Handler{Sweep: wake, Logger: slog.New(slog.DiscardHandler)}
		outcome, err := handler.Handle(context.Background(), wakes.ForTicket(runID, verifyStep, 1, ticket.Deadline))
		if outcome != wakes.OutcomeSwept || err != nil {
			t.Fatalf("the wake gave %s and %v", outcome, err)
		}
		wake.Wait()
		expect(t, "expired", b.stepResult(runID, verifyStep).Expired, true)
	})
}

package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const verifiedTrue = `{"verified":true}`

const verifiedField = "verified"

type doorMinter struct{}

func (doorMinter) Mint(ref tickets.Ref) string {
	return tickets.Mint(ticketKey(), "https://door.example", ref)
}

const verifyOutput = `"output":{"type":"object","required":["verified"],"properties":{"verified":{"type":"boolean"}}}`

func slowStep(access string) string {
	return `{"id":"verify","kind":"tool","tool":"verify","access":"` + access + `","slow":true,"deadline":"2h",` +
		verifyOutput + `}`
}

func (b *bench) slowEngine() *engine.Engine {
	return engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		Tickets: doorMinter{},
	})
}

// parks scripts the slow tool to start its job and return nothing, and keeps the ticket its call carried.
func parks(b *bench) *wire.Ticket {
	held := &wire.Ticket{}
	b.stub.On("verify", script(func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		if req.Ticket != nil {
			*held = *req.Ticket
		}
		return wire.ExecuteResponse{Parked: true}, nil
	}))
	return held
}

func refOf(t *testing.T, ticket *wire.Ticket, now time.Time) tickets.Ref {
	t.Helper()
	token := ticket.URL[strings.LastIndex(ticket.URL, "/")+1:]
	ref, err := tickets.Open(ticketKey(), token, now)
	if err != nil {
		t.Fatalf("the minted ticket does not open: %v", err)
	}
	return ref
}

func TestAC116ASlowToolThatReturnsNothingParksTheRunWithAMarkerAndNoAddress(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		ticket := parks(b)
		started := time.Now()
		runID, err := e.Start(engine.StartRequest{Plan: planOf(t, slowStep("read"))})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expect(t, "status", b.status(runID), store.RunWaiting)
		res := b.stepResult(runID, "verify")
		expect(t, "step", res.Status, events.StatusWaiting)
		expect(t, "awaiting", res.Awaiting, slowtool.Event("verify", 1))
		if !strings.HasPrefix(ticket.URL, "https://door.example/tickets/") ||
			!ticket.Deadline.Equal(started.Add(2*time.Hour).Truncate(time.Second)) {
			t.Errorf("the call carried %+v", ticket)
		}
		results := typed(b.events(runID), events.TypeToolCallResult)
		if len(results) != 1 || !strings.Contains(fmt.Sprint(results[0].Content), `"parked":true`) {
			t.Fatalf("the tool result is not the parked marker: %+v", results)
		}
		stream, _ := json.Marshal(b.events(runID))
		if strings.Contains(string(stream), "/tickets/") || strings.Contains(string(stream), ticket.URL) {
			t.Error("an event holds the ticket address")
		}
	})
}

func TestAC118TheFirstAnswerTheSchemaAcceptsBecomesTheUntrustedOutputAndASecondChangesNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		ticket := parks(b)
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, slowStep("read"))})
		e.Wait()
		ref := refOf(t, ticket, time.Now())
		var refused *tickets.Refused
		if _, err := e.AnswerTicket(ref, map[string]any{verifiedField: "yes"}); !errors.As(err, &refused) ||
			strings.Join(refused.Fields, ",") != "/verified" {
			t.Fatalf("a refused answer gave %v", err)
		}
		expect(t, "status after a refused answer", b.status(runID), store.RunWaiting)
		if first, err := e.AnswerTicket(ref, map[string]any{verifiedField: true}); !first || err != nil {
			t.Fatalf("the first answer gave %v %v", first, err)
		}
		e.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		res := b.stepResult(runID, "verify")
		if !res.Untrusted || asText(t, res.Output) != verifiedTrue {
			t.Errorf("the step ended %+v", res)
		}
		secondChangesNothing(t, b, e, ref, runID)
	})
}

func secondChangesNothing(t *testing.T, b *bench, e *engine.Engine, ref tickets.Ref, runID string) {
	t.Helper()
	for _, repeat := range []any{map[string]any{verifiedField: false}, map[string]any{verifiedField: "yes"}} {
		if first, err := e.AnswerTicket(ref, repeat); first || !errors.Is(err, tickets.ErrAnswered) {
			t.Errorf("a different answer %v to a finished run gave %v %v, not already answered", repeat, first, err)
		}
	}
	if first, err := e.AnswerTicket(ref, map[string]any{verifiedField: true}); first || err != nil {
		t.Errorf("the same answer again gave %v %v, not already received", first, err)
	}
	if asText(t, b.stepResult(runID, "verify").Output) != verifiedTrue {
		t.Error("a second answer changed the output")
	}
	if len(named(b.events(runID), events.NameWaitEnded)) != 1 {
		t.Error("the delivery did not end the wait once")
	}
}

func TestAC118ASecondAnswerToAWaitingRunIsAlreadyReceived(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		ticket := parks(b)
		p := planOf(t, slowStep("read"), `{"id":"ask","kind":"waitFor","event":"later"}`)
		runID, _ := e.Start(engine.StartRequest{Plan: p})
		e.Wait()
		ref := refOf(t, ticket, time.Now())
		if first, _ := e.AnswerTicket(ref, map[string]any{verifiedField: true}); !first {
			t.Fatal("the first answer was not first")
		}
		e.Wait()
		first, err := e.AnswerTicket(ref, map[string]any{verifiedField: false})
		if first || !errors.Is(err, tickets.ErrAnswered) {
			t.Errorf("a second, different answer gave %v %v", first, err)
		}
		e.Wait()
		if asText(t, b.stepResult(runID, "verify").Output) != verifiedTrue {
			t.Error("a second answer changed the output")
		}
	})
}

func TestAC116ASlowToolThatReturnsAValueEndsWithoutParking(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		b.stub.On("verify", script(func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{Output: map[string]any{verifiedField: true}}, nil
		}))
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, slowStep("read"))})
		e.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "output", asText(t, b.stepResult(runID, "verify").Output), verifiedTrue)
	})
}

func TestAC118AnAnswerPostedBeforeTheParkIsHeldAndAppliedOnceAfterIt(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		b.stub.On("verify", script(func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			first, err := e.AnswerTicket(refOf(t, req.Ticket, time.Now()), map[string]any{verifiedField: true})
			if !first || err != nil {
				t.Errorf("an early answer gave %v %v", first, err)
			}
			return wire.ExecuteResponse{Parked: true}, nil
		}))
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, slowStep("read"))})
		e.Wait()
		e.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "output", asText(t, b.stepResult(runID, "verify").Output), verifiedTrue)
		expect(t, "wait ends", len(named(b.events(runID), events.NameWaitEnded)), 1)
	})
}

func TestAC118AHeldAnswerIsAppliedByAFreshEngineAndASlowWriteIsNeverSentAgain(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		first := b.slowEngine()
		ticket := parks(b)
		runID, _ := first.Start(engine.StartRequest{Plan: planOf(t, slowStep("write"))})
		first.Wait()
		first.Close()
		ref := refOf(t, ticket, time.Now())
		payload := map[string]any{verifiedField: true}
		held := store.TicketAnswer{RunID: runID, Path: ref.Path, Attempt: ref.Attempt, Payload: payload}
		if _, saved, err := b.store.SaveTicketAnswer(held); !saved || err != nil {
			t.Fatal(err)
		}
		fresh := b.slowEngine()
		defer fresh.Close()
		if err := fresh.ResumeLapsed(); err != nil {
			t.Fatal(err)
		}
		fresh.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "sends of the slow write", len(b.stub.CallsTo(workertest.EndpointExecute, "verify")), 1)
		ops, _ := b.store.Unresolved(runID)
		expect(t, "unresolved operations", len(ops), 0)
	})
}

func TestAC119ARunFoundRunningWithNoDriveIsResumedFromItsRecord(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		data, _ := json.Marshal(planOf(t, `{"id":"look","kind":"tool","tool":"look","access":"read"}`))
		run := store.Run{
			ID: "run_left", Agent: "demo", ThreadID: "thread_1", Mode: engine.ModeFakes,
			Status: store.RunRunning, Plan: data, Input: map[string]any{}, Created: time.Now(),
		}
		if err := b.store.CreateRun(run); err != nil {
			t.Fatal(err)
		}
		e := b.slowEngine()
		defer e.Close()
		if err := e.ResumeLapsed(); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expect(t, "status", b.status("run_left"), store.RunCompleted)
	})
}

func TestAC117ATicketForNoSlowStepOrAnEndedRunOrNoRunAnswersNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, `{"id":"look","kind":"tool","tool":"look","access":"read"}`)})
		e.Wait()
		for name, ref := range map[string]tickets.Ref{
			"no run":       {RunID: "run_none", Path: "verify", Attempt: 1},
			"a quick tool": {RunID: runID, Path: "look", Attempt: 1},
		} {
			if _, err := e.AnswerTicket(ref, map[string]any{}); !errors.Is(err, tickets.ErrGone) {
				t.Errorf("%s gave %v", name, err)
			}
		}
	})
}

func ticketKey() []byte { return []byte("bench ticket key") }

func script(execute func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error)) workertest.Script {
	return workertest.Script{Execute: execute}
}

func TestAC118AnAnswerOfAStaleAttemptOrAStepThatEndedIsRefused(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		held := &wire.Ticket{}
		b.stub.On("verify", script(func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			*held = *req.Ticket
			return wire.ExecuteResponse{Output: map[string]any{verifiedField: true}}, nil
		}))
		p := planOf(t, slowStep("read"), `{"id":"ask","kind":"waitFor","event":"later"}`)
		runID, _ := e.Start(engine.StartRequest{Plan: p})
		e.Wait()
		ended := refOf(t, held, time.Now())
		if first, err := e.AnswerTicket(ended, map[string]any{verifiedField: false}); first ||
			!errors.Is(err, tickets.ErrGone) {
			t.Errorf("an answer to a step that ended gave %v %v", first, err)
		}
		if answers, _ := b.store.TicketAnswers(runID); len(answers) != 0 {
			t.Errorf("a refused answer was kept: %+v", answers)
		}
		parked := parks(b)
		second, _ := e.Start(engine.StartRequest{Plan: planOf(t, slowStep("read"))})
		e.Wait()
		stale := refOf(t, parked, time.Now())
		stale.Attempt++
		if _, err := e.AnswerTicket(stale, map[string]any{verifiedField: true}); !errors.Is(err, tickets.ErrGone) {
			t.Errorf("an answer of an attempt the step does not wait on gave %v", err)
		}
		expect(t, "status after a stale answer", b.status(second), store.RunWaiting)
	})
}

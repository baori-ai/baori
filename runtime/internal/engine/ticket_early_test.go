package engine_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// earlyAnswerer scripts the slow tool to post its own answer before it parks, and keeps what that answer gave.
func earlyAnswerer(b *bench, e **engine.Engine, payload any) *[]error {
	got := &[]error{}
	b.stub.On("verify", script(func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		first, err := (*e).AnswerTicket(refOf(b.t, req.Ticket, time.Now()), payload)
		if !first && err == nil {
			err = errors.New("the early answer was not the first")
		}
		*got = append(*got, err)
		return wire.ExecuteResponse{Parked: true}, nil
	}))
	return got
}

func TestAC21AnEarlyAnswerIsAcceptedAtOnceAndTheCardShowsTheRunResumed(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		cards := &frontdesk.Cards{
			Desk: frontdesk.NewInside(time.Now), Tenant: "t1", Now: time.Now, Logger: slog.New(slog.DiscardHandler),
		}
		e := engine.New(engine.Options{
			Store: cards.Wrap(b.store), Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
			Tickets: doorMinter{},
		})
		defer e.Close()
		got := earlyAnswerer(b, &e, map[string]any{verifiedField: true})
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, slowStep("read"))})
		e.Wait()
		e.Wait()
		status, carded := cards.Status(runID)
		if len(*got) != 1 || (*got)[0] != nil || !carded || status == store.RunWaiting {
			t.Errorf("the early answer gave %v; the card shows %q (%v)", *got, status, carded)
		}
		expect(t, "status", b.status(runID), store.RunCompleted)
	})
}

func TestAC27AnAnswerEarlyAndLateLandsOnOneKeyMarkedDeliveredWhenTheStepResumes(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		payload := map[string]any{verifiedField: true}
		got := earlyAnswerer(b, &e, payload)
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, slowStep("read"))})
		e.Wait()
		e.Wait()
		answers, _ := b.store.TicketAnswers(runID)
		if len(answers) != 1 || !answers[0].Delivered || (*got)[0] != nil {
			t.Fatalf("the early answer: %v; kept %+v", *got, answers)
		}
		late := tickets.Ref{RunID: runID, Path: answers[0].Path, Attempt: answers[0].Attempt}
		if first, err := e.AnswerTicket(late, payload); first || err != nil {
			t.Errorf("the late repeat gave %v %v, want already received", first, err)
		}
		again, _ := b.store.TicketAnswers(runID)
		expect(t, "kept answers", len(again), 1)
	})
}

func TestAC25AC17ATicketNamingAStepOfAnotherRunOrNoRunIsRefusedAndNeverHeld(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		parks(b)
		slow, _ := e.Start(engine.StartRequest{Plan: planOf(t, slowStep("read"))})
		quick, _ := e.Start(engine.StartRequest{Plan: planOf(t, `{"id":"look","kind":"tool","tool":"look","access":"read"}`)})
		e.Wait()
		for name, ref := range map[string]tickets.Ref{
			"another run's step": {RunID: quick, Path: verifyStep, Attempt: 1},
			"an expired attempt": {RunID: slow, Path: verifyStep, Attempt: 9},
			"no run":             {RunID: "run_gone", Path: verifyStep, Attempt: 1},
		} {
			if _, err := e.AnswerTicket(ref, map[string]any{verifiedField: true}); !errors.Is(err, tickets.ErrGone) {
				t.Errorf("%s gave %v, want refused", name, err)
			}
			if held, _ := b.store.TicketAnswers(ref.RunID); len(held) != 0 {
				t.Errorf("%s was held: %+v", name, held)
			}
		}
	})
}

func TestAC26AnAnswerOfTheWrongShapeIsRefusedAndNeverApplied(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		e := b.slowEngine()
		defer e.Close()
		ticket := parks(b)
		runID, _ := e.Start(engine.StartRequest{Plan: planOf(t, slowStep("read"))})
		e.Wait()
		_, err := e.AnswerTicket(refOf(t, ticket, time.Now()), map[string]any{verifiedField: 1})
		var refused *tickets.Refused
		if !errors.As(err, &refused) {
			t.Errorf("a wrong shape gave %v, want refused with its fields", err)
		}
		held, _ := b.store.TicketAnswers(runID)
		expect(t, "kept answers", len(held), 0)
		expect(t, "status", b.status(runID), store.RunWaiting)
	})
}

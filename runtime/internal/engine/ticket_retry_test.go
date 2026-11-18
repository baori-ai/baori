package engine_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/slowtool"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	triedTwice  = `"retry":{"tries":2},`
	handOverTo  = `"otherwise":{"action":"handover","to":"support"},`
	manualCheck = "manualCheck"
	alertVia    = "#alerts"
)

// slowLine is the slow step slowStep gives with the given access, its line's failure handling put before its output.
func slowLine(access, handling string) string {
	return `{"id":"verify","kind":"tool","tool":"verify","access":"` + access + `","slow":true,"deadline":"2h",` +
		handling + verifyOutput + `}`
}

// lose lets the deadline of the ticket pass with no answer and runs the sweep, and gives the ticket it lost.
func lose(b *bench, e *engine.Engine, ticket *wire.Ticket) wire.Ticket {
	b.t.Helper()
	lost := *ticket
	pastGrace(lost.Deadline)
	expireNow(b.t, e)
	return lost
}

func runErrorCode(b *bench, runID string) string {
	b.t.Helper()
	found := typed(b.events(runID), events.TypeRunError)
	if len(found) != 1 {
		b.t.Fatalf("the run has %d RUN_ERROR events", len(found))
	}
	return found[0].Code
}

func TestAC14AC27ALostAnswerOnATriesLineGetsANewAttemptWithAFreshDeadline(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.slowEngine()
		defer e.Close()
		runID, ticket := parkedSlow(b, e, slowLine("read", triedTwice))
		first := lose(b, e, ticket)
		step := b.stepResult(runID, verifyStep)
		expect(t, "step", step.Status, events.StatusWaiting)
		expect(t, "awaiting", step.Awaiting, "ticket:verify#2")
		expect(t, "a new ticket", ticket.URL != first.URL, true)
		expect(t, "a fresh deadline", ticket.Deadline.Equal(time.Now().Add(2*time.Hour).Truncate(time.Second)), true)
		expect(t, "run deadline", b.run(runID).Deadline.Equal(ticket.Deadline), true)
		expect(t, "status", b.status(runID), store.RunWaiting)
		expect(t, "calls", len(b.stub.CallsTo(workertest.EndpointExecute, "verify")), 2)
		b.expectValidStream(runID)
	})
}

func TestAC15AC27TwoLostAnswersFailTheRunWithTicketExpiredAndOpenNoThirdTicket(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.slowEngine()
		defer e.Close()
		runID, ticket := parkedSlow(b, e, slowLine("read", triedTwice))
		lose(b, e, ticket)
		lose(b, e, ticket)
		expect(t, "status", b.status(runID), store.RunFailed)
		expect(t, "code", runErrorCode(b, runID), "ticket_expired")
		step := b.stepResult(runID, verifyStep)
		expect(t, "attempt", step.Attempt, 2)
		expect(t, "expired", step.Expired, true)
		pass(3 * time.Hour)
		expireNow(t, e)
		expect(t, "tickets minted", len(b.stub.CallsTo(workertest.EndpointExecute, "verify")), 2)
		b.expectValidStream(runID)
	})
}

func TestAC16AnAnswerOnTheFirstTicketAfterTheRetryIsRefusedAndOnlyTheSecondResumes(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.slowEngine()
		defer e.Close()
		runID, ticket := parkedSlow(b, e, slowLine("read", triedTwice))
		first := lose(b, e, ticket)
		late := tickets.Ref{RunID: runID, Path: verifyStep, Attempt: 1, Deadline: first.Deadline}
		kept, err := e.AnswerTicket(late, map[string]any{verifiedField: true})
		if kept || !errors.Is(err, tickets.ErrGone) {
			t.Fatalf("the late answer gave %v and %v, want it refused as gone", kept, err)
		}
		e.Wait()
		expect(t, "step after the late answer", b.stepResult(runID, verifyStep).Awaiting, "ticket:verify#2")
		expect(t, "status after the late answer", b.status(runID), store.RunWaiting)
		if _, err := e.AnswerTicket(refOf(t, ticket, time.Now()), map[string]any{verifiedField: true}); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		step := b.stepResult(runID, verifyStep)
		expect(t, "step", step.Status, events.StatusDone)
		expect(t, "attempt", step.Attempt, 2)
		expect(t, "status", b.status(runID), store.RunCompleted)
	})
}

// exit is a line's failure handling and where a lost answer on it leaves the run.
type exit struct {
	name, handling, status string
	check                  func(b *bench, runID string, lost wire.Ticket)
}

func exits() []exit {
	return []exit{
		{"orHandOver tells the team and stops", handOverTo, store.RunStopped, func(b *bench, runID string, lost wire.Ticket) {
			said := "Run " + runID + " of demo is handed to support: the slow tool step verify got no answer by " +
				lost.Deadline.UTC().Format(time.RFC3339) + "."
			expect(b.t, "hand-over messages", outboxStarting(b, "Run "), 1)
			expect(b.t, "hand-over words", outboxStarting(b, said), 1)
		}},
		{
			"orUse runs the fallback", `"orUse":{"id":"manual","kind":"tool","tool":"` + manualCheck + `","access":"read"},`,
			store.RunCompleted, func(b *bench, runID string, _ wire.Ticket) {
				expect(b.t, "fallback.used", len(named(b.events(runID), events.NameFallbackUsed)), 1)
			},
		},
		{"orContinue goes on with undefined", `"otherwise":{"action":"continue"},`, store.RunCompleted, nil},
		{
			"orStop stops with its reason", `"otherwise":{"action":"stop","reason":"no word from the checker"},`,
			store.RunStopped, func(b *bench, _ string, _ wire.Ticket) {
				expect(b.t, "hand-over messages", outboxStarting(b, "Run "), 0)
			},
		},
		{"no handling fails the run with ticket_expired and alerts", "", store.RunFailed, func(
			b *bench, runID string, _ wire.Ticket,
		) {
			expect(b.t, "code", runErrorCode(b, runID), "ticket_expired")
			expect(b.t, "onFailed alerts", outboxStarting(b, "run "+runID+" of demo failed"), 1)
		}},
	}
}

func TestAC14AC28ALostAnswerLeavesTheWaitByTheOneExitItsLineDeclares(t *testing.T) {
	for _, each := range exits() {
		t.Run(each.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				e := b.slowEngine()
				defer e.Close()
				b.stub.On(manualCheck, outputs(map[string]any{verifiedField: false}))
				ticket := parks(b)
				p := planOf(t, slowLine("read", each.handling))
				p.OnFailed = &plan.FailureAction{Action: plan.ActionAlert, Via: map[string]any{"slack": alertVia}}
				runID, err := e.Start(engine.StartRequest{Plan: p})
				if err != nil {
					t.Fatal(err)
				}
				e.Wait()
				lost := lose(b, e, ticket)
				expect(t, "status", b.status(runID), each.status)
				expect(t, "expired", b.stepResult(runID, verifyStep).Expired, true)
				expect(t, "tickets minted", len(b.stub.CallsTo(workertest.EndpointExecute, "verify")), 1)
				if each.check != nil {
					each.check(b, runID, lost)
				}
				b.expectValidStream(runID)
			})
		})
	}
}

// idempotentProvider is a fake outside service that starts a job once per idempotency key: a call under a key it
// already took gives the first result back and does no second write.
type idempotentProvider struct {
	mu     sync.Mutex
	keys   []string
	writes map[string]int
	ticket wire.Ticket
}

func (p *idempotentProvider) execute(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.keys = append(p.keys, req.OperationID)
	if req.Ticket != nil {
		p.ticket = *req.Ticket
	}
	if p.writes[req.OperationID] == 0 {
		p.writes[req.OperationID]++
	}
	return wire.ExecuteResponse{Parked: true}, nil
}

func TestAC17AC29ASlowWriteRetriedAfterItsDeadlineGoesUnderTheSameOperationIDAndKey(t *testing.T) {
	inBubble(t, func(b *bench) {
		e := b.slowEngine()
		defer e.Close()
		provider := &idempotentProvider{writes: map[string]int{}}
		b.stub.On("verify", script(provider.execute))
		runID, err := e.Start(engine.StartRequest{Plan: planOf(t, slowLine("write", triedTwice))})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		pass(2*time.Hour + slowtool.Grace + time.Second)
		expireNow(t, e)
		if len(provider.keys) != 2 || provider.keys[0] == "" || provider.keys[0] != provider.keys[1] {
			t.Fatalf("the provider saw the keys %v, want one key twice", provider.keys)
		}
		expect(t, "writes", len(provider.writes), 1)
		expect(t, "writes under the key", provider.writes[provider.keys[0]], 1)
		step := b.stepResult(runID, verifyStep)
		expect(t, "awaiting", step.Awaiting, "ticket:verify#2")
		expect(t, "operation kept", step.Operation, provider.keys[0])
		if !strings.Contains(provider.ticket.URL, "/tickets/") {
			t.Fatalf("the retry carried no ticket: %+v", provider.ticket)
		}
		if _, err := e.AnswerTicket(refOf(t, &provider.ticket, time.Now()), map[string]any{verifiedField: true}); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		expect(t, "status", b.status(runID), store.RunCompleted)
		b.expectValidStream(runID)
	})
}

func TestAC15ASlowStepThatExpiresInsideAContainerFailsTheRunWithTicketExpired(t *testing.T) {
	containers := []struct{ name, path, step string }{
		{"sequence", "flow.verify", `{"id":"flow","kind":"sequence","steps":[` + slowStep("read") + `]}`},
		{
			"parallel", "both.verify",
			`{"id":"both","kind":"parallel","steps":[` + slowStep("read") + `,{"id":"other","kind":"code"}]}`,
		},
	}
	for _, each := range containers {
		t.Run(each.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				e := b.slowEngine()
				defer e.Close()
				ticket := &wire.Ticket{}
				b.stub.On(each.path, script(func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
					*ticket = *req.Ticket
					return wire.ExecuteResponse{Parked: true}, nil
				}))
				runID, err := e.Start(engine.StartRequest{Plan: planOf(t, each.step)})
				if err != nil {
					t.Fatal(err)
				}
				e.Wait()
				lose(b, e, ticket)
				expect(t, "expired", b.stepResult(runID, each.path).Expired, true)
				expect(t, "status", b.status(runID), store.RunFailed)
				expect(t, "code", runErrorCode(b, runID), "ticket_expired")
				b.expectValidStream(runID)
			})
		})
	}
}

package engine_test

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	plainWrite  = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write"}`
	uniqueWrite = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","unique":["input.orderId"]}`
	typedWrite  = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write",` +
		`"output":{"type":"object","required":["id"],"properties":{"id":{"type":"string"}}}}`
	refundMade = "re_1"
	madeOutput = `{"id":"` + refundMade + `"}`
)

// dyingStore is the store of a guard process that dies right after it records a write done: that record is kept, and
// nothing the process does after it reaches the store. One of an older guard leaves out what that guard did not keep.
type dyingStore struct {
	store.Store
	dead  atomic.Bool
	older func(*store.Outcome)
}

func (s *dyingStore) UpdateOperation(id string, outcome store.Outcome) error {
	if s.dead.Load() {
		return errBroken
	}
	if s.older != nil {
		s.older(&outcome)
	}
	err := s.Store.UpdateOperation(id, outcome)
	s.dead.Store(outcome.Status == store.OpDone)
	return err
}

func (s *dyingStore) SaveStep(runID, path string, r store.StepResult) error {
	if s.dead.Load() {
		return errBroken
	}
	return s.Store.SaveStep(runID, path, r)
}

func (s *dyingStore) UpdateRun(run store.Run) error {
	if s.dead.Load() {
		return errBroken
	}
	return s.Store.UpdateRun(run)
}

func (s *dyingStore) AppendEvent(runID string, event store.Event) (int, error) {
	if s.dead.Load() {
		return 0, errBroken
	}
	return s.Store.AppendEvent(runID, event)
}

// process is a guard process over a store, with the slow tools' tickets and the loops' checkpoints.
func (b *bench) process(s store.Store, book checkpoints.Book) *engine.Engine {
	return engine.New(engine.Options{
		Approvers: approverstest.Shop(), Store: s, Worker: b.stub, Hub: b.hub, IDs: b.ids,
		Logger: slog.New(slog.DiscardHandler), Tickets: doorMinter{}, Checkpoints: book,
	})
}

// diesOnceDone runs a plan in a process that dies between the write's done record and its step save. An approval on
// the way is answered.
func (b *bench) diesOnceDone(book checkpoints.Book, input any, steps ...string) string {
	b.t.Helper()
	return b.diesOver(&dyingStore{Store: b.store}, book, input, steps...)
}

func (b *bench) diesOver(s *dyingStore, book checkpoints.Book, input any, steps ...string) string {
	b.t.Helper()
	dying := b.process(s, book)
	defer dying.Close()
	runID, err := dying.Start(engine.StartRequest{Plan: planOf(b.t, steps...), Input: input})
	if err != nil {
		b.t.Fatal(err)
	}
	dying.Wait()
	pending, err := b.store.PendingApprovals()
	if err != nil {
		b.t.Fatal(err)
	}
	for _, approval := range pending {
		if _, err := dying.Answer(approval.ID, approveWith(nil)); err != nil {
			b.t.Fatal(err)
		}
		dying.Wait()
	}
	expect(b.t, "status after the crash", b.status(runID), store.RunRunning)
	return runID
}

// comesBack drives the run in a new process over the same store.
func (b *bench) comesBack(book checkpoints.Book) *engine.Engine {
	b.t.Helper()
	after := b.process(b.store, book)
	if err := after.ResumeLapsed(); err != nil {
		b.t.Fatal(err)
	}
	after.Wait()
	return after
}

func (b *bench) sends(path string) int {
	return len(b.stub.CallsTo(workertest.EndpointExecute, path))
}

func refunded(untrusted bool, cost *events.Cost) executeFunc {
	return func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		return wire.ExecuteResponse{Output: map[string]any{"id": refundMade}, Untrusted: untrusted, Cost: cost}, nil
	}
}

// @obligation AC-31 AC-32
func TestAWriteDoneBeforeACrashIsSentOnceAndItsRunCompletes(t *testing.T) {
	cases := []struct {
		name, sent, saved, output string
		steps                     []string
	}{
		{"a plain write", refundPath, refundPath, madeOutput, []string{plainWrite, afterStep}},
		{"an approval-bound write", refundPath, refundPath, madeOutput, []string{askStep, boundWrite, afterStep}},
		{"a write with a unique key", refundPath, refundPath, madeOutput, []string{uniqueWrite, afterStep}},
		{"a write in a loop", madePath, "made", `[{"create":` + madeOutput + `}]`, []string{gatherStep, makeStep}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sentOnce := func(b *bench) {
				scriptApproval(b)
				b.gathering("s1")
				executeScript(b, "1042", refunded(false, nil))
				b.stub.On(madePath, outputs(map[string]any{"id": refundMade}))
				book := checkpoints.NewInside()
				runID := b.diesOnceDone(book, map[string]any{orderKey: "1042"}, tc.steps...)
				defer b.comesBack(book).Close()
				expect(b.t, "sends", b.sends(tc.sent), 1)
				expect(b.t, "status", b.status(runID), store.RunCompleted)
				got := b.stepResult(runID, tc.saved)
				expect(b.t, "output", asText(b.t, got.Output), tc.output)
				expect(b.t, "untrusted", got.Untrusted, false)
				b.expectValidStream(runID)
			}
			inBubble(t, sentOnce)
			onSQL(t, sentOnce)
		})
	}
}

// @obligation AC-33
func TestAReplayedAnswerStaysUntrustedAndItsCostIsCountedOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		cost := &events.Cost{Money: &plan.Money{Amount: 0.25, Currency: fakeEUR}}
		executeScript(b, "1042", refunded(true, cost))
		runID := b.diesOnceDone(nil, nil, plainWrite, afterStep)
		defer b.comesBack(nil).Close()
		expect(b.t, "sends", b.sends(refundPath), 1)
		expect(b.t, "untrusted", b.stepResult(runID, refundPath).Untrusted, true)
		updates := named(b.events(runID), events.NameCostUpdated)
		expect(b.t, "cost.updated events", len(updates), 1)
		expect(b.t, "run total", asText(b.t, updates[0].Value["runTotal"]), asText(b.t, cost))
	})
}

// @obligation AC-33
func TestAReplayedSlowWriteWaitsOnItsOwnTicketUnderTheSameOperation(t *testing.T) {
	inBubble(t, func(b *bench) {
		ticket := parks(b)
		runID := b.diesOnceDone(nil, nil, slowLine("write", triedTwice))
		pass(10 * time.Minute)
		after := b.comesBack(nil)
		defer after.Close()
		expect(b.t, "sends", b.sends(verifyStep), 1)
		step := b.stepResult(runID, verifyStep)
		expect(b.t, "step", step.Status, events.StatusWaiting)
		expect(b.t, "awaiting", step.Awaiting, "ticket:verify#1")
		expect(b.t, "operation", step.Operation, b.stub.CallsTo(workertest.EndpointExecute, verifyStep)[0].OperationID)
		expect(b.t, "run deadline", b.run(runID).Deadline.Equal(ticket.Deadline), true)
		if _, err := after.AnswerTicket(refOf(b.t, ticket, time.Now()), map[string]any{verifiedField: true}); err != nil {
			b.t.Fatal(err)
		}
		after.Wait()
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "sends at the end", b.sends(verifyStep), 1)
	})
}

// @obligation AC-37
func TestASlowWritePastItsTicketDeadlineIsSentAgainAfterAReplay(t *testing.T) {
	inBubble(t, func(b *bench) {
		ticket := parks(b)
		runID := b.diesOnceDone(nil, nil, slowLine("write", triedTwice))
		after := b.comesBack(nil)
		defer after.Close()
		expect(b.t, "sends before the deadline", b.sends(verifyStep), 1)
		lose(b, after, ticket)
		calls := b.stub.CallsTo(workertest.EndpointExecute, verifyStep)
		if len(calls) != 2 || calls[0].OperationID != calls[1].OperationID {
			b.t.Fatalf("the retry went out as %+v, want two sends under one operation id", calls)
		}
		expect(b.t, "awaiting", b.stepResult(runID, verifyStep).Awaiting, "ticket:verify#2")
	})
}

// @obligation AC-34
func TestADoneWriteIsReplayedOnlyForItsOwnRunPathAndInput(t *testing.T) {
	inBubble(t, func(b *bench) {
		executeScript(b, "1042", refunded(false, nil))
		b.stub.On("second", outputs(map[string]any{"id": "re_2"}))
		second := `{"id":"second","kind":"tool","tool":"issue-refund","access":"write"}`
		runID := b.diesOnceDone(nil, nil, plainWrite, second)
		executeScript(b, "2000", refunded(false, nil))
		after := b.comesBack(nil)
		defer after.Close()
		expect(b.t, "sends of a changed input", b.sends(refundPath), 1)
		expect(b.t, "a changed input", b.stepResult(runID, refundPath).Status, store.StepRefused)
		other, err := after.Start(engine.StartRequest{Plan: planOf(b.t, plainWrite, second)})
		if err != nil {
			b.t.Fatal(err)
		}
		after.Wait()
		expect(b.t, "sends of another run", b.sends(refundPath), 2)
		expect(b.t, "sends of another path", b.sends("second"), 1)
		expect(b.t, "status of the other run", b.status(other), store.RunCompleted)
	})
}

// doneUnanswered leaves a run whose write an older guard, which kept no answer, recorded done before it died.
func (b *bench) doneUnanswered(steps ...string) (runID, operation string) {
	b.t.Helper()
	older := func(outcome *store.Outcome) { outcome.Answer, outcome.Facts = nil, nil }
	runID = b.diesOver(&dyingStore{Store: b.store, older: older}, nil, nil, steps...)
	return runID, loop.ActionID(runID, refundPath)
}

// @obligation AC-35
func TestADoneWriteWithNoKeptAnswerParksAndAPersonGivesItsOutput(t *testing.T) {
	inBubble(t, func(b *bench) {
		executeScript(b, "1042", refunded(false, nil))
		runID, operation := b.doneUnanswered(typedWrite, afterStep)
		after := b.comesBack(nil)
		defer after.Close()
		expect(b.t, "sends", b.sends(refundPath), 1)
		expect(b.t, "status", b.status(runID), store.RunParked)
		parked, err := after.Parked()
		if err != nil || len(parked) != 1 || parked[0].OperationID != operation {
			b.t.Fatalf("the parked writes are %+v (%v)", parked, err)
		}
		settled := engine.Settlement{
			OperationID: operation, Happened: true, By: approverName, Output: map[string]any{"id": refundMade},
		}
		if _, err := after.Settle(runID, settled); err != nil {
			b.t.Fatal(err)
		}
		after.Wait()
		expect(b.t, "status after the settle", b.status(runID), store.RunCompleted)
		expect(b.t, "sends after the settle", b.sends(refundPath), 1)
		left, err := b.store.Unanswered(runID)
		if err != nil || len(left) != 0 {
			b.t.Fatalf("the person's output is not kept: %+v (%v)", left, err)
		}
		b.expectValidStream(runID)
	})
}

// @obligation AC-35
func TestADoneWriteAPersonSaysDidNotHappenIsStillNeverSentAgain(t *testing.T) {
	inBubble(t, func(b *bench) {
		executeScript(b, "1042", refunded(false, nil))
		runID, operation := b.doneUnanswered(typedWrite, afterStep)
		after := b.comesBack(nil)
		defer after.Close()
		if _, err := after.Settle(runID, engine.Settlement{OperationID: operation, By: approverName}); err != nil {
			b.t.Fatal(err)
		}
		after.Wait()
		expect(b.t, "status", b.status(runID), store.RunFailed)
		expect(b.t, "sends", b.sends(refundPath), 1)
		left, err := b.store.Unanswered(runID)
		if err != nil || len(left) != 1 {
			b.t.Fatalf("the write no longer reads as done: %+v (%v)", left, err)
		}
	})
}

// @obligation AC-33
func TestAnAnswerAnOlderGuardKeptWithoutItsTrustComesBackUntrusted(t *testing.T) {
	inBubble(t, func(b *bench) {
		executeScript(b, "1042", refunded(false, nil))
		older := func(outcome *store.Outcome) { outcome.Facts = nil }
		runID := b.diesOver(&dyingStore{Store: b.store, older: older}, nil, nil, plainWrite, afterStep)
		defer b.comesBack(nil).Close()
		expect(b.t, "sends", b.sends(refundPath), 1)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		expect(b.t, "untrusted", b.stepResult(runID, refundPath).Untrusted, true)
	})
}

func TestAWriteThatAnsweredNothingIsReplayedAsNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		executeScript(b, "1042", func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, nil
		})
		runID := b.diesOnceDone(nil, nil, plainWrite, afterStep)
		defer b.comesBack(nil).Close()
		expect(b.t, "sends", b.sends(refundPath), 1)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
	})
}

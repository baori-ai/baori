package conformance

import (
	"errors"
	"reflect"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

const keptText = `{"record":"r-1"}`

func durability(t suite.T, h Harness) {
	t.Helper()
	t.Run("18 AC-5 AC-14 an approval answered before a reopen refuses a second answer after it", func(t suite.T) {
		durable(t, h)
		answeredOnce(t, h)
	})
	t.Run("19 AC-5 a repeat key and a unique claim dedupe after a reopen", func(t suite.T) {
		durable(t, h)
		dedupedAfter(t, h)
	})
	t.Run("20 AC-6 an acknowledged answer and write step survive a crash without close", func(t suite.T) {
		durable(t, h)
		survivesCrash(t, h)
	})
	t.Run("21 AC-10 erase holds after a reopen", func(t suite.T) {
		durable(t, h)
		eraseHolds(t, h)
	})
	keptAnswers(t, h)
}

func reopen(t suite.T, h Harness, s store.Store) store.Store {
	t.Helper()
	again := h.Reopen(t.Testing(), s)
	t.Cleanup(func() { _ = again.Close() })
	return again
}

func answeredOnce(t suite.T, h Harness) {
	t.Helper()
	s := h.Fresh(t.Testing())
	withRun(t, s, "r1")
	must(t, s.CreateApproval(approvalOf(approvalID, "r1")))
	if _, err := s.AnswerApproval(approvalID, answerOf("ann")); err != nil {
		t.Fatalf("the first answer: %v", err)
	}
	again := reopen(t, h, s)
	for _, by := range []string{"ann", "bob"} {
		if _, err := again.AnswerApproval(approvalID, answerOf(by)); !errors.Is(err, store.ErrAlreadyAnswered) {
			t.Fatalf("a second answer by %s after the reopen gave %v", by, err)
		}
	}
}

func dedupedAfter(t suite.T, h Harness) {
	t.Helper()
	s := h.Fresh(t.Testing())
	record := store.Repeat{Scope: "key:k1", Key: "idem-1", Digest: "d", RunID: "r1", Expires: noon().AddDate(1, 0, 0)}
	must(t, s.SaveRepeat(record))
	if _, err := s.ClaimUnique(agentName, []string{orderID}, opID); err != nil {
		t.Fatalf("claim: %v", err)
	}
	again := reopen(t, h, s)
	got, found, err := again.Repeat("key:k1", "idem-1", noon())
	if err != nil || !found || got.RunID != "r1" {
		t.Fatalf("after the reopen the repeat key reads %+v found %v (%v)", got, found, err)
	}
	if won, err := again.ClaimUnique(agentName, []string{orderID}, "op_2"); err != nil || won {
		t.Fatalf("after the reopen another operation won the claim (%v)", err)
	}
}

func survivesCrash(t suite.T, h Harness) {
	t.Helper()
	s := h.Fresh(t.Testing())
	withRun(t, s, "r1")
	must(t, s.CreateApproval(approvalOf(approvalID, "r1")))
	if _, err := s.AnswerApproval(approvalID, answerOf("ann")); err != nil {
		t.Fatalf("the answer: %v", err)
	}
	must(t, s.CreateOperation(store.Operation{ID: opID, RunID: "r1", Path: sendPath, Status: store.OpSent}))
	again := h.Crash(t.Testing(), s)
	t.Cleanup(func() { _ = again.Close() })
	got, err := again.Approval(approvalID)
	if err != nil || got.Status != store.ApprovalApproved {
		t.Fatalf("after the crash the answered approval is %+v (%v)", got, err)
	}
	if ops, err := again.Unresolved("r1"); err != nil || len(ops) != 1 {
		t.Fatalf("after the crash the sent write step is %+v (%v)", ops, err)
	}
}

func eraseHolds(t suite.T, h Harness) {
	t.Helper()
	s := h.Fresh(t.Testing())
	everything(t, s)
	must(t, s.EraseContent("r1"))
	checkErased(t, reopen(t, h, s), "r1")
}

func keptAnswers(t suite.T, h Harness) {
	t.Helper()
	t.Run("45 AC-32 a write done before a crash is met again with its whole answer", func(t suite.T) {
		durable(t, h)
		answerSurvives(t, h.Fresh(t.Testing()), h.Crash)
	})
	t.Run("46 AC-32 a write done before a reopen is met again with its whole answer", func(t suite.T) {
		durable(t, h)
		answerSurvives(t, h.Fresh(t.Testing()), h.Reopen)
	})
	t.Run("47 AC-32 a done write with no answer takes one answer once and never reads as failed", func(t suite.T) {
		answeredLater(t, fresh(t, h))
	})
	for _, by := range []string{"", "customer:d1", "case:c1"} {
		t.Run("48 AC-36 erasing by "+eraseRoad(by)+" leaves no kept answer", func(t suite.T) {
			answerErased(t, fresh(t, h), by)
		})
	}
}

func eraseRoad(subject string) string {
	if subject == "" {
		return "run"
	}
	return subject
}

// doneWrite is a write outside any loop, as its first attempt records it.
func doneWrite() store.Operation {
	return store.Operation{ID: opID, RunID: "r1", Path: sendPath, Attempt: 1, Digest: "d", Status: store.OpPending}
}

func wholeAnswer() store.Outcome {
	return store.Outcome{Status: store.OpDone, Answer: []byte(keptText), Facts: &store.AnswerFacts{
		Untrusted: true, Cost: &events.Cost{Money: &plan.Money{Amount: 0.25, Currency: "EUR"}},
		Ticket: &store.KeptTicket{Attempt: 1, Deadline: noon()},
	}}
}

// metAgain sends a write again, as a run that comes back does, and gives the done operation it meets.
func metAgain(t suite.T, s store.Store) store.Operation {
	t.Helper()
	var settled *store.SettledOperation
	if err := s.CreateOperation(doneWrite()); !errors.As(err, &settled) {
		t.Fatalf("a done write that runs again met %v", err)
	}
	return settled.Operation
}

func answerSurvives(t suite.T, s store.Store, again func(*testing.T, store.Store) store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	must(t, s.CreateOperation(doneWrite()))
	must(t, s.UpdateOperation(opID, wholeAnswer()))
	back := again(t.Testing(), s)
	t.Cleanup(func() { _ = back.Close() })
	op, want := metAgain(t, back), wholeAnswer()
	if string(op.Answer) != keptText || !reflect.DeepEqual(op.Facts, want.Facts) {
		t.Fatalf("the answer came back as %s with %+v", op.Answer, op.Facts)
	}
	if left, err := back.Unanswered("r1"); err != nil || len(left) != 0 {
		t.Fatalf("an answered write is listed as unanswered: %+v (%v)", left, err)
	}
}

func answeredLater(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	must(t, s.CreateOperation(doneWrite()))
	must(t, s.UpdateOperation(opID, store.Outcome{Status: store.OpDone}))
	left, err := s.Unanswered("r1")
	if err != nil || len(left) != 1 || left[0].ID != opID {
		t.Fatalf("the done writes with no answer are %+v (%v)", left, err)
	}
	refused := []store.Outcome{
		{Status: store.OpFailed, Answer: []byte(keptText)}, {Status: store.OpUnknown}, {Status: store.OpDone},
	}
	for _, outcome := range refused {
		if err := s.UpdateOperation(opID, outcome); !errors.Is(err, store.ErrSettled) {
			t.Fatalf("a done write took %+v: %v", outcome, err)
		}
	}
	must(t, s.UpdateOperation(opID, store.Outcome{Status: store.OpDone, Answer: []byte("null")}))
	if err := s.UpdateOperation(opID, wholeAnswer()); !errors.Is(err, store.ErrSettled) {
		t.Fatalf("a second answer gave %v", err)
	}
	if op := metAgain(t, s); string(op.Answer) != "null" {
		t.Fatalf("an answer of nothing came back as %q", op.Answer)
	}
}

func answerErased(t suite.T, s store.Store, subject string) {
	t.Helper()
	withRun(t, s, "r1")
	must(t, s.CreateOperation(doneWrite()))
	must(t, s.UpdateOperation(opID, wholeAnswer()))
	about := []store.Run{{ID: "r1"}}
	if subject != "" {
		must(t, s.TagSubject("r1", subject))
		tagged, err := s.RunsAbout(subject)
		must(t, err)
		about = tagged
	}
	for _, run := range about {
		must(t, s.EraseContent(run.ID))
	}
	if op := metAgain(t, s); op.Answer != nil || op.Facts != nil {
		t.Fatalf("after the erase the write still holds %s with %+v", op.Answer, op.Facts)
	}
}

func reopened(t suite.T, h Harness) {
	t.Helper()
	t.Run("17 AC-1 a durable store keeps every kind across a close and a reopen", func(t suite.T) {
		durable(t, h)
		keepsEverything(t, h)
	})
}

// everything writes one record of every kind.
func everything(t suite.T, s store.Store) {
	t.Helper()
	withRun(t, s, "r1")
	must(t, s.SaveStep("r1", "a", store.StepResult{Status: stepDone, Output: "out"}))
	if _, err := s.AppendEvent("r1", eventOf(events.TypeRunStarted)); err != nil {
		t.Fatalf("append: %v", err)
	}
	must(t, s.CreateOperation(store.Operation{ID: opID, RunID: "r1", Path: sendPath, Status: store.OpSent}))
	if _, err := s.ClaimUnique(agentName, []string{orderID}, opID); err != nil {
		t.Fatalf("claim: %v", err)
	}
	must(t, s.CreateApproval(approvalOf(approvalID, "r1")))
	must(t, s.SaveCard(store.Card{ApprovalID: approvalID, Connection: "slack", Ref: "m", Revision: 1, State: "open"}))
	must(t, s.SaveOutbox(store.Message{RunID: "r1", Channel: "email", Text: "hi", Created: noon()}))
	must(t, s.SaveRepeat(store.Repeat{Scope: "k", Key: "i", RunID: "r1", Expires: noon().AddDate(1, 0, 0)}))
	must(t, s.TagSubject("r1", "customer:d1"))
}

type snapshot struct {
	Run       store.Run
	Steps     []store.StepResult
	Events    []store.Event
	Unsettled []store.Operation
	Pending   []store.Approval
	Cards     []store.Card
	Outbox    []store.Message
	About     []store.Run
	Repeat    store.Repeat
	Claimed   bool
}

func snapshotOf(t suite.T, s store.Store) snapshot {
	t.Helper()
	var got snapshot
	var err error
	got.Run, got.Steps, err = s.LoadRun("r1")
	must(t, err)
	got.Events, err = s.Events("r1", 0)
	must(t, err)
	got.Unsettled, err = s.Unresolved("r1")
	must(t, err)
	got.Pending, err = s.PendingApprovals()
	must(t, err)
	got.Cards, err = s.Cards(approvalID)
	must(t, err)
	got.Outbox, err = s.Outbox()
	must(t, err)
	got.About, err = s.RunsAbout("customer:d1")
	must(t, err)
	got.Repeat, _, err = s.Repeat("k", "i", noon())
	must(t, err)
	got.Claimed, err = s.ClaimUnique(agentName, []string{orderID}, "op_2")
	must(t, err)
	return got
}

func keepsEverything(t suite.T, h Harness) {
	t.Helper()
	s := h.Fresh(t.Testing())
	everything(t, s)
	before := snapshotOf(t, s)
	again := h.Reopen(t.Testing(), s)
	t.Cleanup(func() { _ = again.Close() })
	if after := snapshotOf(t, again); !reflect.DeepEqual(before, after) {
		t.Fatalf("after a reopen the store holds %+v, before it held %+v", after, before)
	}
}

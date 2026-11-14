package conformance

import (
	"errors"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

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

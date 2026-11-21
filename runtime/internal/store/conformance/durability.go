package conformance

import (
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

const consoleDigest = "console-digest-1"

// keptSeal is the sealed value a record keeps so a reopen can find it unchanged.
const keptSeal = "kept"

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

func consoleSessions(t suite.T, h Harness) {
	t.Helper()
	t.Run("AC-2 a console pending flow is taken once and expired ones are purged", func(t suite.T) {
		consolePendingOnce(t, h)
	})
	t.Run("AC-14 a console session renews within the absolute bound and idle wins", func(t suite.T) {
		consoleRenewed(t, h)
	})
	t.Run("AC-1 a console nonce records its first use and refuses a replay", func(t suite.T) {
		consoleNonceOnce(t, h)
	})
	t.Run("AC-8 a console session survives a reopen", func(t suite.T) {
		durable(t, h)
		consoleRestarted(t, h)
	})
}

func consolePendingOnce(t suite.T, h Harness) {
	t.Helper()
	s := fresh(t, h)
	live := store.ConsolePending{Digest: consoleDigest, Nonce: "n1", Verifier: "v1", ExpiresAt: noon().Add(time.Minute)}
	old := store.ConsolePending{Digest: "d0", Nonce: "n0", ExpiresAt: noon().Add(-time.Second)}
	must(t, s.SaveConsolePending(live))
	must(t, s.SaveConsolePending(old))
	got, err := s.TakeConsolePending(consoleDigest, noon())
	if err != nil || got.Nonce != "n1" || got.Verifier != "v1" {
		t.Fatalf("the take gave %+v, %v", got, err)
	}
	if _, err := s.TakeConsolePending(consoleDigest, noon()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a replayed take must find nothing, got %v", err)
	}
	if _, err := s.TakeConsolePending("d0", noon()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("an expired pending flow must be purged, got %v", err)
	}
}

func consoleRenewed(t suite.T, h Harness) {
	t.Helper()
	s := fresh(t, h)
	live := store.ConsoleSession{
		Digest: consoleDigest, Issuer: "shop", Subject: "sara", Environment: "prod", Company: "acme",
		AuthTime: noon(), IdleAt: noon().Add(time.Hour), AbsoluteAt: noon().Add(8 * time.Hour),
	}
	must(t, s.SaveConsoleSession(live))
	got, err := s.RenewConsoleSession(consoleDigest, noon(), noon().Add(2*time.Hour))
	if err != nil || got.Subject != "sara" || !got.IdleAt.Equal(noon().Add(2*time.Hour)) {
		t.Fatalf("the renew gave %+v, %v", got, err)
	}
	capped, err := s.RenewConsoleSession(consoleDigest, noon().Add(time.Hour), noon().Add(20*time.Hour))
	if err != nil || !capped.IdleAt.Equal(noon().Add(8*time.Hour)) {
		t.Fatalf("the idle bound must cap at the absolute bound, got %+v, %v", capped, err)
	}
	if _, err := s.RenewConsoleSession(consoleDigest, noon().Add(9*time.Hour), noon().Add(10*time.Hour)); !errors.Is(
		err, store.ErrNotFound) {
		t.Fatalf("an over-age session must be refused, got %v", err)
	}
}

func consoleNonceOnce(t suite.T, h Harness) {
	t.Helper()
	s := fresh(t, h)
	first, err := s.RecordConsoleNonce(consoleDigest, noon(), noon().Add(time.Hour))
	if err != nil || !first {
		t.Fatalf("the first use gave %v, %v", first, err)
	}
	again, err := s.RecordConsoleNonce(consoleDigest, noon(), noon().Add(time.Hour))
	if err != nil || again {
		t.Fatalf("a replayed nonce must be refused, got %v, %v", again, err)
	}
}

func consoleRestarted(t suite.T, h Harness) {
	t.Helper()
	s := h.Fresh(t.Testing())
	must(t, s.SaveConsoleSession(store.ConsoleSession{
		Digest: consoleDigest, Issuer: "shop", Subject: keptSeal, IdleAt: noon().Add(time.Hour),
		AbsoluteAt: noon().Add(8 * time.Hour),
	}))
	again := reopen(t, h, s)
	got, err := again.RenewConsoleSession(consoleDigest, noon(), noon().Add(time.Hour))
	if err != nil || got.Subject != keptSeal {
		t.Fatalf("after a reopen the session read %+v, %v", got, err)
	}
}

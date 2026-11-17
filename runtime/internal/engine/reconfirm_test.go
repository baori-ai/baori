package engine_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// heldClock is the engine's injected clock for the re-confirmation window: a set time, and no sleeping.
type heldClock struct{ at time.Time }

func (c heldClock) Now() time.Time { return c.at }

func (heldClock) Sleep(context.Context, time.Duration) error { return nil }

const viaConsole = "console"

func signedInAt() time.Time { return time.Unix(1793714400, 0) }

// highBench is a bench holding one pending high-risk approval, in a mode, with the clock at an offset from the
// sign-in.
func highBench(t *testing.T, mode string, since time.Duration) (*bench, string, store.Approval) {
	t.Helper()
	b := newBench(t)
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler), Mode: mode,
		Approvers: approverstest.Shop(), Clock: heldClock{at: signedInAt().Add(since)},
	})
	t.Cleanup(b.engine.Close)
	head := strings.Replace(planHead, `"version":"1.0.0",`, `"version":"1.0.0","risk":"high",`, 1)
	runID := b.runToRest(decodePlan(t, head+cardAsk+`]}`), nil)
	return b, runID, pendingOf(t, b)
}

func signedInAnswer(approval store.Approval, window time.Duration) engine.Verified {
	person := callers.Person{Kind: callers.KindUser, Issuer: "shop", Subject: "00u1sara", AuthTime: signedInAt()}
	return engine.Verified{
		Answer:   store.Answer{Decision: store.ApprovalApproved, Revision: approval.Revision, Via: viaConsole},
		Identity: approvers.Identity{Name: personName, Roles: []string{supportLead}}, SignedIn: &person, Window: window,
	}
}

func TestTD01M77BT3GQAc29AHighRiskSignInIsTakenWithinItsWindowOnly(t *testing.T) {
	cases := []struct {
		name   string
		since  time.Duration
		window time.Duration
		want   error
	}{
		{"one second before five minutes", 5*time.Minute - time.Second, 0, nil},
		{"at five minutes", 5 * time.Minute, 0, nil},
		{"one second after five minutes", 5*time.Minute + time.Second, 0, engine.ErrReconfirm},
		{"an issuer window of ten minutes, at it", 10 * time.Minute, 10 * time.Minute, nil},
		{"ten minutes of the issuer, one second past", 10*time.Minute + time.Second, 10 * time.Minute, engine.ErrReconfirm},
		{"an issuer window of one minute, one second past", time.Minute + time.Second, time.Minute, engine.ErrReconfirm},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, runID, approval := highBench(t, engine.ModeLive, c.since)
			_, err := b.engine.AnswerVerified(approval.ID, signedInAnswer(approval, c.window))
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
			b.engine.Wait()
			if c.want != nil {
				expect(t, "the approval stays open", pendingOf(t, b).Status, store.ApprovalPending)
				expect(t, "nothing ran on", b.status(runID), store.RunWaiting)
			}
		})
	}
}

func TestTD01M77BT3GQAc29AnOperatorKeyAloneIsRefusedLiveAndFakesKeepTheDevKey(t *testing.T) {
	b, runID, approval := highBench(t, engine.ModeLive, 0)
	answer := store.Answer{Decision: store.ApprovalApproved, By: personName, Revision: approval.Revision}
	if _, err := b.engine.Answer(approval.ID, answer); !errors.Is(err, engine.ErrReconfirm) {
		t.Fatalf("an operator key in live mode: got %v, want a fresh sign-in asked", err)
	}
	refused := named(b.events(runID), events.NameApprovalAnswerRefused)
	if len(refused) != 1 || refused[0].Value["reason"] != "reconfirm" {
		t.Errorf("got %v, want the refusal recorded as reconfirm", refused)
	}
	verified := signedInAnswer(approval, 0)
	verified.SignedIn = nil
	if _, err := b.engine.AnswerVerified(approval.ID, verified); !errors.Is(err, engine.ErrHighRisk) {
		t.Errorf("a chat channel: got %v, want refused as high risk", err)
	}
	stale := signedInAnswer(approval, 0)
	stale.SignedIn.AuthTime = time.Time{}
	if _, err := b.engine.AnswerVerified(approval.ID, stale); !errors.Is(err, engine.ErrReconfirm) {
		t.Errorf("a sign-in with no auth time: got %v, want a fresh sign-in asked", err)
	}
	b.expectValidStream(runID)
	fakes, _, held := highBench(t, engine.ModeFakes, time.Hour)
	if _, err := fakes.engine.Answer(held.ID, answer); err != nil {
		t.Errorf("the dev key on fakes: got %v, want taken", err)
	}
}

func TestAC29AnOperatorKeyKeepsAnsweringANonHighRiskApprovalLive(t *testing.T) {
	b := newBench(t)
	b.engine = b.newEngine(engine.ModeLive)
	t.Cleanup(b.engine.Close)
	b.runToRest(decodePlan(t, planHead+cardAsk+`]}`), nil)
	approval := pendingOf(t, b)
	answer := store.Answer{Decision: store.ApprovalApproved, By: personName, Revision: approval.Revision}
	if _, err := b.engine.Answer(approval.ID, answer); err != nil {
		t.Errorf("got %v, want a medium-risk answer taken from an operator key", err)
	}
}

func TestAC34TwoAnswersAtOnceFromTwoChannelsLetTheFirstWinAndTellTheSecond(t *testing.T) {
	b, runID, approval := highBench(t, engine.ModeLive, time.Minute)
	results := make([]error, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			_, results[i] = b.engine.AnswerVerified(approval.ID, signedInAnswer(approval, 0))
		})
	}
	wg.Wait()
	b.engine.Wait()
	won, told := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			won++
		case engine.ReasonOf(err) == "answered":
			told++
		}
	}
	if won != 1 || told != 1 {
		t.Fatalf("got %v, want one answer taken and the other told it is already answered", results)
	}
	if answered := named(b.events(runID), events.NameApprovalAnswered); len(answered) != 1 {
		t.Errorf("got %d answers recorded, want one", len(answered))
	}
	expect(t, "the run went on once", b.status(runID), store.RunCompleted)
	if _, err := b.engine.Answer(approval.ID, store.Answer{
		Decision: store.ApprovalDeclined, By: personName,
		Revision: approval.Revision,
	}); err == nil {
		t.Error("a third answer by double click was taken")
	}
}

func TestAC35TheAnswerRecordHoldsThePersonTheSignInTimeAndTheChannel(t *testing.T) {
	b, runID, approval := highBench(t, engine.ModeLive, time.Minute)
	got, err := b.engine.AnswerVerified(approval.ID, signedInAnswer(approval, 0))
	if err != nil {
		t.Fatal(err)
	}
	answer := got.Answers[0]
	if answer.Person != "shop#00u1sara" || !answer.SignedInAt.Equal(signedInAt()) || answer.Via != viaConsole {
		t.Errorf("got %+v, want the person, the sign-in time used and the channel", answer)
	}
	b.engine.Wait()
	value := named(b.events(runID), events.NameApprovalAnswered)[0].Value
	if value["person"] != "shop#00u1sara" || value["via"] != viaConsole {
		t.Errorf("got %v, want approval.answered to carry the person and the channel", value)
	}
	b.expectValidStream(runID)
}

package engine_test

import (
	"log/slog"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The guard for a check run failure under load (D-01M7S2AV1P0B6H9JFAKF7EAKTB): the answered card's report reached the
// run before the resumed run took its lock, so notify.sent of the answered card landed on the stream only on a slow
// machine. Pause keeps the run from resuming, which forces that order every time.
func TestACardReportOfAnAnsweredApprovalStaysOffTheStreamEvenBeforeTheRunResumes(t *testing.T) {
	b := newBench(t)
	service, err := controls.New(b.store, scheduler.SystemClock{})
	if err != nil {
		t.Fatal(err)
	}
	cards := &heldCards{}
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler), Channels: cards,
		Controls: service,
	})
	service.Effect(b.engine.Effects())
	t.Cleanup(b.engine.Close)
	runID := b.runToRest(decodePlan(t, planHead+cardAsk+`]}`), nil)
	cards.report(t, 0, cardPosted)
	approval := pendingOf(t, b)
	applied(b, service, store.ControlPause)
	sara := approvers.Identity{Name: personName, Roles: []string{supportLead}}
	answer := store.Answer{Decision: store.ApprovalApproved, Revision: approval.Revision, Via: slackChannel}
	if _, err := b.engine.AnswerVerified(approval.ID, engine.Verified{Answer: answer, Identity: sara}); err != nil {
		t.Fatal(err)
	}
	b.engine.Wait()
	expect(t, "status before the report", b.status(runID), store.RunWaiting)
	cards.report(t, 1, "answered")
	sent := named(b.events(runID), events.NameNotifySent)
	if len(sent) != 1 || sent[0].Value["card"] != cardPosted {
		t.Errorf("got %v, want only the posted card on the stream", sent)
	}
	applied(b, service, store.ControlUnpause)
	b.engine.Wait()
	expect(t, "status", b.status(runID), store.RunCompleted)
	b.expectValidStream(runID)
}

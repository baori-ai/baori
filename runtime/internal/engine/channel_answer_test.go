package engine_test

import (
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const cardAsk = `{"id":"approval","kind":"approval","approvers":["support-lead"],"via":{"slack":"#refund-approvals"}}`

type recordedCards struct {
	mu      sync.Mutex
	notes   []engine.ChannelNote
	reports sync.WaitGroup
}

func (*recordedCards) Holds(connection string) bool { return connection == slackChannel }

func (*recordedCards) Close() {}

func (r *recordedCards) Send(note engine.ChannelNote, report func([]engine.CardSent)) {
	r.mu.Lock()
	r.notes = append(r.notes, note)
	r.mu.Unlock()
	r.reports.Go(func() {
		report([]engine.CardSent{{
			Connection: slackChannel, To: "#refund-approvals", Card: outcomeFailed, Thread: cardThread, Reason: "ratelimited",
		}})
	})
}

func cardBench(t *testing.T, risk string) (*bench, *recordedCards, *plan.Plan) {
	t.Helper()
	b := newBench(t)
	cards := &recordedCards{}
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler), Channels: cards,
	})
	t.Cleanup(b.engine.Close)
	head := strings.Replace(planHead, `"version":"1.0.0",`, `"version":"1.0.0","risk":"`+risk+`",`, 1)
	return b, cards, decodePlan(t, head+cardAsk+`]}`)
}

func pendingOf(t *testing.T, b *bench) store.Approval {
	t.Helper()
	pending, err := b.store.PendingApprovals()
	if err != nil || len(pending) != 1 {
		t.Fatalf("got %v %v, want one approval", pending, err)
	}
	return pending[0]
}

func TestAC2TheEngineTellsTheChannelsAndWritesWhatTheyDid(t *testing.T) {
	b, cards, p := cardBench(t, "medium")
	runID := b.runToRest(p, nil)
	cards.reports.Wait()
	sent := named(b.events(runID), events.NameNotifySent)
	if len(cards.notes) != 1 || cards.notes[0].Kind != engine.NoteRequested || len(sent) != 1 {
		t.Fatalf("got %+v and %d events, want one requested note and its notify.sent", cards.notes, len(sent))
	}
	if sent[0].Value["card"] != outcomeFailed || sent[0].Value["reason"] != "ratelimited" ||
		sent[0].Value["thread"] != cardThread {
		t.Errorf("got %v, want the card's outcome on notify.sent", sent[0].Value)
	}
	b.expectValidStream(runID)
}

func TestAC9AVerifiedAnswerTakesTheSameStorePath(t *testing.T) {
	b, cards, p := cardBench(t, "medium")
	runID := b.runToRest(p, nil)
	approval := pendingOf(t, b)
	sara := approvers.Identity{Name: personName, Roles: []string{supportLead}}
	answer := store.Answer{Decision: store.ApprovalApproved, Revision: approval.Revision, Via: slackChannel}
	if _, err := b.engine.AnswerVerified(approval.ID, engine.Verified{
		Answer:   answer,
		Identity: approvers.Identity{Name: "kim"},
	}); !errors.Is(err, approvers.ErrIneligible) {
		t.Fatalf("AC-5: got %v, want ineligible", err)
	}
	got, err := b.engine.AnswerVerified(approval.ID, engine.Verified{Answer: answer, Identity: sara})
	if err != nil || got.Answers[0].Unverified || got.Answers[0].By != personName || got.Answers[0].Slot != supportLead {
		t.Fatalf("got %+v %v, want sara verified in the support-lead slot", got.Answers, err)
	}
	b.engine.Wait()
	expect(t, "status", b.status(runID), store.RunCompleted)
	if cards.notes[len(cards.notes)-1].Kind != engine.NoteAnswered {
		t.Errorf("got %+v, want the answer told", cards.notes)
	}
	if _, err := b.engine.AnswerVerified("apr_none", engine.Verified{Identity: sara}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("got %v, want not found", err)
	}
}

func TestAC22AHighRiskApprovalRefusesEveryVerifiedAnswer(t *testing.T) {
	b, _, p := cardBench(t, "high")
	runID := b.runToRest(p, nil)
	approval := pendingOf(t, b)
	sara := approvers.Identity{Name: personName, Roles: []string{supportLead}}
	_, err := b.engine.AnswerVerified(approval.ID, engine.Verified{Answer: store.Answer{Revision: 1}, Identity: sara})
	if !errors.Is(err, engine.ErrHighRisk) {
		t.Fatalf("got %v, want refused as high risk", err)
	}
	refusal := engine.Refusal{Via: slackChannel, Reason: "high-risk", User: "U01", Identity: personName}
	if err := b.engine.RefuseAnswer(approval.ID, refusal); err != nil {
		t.Fatal(err)
	}
	refused := named(b.events(runID), events.NameApprovalAnswerRefused)
	if len(refused) != 1 || refused[0].Value["identity"] != personName || refused[0].Value["channelUser"] != "U01" {
		t.Errorf("got %v, want the refused answer recorded", refused)
	}
	if err := b.engine.RefuseAnswer("apr_none", refusal); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("got %v, want not found", err)
	}
	b.expectValidStream(runID)
}

type heldCards struct {
	recordedCards
	held []func([]engine.CardSent)
}

func (h *heldCards) Send(note engine.ChannelNote, report func([]engine.CardSent)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.notes = append(h.notes, note)
	h.held = append(h.held, report)
}

func (h *heldCards) report(t *testing.T, index int, card string) {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.held) <= index {
		t.Fatalf("got %d reports held, want report %d", len(h.held), index)
	}
	h.held[index]([]engine.CardSent{{Connection: slackChannel, To: "#refund-approvals", Card: card, Thread: cardThread}})
}

func TestAC36ACardReportedAfterItsRunEndedLeavesRunFinishedLast(t *testing.T) {
	b := newBench(t)
	cards := &heldCards{}
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler), Channels: cards,
	})
	t.Cleanup(b.engine.Close)
	runID := b.runToRest(decodePlan(t, planHead+cardAsk+`]}`), nil)
	cards.report(t, 0, cardPosted)
	approval := pendingOf(t, b)
	sara := approvers.Identity{Name: personName, Roles: []string{supportLead}}
	answer := store.Answer{Decision: store.ApprovalApproved, Revision: approval.Revision, Via: slackChannel}
	if _, err := b.engine.AnswerVerified(approval.ID, engine.Verified{Answer: answer, Identity: sara}); err != nil {
		t.Fatal(err)
	}
	b.engine.Wait()
	expect(t, "status", b.status(runID), store.RunCompleted)
	cards.report(t, 1, "answered")
	stream := b.events(runID)
	if last := stream[len(stream)-1]; last.Type != events.TypeRunFinished {
		t.Errorf("got %s last, want RUN_FINISHED last", last.Type)
	}
	sent := named(stream, events.NameNotifySent)
	if len(sent) != 1 || sent[0].Value["card"] != cardPosted {
		t.Errorf("got %v, want only the posted card recorded on the stream", sent)
	}
	b.expectValidStream(runID)
}

const (
	cardThread   = "C1:1"
	cardPosted   = "posted"
	slackChannel = "slack"
	supportLead  = "support-lead"
)

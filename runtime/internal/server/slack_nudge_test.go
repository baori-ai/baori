package server_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func (s *slackSite) sweepAt(at time.Time) {
	s.t.Helper()
	s.moveTo(at)
	if err := s.engine.ExpireDue(); err != nil {
		s.t.Fatal(err)
	}
	s.settle()
}

func TestAC11RemindersAndEscalationPostInTheThreadOnce(t *testing.T) {
	s := newSlackSite(t, shape{})
	_, approval := s.waiting()
	s.sweepAt(approval.RemindAt.Add(-time.Second))
	if replies := s.sent("chat.postMessage"); len(replies) != 1 {
		t.Fatalf("got %d posts before the reminder is due, want the card only", len(replies))
	}
	s.sweepAt(approval.RemindAt)
	s.sweepAt(approval.EscalateAt)
	s.sweepAt(approval.EscalateAt.Add(time.Hour))
	replies := s.sent("chat.postMessage")[1:]
	if len(replies) != 2 || !strings.Contains(replies[0], "Reminder:") || !strings.Contains(replies[1], "Escalated:") {
		t.Fatalf("AC-31: got %v, want exactly one reminder and one escalation", replies)
	}
	for _, reply := range replies {
		if !strings.Contains(reply, `"thread_ts":"1793714400.000001"`) || !strings.Contains(reply, "left to answer") {
			t.Errorf("got %s, want it in the card's thread naming the time left", reply)
		}
	}
	restarted := channels.New(channels.Options{
		Store: s.store, Drivers: map[string]channels.Driver{slackChannel: s.fake}, Clock: s.clock,
		Logger: slog.New(slog.DiscardHandler),
	})
	pending, _ := s.store.Approval(approval.ID)
	for _, kind := range []string{engine.NoteReminded, engine.NoteEscalated} {
		note := engine.ChannelNote{Kind: kind, Approval: pending, Via: map[string]any{slackChannel: refundChannel}}
		if sent := restarted.Tell(note); len(sent) != 0 {
			t.Errorf("AC-31: got %v after a restart, want nothing posted again", sent)
		}
	}
}

func TestAC30AnAnsweredCardGetsNoMoreNudges(t *testing.T) {
	s := newSlackSite(t, shape{})
	_, approval := s.waiting()
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	s.sweepAt(approval.EscalateAt)
	note := engine.ChannelNote{
		Kind: engine.NoteReminded, Approval: approval,
		Via: map[string]any{slackChannel: refundChannel},
	}
	if sent := s.cards.Tell(note); len(sent) != 0 || len(s.sent("chat.postMessage")) != 1 {
		t.Errorf("got %v, want no reminder on an answered card", sent)
	}
}

func TestAC20AFailedPostRetriesOrStopsAndTheConsoleStillAnswers(t *testing.T) {
	stop := func(reason string) []error { return []error{&channels.SendError{Reason: reason, Permanent: true}} }
	x := errors.New("x")
	limited := []error{&channels.SendError{Reason: "ratelimited", RetryAfter: 3 * time.Second}}
	cases := []struct {
		name     string
		failures []error
		card     string
		reason   string
	}{
		{"a rate limit then a post", limited, postedCard, ""},
		{"a timeout then a post", []error{context.DeadlineExceeded}, postedCard, ""},
		{"a revoked token stops", stop("token_revoked"), failedCard, "token_revoked"},
		{"a removed app stops", stop("app_uninstalled"), failedCard, "app_uninstalled"},
		{"four transient failures give up", []error{x, x, x, x}, failedCard, "unreachable"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newSlackSite(t, shape{})
			s.fake.FailPosts(c.failures...)
			runID, approval := s.waiting()
			sent := s.named(runID, events.NameNotifySent)
			last := sent[len(sent)-1]
			if last["card"] != c.card || (c.reason != "" && last["reason"] != c.reason) {
				t.Fatalf("got %v, want %s %s", last, c.card, c.reason)
			}
			expect(t, "status", s.engineStatus(runID), store.RunWaiting)
			s.expectStatus(http.MethodPost, "/api/approvals/"+approval.ID,
				`{"decision":"approved","by":"sara","revision":1}`, http.StatusOK)
			s.settle()
			expect(t, "status", s.engineStatus(runID), store.RunCompleted)
		})
	}
}

func TestAC34AnExpiredTriggerLeavesTheCardAnswerableOnce(t *testing.T) {
	s := newSlackSite(t, shape{})
	runID, approval := s.waiting()
	s.fake.ExpireTriggers()
	s.pressAs(button(channels.PressChange, saraSlack, approval))
	if len(s.sent("views.open")) != 0 || !strings.Contains(s.logs.String(), "expired_trigger_id") {
		t.Fatalf("got %v, want the modal not opened and the reason logged", s.sent("views.open"))
	}
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	s.pressAs(button(channels.PressApprove, saraSlack, approval))
	if got := len(s.named(runID, events.NameApprovalAnswered)); got != 1 {
		t.Errorf("got %d answers, want the engine to see one", got)
	}
	s.pressAs(button(channels.PressChange, saraSlack, approval))
	if !hasText(s.sent("chat.postEphemeral"), "already has its answer") {
		t.Errorf("got %v, want a change on an answered card told so", s.sent("chat.postEphemeral"))
	}
}

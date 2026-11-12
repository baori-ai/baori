package channels_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

type stillClock struct {
	slept []time.Duration
}

func (c *stillClock) Now() time.Time { return time.Unix(1793714400, 0) }

func (c *stillClock) Sleep(ctx context.Context, d time.Duration) error {
	c.slept = append(c.slept, d)
	return ctx.Err()
}

type brokenStore struct {
	*memory.Store
}

var errStore = errors.New("the store is down")

func (brokenStore) Cards(string) ([]store.Card, error) { return nil, errStore }

func (brokenStore) SaveCard(store.Card) error { return errStore }

func (brokenStore) Approval(string) (store.Approval, error) { return store.Approval{}, errStore }

type failing struct {
	*slack.Fake
}

func (failing) Update(context.Context, string, channels.Card) error {
	return &channels.SendError{Reason: "message_not_found", Permanent: true}
}

func (failing) Reply(context.Context, string, string) error {
	return &channels.SendError{Reason: rateLimited}
}

func (failing) Ephemeral(context.Context, string, string, string) error {
	return &channels.SendError{Reason: rateLimited}
}

func serviceOf(st store.Store, driver channels.Driver, logs *bytes.Buffer) (*channels.Service, *stillClock) {
	clock := &stillClock{}
	return channels.New(channels.Options{
		Store: st, Drivers: map[string]channels.Driver{slackChannel: driver}, Clock: clock,
		Logger: slog.New(slog.NewTextHandler(logs, nil)),
	}), clock
}

func TestAC20RetriesWaitAsSlackSaysAndDouble(t *testing.T) {
	fake := slack.NewFake()
	fake.FailPosts(&channels.SendError{Reason: rateLimited, RetryAfter: 90 * time.Second}, errors.New("x"),
		errors.New("y"))
	service, clock := serviceOf(memory.New(), fake, &bytes.Buffer{})
	sent := service.Tell(refundNote())
	if len(sent) != 1 || sent[0].Card != postedCard || sent[0].Connection != slackChannel {
		t.Fatalf("got %+v, want the card posted on the fourth try", sent)
	}
	want := []time.Duration{30 * time.Second, 30 * time.Second, 30 * time.Second}
	if len(clock.slept) != 3 || clock.slept[0] != want[0] || clock.slept[2] != want[2] {
		t.Errorf("got %v, want waits held to the most", clock.slept)
	}
	if got := service.Connections(); len(got) != 1 || got[0] != slackChannel {
		t.Errorf("got %v", got)
	}
}

func TestAC20AStoppedClockEndsTheRetries(t *testing.T) {
	fake := slack.NewFake()
	fake.FailPosts(errors.New("x"))
	clock := &stillClock{}
	service := channels.New(channels.Options{
		Store: memory.New(), Drivers: map[string]channels.Driver{slackChannel: fake}, Logger: slog.New(slog.DiscardHandler),
		Clock: stoppedClock{clock},
	})
	if sent := service.Tell(refundNote()); sent[0].Card != failedCard || sent[0].Reason != "unreachable" {
		t.Errorf("got %+v, want it failed", sent)
	}
}

type stoppedClock struct {
	*stillClock
}

func (stoppedClock) Sleep(context.Context, time.Duration) error { return context.Canceled }

func TestAC28AFailedUpdateOrReplyIsReportedNotFatal(t *testing.T) {
	logs := &bytes.Buffer{}
	st := memory.New()
	service, _ := serviceOf(st, failing{slack.NewFake()}, logs)
	service.Tell(refundNote())
	note := refundNote()
	note.Kind = engine.NoteExpired
	note.Approval.Status = store.ApprovalExpired
	if sent := service.Tell(note); len(sent) != 1 || sent[0].Card != failedCard || sent[0].Reason != "message_not_found" {
		t.Errorf("got %+v, want the update failure reported", sent)
	}
	note.Kind = engine.NoteReminded
	note.Approval.ExpiresAt = time.Time{}
	if sent := service.Tell(note); len(sent) != 1 || sent[0].Card != failedCard {
		t.Errorf("got %+v, want the reply failure reported", sent)
	}
	if !strings.Contains(logs.String(), "reason=message_not_found") {
		t.Errorf("got %s, want the reason logged", logs)
	}
}

func TestAStoreThatFailsLosesNoRun(t *testing.T) {
	logs := &bytes.Buffer{}
	service, _ := serviceOf(brokenStore{memory.New()}, slack.NewFake(), logs)
	if sent := service.Tell(refundNote()); len(sent) != 1 || sent[0].Card != postedCard {
		t.Errorf("got %+v, want the card posted", sent)
	}
	note := refundNote()
	note.Kind = engine.NoteAnswered
	if sent := service.Tell(note); len(sent) != 0 {
		t.Errorf("got %+v, want nothing to update", sent)
	}
	if !strings.Contains(logs.String(), "could not be recorded") || !strings.Contains(logs.String(), "could not be read") {
		t.Errorf("got %s, want both failures logged", logs)
	}
}

func TestAC20SendShowsNotesInOrderAwayFromTheCallerAndNothingAfterClose(t *testing.T) {
	service, _ := serviceOf(memory.New(), slack.NewFake(), &bytes.Buffer{})
	var mu sync.Mutex
	reported := []string{}
	report := func(sent []engine.CardSent) {
		mu.Lock()
		defer mu.Unlock()
		for _, card := range sent {
			reported = append(reported, card.Card)
		}
	}
	service.Send(refundNote(), report)
	answered := refundNote()
	answered.Kind = engine.NoteAnswered
	service.Send(answered, report)
	service.Wait()
	if strings.Join(reported, " then ") != "posted then answered" {
		t.Fatalf("got %v, want the card posted then answered", reported)
	}
	service.Close()
	service.Send(refundNote(), func([]engine.CardSent) { t.Error("got a report after close") })
	service.Wait()
}

const (
	slackChannel    = "slack"
	saraName        = "sara"
	amountField     = "amount"
	rateLimited     = "ratelimited"
	saraUser        = "U01"
	answeredCard    = "answered"
	firstApproval   = "apr_1"
	unknownApproval = "apr_9"
	changeRefused   = "change-refused"
	postedCard      = "posted"
	failedCard      = "failed"
	supportLead     = "support-lead"
	noteField       = "note"
	signingEnv      = "SLACK_SIGNING_SECRET"
)
